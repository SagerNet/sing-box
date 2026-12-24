//go:build !with_netbird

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

func registerNetBirdEndpoint(registry *endpoint.Registry) {
	endpoint.Register[option.NetBirdEndpointOptions](registry, C.TypeNetBird, func(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.NetBirdEndpointOptions) (adapter.Endpoint, error) {
		return nil, E.New(`NetBird is not included in this build, rebuild with -tags with_netbird`)
	})
}

func registerNetBirdTransport(registry *dns.TransportRegistry) {
	dns.RegisterTransport[option.NetBirdDNSServerOptions](registry, C.DNSTypeNetBird, func(ctx context.Context, logger log.ContextLogger, tag string, options option.NetBirdDNSServerOptions) (adapter.DNSTransport, error) {
		return nil, E.New(`NetBird is not included in this build, rebuild with -tags with_netbird`)
	})
}
