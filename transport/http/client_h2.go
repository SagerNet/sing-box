package http

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sagernet/sing-box/transport/http2client"
	"github.com/sagernet/sing/common/bufio/deadline"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"golang.org/x/net/http2"
)

func (c *Client) dialHTTP2(ctx context.Context, dialer tlsDialer) (net.Conn, bool, error) {
	conn, err := dialer.DialTLSContext(ctx, c.server)
	if err != nil {
		return nil, false, err
	}
	if conn.ConnectionState().NegotiatedProtocol != http2.NextProtoTLS {
		if !c.disableVersionFallback {
			c.http2Unsupported.Store(true)
		}
		return conn, false, nil
	}
	return conn, true, nil
}

func (c *Client) connectHTTP2(ctx context.Context, session *http2client.Session, destination M.Socksaddr) (net.Conn, error) {
	request := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Host: destination.String()},
		Host:   destination.String(),
		Header: buildRequestHeader(c.headers, c.authorization, false),
	}
	streamConn, err := roundTripHTTP2(ctx, session, request)
	if err != nil {
		return nil, err
	}
	return newClientTunnelConn(streamConn, destination), nil
}

func roundTripHTTP2(ctx context.Context, session *http2client.Session, request *http.Request) (*http2client.StreamConn, error) {
	streamConn, response, err := session.RoundTrip(ctx, request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if isExtendedConnectNotSupported(err) {
			return nil, E.Cause1(errExtendedConnectUnsupported, err)
		}
		return nil, E.Cause(err, "HTTP/2 CONNECT")
	}
	if response.StatusCode != http.StatusOK {
		streamConn.Close()
		return nil, statusError(response)
	}
	return streamConn, nil
}

// golang.org/x/net/http2 and net/http/internal/http2 have no exported sentinel for a peer
// that lacks SETTINGS_ENABLE_CONNECT_PROTOCOL; RoundTrip returns errExtendedConnectNotSupported
// ("net/http: extended connect not supported by peer").
func isExtendedConnectNotSupported(err error) bool {
	return strings.Contains(err.Error(), "extended connect not supported")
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
	N.ExtendedConn
	streamConn *http2client.StreamConn
	remoteAddr net.Addr
}

func newClientTunnelConn(streamConn *http2client.StreamConn, remoteAddr net.Addr) *clientTunnelConn {
	return &clientTunnelConn{ExtendedConn: deadline.NewConn(streamConn), streamConn: streamConn, remoteAddr: remoteAddr}
}

func (c *clientTunnelConn) RemoteAddr() net.Addr {
	return c.remoteAddr
}

func (c *clientTunnelConn) CloseWrite() error {
	return c.streamConn.CloseWrite()
}

func (c *clientTunnelConn) SetDeadline(t time.Time) error {
	return E.Errors(c.SetReadDeadline(t), c.SetWriteDeadline(t))
}

func (c *clientTunnelConn) Upstream() any {
	return c.ExtendedConn
}

var _ N.WriteCloser = (*clientTunnelConn)(nil)
