//go:build darwin

package local

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/sagernet/sing-box/dns"
	dnsTransport "github.com/sagernet/sing-box/dns/transport"
	"github.com/sagernet/sing-box/dns/transport/mdns"
	E "github.com/sagernet/sing/common/exceptions"

	mDNS "github.com/miekg/dns"
)

func (t *Transport) systemExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	question := message.Question[0]
	var interfaceIndex uint32
	if t.interfaceMonitor != nil && !mdns.IsLocalDomain(question.Name) {
		defaultInterface := t.interfaceMonitor.DefaultInterface()
		if defaultInterface != nil && !slices.Contains(t.interfaceMonitor.MyInterfaces(), defaultInterface.Name) {
			interfaceIndex = uint32(defaultInterface.Index)
		}
	}
	t.system.exchangeAsync(ctx, interfaceIndex, question.Name, question.Qtype, question.Qclass, func(response *mDNS.Msg, err error) {
		if err != nil {
			if rcodeError, ok := errors.AsType[dns.RcodeError](err); ok {
				callback(dns.FixedResponseStatus(message, int(rcodeError)), nil)
				return
			}
			callback(nil, err)
			return
		}
		response.Id = message.Id
		response.Response = true
		response.RecursionAvailable = true
		callback(response, nil)
	})
}

// The mDNSResponder daemon speaks an undocumented binary protocol over a
// AF_UNIX SOCK_STREAM socket. The framing below is taken from the client
// stub of Apple's open-source mDNSResponder (mDNSShared/dnssd_ipc.h,
// dnssd_clientstub.c and uds_daemon.c). All multi-byte fields are
// big-endian. A connection opened with connection_request acts as a shared
// connection (DNSServiceCreateConnection): subsequent requests on the same
// stream carry a unique client_context in header bytes 16-24, which the
// daemon echoes back in every reply, allowing concurrent queries to be
// demultiplexed. With IPC_FLAGS_NOERRSD set the daemon does not expect the
// SCM_RIGHTS error-return socket used by Apple's stub; request errors are
// instead delivered as async_error_op replies, and success produces no
// acknowledgment at all. A query is cancelled by sending cancel_request
// with the same client_context and no payload.
const (
	mdnsResponderSocketPath        = "/var/run/mDNSResponder"
	mdnsResponderSocketEnv         = "DNSSD_UDS_PATH"
	mdnsResponderVersion           = 1
	mdnsResponderHeaderLength      = 28
	mdnsResponderConnectionRequest = 1  // connection_request
	mdnsResponderQueryRequest      = 8  // query_request
	mdnsResponderCancelRequest     = 63 // cancel_request
	mdnsResponderQueryReply        = 68 // query_reply_op
	mdnsResponderAsyncErrorReply   = 73 // async_error_op

	mdnsResponderFlagMoreComing          = 0x1
	mdnsResponderFlagAdd                 = 0x2
	mdnsResponderFlagReturnIntermediates = 0x1000
	mdnsResponderFlagShareConnection     = 0x4000
	mdnsResponderFlagTimeout             = 0x10000

	mdnsResponderIPCFlagNoErrorSocket = 0x4 // IPC_FLAGS_NOERRSD

	mdnsResponderErrNoError      = 0
	mdnsResponderErrNoSuchName   = -65538
	mdnsResponderErrNoSuchRecord = -65554
	mdnsResponderErrTimeout      = -65568

	mdnsResponderMaxReplyLength = 1 << 20
)

// Before Darwin 22, shared queries require a separate SCM_RIGHTS error socket.
// A standalone query returns its status on the query socket itself.
var mdnsResponderSupportsNoErrorSocket = func() bool {
	release, _ := syscall.Sysctl("kern.osrelease")
	major, _, _ := strings.Cut(release, ".")
	version, _ := strconv.Atoi(major)
	return version >= 22
}()

type systemResolver struct {
	initOnce    sync.Once
	connection  *dnsTransport.ConnPool[net.Conn]
	writeAccess sync.Mutex
	queryAccess sync.Mutex
	queryId     uint64
	queries     map[uint64]*systemPendingQuery
}

type systemPendingQuery struct {
	conn           net.Conn
	id             uint64
	name           string
	qtype          uint16
	qclass         uint16
	answers        []mDNS.RR
	hasFinalAnswer bool
	callback       func(response *mDNS.Msg, err error)
	stopContext    func() bool
	stopConn       func() bool
}

