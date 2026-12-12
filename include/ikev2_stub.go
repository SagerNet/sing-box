//go:build !with_ikev2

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

func registerIKEv2Endpoints(registry *endpoint.Registry) {
	endpoint.Register[option.IKEv2ClientEndpointOptions](registry, C.TypeIKEv2Client, func(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.IKEv2ClientEndpointOptions) (adapter.Endpoint, error) {
		return nil, E.New(`IKEv2 is not included in this build, rebuild with -tags with_ikev2`)
	})
	endpoint.Register[option.IKEv2ServerEndpointOptions](registry, C.TypeIKEv2Server, func(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.IKEv2ServerEndpointOptions) (adapter.Endpoint, error) {
		return nil, E.New(`IKEv2 is not included in this build, rebuild with -tags with_ikev2`)
	})
}

func registerIKEv2DNSTransport(registry *dns.TransportRegistry) {
	dns.RegisterTransport[option.IKEv2DNSServerOptions](registry, C.DNSTypeIKEv2, func(ctx context.Context, logger log.ContextLogger, tag string, options option.IKEv2DNSServerOptions) (adapter.DNSTransport, error) {
		return nil, E.New(`IKEv2 is not included in this build, rebuild with -tags with_ikev2`)
	})
}
