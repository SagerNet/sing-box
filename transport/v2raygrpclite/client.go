package v2raygrpclite

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/http2client"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

var _ adapter.V2RayMultiplexClientTransport = (*Client)(nil)

var defaultClientHeader = http.Header{
	"Content-Type": []string{"application/grpc"},
	"User-Agent":   []string{"grpc-go/1.48.0"},
	"TE":           []string{"trailers"},
}

type Client struct {
	*http2client.Client
	url  *url.URL
	host string
}

func NewClient(ctx context.Context, dialer N.Dialer, serverAddr M.Socksaddr, options option.V2RayGRPCOptions, tlsConfig tls.Config) adapter.V2RayClientTransport {
	var host string
	if tlsConfig != nil && tlsConfig.ServerName() != "" {
		host = M.ParseSocksaddrHostPort(tlsConfig.ServerName(), serverAddr.Port).String()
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
		Client: http2client.NewClient(dialer, serverAddr, &http.Transport{
			HTTP2: &http.HTTP2Config{
				SendPingTimeout: time.Duration(options.IdleTimeout),
				PingTimeout:     time.Duration(options.PingTimeout),
			},
			DisableCompression: true,
		}),
		url: &url.URL{
			Scheme:  "https",
			Host:    serverAddr.String(),
			Path:    "/" + options.ServiceName + "/Tun",
			RawPath: "/" + url.PathEscape(options.ServiceName) + "/Tun",
		},
		host: host,
	}
}

func (c *Client) DialContext(ctx context.Context) (net.Conn, error) {
	session, _, err := c.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	stream := session.Open(ctx, &http.Request{
		Method: http.MethodPost,
		URL:    c.url,
		Header: defaultClientHeader,
		Host:   c.host,
	}, 0)
	return newGunConn(stream, stream, nil), nil
}

func (c *Client) MultiplexEnabled() bool {
	return true
}