type systemCompletion struct {
	pending *systemPendingQuery
	err     error
}

func (r *systemResolver) init() {
	mode := dnsTransport.ConnPoolOrdered
	if mdnsResponderSupportsNoErrorSocket {
		mode = dnsTransport.ConnPoolSingle
		r.queries = make(map[uint64]*systemPendingQuery)
	}
	r.connection = dnsTransport.NewConnPool(dnsTransport.ConnPoolOptions[net.Conn]{
		Mode: mode,
		IsAlive: func(conn net.Conn) bool {
			return conn != nil
		},
		Close: func(conn net.Conn, cause error) {
			conn.Close()
		},
	})
}

func (r *systemResolver) close() {
	r.initOnce.Do(r.init)
	_ = r.connection.Close()
}

func (r *systemResolver) reset() {
	r.initOnce.Do(r.init)
	r.connection.Reset()
}

func (r *systemResolver) exchangeAsync(ctx context.Context, interfaceIndex uint32, name string, qtype uint16, qclass uint16, callback func(response *mDNS.Msg, err error)) {
	r.initOnce.Do(r.init)
	if !mdnsResponderSupportsNoErrorSocket {
		go func() {
			callback(r.exchangeSingle(ctx, interfaceIndex, name, qtype, qclass))
		}()
		return
	}
	for firstAttempt := true; ; firstAttempt = false {
		conn, connCtx, created, err := r.connection.AcquireShared(ctx, r.dial)
		if err != nil {
			callback(nil, err)
			return
		}
		if created {
			go r.recvLoop(conn)
		}
		r.writeAccess.Lock()
		queryId := r.register(ctx, connCtx, conn, name, qtype, qclass, callback)
		_, writeErr := conn.Write(buildQueryRequest(queryId, interfaceIndex, name, qtype, qclass))
		r.writeAccess.Unlock()
		if writeErr == nil {
			return
		}
		pending := r.take(queryId)
		r.connection.Invalidate(conn, writeErr)
		if pending == nil {
			return
		}
		if !created && firstAttempt {
			continue
		}
		callback(nil, E.Cause(writeErr, "write mDNSResponder query"))
		return
	}
}

func (r *systemResolver) exchangeSingle(ctx context.Context, interfaceIndex uint32, name string, qtype uint16, qclass uint16) (*mDNS.Msg, error) {
	conn, _, err := r.connection.Acquire(ctx, r.dial)
	if err != nil {
		return nil, err
	}
	defer r.connection.Release(conn, false)
	stopCancel := context.AfterFunc(ctx, func() {
		conn.Close()
	})
	defer stopCancel()

	status, err := writeResponderRequest(conn, buildQueryRequest(0, interfaceIndex, name, qtype, qclass))
	if err != nil {
		return nil, contextError(ctx, err)
	}
	if status != mdnsResponderErrNoError {
		return nil, darwinResolverError(name, status)
	}
	pending := systemPendingQuery{name: name, qtype: qtype, qclass: qclass}
	for {
		operation, _, data, err := readResponderReply(conn)
		if err != nil {
			return nil, contextError(ctx, err)
		}
		if operation != mdnsResponderQueryReply {
			return nil, E.New("unexpected mDNSResponder reply op ", operation)
		}
		reply, err := parseResponderReply(data)
		if err != nil {
			return nil, err
		}
		done, err := pending.handleReply(reply)
		if err != nil {
			return nil, err
		}
		if done {
			return pending.response(), nil
		}
	}
}

func (r *systemResolver) dial(ctx context.Context) (net.Conn, error) {
	socketPath := cmp.Or(os.Getenv(mdnsResponderSocketEnv), mdnsResponderSocketPath)
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", socketPath)
	if err != nil {
		return nil, E.Cause(err, "connect mDNSResponder")
	}
	if !mdnsResponderSupportsNoErrorSocket {
		return conn, nil
	}
	stopCancel := context.AfterFunc(ctx, func() {
		conn.Close()
	})
	request := appendResponderHeader(make([]byte, 0, mdnsResponderHeaderLength), mdnsResponderConnectionRequest, 0, 0, 0)
	status, err := writeResponderRequest(conn, request)
	stopCancel()
	if err != nil {
		conn.Close()
		return nil, contextError(ctx, err)
	}
	if status != mdnsResponderErrNoError {
		conn.Close()
		return nil, E.New("mDNSResponder connection request failed: error ", status)
	}
	return conn, nil
}

