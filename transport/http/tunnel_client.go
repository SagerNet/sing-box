package http

import (
	std_bufio "bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/sagernet/sing-box/transport/http2client"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	N "github.com/sagernet/sing/common/network"

	"golang.org/x/net/http/httpguts"
)

type ClientTunnelRequest struct {
	protocol            string
	url                 *url.URL
	http2PlainConnect   bool
	originAuthorization bool
}

func NewClientTunnelRequest(protocol string, path string, http2ConnectMode string) (*ClientTunnelRequest, error) {
	if !httpguts.ValidHeaderFieldName(protocol) {
		return nil, E.New("invalid tunnel protocol: ", protocol)
	}
	switch http2ConnectMode {
	case "", "extended", "plain":
	default:
		return nil, E.New("unknown HTTP/2 CONNECT mode: ", http2ConnectMode)
	}
	requestURL, err := url.ParseRequestURI(path)
	if err != nil {
		return nil, E.Cause(err, "parse tunnel path")
	}
	return &ClientTunnelRequest{
		protocol:            protocol,
		url:                 &url.URL{Path: requestURL.Path, RawPath: requestURL.RawPath, RawQuery: requestURL.RawQuery},
		http2PlainConnect:   http2ConnectMode == "plain",
		originAuthorization: true,
	}, nil
}

func (c *Client) OpenTunnel(ctx context.Context, request *ClientTunnelRequest) (io.ReadWriteCloser, error) {
	conn, stream, err := c.openTunnel(ctx, request)
	if err != nil {
		return nil, err
	}
	if stream != nil {
		return stream, nil
	}
	return conn, nil
}

func (c *Client) openTunnel(ctx context.Context, request *ClientTunnelRequest) (net.Conn, DatagramStream, error) {
	if c.http3Available() && !c.http3ExtendedConnectUnsupported.Load() {
		stream, err := c.http3.OpenTunnel(ctx, request)
		if err == nil {
			c.clearHTTP3Broken()
			return nil, stream, nil
		}
		if c.disableVersionFallback {
			return nil, nil, err
		}
		if errors.Is(err, errHTTP3ExtendedConnectUnsupported) {
			c.http3ExtendedConnectUnsupported.Store(true)
		} else if errors.Is(err, ErrHTTP3Unavailable) {
			c.markHTTP3Broken()
		} else {
			return nil, nil, err
		}
	}
	http2Available := c.http2 != nil && !c.http2Unsupported.Load()
	if http2Available && !request.http2PlainConnect {
		if !extendedConnectAvailable && c.disableVersionFallback {
			return nil, nil, errExtendedConnectUnavailable
		}
		http2Available = extendedConnectAvailable && !c.http2ExtendedConnectUnsupported.Load()
	}
	if http2Available {
		session, conn, err := c.http2.Acquire(ctx)
		if err != nil {
			return nil, nil, err
		}
		if session != nil {
			streamConn, connectErr := c.openTunnelHTTP2(ctx, session, request)
			if connectErr == nil {
				return streamConn, nil, nil
			}
			if !errors.Is(connectErr, errExtendedConnectUnsupported) || c.disableVersionFallback {
				return nil, nil, connectErr
			}
			c.http2ExtendedConnectUnsupported.Store(true)
		} else if c.disableVersionFallback {
			conn.Close()
			return nil, nil, ErrHTTP2Unsupported
		} else {
			return c.openTunnelHTTP1AndClose(ctx, conn, request)
		}
	}
	conn, err := c.http1Dialer.DialContext(ctx, N.NetworkTCP, c.server)
	if err != nil {
		return nil, nil, err
	}
	return c.openTunnelHTTP1AndClose(ctx, conn, request)
}

func (c *Client) openTunnelHTTP1AndClose(ctx context.Context, conn net.Conn, request *ClientTunnelRequest) (net.Conn, DatagramStream, error) {
	tunnelConn, err := c.openTunnelHTTP1(ctx, conn, request)
	if err != nil {
		conn.Close()
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		return nil, nil, err
	}
	return tunnelConn, nil, nil
}

func (c *Client) openTunnelHTTP1(ctx context.Context, conn net.Conn, request *ClientTunnelRequest) (net.Conn, error) {
	stop := context.AfterFunc(ctx, func() {
		conn.Close()
	})
	defer stop()
	httpRequest := &http.Request{
		Method: http.MethodGet,
		URL:    request.url,
		Host:   c.authority(),
		Header: buildRequestHeader(c.headers, c.authorization, request.originAuthorization),
	}
	httpRequest.Header.Set("Connection", "Upgrade")
	httpRequest.Header.Set("Upgrade", request.protocol)
	httpRequest.Header.Set("Capsule-Protocol", "?1")
	err := httpRequest.Write(conn)
	if err != nil {
		return nil, E.Cause(err, "write request")
	}
	reader := std_bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, httpRequest)
	if err != nil {
		return nil, E.Cause(err, "read response")
	}
	if response.StatusCode != http.StatusSwitchingProtocols {
		return nil, statusError(response)
	}
	if !strings.EqualFold(response.Header.Get("Upgrade"), request.protocol) {
		return nil, E.New("unexpected upgrade protocol: ", response.Header.Get("Upgrade"))
	}
	if !stop() {
		return nil, ctx.Err()
	}
	if reader.Buffered() > 0 {
		buffer := buf.NewSize(reader.Buffered())
		_, err = buffer.ReadFullFrom(reader, buffer.FreeLen())
		if err != nil {
			buffer.Release()
			return nil, err
		}
		return bufio.NewCachedConn(conn, buffer), nil
	}
	return conn, nil
}

func (c *Client) openTunnelHTTP2(ctx context.Context, session *http2client.Session, request *ClientTunnelRequest) (net.Conn, error) {
	httpRequest := &http.Request{
		Method: http.MethodConnect,
		Host:   c.authority(),
		Header: buildRequestHeader(c.headers, c.authorization, request.originAuthorization),
	}
	if request.http2PlainConnect {
		httpRequest.Host = parseAuthority(httpRequest.Host, 443).String()
		httpRequest.URL = &url.URL{Host: httpRequest.Host}
	} else {
		requestURL := *request.url
		requestURL.Scheme = "https"
		requestURL.Host = httpRequest.Host
		httpRequest.URL = &requestURL
		httpRequest.Header.Set(":protocol", request.protocol)
		httpRequest.Header.Set("Capsule-Protocol", "?1")
	}
	streamConn, err := roundTripHTTP2(ctx, session, httpRequest)
	if err != nil {
		return nil, err
	}
	return streamConn, nil
}

func (c *Client) authority() string {
	if c.host != "" {
		return c.host
	}
	if c.authorityOverride != "" {
		return c.authorityOverride
	}
	return c.server.String()
}
