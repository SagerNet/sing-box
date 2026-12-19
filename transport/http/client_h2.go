package http

import (
	"context"
	"net"
	"net/http"
	"time"

	"github.com/sagernet/sing-box/transport/http2client"
	M "github.com/sagernet/sing/common/metadata"
)

func (c *Client) initHTTP2(dialer tlsDialer, options ClientOptions) error {
	header, err := http2client.NewHeader(buildRequestHeader(c.headers, c.authorization, false))
	if err != nil {
		return err
	}
	c.http2ConnectHeader = header
	http2Options := options.HTTP2Options
	c.http2 = http2client.NewClient(http2client.Config{
		StreamReceiveWindow:        http2Options.StreamReceiveWindow.Value(),
		ConnectionReceiveWindow:    http2Options.ConnectionReceiveWindow.Value(),
		ConnectionRotationInterval: options.ConnectionRotationInterval,
		MaxConcurrentStreams:       http2Options.MaxConcurrentStreams,
		SendPingTimeout:            time.Duration(http2Options.KeepAlivePeriod),
		PingTimeout:                time.Duration(http2Options.IdleTimeout),
	}, func(ctx context.Context) (net.Conn, bool, error) {
		return c.dialHTTP2(ctx, dialer)
	})
	return nil
}

func (c *Client) dialHTTP2(ctx context.Context, dialer tlsDialer) (net.Conn, bool, error) {
	conn, err := dialer.DialTLSContext(ctx, c.server)
	if err != nil {
		return nil, false, err
	}
	if conn.ConnectionState().NegotiatedProtocol != "h2" {
		if c.disableVersionFallback {
			conn.Close()
			return nil, false, ErrHTTP2Unsupported
		}
		c.http2Unsupported.Store(true)
		return conn, false, nil
	}
	return conn, true, nil
}

func (c *Client) connectHTTP2(ctx context.Context, destination M.Socksaddr) (net.Conn, error) {
	stream, fallback, err := c.openHTTP2(ctx, http2client.Request{
		Method:    http.MethodConnect,
		Authority: destination.String(),
		Header:    c.http2ConnectHeader,
	})
	if err != nil {
		return nil, err
	}
	if fallback != nil {
		return c.connectAndClose(ctx, fallback, destination)
	}
	return &clientTunnelConn{StreamConn: stream, remoteAddr: destination}, nil
}

func (c *Client) openHTTP2(ctx context.Context, request http2client.Request) (*http2client.StreamConn, net.Conn, error) {
	stream, fallback, err := c.http2.Open(ctx, request)
	if err != nil || fallback != nil {
		return nil, fallback, err
	}
	err = stream.WaitResponse(ctx)
	if err != nil {
		stream.Close()
		if status, ok := err.(http2client.StatusError); ok {
			if mapped := proxyStatusError(int(status)); mapped != nil {
				return nil, nil, mapped
			}
		}
		return nil, nil, err
	}
	return stream, nil, nil
}

func (c *Client) connectAndClose(ctx context.Context, conn net.Conn, destination M.Socksaddr) (net.Conn, error) {
	result, err := c.connect(ctx, conn, destination)
	if err != nil {
		conn.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	return result, nil
}

type clientTunnelConn struct {
	*http2client.StreamConn
	remoteAddr net.Addr
}

func (c *clientTunnelConn) RemoteAddr() net.Addr {
	return c.remoteAddr
}

func (c *clientTunnelConn) Upstream() any {
	return c.StreamConn
}