func writeResponderRequest(conn net.Conn, request []byte) (int32, error) {
	_, err := conn.Write(request)
	if err != nil {
		return 0, E.Cause(err, "write mDNSResponder request")
	}
	var status [4]byte
	_, err = io.ReadFull(conn, status[:])
	if err != nil {
		return 0, E.Cause(err, "read mDNSResponder status")
	}
	return int32(binary.BigEndian.Uint32(status[:])), nil
}

func (r *systemResolver) register(ctx context.Context, connCtx context.Context, conn net.Conn, name string, qtype uint16, qclass uint16, callback func(response *mDNS.Msg, err error)) uint64 {
	r.queryAccess.Lock()
	defer r.queryAccess.Unlock()
	r.queryId++
	queryId := r.queryId
	pending := &systemPendingQuery{
		conn:     conn,
		id:       queryId,
		name:     name,
		qtype:    qtype,
		qclass:   qclass,
		callback: callback,
	}
	r.queries[queryId] = pending
	pending.stopContext = context.AfterFunc(ctx, func() {
		r.cancelQuery(queryId, ctx)
	})
	pending.stopConn = context.AfterFunc(connCtx, func() {
		r.completeConnClosed(queryId, connCtx)
	})
	return queryId
}

func (r *systemResolver) take(queryId uint64) *systemPendingQuery {
	r.queryAccess.Lock()
	pending, loaded := r.queries[queryId]
	if !loaded {
		r.queryAccess.Unlock()
		return nil
	}
	delete(r.queries, queryId)
	r.queryAccess.Unlock()
	pending.stopContext()
	pending.stopConn()
	return pending
}

func (r *systemResolver) cancelQuery(queryId uint64, ctx context.Context) {
	pending := r.take(queryId)
	if pending == nil {
		return
	}
	r.releaseQuery(pending)
	pending.callback(nil, ctx.Err())
}

// DNSServiceQueryRecord keeps producing updates until the client cancels
// the operation, even after the last reply in a batch.
func (r *systemResolver) releaseQuery(pending *systemPendingQuery) {
	request := appendResponderHeader(make([]byte, 0, mdnsResponderHeaderLength), mdnsResponderCancelRequest, 0, pending.id, 0)
	r.writeAccess.Lock()
	_, err := pending.conn.Write(request)
	r.writeAccess.Unlock()
	if err != nil {
		r.connection.Invalidate(pending.conn, err)
	} else {
		r.connection.Release(pending.conn, true)
	}
}

func (r *systemResolver) completeConnClosed(queryId uint64, connCtx context.Context) {
	pending := r.take(queryId)
	if pending == nil {
		return
	}
	pending.callback(nil, context.Cause(connCtx))
}

func (r *systemResolver) finish(pending *systemPendingQuery, err error) {
	pending.stopContext()
	pending.stopConn()
	r.releaseQuery(pending)
	if err != nil {
		pending.callback(nil, err)
		return
	}
	pending.callback(pending.response(), nil)
}

func (pending *systemPendingQuery) response() *mDNS.Msg {
	return &mDNS.Msg{
		Question: []mDNS.Question{{Name: mDNS.Fqdn(pending.name), Qtype: pending.qtype, Qclass: pending.qclass}},
		Answer:   pending.answers,
	}
}

func (r *systemResolver) recvLoop(conn net.Conn) {
	for {
		operation, clientContext, data, err := readResponderReply(conn)
		if err != nil {
			r.connection.Invalidate(conn, err)
			return
		}
		switch operation {
		case mdnsResponderQueryReply:
			reply, parseErr := parseResponderReply(data)
			if parseErr != nil {
				r.connection.Invalidate(conn, parseErr)
				return
			}
			r.handleQueryReply(clientContext, reply)
		case mdnsResponderAsyncErrorReply:
			if len(data) >= 12 {
				r.completeQueryError(clientContext, binary.BigEndian.Uint32(data[0:4]), int32(binary.BigEndian.Uint32(data[8:12])))
			}
		}
	}
}

