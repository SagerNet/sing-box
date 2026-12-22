//go:build linux

package libbox

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"os"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/srs"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"golang.org/x/sys/unix"
)

func (w *platformInterfaceWrapper) CreateAutoRedirect(options adapter.AutoRedirectOptions) (adapter.AutoRedirectSession, error) {
	encodedOptions, err := encodeAutoRedirectOptions(options)
	if err != nil {
		return nil, err
	}
	socketPair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, E.Cause(err, "create judge flow socketpair")
	}
	defer unix.Close(socketPair[1])
	serverConn, err := connFromFileDescriptor(socketPair[0], "auto-redirect-judge-server")
	if err != nil {
		return nil, E.Cause(err, "open judge flow server socket")
	}
	judgeServer := newJudgeFlowServer(serverConn, options.Handler)
	session, err := w.iif.CreateAutoRedirect(encodedOptions, &autoRedirectHandlerWrapper{
		judgeFlowFD:               socketPair[1],
		listenerFileDescriptor:    options.RedirectListenerFileDescriptor,
		packetFileDescriptor:      options.RedirectPacketFileDescriptor,
		routeAddressSetDescriptor: options.RouteAddressSetFileDescriptor,
		logger:                    options.TunOptions.Logger,
	})
	if err != nil {
		_ = judgeServer.Close()
		return nil, err
	}
	return &autoRedirectSessionWrapper{
		session:     session,
		judgeServer: judgeServer,
	}, nil
}

type autoRedirectSessionWrapper struct {
	session     AutoRedirectSession
	judgeServer *judgeFlowServer
}

func (w *autoRedirectSessionWrapper) Close() error {
	return common.Close(w.judgeServer, w.session)
}

func (w *autoRedirectSessionWrapper) UpdateRouteAddressSet() error {
	return w.session.UpdateRouteAddressSet()
}

type autoRedirectHandlerWrapper struct {
	judgeFlowFD               int
	listenerFileDescriptor    func() (int, error)
	packetFileDescriptor      func() (int, error)
	routeAddressSetDescriptor func() (int, error)
	logger                    logger.Logger
}

func (w *autoRedirectHandlerWrapper) JudgeFlowFileDescriptor() (int32, error) {
	fd, err := unix.FcntlInt(uintptr(w.judgeFlowFD), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return 0, err
	}
	return int32(fd), nil
}

func (w *autoRedirectHandlerWrapper) RedirectListenerFileDescriptor() (int32, error) {
	fd, err := w.listenerFileDescriptor()
	if err != nil {
		return 0, err
	}
	return int32(fd), nil
}

func (w *autoRedirectHandlerWrapper) RedirectPacketFileDescriptor() (int32, error) {
	fd, err := w.packetFileDescriptor()
	if err != nil {
		return 0, err
	}
	return int32(fd), nil
}

func (w *autoRedirectHandlerWrapper) RouteAddressSetFileDescriptor() (int32, error) {
	fd, err := w.routeAddressSetDescriptor()
	if err != nil {
		return 0, err
	}
	return int32(fd), nil
}

func (w *autoRedirectHandlerWrapper) WriteLog(level int32, message string) {
	switch log.Level(level) {
	case log.LevelTrace:
		w.logger.Trace(message)
	case log.LevelDebug:
		w.logger.Debug(message)
	case log.LevelInfo:
		w.logger.Info(message)
	case log.LevelWarn:
		w.logger.Warn(message)
	default:
		w.logger.Error(message)
	}
}

