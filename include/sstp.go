//go:build with_sstp

package include

import (
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/protocol/sstp"
)

func registerSSTPEndpoints(registry *endpoint.Registry) {
	sstp.RegisterEndpoint(registry)
}

func registerSSTPDNSTransport(registry *dns.TransportRegistry) {
	sstp.RegisterDNSTransport(registry)
}