func (pending *systemPendingQuery) handleReply(reply mdnsResponderReply) (bool, error) {
	if reply.errorCode != mdnsResponderErrNoError {
		if len(pending.answers) > 0 {
			return true, nil
		}
		return true, darwinResolverError(pending.name, reply.errorCode)
	}
	if reply.flags&mdnsResponderFlagAdd != 0 && len(reply.rdata) > 0 {
		record, err := buildResourceRecord(reply)
		if err == nil {
			pending.answers = append(pending.answers, record)
			if record.Header().Rrtype == pending.qtype {
				pending.hasFinalAnswer = true
			}
		}
	}
	return pending.hasFinalAnswer && reply.flags&mdnsResponderFlagMoreComing == 0, nil
}

// On a shared connection MoreComing applies collectively to all operations
// (dns_sd.h "Collective kDNSServiceFlagsMoreComing flag"): the daemon sets it
// whenever another reply, for any query, is queued behind this one. A reply
// without it is therefore a connection-wide flush point, at which every query
// that already collected its final answer is completed.
func (r *systemResolver) handleQueryReply(queryId uint64, reply mdnsResponderReply) {
	var completions []systemCompletion
	r.queryAccess.Lock()
	pending, loaded := r.queries[queryId]
	if loaded {
		if done, err := pending.handleReply(reply); done {
			delete(r.queries, queryId)
			completions = append(completions, systemCompletion{pending: pending, err: err})
		}
	}
	if reply.flags&mdnsResponderFlagMoreComing == 0 {
		completions = r.collectReadyLocked(completions)
	}
	r.queryAccess.Unlock()
	for _, completion := range completions {
		r.finish(completion.pending, completion.err)
	}
}

func (r *systemResolver) completeQueryError(queryId uint64, flags uint32, errorCode int32) {
	var completions []systemCompletion
	r.queryAccess.Lock()
	pending, loaded := r.queries[queryId]
	if loaded {
		delete(r.queries, queryId)
		completions = append(completions, systemCompletion{pending: pending, err: darwinResolverError(pending.name, errorCode)})
	}
	if flags&mdnsResponderFlagMoreComing == 0 {
		completions = r.collectReadyLocked(completions)
	}
	r.queryAccess.Unlock()
	for _, completion := range completions {
		r.finish(completion.pending, completion.err)
	}
}

func (r *systemResolver) collectReadyLocked(completions []systemCompletion) []systemCompletion {
	for queryId, pending := range r.queries {
		if pending.hasFinalAnswer {
			delete(r.queries, queryId)
			completions = append(completions, systemCompletion{pending: pending})
		}
	}
	return completions
}

func appendResponderHeader(buffer []byte, operation uint32, dataLength int, clientContext uint64, ipcFlags uint32) []byte {
	buffer = binary.BigEndian.AppendUint32(buffer, mdnsResponderVersion)
	buffer = binary.BigEndian.AppendUint32(buffer, uint32(dataLength))
	buffer = binary.BigEndian.AppendUint32(buffer, ipcFlags)
	buffer = binary.BigEndian.AppendUint32(buffer, operation)
	buffer = binary.BigEndian.AppendUint64(buffer, clientContext)
	buffer = binary.BigEndian.AppendUint32(buffer, 0) // reg_index
	return buffer
}

func buildQueryRequest(queryId uint64, interfaceIndex uint32, name string, qtype uint16, qclass uint16) []byte {
	payloadLength := 4 + 4 + len(name) + 1 + 2 + 2
	message := make([]byte, 0, mdnsResponderHeaderLength+payloadLength)
	var ipcFlags uint32
	flags := uint32(mdnsResponderFlagReturnIntermediates | mdnsResponderFlagTimeout)
	if queryId != 0 {
		ipcFlags = mdnsResponderIPCFlagNoErrorSocket
		flags |= mdnsResponderFlagShareConnection
	}
	message = appendResponderHeader(message, mdnsResponderQueryRequest, payloadLength, queryId, ipcFlags)
	message = binary.BigEndian.AppendUint32(message, flags)
	message = binary.BigEndian.AppendUint32(message, interfaceIndex)
	message = append(message, name...)
	message = append(message, 0)
	message = binary.BigEndian.AppendUint16(message, qtype)
	message = binary.BigEndian.AppendUint16(message, qclass)
	return message
}

