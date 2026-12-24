package dialer

import (
	"context"
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/listener"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/control"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

func (d *DefaultDialer) BindInterface() string {
	return d.bindInterface
}

func (d *DefaultDialer) InterfaceFinder(ctx context.Context) (control.InterfaceFinder, tun.DefaultInterfaceMonitor, error) {
	if d.netns != "" {
		manager := service.FromContext[adapter.NetworkNamespaceManager](ctx)
		return manager.InterfaceFinder(d.netns)
	}
	return d.networkManager.InterfaceFinder(), d.networkManager.InterfaceMonitor(), nil
}

func (d *DefaultDialer) GatewayAddresses(ctx context.Context, index int) ([]netip.Addr, error) {
	if d.netns == "" {
		return d.networkManager.GatewayAddresses(index), nil
	}
	return listener.ListenNetworkNamespace(ctx, d.netns, func() ([]netip.Addr, error) {
		return control.GatewayAddresses(index), nil
	})
}

func (d *DefaultDialer) Bind(interfaceName string, interfaceIndex int, local netip.Addr) N.Dialer {
	bound := &DefaultDialer{
		dialer:              d.dialer,
		udpListener:         d.udpListener,
		netns:               d.netns,
		bindInterface:       interfaceName,
		connectionManager:   d.connectionManager,
		networkManager:      d.networkManager,
		powerManager:        d.powerManager,
		outboundManager:     d.outboundManager,
		dnsTransportManager: d.dnsTransportManager,
	}
	if local.Is4() {
		bound.bind4 = option.BindAddress{Addr: local}
	} else {
		bound.bind6 = option.BindAddress{Addr: local}
	}
	if d.bindInterface == "" {
		bind := control.BindToInterface(nil, interfaceName, interfaceIndex)
		bound.dialer.Control = control.Append(d.baseControl, bind)
		bound.udpListener.Control = control.Append(d.udpListener.Control, bind)
	}
	return bound
}