func NewAutoRedirectService(options []byte, handler AutoRedirectHandler) (AutoRedirectSession, error) {
	tunOptions, tableName, redirectPort, err := decodeAutoRedirectOptions(options)
	if err != nil {
		return nil, err
	}
	judgeFD, err := handler.JudgeFlowFileDescriptor()
	if err != nil {
		return nil, E.Cause(err, "get judge flow socket")
	}
	judgeConn, err := connFromFileDescriptor(int(judgeFD), "auto-redirect-judge-client")
	if err != nil {
		return nil, E.Cause(err, "open judge flow client socket")
	}
	tunOptions.AutoRedirectMarkMode = true
	autoRedirectLogger := &autoRedirectServiceLogger{handler}
	tunOptions.Logger = autoRedirectLogger
	session := &autoRedirectServiceSession{
		judgeClient: newJudgeFlowClient(judgeConn),
	}
	session.close = sync.OnceValue(func() error {
		return common.Close(session.autoRedirect, session.judgeClient, session.networkMonitor)
	})
	networkMonitor, err := tun.NewNetworkUpdateMonitor(autoRedirectLogger)
	if err != nil {
		_ = session.Close()
		return nil, E.Cause(err, "create network monitor")
	}
	session.networkMonitor = networkMonitor
	err = networkMonitor.Start()
	if err != nil {
		_ = session.Close()
		return nil, E.Cause(err, "start network monitor")
	}
	autoRedirect, err := tun.NewAutoRedirect(tun.AutoRedirectOptions{
		TunOptions:         tunOptions,
		Context:            context.Background(),
		Handler:            &autoRedirectServiceHandler{judgeClient: session.judgeClient, logger: autoRedirectLogger},
		Logger:             autoRedirectLogger,
		NetworkMonitor:     networkMonitor,
		InterfaceFinder:    control.NewDefaultInterfaceFinder(),
		TableName:          tableName,
		CustomRedirectPort: func() int { return int(redirectPort) },
		CustomRedirectListenerFD: func() (int, error) {
			fd, fdErr := handler.RedirectListenerFileDescriptor()
			return int(fd), fdErr
		},
		CustomRedirectPacketFD: func() (int, error) {
			fd, fdErr := handler.RedirectPacketFileDescriptor()
			return int(fd), fdErr
		},
		RouteAddressSet: func() ([]netip.Prefix, []netip.Prefix, error) {
			fd, fdErr := handler.RouteAddressSetFileDescriptor()
			if fdErr != nil {
				return nil, nil, fdErr
			}
			file := os.NewFile(uintptr(fd), "route-address-set")
			defer file.Close()
			return srs.ReadRouteAddressSet(file)
		},
		AndroidVPNService: runtime.GOOS == "android",
	})
	if err != nil {
		_ = session.Close()
		return nil, E.Cause(err, "initialize auto-redirect")
	}
	err = autoRedirect.Start()
	if err != nil {
		_ = session.Close()
		return nil, E.Cause(err, "start auto-redirect")
	}
	session.autoRedirect = autoRedirect
	return session, nil
}

func connFromFileDescriptor(fd int, name string) (net.Conn, error) {
	file := os.NewFile(uintptr(fd), name)
	if file == nil {
		return nil, os.ErrInvalid
	}
	defer file.Close()
	return net.FileConn(file)
}

type autoRedirectServiceSession struct {
	autoRedirect   tun.AutoRedirect
	judgeClient    *judgeFlowClient
	networkMonitor tun.NetworkUpdateMonitor
	close          func() error
}

func (s *autoRedirectServiceSession) Close() error {
	return s.close()
}

func (s *autoRedirectServiceSession) UpdateRouteAddressSet() error {
	return s.autoRedirect.UpdateRouteAddressSet()
}

type autoRedirectServiceHandler struct {
	judgeClient *judgeFlowClient
	logger      logger.Logger
}

func (h *autoRedirectServiceHandler) JudgeFlow(network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	action, err := h.judgeClient.JudgeFlow(network, source, destination, firstPacket)
	if err != nil {
		if !E.IsClosedOrCanceled(err) {
			h.logger.Error("judge flow ", source, " -> ", destination, ": ", err)
		}
		return tun.FlowVerdict{Action: tun.ActionAccept}
	}
	return tun.FlowVerdict{Action: action}
}

func (h *autoRedirectServiceHandler) NewConnectionEx(ctx context.Context, conn net.Conn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	_ = conn.Close()
}

func (h *autoRedirectServiceHandler) NewPacketConnectionEx(ctx context.Context, conn N.PacketConn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	_ = conn.Close()
}

func (h *autoRedirectServiceHandler) NewDNSPacket(payload []byte, source M.Socksaddr, destination M.Socksaddr, writer N.PacketWriter) {
}

