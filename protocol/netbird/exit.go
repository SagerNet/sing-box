//go:build with_netbird

package netbird

import (
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing-netbird"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/json"
)

var _ adapter.ParameterizedOutbound = (*Endpoint)(nil)

func (e *Endpoint) DeriveOutbound(parameters json.RawMessage) (adapter.Outbound, error) {
	return device.NewExitNodeOutbound(e.ctx, e, parameters, e.client.NewExitNodeDialer, e.prepareDial)
}

func (e *Endpoint) newExitNodeStack(addresses []netip.Prefix, write func([]*buf.Buffer)) (netbird.ExitNodeStack, error) {
	options := e.deviceOptions
	options.Handler = nil
	options.Configuration.Address = addresses
	options.MemoryPressure = oomkiller.MemoryPressure(e.ctx)
	return device.NewPeerStack(e.device, options, write)
}
