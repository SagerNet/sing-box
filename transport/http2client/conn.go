package http2client

import (
	"context"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/pipe"
	"github.com/sagernet/sing/common/x/list"

	"golang.org/x/net/http2"
)

var (
	_ net.Conn      = (*StreamConn)(nil)
	_ N.WriteCloser = (*StreamConn)(nil)
)

type StreamConn struct {
	conn          *clientConn
	id            uint32
	keepSession   bool
	response      chan struct{}
	responseTimer *time.Timer
	responded     bool
	err           error
	closed        bool
	onClose       []func()

	readAccess    sync.Mutex
	readable      chan struct{}
	queue         []*buf.Buffer
	receiveWindow receiveWindow
	readEnd       bool
	readDeadline  pipe.Deadline

	writeAccess   sync.Mutex
	written       chan writeResult
	pending       []byte
	writer        *list.Element[*StreamConn]
	sendWindow    int64
	writeEnd      bool
	writeDeadline pipe.Deadline
}

func (s *StreamConn) WaitResponse(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.response:
		if !s.responded {
			return s.err
		}
		return nil
	}
}

func (s *StreamConn) responseTimeout() {
	s.conn.access.Lock()
	defer s.conn.access.Unlock()
	if !s.responded && s.err == nil {
		s.reset(os.ErrDeadlineExceeded, http2.ErrCodeCancel)
	}
}

func (s *StreamConn) finishResponse() {
	if s.responseTimer != nil {
		s.responseTimer.Stop()
	}
	close(s.response)
}

func (s *StreamConn) NotifyClose(callback func()) {
	s.conn.access.Lock()
	if s.err != nil || s.writeEnd && s.readEnd {
		s.conn.access.Unlock()
		callback()
		return
	}
	s.onClose = append(s.onClose, callback)
	s.conn.access.Unlock()
}

func (s *StreamConn) notifyClosed() {
	for _, callback := range s.onClose {
		go callback()
	}
	s.onClose = nil
}

func (s *StreamConn) fail(err error) {
	if s.err != nil {
		return
	}
	s.err = err
	if !s.responded {
		s.finishResponse()
	}
	s.finishWrite(err)
	close(s.readable)
	s.notifyClosed()
}

func (s *StreamConn) reset(err error, code http2.ErrCode) {
	if s.err == nil && !(s.readEnd && s.writeEnd) {
		s.conn.queueControl(func(w *frameWriter) error { return w.WriteRSTStream(s.id, code) })
	}
	s.fail(err)
}

func (s *StreamConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	s.readAccess.Lock()
	defer s.readAccess.Unlock()
	cc := s.conn
	cc.access.Lock()
	defer cc.access.Unlock()
	for {
		if s.closed {
			return 0, net.ErrClosed
		}
		deadline := s.readDeadline.Wait()
		select {
		case <-deadline:
			return 0, os.ErrDeadlineExceeded
		default:
		}
		if len(s.queue) != 0 {
			break
		}
		if s.readEnd {
			return 0, io.EOF
		}
		if s.err != nil {
			return 0, s.err
		}
		cc.access.Unlock()
		select {
		case <-s.readable:
		case <-deadline:
		}
		cc.access.Lock()
	}
	var n int
	for n < len(p) && len(s.queue) > 0 {
		b := s.queue[0]
		readN, _ := b.Read(p[n:])
		n += readN
		if b.IsEmpty() {
			b.Release()
			s.queue[0] = nil
			if len(s.queue) == 1 {
				s.queue = s.queue[:0]
			} else {
				s.queue = s.queue[1:]
			}
		}
	}
	s.refund(n)
	return n, nil
}

func (s *StreamConn) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	s.writeAccess.Lock()
	defer s.writeAccess.Unlock()
	cc := s.conn
	cc.access.Lock()
	if s.err != nil {
		cc.access.Unlock()
		return 0, s.err
	}
	if s.writeEnd {
		cc.access.Unlock()
		return 0, net.ErrClosed
	}
	deadline := s.writeDeadline.Wait()
	select {
	case <-deadline:
		cc.access.Unlock()
		return 0, os.ErrDeadlineExceeded
	default:
	}
	s.pending = p
	s.scheduleWrite()
	cc.access.Unlock()
	var result writeResult
	select {
	case result = <-s.written:
	case <-deadline:
		cc.access.Lock()
		s.finishWrite(os.ErrDeadlineExceeded)
		cc.access.Unlock()
		result = <-s.written
	}
	return len(p) - result.remaining, result.err
}

func (s *StreamConn) CloseWrite() error {
	s.writeAccess.Lock()
	defer s.writeAccess.Unlock()
	cc := s.conn
	cc.access.Lock()
	defer cc.access.Unlock()
	if s.writeEnd {
		return nil
	}
	if s.err != nil {
		return s.err
	}
	s.writeEnd = true
	cc.queueControl(func(w *frameWriter) error { return w.WriteData(s.id, true, nil) })
	if s.readEnd {
		s.notifyClosed()
	}
	return nil
}

func (s *StreamConn) Close() error {
	cc := s.conn
	cc.access.Lock()
	if s.closed {
		cc.access.Unlock()
		return nil
	}
	s.closed = true
	s.reset(net.ErrClosed, http2.ErrCodeCancel)
	delete(cc.streams, s.id)
	s.refund(buf.LenMulti(s.queue))
	buf.ReleaseMulti(s.queue)
	s.queue = nil
	if len(cc.streams) == 0 && (cc.draining || !s.keepSession && cc.closeIdle.Load()) {
		cc.draining = true
		cc.writeReady.Signal()
	}
	cc.access.Unlock()
	s.readDeadline.Set(time.Time{})
	s.writeDeadline.Set(time.Time{})
	return nil
}

func (s *StreamConn) LocalAddr() net.Addr {
	return M.Socksaddr{}
}

func (s *StreamConn) RemoteAddr() net.Addr {
	return M.Socksaddr{}
}

func (s *StreamConn) SetDeadline(t time.Time) error {
	s.readDeadline.Set(t)
	s.writeDeadline.Set(t)
	return nil
}

func (s *StreamConn) SetReadDeadline(t time.Time) error {
	s.readDeadline.Set(t)
	return nil
}

func (s *StreamConn) SetWriteDeadline(t time.Time) error {
	s.writeDeadline.Set(t)
	return nil
}