func readResponderReply(conn net.Conn) (operation uint32, clientContext uint64, data []byte, err error) {
	var header [mdnsResponderHeaderLength]byte
	_, err = io.ReadFull(conn, header[:])
	if err != nil {
		return
	}
	dataLength := binary.BigEndian.Uint32(header[4:8])
	if dataLength > mdnsResponderMaxReplyLength {
		err = E.New("oversized mDNSResponder reply: ", dataLength)
		return
	}
	operation = binary.BigEndian.Uint32(header[12:16])
	clientContext = binary.BigEndian.Uint64(header[16:24])
	data = make([]byte, dataLength)
	_, err = io.ReadFull(conn, data)
	return
}

type mdnsResponderReply struct {
	flags     uint32
	errorCode int32
	name      string
	rrtype    uint16
	rrclass   uint16
	ttl       uint32
	rdata     []byte
}

func parseResponderReply(data []byte) (mdnsResponderReply, error) {
	var reply mdnsResponderReply
	reader := replyReader{data: data}
	reply.flags = reader.uint32()
	reader.uint32() // interfaceIndex
	reply.errorCode = int32(reader.uint32())
	reply.name = reader.cString()
	reply.rrtype = reader.uint16()
	reply.rrclass = reader.uint16()
	rdlen := reader.uint16()
	reply.rdata = reader.bytes(int(rdlen))
	reply.ttl = reader.uint32()
	if reader.err != nil {
		return reply, reader.err
	}
	return reply, nil
}

func buildResourceRecord(reply mdnsResponderReply) (mDNS.RR, error) {
	name := mDNS.Fqdn(reply.name)
	nameBuffer := make([]byte, 256)
	offset, err := mDNS.PackDomainName(name, nameBuffer, 0, nil, false)
	if err != nil {
		return nil, err
	}
	record := make([]byte, 0, offset+10+len(reply.rdata))
	record = append(record, nameBuffer[:offset]...)
	record = binary.BigEndian.AppendUint16(record, reply.rrtype)
	record = binary.BigEndian.AppendUint16(record, reply.rrclass)
	record = binary.BigEndian.AppendUint32(record, reply.ttl)
	record = binary.BigEndian.AppendUint16(record, uint16(len(reply.rdata)))
	record = append(record, reply.rdata...)
	resourceRecord, _, err := mDNS.UnpackRR(record, 0)
	if err != nil {
		return nil, err
	}
	return resourceRecord, nil
}

// The daemon's NoSuchRecord conflates NXDOMAIN and NODATA, so it is reported as
// an empty NOERROR to avoid a false NXDOMAIN.
func darwinResolverError(name string, code int32) error {
	switch code {
	case mdnsResponderErrNoSuchRecord:
		return dns.RcodeSuccess
	case mdnsResponderErrNoSuchName:
		return dns.RcodeNameError
	case mdnsResponderErrTimeout:
		return E.New("mDNSResponder query timeout for ", name)
	default:
		return E.New("mDNSResponder query failed for ", name, ": error ", code)
	}
}

func contextError(ctx context.Context, err error) error {
	ctxErr := ctx.Err()
	if ctxErr != nil {
		return ctxErr
	}
	return err
}

type replyReader struct {
	data   []byte
	offset int
	err    error
}

func (r *replyReader) uint32() uint32 {
	if r.err != nil || r.offset+4 > len(r.data) {
		r.fail()
		return 0
	}
	value := binary.BigEndian.Uint32(r.data[r.offset:])
	r.offset += 4
	return value
}

func (r *replyReader) uint16() uint16 {
	if r.err != nil || r.offset+2 > len(r.data) {
		r.fail()
		return 0
	}
	value := binary.BigEndian.Uint16(r.data[r.offset:])
	r.offset += 2
	return value
}

func (r *replyReader) cString() string {
	if r.err != nil {
		return ""
	}
	end := r.offset
	for end < len(r.data) && r.data[end] != 0 {
		end++
	}
	if end >= len(r.data) {
		r.fail()
		return ""
	}
	value := string(r.data[r.offset:end])
	r.offset = end + 1
	return value
}

func (r *replyReader) bytes(length int) []byte {
	if r.err != nil || length < 0 || r.offset+length > len(r.data) {
		r.fail()
		return nil
	}
	value := r.data[r.offset : r.offset+length]
	r.offset += length
	return value
}

func (r *replyReader) fail() {
	if r.err == nil {
		r.err = E.New("truncated mDNSResponder reply")
	}
}
