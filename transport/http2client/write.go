package http2client

import (
	std_bufio "bufio"
	"bytes"
	"net"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
)

const frameHeaderSize = 9

type frameWriter struct {
	*http2.Framer
	headers bytes.Buffer
	encoder *hpack.Encoder
}

type writeControl func(*frameWriter) error

func (cc *clientConn) queueControl(write writeControl) {
	cc.control = append(cc.control, write)
	cc.writeReady.Signal()
}

func (cc *clientConn) hasWritableStream() bool {
	return cc.sendWindow > 0 && cc.writers.Len() > 0
}

func (cc *clientConn) writeLoop() {
	output := std_bufio.NewWriterSize(cc.conn, 2*(frameSize+frameHeaderSize))
	w := &frameWriter{Framer: http2.NewFramer(output, nil)}
	w.encoder = hpack.NewEncoder(&w.headers)
	output.WriteString(http2.ClientPreface)
	w.WriteSettings(
		http2.Setting{ID: http2.SettingEnablePush, Val: 0},
		http2.Setting{ID: http2.SettingInitialWindowSize, Val: uint32(cc.config.StreamReceiveWindow)},
		http2.Setting{ID: http2.SettingMaxHeaderListSize, Val: maxHeaderBytes},
	)
	if window := cc.config.ConnectionReceiveWindow; window > initialWindow {
		w.WriteWindowUpdate(0, uint32(window-initialWindow))
	}
	var controls []writeControl
	for {
		cc.access.Lock()
		for cc.err == nil && output.Buffered() == 0 && len(cc.control) == 0 && !cc.hasWritableStream() {
			if cc.draining && len(cc.streams) == 0 {
				cc.access.Unlock()
				cc.close(net.ErrClosed)
				return
			}
			cc.writeReady.Wait()
		}
		if cc.err != nil {
			cc.access.Unlock()
			return
		}
		if len(cc.control) > 0 {
			controls, cc.control = cc.control, controls[:0]
			cc.controlSpace.Signal()
			cc.access.Unlock()
			for _, write := range controls {
				if err := write(w); err != nil {
					cc.close(err)
					return
				}
			}
			clear(controls)
			continue
		}
		for cc.hasWritableStream() && output.Available() >= frameSize+frameHeaderSize {
			stream := cc.writers.Front().Value
			if err := stream.writeFrame(w); err != nil {
				cc.access.Unlock()
				cc.close(err)
				return
			}
		}
		cc.access.Unlock()
		if err := output.Flush(); err != nil {
			cc.close(err)
			return
		}
	}
}

func (cc *clientConn) queueAck(write writeControl) {
	const maxControlFrames = 64
	for len(cc.control) >= maxControlFrames && cc.err == nil {
		cc.controlSpace.Wait()
	}
	if cc.err == nil {
		cc.queueControl(write)
	}
}

type writeResult struct {
	remaining int
	err       error
}

func (s *StreamConn) finishWrite(err error) {
	if s.pending == nil {
		return
	}
	s.unscheduleWrite()
	result := writeResult{remaining: len(s.pending), err: err}
	s.pending = nil
	s.written <- result
}

func (s *StreamConn) scheduleWrite() {
	if len(s.pending) == 0 || s.writer != nil || s.sendWindow <= 0 {
		return
	}
	cc := s.conn
	s.writer = cc.writers.PushBack(s)
	cc.writeReady.Signal()
}

func (s *StreamConn) unscheduleWrite() {
	if s.writer != nil {
		s.conn.writers.Remove(s.writer)
		s.writer = nil
	}
}

func (s *StreamConn) writeFrame(w *frameWriter) error {
	cc := s.conn
	size := min(int64(len(s.pending)), frameSize, s.sendWindow, cc.sendWindow)
	if err := w.WriteData(s.id, false, s.pending[:size]); err != nil {
		return err
	}
	s.sendWindow -= size
	cc.sendWindow -= size
	s.pending = s.pending[size:]
	if len(s.pending) == 0 {
		s.finishWrite(nil)
	} else if s.sendWindow == 0 {
		s.unscheduleWrite()
	} else {
		cc.writers.MoveToBack(s.writer)
	}
	return nil
}
