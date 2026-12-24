//go:build with_netbird

package include

import (
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/protocol/netbird"
)

func registerNetBirdEndpoint(registry *endpoint.Registry) {
	netbird.RegisterEndpoint(registry)
}

func registerNetBirdTransport(registry *dns.TransportRegistry) {
	netbird.RegisterTransport(registry)
}
