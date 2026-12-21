package http2client

import (
	std_bufio "bufio"
	"math"
	"net"

	"github.com/sagernet/sing/common/baderror"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
)

func (cc *clientConn) readLoop() {
	reader := http2.NewFramer(nil, std_bufio.NewReader(cc.conn))
	reader.SetReuseFrames()
	reader.SetMaxReadFrameSize(frameSize)
	reader.ReadMetaHeaders = hpack.NewDecoder(4096, nil)
	reader.MaxHeaderListSize = maxHeaderBytes
	frame, err := reader.ReadFrame()
	if err != nil {
		cc.close(baderror.WrapH2(err))
		return
	}
	if settings, ok := frame.(*http2.SettingsFrame); !ok || settings.IsAck() {
		cc.close(E.New("expected initial HTTP/2 SETTINGS"))
		return
	}
	if err := cc.receive(frame); err != nil {
		cc.close(err)
		return
	}
	close(cc.settings)
	for {
		frame, err := reader.ReadFrame()
		if err != nil {
			if streamErr, ok := err.(http2.StreamError); ok {
				cc.access.Lock()
				if stream := cc.streams[streamErr.StreamID]; stream != nil {
					stream.reset(baderror.WrapH2(err), streamErr.Code)
				}
				cc.access.Unlock()
				continue
			}
			cc.close(baderror.WrapH2(err))
			return
		}
		if err := cc.receive(frame); err != nil {
			cc.close(err)
			return
		}
	}
}

func (cc *clientConn) receive(frame http2.Frame) error {
	cc.access.Lock()
	defer cc.access.Unlock()
	if cc.err != nil {
		return cc.err
	}
	if cc.pingTimer != nil && !cc.pingPending {
		cc.pingTimer.Reset(cc.config.SendPingTimeout)
	}
	header := frame.Header()
	id := header.StreamID
	var stream *StreamConn
	if id != 0 {
		switch header.Type {
		case http2.FrameHeaders, http2.FrameData, http2.FrameWindowUpdate, http2.FrameRSTStream:
			if id >= cc.nextID || id%2 == 0 {
				return E.New("invalid HTTP/2 stream ID: ", id)
			}
		}
		stream = cc.streams[id]
		if stream != nil && stream.err != nil {
			stream = nil
		}
	}
	switch f := frame.(type) {
	case *http2.SettingsFrame:
		if !f.IsAck() {
			if err := f.ForeachSetting(cc.applySetting); err != nil {
				return err
			}
			cc.queueAck(func(w *frameWriter) error { return w.WriteSettingsAck() })
		}
	case *http2.PingFrame:
		if !f.IsAck() {
			data := f.Data
			cc.queueAck(func(w *frameWriter) error { return w.WritePing(true, data) })
		} else if cc.pingPending {
			cc.pingPending = false
			cc.pingTimer.Reset(cc.config.SendPingTimeout)
		}
	case *http2.GoAwayFrame:
		cc.draining = true
		for streamID, active := range cc.streams {
			if streamID > f.LastStreamID {
				active.fail(E.New("HTTP/2 GOAWAY: ", f.ErrCode))
			}
		}
		cc.writeReady.Signal()
	case *http2.PushPromiseFrame:
		return E.New("unexpected HTTP/2 PUSH_PROMISE")
	case *http2.WindowUpdateFrame:
		if id == 0 {
			cc.sendWindow += int64(f.Increment)
			if cc.sendWindow > math.MaxInt32 {
				return E.New("HTTP/2 connection send window overflow")
			}
			cc.writeReady.Signal()
		} else if stream != nil {
			stream.sendWindow += int64(f.Increment)
			if stream.sendWindow > math.MaxInt32 {
				stream.reset(E.New("HTTP/2 stream send window overflow"), http2.ErrCodeFlowControl)
			}
			stream.scheduleWrite()
		}
	case *http2.MetaHeadersFrame:
		if stream != nil {
			stream.receiveHeaders(f)
		}
	case *http2.DataFrame:
		return cc.receiveData(stream, f)
	case *http2.RSTStreamFrame:
		if stream == nil {
			return nil
		}
		if f.ErrCode == http2.ErrCodeCancel || f.ErrCode == http2.ErrCodeNo && stream.readEnd {
			stream.fail(net.ErrClosed)
		} else {
			stream.fail(E.New("HTTP/2 stream ", id, " reset: ", f.ErrCode))
		}
	}
	return nil
}

