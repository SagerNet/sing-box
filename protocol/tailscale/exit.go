//go:build with_tailscale

package tailscale

import (
	"context"
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing-tailscale"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
	N "github.com/sagernet/sing/common/network"
)

var _ adapter.ParameterizedOutbound = (*Endpoint)(nil)

func (t *Endpoint) DeriveOutbound(parameters json.RawMessage) (adapter.Outbound, error) {
	var options struct {
		ExitNode string `json:"exit_node"`
	}
	err := json.UnmarshalContextDisallowUnknownFields(t.ctx, parameters, &options)
	if err != nil {
		return nil, err
	}
	if options.ExitNode == "" {
		return nil, E.New("missing exit_node")
	}
	tag := t.Tag() + "[exit_node=" + options.ExitNode + "]"
	exitDialer := t.client.NewExitNodeDialer(options.ExitNode)
	return device.NewPeerOutbound(t.ctx, t, tag, func(ctx context.Context) (N.Dialer, error) {
		err := t.prepareDial(ctx)
		if err != nil {
			return nil, err
		}
		return exitDialer, nil
	}), nil
}

func (t *Endpoint) newExitNodeStack(addresses []netip.Prefix, write func([]*buf.Buffer)) (tailscale.ExitNodeStack, error) {
	options := t.deviceOptions
	options.Handler = nil
	options.Configuration.Address = addresses
	options.MemoryPressure = oomkiller.MemoryPressure(t.ctx)
	return device.NewPeerStack(t.device, options, write)
}
