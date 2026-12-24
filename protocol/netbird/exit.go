//go:build with_netbird

package netbird

import (
	"context"
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing-netbird"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
	N "github.com/sagernet/sing/common/network"
)

var _ adapter.ParameterizedOutbound = (*Endpoint)(nil)

func (e *Endpoint) DeriveOutbound(parameters json.RawMessage) (adapter.Outbound, error) {
	var options struct {
		ExitNode string `json:"exit_node"`
	}
	err := json.UnmarshalContextDisallowUnknownFields(e.ctx, parameters, &options)
	if err != nil {
		return nil, err
	}
	if options.ExitNode == "" {
		return nil, E.New("missing exit_node")
	}
	tag := e.Tag() + "[exit_node=" + options.ExitNode + "]"
	exitDialer := e.client.NewExitNodeDialer(options.ExitNode)
	return device.NewPeerOutbound(e.ctx, e, tag, func(ctx context.Context) (N.Dialer, error) {
		if !e.started.Load() {
			return nil, netbird.ErrNotReady
		}
		err := e.resume(ctx)
		if err != nil {
			return nil, err
		}
		return exitDialer, nil
	}), nil
}

type exitNodeStack struct {
	device.Device
}

func (e *Endpoint) newExitNodeStack(addresses []netip.Prefix, write func([]*buf.Buffer)) (netbird.ExitNodeStack, error) {
	options := e.deviceOptions
	if e.device != nil {
		if mtu := e.device.PortMTU(); mtu != 0 {
			options.MTU = mtu
			options.Configuration.MTU = mtu
		}
	}
	options.System = false
	options.Handler = nil
	options.RouteByDestination = nil
	options.StackFlow = nil
	options.InterfaceRoute = false
	options.Configuration.Address = addresses
	options.MemoryPressure = oomkiller.MemoryPressure(e.ctx)
	stack, err := device.New(options)
	if err != nil {
		return nil, err
	}
	stack.SetPacketWriter(func(packets []*buf.Buffer) error {
		write(packets)
		return nil
	})
	err = stack.Start()
	if err != nil {
		stack.Close()
		return nil, err
	}
	return &exitNodeStack{stack}, nil
}

func (s *exitNodeStack) UpdateAddresses(addresses []netip.Prefix) error {
	return s.UpdateConfiguration(device.Configuration{MTU: s.PortMTU(), Address: addresses})
}
