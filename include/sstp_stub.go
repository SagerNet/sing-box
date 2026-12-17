//go:build !with_sstp

package include

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
)

func registerSSTPEndpoints(registry *endpoint.Registry) {
	endpoint.Register[option.SSTPClientEndpointOptions](registry, C.TypeSSTPClient, func(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.SSTPClientEndpointOptions) (adapter.Endpoint, error) {
		return nil, E.New(`SSTP is not included in this build, rebuild with -tags with_sstp`)
	})
	endpoint.Register[option.SSTPServerEndpointOptions](registry, C.TypeSSTPServer, func(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.SSTPServerEndpointOptions) (adapter.Endpoint, error) {
		return nil, E.New(`SSTP is not included in this build, rebuild with -tags with_sstp`)
	})
}

func registerSSTPDNSTransport(registry *dns.TransportRegistry) {
	dns.RegisterTransport[option.SSTPDNSServerOptions](registry, C.DNSTypeSSTP, func(ctx context.Context, logger log.ContextLogger, tag string, options option.SSTPDNSServerOptions) (adapter.DNSTransport, error) {
		return nil, E.New(`SSTP is not included in this build, rebuild with -tags with_sstp`)
	})
}
