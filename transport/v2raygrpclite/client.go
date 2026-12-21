package v2raygrpclite

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/badhttp"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/http2client"
	"github.com/sagernet/sing/common"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

var _ adapter.V2RayMultiplexClientTransport = (*Client)(nil)

var defaultClientHeader = common.Must1(http2client.NewHeader(http.Header{
	"Content-Type": []string{"application/grpc"},
	"User-Agent":   []string{"grpc-go/1.48.0"},
	"TE":           []string{"trailers"},
}))

type Client struct {
	*http2client.Client
	request http2client.Request
}

func NewClient(ctx context.Context, dialer N.Dialer, serverAddr M.Socksaddr, options option.V2RayGRPCOptions, tlsConfig tls.Config) adapter.V2RayClientTransport {
	var host string
	if tlsConfig != nil && tlsConfig.ServerName() != "" {
		host = badhttp.FormatHost(tlsConfig.ServerName())
	} else {
		host = serverAddr.String()
	}
	if tlsConfig != nil {
		if len(tlsConfig.NextProtos()) == 0 {
			tlsConfig.SetNextProtos([]string{"h2"})
		}
		dialer = tls.NewDialer(dialer, tlsConfig)
	}
	return &Client{
		Client: http2client.NewClient(http2client.Config{
			SendPingTimeout: time.Duration(options.IdleTimeout),
			PingTimeout:     time.Duration(options.PingTimeout),
		}, http2client.NewDialFunc(dialer, serverAddr)),
		request: http2client.Request{
			Method:    http.MethodPost,
			Authority: host,
			Scheme:    "https",
			Path:      "/" + url.PathEscape(options.ServiceName) + "/Tun",
			Header:    defaultClientHeader,
		},
	}
}

func (c *Client) DialContext(ctx context.Context) (net.Conn, error) {
	stream, _, err := c.Open(ctx, c.request)
	if err != nil {
		return nil, err
	}
	return newGunConn(stream), nil
}

func (c *Client) MultiplexEnabled() bool {
	return true
}
