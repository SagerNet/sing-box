package httpclient

import (
	"context"
	"net"
	"net/http"
	"time"

	"github.com/sagernet/sing-box/option"
)

func NewHTTP2Config(options option.HTTP2Options) *http.HTTP2Config {
	return &http.HTTP2Config{
		MaxReceiveBufferPerStream:     int(options.StreamReceiveWindow.Value()),
		MaxReceiveBufferPerConnection: int(options.ConnectionReceiveWindow.Value()),
		MaxConcurrentStreams:          options.MaxConcurrentStreams,
		SendPingTimeout:               time.Duration(options.KeepAlivePeriod),
		PingTimeout:                   time.Duration(options.IdleTimeout),
	}
}

func NewHTTP2Transport(config *http.HTTP2Config, dialTLSContext func(context.Context, string, string) (net.Conn, error)) *http.Transport {
	var protocols http.Protocols
	protocols.SetHTTP2(true)
	// Go 1.26 only recognizes *tls.Conn for ALPN. Use prior knowledge for
	// wrapped connections whose TLS handshake already negotiated h2.
	protocols.SetUnencryptedHTTP2(true)
	return &http.Transport{
		Protocols:      &protocols,
		HTTP2:          config,
		DialTLSContext: dialTLSContext,
		// Go 1.26 and 1.27 release the dial slot when all HTTP/2 streams are in use.
		MaxConnsPerHost: 1,
	}
}