const (
	judgeFlowRequestHeaderSize = 50
	judgeFlowResponseSize      = 9
	judgeFlowMaxPacketSize     = 65535

	judgeFlowFlagSourceIPv4      = 1 << 0
	judgeFlowFlagDestinationIPv4 = 1 << 1
)

type judgeFlowServer struct {
	conn        net.Conn
	handler     tun.AutoRedirectHandler
	writeAccess sync.Mutex
}

func newJudgeFlowServer(conn net.Conn, handler tun.AutoRedirectHandler) *judgeFlowServer {
	server := &judgeFlowServer{
		conn:    conn,
		handler: handler,
	}
	go server.loopRead()
	return server
}

func (s *judgeFlowServer) Close() error {
	return s.conn.Close()
}

func (s *judgeFlowServer) loopRead() {
	var header [judgeFlowRequestHeaderSize]byte
	for {
		_, err := io.ReadFull(s.conn, header[:])
		if err != nil {
			_ = s.conn.Close()
			return
		}
		requestID := binary.BigEndian.Uint64(header[0:8])
		network := header[8]
		flags := header[9]
		var sourceAddr netip.Addr
		if flags&judgeFlowFlagSourceIPv4 != 0 {
			sourceAddr = netip.AddrFrom4([4]byte(header[22:26]))
		} else {
			sourceAddr = netip.AddrFrom16([16]byte(header[10:26]))
		}
		source := netip.AddrPortFrom(sourceAddr, binary.BigEndian.Uint16(header[26:28]))
		var destinationAddr netip.Addr
		if flags&judgeFlowFlagDestinationIPv4 != 0 {
			destinationAddr = netip.AddrFrom4([4]byte(header[40:44]))
		} else {
			destinationAddr = netip.AddrFrom16([16]byte(header[28:44]))
		}
		destination := netip.AddrPortFrom(destinationAddr, binary.BigEndian.Uint16(header[44:46]))
		packetLen := binary.BigEndian.Uint32(header[46:50])
		if packetLen > judgeFlowMaxPacketSize {
			_ = s.conn.Close()
			return
		}
		var firstPacket []byte
		if packetLen > 0 {
			firstPacket = make([]byte, packetLen)
			_, err = io.ReadFull(s.conn, firstPacket)
			if err != nil {
				_ = s.conn.Close()
				return
			}
		}
		go s.handleRequest(requestID, network, source, destination, firstPacket)
	}
}

func (s *judgeFlowServer) handleRequest(requestID uint64, network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) {
	verdict := s.handler.JudgeFlow(network, source, destination, firstPacket)
	var response [judgeFlowResponseSize]byte
	binary.BigEndian.PutUint64(response[0:8], requestID)
	response[8] = uint8(verdict.Action)
	s.writeAccess.Lock()
	_, err := s.conn.Write(response[:])
	s.writeAccess.Unlock()
	if err != nil {
		_ = s.conn.Close()
	}
}

type judgeFlowClient struct {
	conn          net.Conn
	writeAccess   sync.Mutex
	pendingAccess sync.Mutex
	pending       map[uint64]chan tun.FlowAction
	closed        bool
	closeErr      error
	nextID        atomic.Uint64
}

func newJudgeFlowClient(conn net.Conn) *judgeFlowClient {
	client := &judgeFlowClient{
		conn:    conn,
		pending: make(map[uint64]chan tun.FlowAction),
	}
	go client.loopRead()
	return client
}

func (c *judgeFlowClient) Close() error {
	c.failAll(net.ErrClosed)
	return c.conn.Close()
}

func (c *judgeFlowClient) failAll(err error) {
	c.pendingAccess.Lock()
	if !c.closed {
		c.closed = true
		c.closeErr = err
		for id, ch := range c.pending {
			close(ch)
			delete(c.pending, id)
		}
	}
	c.pendingAccess.Unlock()
}

func (c *judgeFlowClient) closeError() error {
	c.pendingAccess.Lock()
	defer c.pendingAccess.Unlock()
	if c.closeErr != nil {
		return c.closeErr
	}
	return net.ErrClosed
}