func (cc *clientConn) receiveData(stream *StreamConn, frame *http2.DataFrame) error {
	size := int(frame.Length)
	if !cc.receiveWindow.consume(size) {
		return E.New("HTTP/2 connection receive window exceeded")
	}
	if stream != nil {
		switch {
		case !stream.responded || stream.readEnd:
			stream.reset(E.New("unexpected HTTP/2 DATA"), http2.ErrCodeProtocol)
		case !stream.receiveWindow.consume(size):
			stream.reset(E.New("HTTP/2 stream receive window exceeded"), http2.ErrCodeFlowControl)
		default:
			data := frame.Data()
			stream.enqueue(data, frame.StreamEnded())
			stream.refund(size - len(data))
			return nil
		}
	}
	cc.updateWindow(0, cc.receiveWindow.refund(size))
	return nil
}

func (cc *clientConn) applySetting(setting http2.Setting) error {
	if err := setting.Valid(); err != nil {
		return E.Cause(err, "invalid HTTP/2 setting ", setting.ID)
	}
	switch setting.ID {
	case http2.SettingMaxConcurrentStreams:
		cc.maxStreams = setting.Val
	case http2.SettingHeaderTableSize:
		cc.queueControl(func(w *frameWriter) error {
			w.encoder.SetMaxDynamicTableSize(min(setting.Val, 4096))
			return nil
		})
	case http2.SettingEnableConnectProtocol:
		cc.extended = setting.Val == 1
	case http2.SettingInitialWindowSize:
		delta := int64(setting.Val) - cc.initialSend
		cc.initialSend = int64(setting.Val)
		for _, stream := range cc.streams {
			stream.sendWindow += delta
			if stream.sendWindow > math.MaxInt32 {
				return E.New("HTTP/2 stream send window overflow")
			}
			if stream.sendWindow <= 0 {
				stream.unscheduleWrite()
			} else {
				stream.scheduleWrite()
			}
		}
	}
	return nil
}

func (s *StreamConn) enqueue(data []byte, endStream bool) {
	s.readEnd = endStream
	if endStream && s.writeEnd {
		s.notifyClosed()
	}
	if len(data) > 0 && len(s.queue) > 0 {
		last := s.queue[len(s.queue)-1]
		n, _ := last.Write(data)
		data = data[n:]
	}
	if len(data) > 0 {
		buffer := buf.NewSize(max(1024, len(data)))
		copy(buffer.Extend(len(data)), data)
		s.queue = append(s.queue, buffer)
	}
	select {
	case s.readable <- struct{}{}:
	default:
	}
}

func (s *StreamConn) refund(size int) {
	cc := s.conn
	if size == 0 || cc.err != nil {
		return
	}
	cc.updateWindow(0, cc.receiveWindow.refund(size))
	if !s.readEnd && s.err == nil {
		cc.updateWindow(s.id, s.receiveWindow.refund(size))
	}
}

type receiveWindow struct {
	available int
	pending   int
}

func (w *receiveWindow) consume(size int) bool {
	if size > w.available {
		return false
	}
	w.available -= size
	return true
}

func (w *receiveWindow) refund(size int) uint32 {
	w.pending += size
	if w.pending < frameSize && w.pending <= w.available {
		return 0
	}
	increment := w.pending
	w.available += increment
	w.pending = 0
	return uint32(increment)
}

func (cc *clientConn) updateWindow(id uint32, increment uint32) {
	if increment != 0 {
		cc.queueControl(func(w *frameWriter) error { return w.WriteWindowUpdate(id, increment) })
	}
}
