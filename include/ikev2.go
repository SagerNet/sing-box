//go:build with_ikev2

package include

import (
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/protocol/ikev2"
)

func registerIKEv2Endpoints(registry *endpoint.Registry) {
	ikev2.RegisterEndpoint(registry)
}

func registerIKEv2DNSTransport(registry *dns.TransportRegistry) {
	ikev2.RegisterDNSTransport(registry)
}