func (c *judgeFlowClient) loopRead() {
	var response [judgeFlowResponseSize]byte
	for {
		_, err := io.ReadFull(c.conn, response[:])
		if err != nil {
			c.failAll(err)
			_ = c.conn.Close()
			return
		}
		requestID := binary.BigEndian.Uint64(response[0:8])
		action := tun.FlowAction(response[8])
		c.pendingAccess.Lock()
		ch, ok := c.pending[requestID]
		if ok {
			delete(c.pending, requestID)
		}
		c.pendingAccess.Unlock()
		if ok {
			ch <- action
		}
	}
}

func (c *judgeFlowClient) JudgeFlow(network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) (tun.FlowAction, error) {
	requestID := c.nextID.Add(1)
	responseChan := make(chan tun.FlowAction, 1)
	c.pendingAccess.Lock()
	if c.closed {
		err := c.closeErr
		c.pendingAccess.Unlock()
		if err == nil {
			err = net.ErrClosed
		}
		return 0, err
	}
	c.pending[requestID] = responseChan
	c.pendingAccess.Unlock()

	var header [judgeFlowRequestHeaderSize]byte
	binary.BigEndian.PutUint64(header[0:8], requestID)
	header[8] = network
	var flags uint8
	if source.Addr().Is4() {
		flags |= judgeFlowFlagSourceIPv4
	}
	if destination.Addr().Is4() {
		flags |= judgeFlowFlagDestinationIPv4
	}
	header[9] = flags
	sourceBytes := source.Addr().As16()
	copy(header[10:26], sourceBytes[:])
	binary.BigEndian.PutUint16(header[26:28], source.Port())
	destinationBytes := destination.Addr().As16()
	copy(header[28:44], destinationBytes[:])
	binary.BigEndian.PutUint16(header[44:46], destination.Port())
	if len(firstPacket) > judgeFlowMaxPacketSize {
		firstPacket = firstPacket[:judgeFlowMaxPacketSize]
	}
	binary.BigEndian.PutUint32(header[46:50], uint32(len(firstPacket)))

	c.writeAccess.Lock()
	var err error
	if len(firstPacket) == 0 {
		_, err = c.conn.Write(header[:])
	} else {
		buffers := net.Buffers{header[:], firstPacket}
		_, err = buffers.WriteTo(c.conn)
	}
	c.writeAccess.Unlock()
	if err != nil {
		c.pendingAccess.Lock()
		delete(c.pending, requestID)
		c.pendingAccess.Unlock()
		c.failAll(err)
		_ = c.conn.Close()
		return 0, err
	}

	action, ok := <-responseChan
	if !ok {
		return 0, c.closeError()
	}
	return action, nil
}

type autoRedirectServiceLogger struct {
	handler AutoRedirectHandler
}

func (l *autoRedirectServiceLogger) Trace(args ...any) {
	l.handler.WriteLog(int32(log.LevelTrace), F.ToString(args...))
}

func (l *autoRedirectServiceLogger) Debug(args ...any) {
	l.handler.WriteLog(int32(log.LevelDebug), F.ToString(args...))
}

func (l *autoRedirectServiceLogger) Info(args ...any) {
	l.handler.WriteLog(int32(log.LevelInfo), F.ToString(args...))
}

func (l *autoRedirectServiceLogger) Warn(args ...any) {
	l.handler.WriteLog(int32(log.LevelWarn), F.ToString(args...))
}

func (l *autoRedirectServiceLogger) Error(args ...any) {
	l.handler.WriteLog(int32(log.LevelError), F.ToString(args...))
}

func (l *autoRedirectServiceLogger) Fatal(args ...any) {
	l.handler.WriteLog(int32(log.LevelFatal), F.ToString(args...))
}

func (l *autoRedirectServiceLogger) Panic(args ...any) {
	l.handler.WriteLog(int32(log.LevelPanic), F.ToString(args...))
}

var (
	_ AutoRedirectSession         = (*autoRedirectServiceSession)(nil)
	_ AutoRedirectHandler         = (*autoRedirectHandlerWrapper)(nil)
	_ adapter.AutoRedirectSession = (*autoRedirectSessionWrapper)(nil)
	_ tun.AutoRedirectHandler     = (*autoRedirectServiceHandler)(nil)
	_ logger.Logger               = (*autoRedirectServiceLogger)(nil)
)
