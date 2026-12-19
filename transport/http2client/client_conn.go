package http2client

import (
	"context"
	"math"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/pipe"
	"github.com/sagernet/sing/common/x/list"
)

const (
	frameSize               = 1 << 14
	initialWindow           = 65535
	maxHeaderBytes          = 1 << 20
	defaultStreamWindow     = 4 << 20
	defaultConnectionWindow = 16 << 20
	defaultMaxStreams       = 1000
	defaultPingTimeout      = 15 * time.Second
)

var ErrExtendedConnectUnsupported = E.New("server does not support HTTP/2 extended CONNECT")

type clientConn struct {
	conn       net.Conn
	config     Config
	access     sync.Mutex
	err        error
	draining   bool
	rotateAt   time.Time
	done       chan struct{}
	settings   chan struct{}
	closeIdle  *atomic.Bool
	extended   bool
	nextID     uint32
	maxStreams uint32
	streams    map[uint32]*StreamConn

	initialSend   int64
	sendWindow    int64
	receiveWindow receiveWindow
	writers       list.List[*StreamConn]
	control       []writeControl
	writeReady    sync.Cond
	controlSpace  sync.Cond

	pingTimer   *time.Timer
	pingPending bool
}

func newClientConn(conn net.Conn, config Config, closeIdle *atomic.Bool) *clientConn {
	cc := &clientConn{
		conn:          conn,
		config:        config,
		done:          make(chan struct{}),
		settings:      make(chan struct{}),
		closeIdle:     closeIdle,
		nextID:        1,
		maxStreams:    defaultMaxStreams,
		streams:       make(map[uint32]*StreamConn),
		initialSend:   initialWindow,
		sendWindow:    initialWindow,
		receiveWindow: receiveWindow{available: int(config.ConnectionReceiveWindow)},
	}
	cc.writeReady.L = &cc.access
	cc.controlSpace.L = &cc.access
	if config.SendPingTimeout > 0 {
		cc.access.Lock()
		cc.pingTimer = time.AfterFunc(config.SendPingTimeout, cc.ping)
		cc.access.Unlock()
	}
	go cc.writeLoop()
	go cc.readLoop()
	return cc
}

func (cc *clientConn) isClosed() bool {
	select {
	case <-cc.done:
		return true
	default:
		return false
	}
}

func (cc *clientConn) waitSettings(ctx context.Context) error {
	select {
	case <-cc.settings:
		return nil
	case <-cc.done:
		return cc.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

type connState uint8

const (
	connReady connState = iota
	connUnavailable
	connWaitSettings
)

func (cc *clientConn) state(extended bool) connState {
	if cc.err != nil || cc.draining {
		return connUnavailable
	}
	if !cc.rotateAt.IsZero() && !time.Now().Before(cc.rotateAt) {
		cc.draining = true
		cc.writeReady.Signal()
		return connUnavailable
	}
	if extended || cc.nextID > 1 {
		select {
		case <-cc.settings:
		default:
			return connWaitSettings
		}
	}
	if cc.maxStreams != 0 && uint32(len(cc.streams)) >= cc.maxStreams || cc.config.MaxConcurrentStreams > 0 && len(cc.streams) >= cc.config.MaxConcurrentStreams {
		return connUnavailable
	}
	return connReady
}

func (cc *clientConn) openStream(request Request, keep bool) (*StreamConn, error) {
	if cc.maxStreams == 0 {
		return nil, E.New("HTTP/2 server allows no concurrent streams")
	}
	if request.Protocol != "" && !cc.extended {
		return nil, ErrExtendedConnectUnsupported
	}
	stream := &StreamConn{
		conn:          cc,
		id:            cc.nextID,
		keepSession:   keep,
		sendWindow:    cc.initialSend,
		receiveWindow: receiveWindow{available: int(cc.config.StreamReceiveWindow)},
		response:      make(chan struct{}),
		readable:      make(chan struct{}, 1),
		written:       make(chan writeResult, 1),
		readDeadline:  pipe.MakeDeadline(),
		writeDeadline: pipe.MakeDeadline(),
	}
	if cc.nextID == 1 && cc.config.ConnectionRotationInterval > 0 {
		cc.rotateAt = time.Now().Add(cc.config.ConnectionRotationInterval)
	}
	cc.streams[stream.id] = stream
	cc.nextID += 2
	if cc.nextID > math.MaxInt32 {
		cc.draining = true
	}
	if !request.ResponseDeadline.IsZero() {
		stream.responseTimer = time.AfterFunc(time.Until(request.ResponseDeadline), stream.responseTimeout)
	}
	cc.queueControl(func(w *frameWriter) error { return w.writeHeaders(stream.id, request) })
	return stream, nil
}

func (cc *clientConn) ping() {
	cc.access.Lock()
	if cc.err != nil {
		cc.access.Unlock()
		return
	}
	if cc.pingPending {
		cc.access.Unlock()
		cc.close(os.ErrDeadlineExceeded)
		return
	}
	cc.pingPending = true
	cc.queueControl(func(w *frameWriter) error { return w.WritePing(false, [8]byte{}) })
	cc.pingTimer.Reset(cc.config.PingTimeout)
	cc.access.Unlock()
}

func (cc *clientConn) closeIfIdle() bool {
	cc.access.Lock()
	defer cc.access.Unlock()
	if len(cc.streams) > 0 {
		return false
	}
	cc.draining = true
	cc.writeReady.Signal()
	return true
}

func (cc *clientConn) close(err error) {
	cc.access.Lock()
	if cc.err != nil {
		cc.access.Unlock()
		return
	}
	cc.err = err
	close(cc.done)
	if cc.pingTimer != nil {
		cc.pingTimer.Stop()
	}
	for _, stream := range cc.streams {
		stream.fail(err)
	}
	cc.control = nil
	cc.writeReady.Signal()
	cc.controlSpace.Signal()
	cc.access.Unlock()
	cc.conn.Close()
}
