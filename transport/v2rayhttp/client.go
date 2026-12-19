package v2rayhttp

import (
	"context"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/badhttp"
	"github.com/sagernet/sing-box/common/tls"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/http2client"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

var (
	_ adapter.V2RayClientTransport          = (*Client)(nil)
	_ adapter.V2RayMultiplexClientTransport = (*http2Client)(nil)
)

type Client struct {
	dialer     N.Dialer
	serverAddr M.Socksaddr
	hosts      []string
	request    http.Request
}

type http2Client struct {
	*http2client.Client
	hosts   []string
	request http2client.Request
}

func NewClient(ctx context.Context, dialer N.Dialer, serverAddr M.Socksaddr, options option.V2RayHTTPOptions, tlsConfig tls.Config) (adapter.V2RayClientTransport, error) {
	if options.Method == "" {
		options.Method = http.MethodPut
	}
	requestURL := url.URL{Host: serverAddr.String()}
	err := badhttp.URLSetPath(&requestURL, options.Path)
	if err != nil {
		return nil, E.Cause(err, "parse path")
	}
	if !strings.HasPrefix(requestURL.Path, "/") {
		requestURL.Path = "/" + requestURL.Path
	}
	hosts := options.Host
	if len(hosts) == 0 {
		if tlsConfig != nil {
			// https://github.com/v2fly/v2ray-core/blob/master/transport/internet/http/config.go#L13
			hosts = []string{"www.example.com"}
		} else if serverAddr.IsIPv6() {
			hosts = []string{"[" + serverAddr.AddrString() + "]"}
		} else {
			hosts = []string{serverAddr.AddrString()}
		}
	}
	if tlsConfig == nil {
		requestURL.Scheme = "http"
		return &Client{
			dialer:     dialer,
			serverAddr: serverAddr,
			hosts:      hosts,
			request: http.Request{
				Method: options.Method,
				URL:    &requestURL,
				Header: options.Headers.Build(),
			},
		}, nil
	}
	header, err := http2client.NewHeader(options.Headers.Build())
	if err != nil {
		return nil, err
	}
	if len(tlsConfig.NextProtos()) == 0 {
		tlsConfig.SetNextProtos([]string{"h2"})
	}
	return &http2Client{
		Client: http2client.NewClient(http2client.Config{
			SendPingTimeout: time.Duration(options.IdleTimeout),
			PingTimeout:     time.Duration(options.PingTimeout),
		}, http2client.NewDialFunc(tls.NewDialer(dialer, tlsConfig), serverAddr)),
		hosts: hosts,
		request: http2client.Request{
			Method: options.Method,
			Scheme: "https",
			Path:   requestURL.RequestURI(),
			Header: header,
		},
	}, nil
}

func (c *Client) DialContext(ctx context.Context) (net.Conn, error) {
	conn, err := c.dialer.DialContext(ctx, N.NetworkTCP, c.serverAddr)
	if err != nil {
		return nil, err
	}

	request := c.request
	request.Header = request.Header.Clone()
	request.Host = c.hosts[rand.Intn(len(c.hosts))]

	return NewHTTP1Conn(conn, &request), nil
}

func (c *Client) Close() error {
	return nil
}

func (c *http2Client) DialContext(ctx context.Context) (net.Conn, error) {
	request := c.request
	request.Authority = c.hosts[rand.Intn(len(c.hosts))]
	deadline, hasDeadline := ctx.Deadline()
	if !hasDeadline {
		deadline = time.Now().Add(C.TCPTimeout)
	}
	request.ResponseDeadline = deadline
	stream, _, err := c.Open(ctx, request)
	if err != nil {
		return nil, err
	}
	return stream, nil
}

func (c *http2Client) MultiplexEnabled() bool {
	return true
}
