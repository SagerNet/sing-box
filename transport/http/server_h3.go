//go:build with_quic

package http

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/common/httpclient"
	"github.com/sagernet/sing-box/common/listener"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-quic"
	congestion_meta2 "github.com/sagernet/sing-quic/congestion_meta2"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
)

func init() {
	ConfigureHTTP3ListenerFunc = func(ctx context.Context, logger logger.Logger, listener *listener.Listener, handler http.Handler, tlsConfig tls.ServerConfig, options option.QUICOptions) (io.Closer, error) {
		err := qtls.ConfigureHTTP3(tlsConfig)
		if err != nil {
			return nil, err
		}
		udpConn, err := listener.ListenUDP()
		if err != nil {
			return nil, err
		}
		quicConfig := httpclient.NewQUICConfig(options)
		if quicConfig.MaxIncomingStreams == 0 {
			quicConfig.MaxIncomingStreams = 1 << 60
		}
		quicConfig.Allow0RTT = true
		quicConfig.DisablePathManager = true
		quicConfig.EnableDatagrams = true
		quicListener, err := qtls.ListenEarly(udpConn, tlsConfig, quicConfig, qtls.ListenOptions{})
		if err != nil {
			udpConn.Close()
			return nil, err
		}
		http3Server := &http3.Server{
			Handler:         handler,
			EnableDatagrams: true,
			ConnContext: func(ctx context.Context, conn *quic.Conn) context.Context {
				conn.SetCongestionControl(congestion_meta2.NewBbrSenderWithProfile(conn.InitialPacketSize(), congestion_meta2.ProfileStandard))
				return log.ContextWithNewID(ctx)
			},
		}
		go func() {
			serveErr := http3Server.ServeListener(quicListener)
			udpConn.Close()
			if serveErr != nil && !E.IsClosedOrCanceled(serveErr) {
				logger.Error("http3 server closed: ", serveErr)
			}
		}()
		return quicListener, nil
	}
	HTTP3StreamFunc = func(ctx context.Context, writer http.ResponseWriter) (DatagramStream, bool) {
		streamer, isStreamer := writer.(http3.HTTPStreamer)
		if !isStreamer {
			return nil, false
		}
		settingser, isSettingser := writer.(http3.Settingser)
		if !isSettingser {
			return nil, false
		}
		select {
		case <-settingser.ReceivedSettings():
		case <-ctx.Done():
			return nil, false
		}
		return &datagramStream{
			http3DatagramStream: streamer.HTTPStream(),
			datagramsEnabled:    settingser.Settings().EnableDatagrams,
		}, true
	}
}

type http3DatagramStream interface {
	DatagramStream
	StreamID() quic.StreamID
	CancelRead(quic.StreamErrorCode)
	SetWriteDeadline(time.Time) error
}

type datagramStream struct {
	http3DatagramStream
	datagramsEnabled bool
	onClose          func()
	writeAccess      sync.Mutex
	closed           atomic.Bool
}

func (s *datagramStream) Write(p []byte) (int, error) {
	s.writeAccess.Lock()
	defer s.writeAccess.Unlock()
	if s.closed.Load() {
		return 0, net.ErrClosed
	}
	return s.http3DatagramStream.Write(p)
}

func (s *datagramStream) SendDatagram(payload []byte) error {
	if !s.datagramsEnabled {
		return ErrDatagramUnsupported
	}
	err := s.http3DatagramStream.SendDatagram(payload)
	if err == nil {
		return nil
	}
	if tooLarge, ok := errors.AsType[*quic.DatagramTooLargeError](err); ok {
		return &DatagramTooLargeError{MaxPayloadSize: int(tooLarge.MaxDatagramPayloadSize) - VarintLen(uint64(s.StreamID()/4))}
	}
	return err
}

func (s *datagramStream) Close() error {
	if s.closed.Swap(true) {
		return nil
	}
	s.SetWriteDeadline(time.Now())
	s.CancelRead(0)
	s.writeAccess.Lock()
	err := s.http3DatagramStream.Close()
	s.writeAccess.Unlock()
	if s.onClose != nil {
		s.onClose()
	}
	return err
}
