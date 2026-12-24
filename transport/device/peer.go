package device

import (
	"context"
	"net"
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/iponly"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

type peerOutbound struct {
	outbound.Adapter
	logger    log.ContextLogger
	dnsRouter adapter.DNSRouter
	prepare   func(context.Context) (N.Dialer, error)
}

func NewPeerOutbound(ctx context.Context, base adapter.Outbound, tag string, prepare func(context.Context) (N.Dialer, error)) adapter.Outbound {
	return &peerOutbound{
		Adapter:   outbound.NewAdapter(base.Type(), tag, []string{N.NetworkTCP, N.NetworkUDP}, []string{base.Tag()}),
		logger:    service.FromContext[log.Factory](ctx).NewLogger("outbound/" + base.Type() + "[" + tag + "]"),
		dnsRouter: service.FromContext[adapter.DNSRouter](ctx),
		prepare:   prepare,
	}
}

func NewExitNodeOutbound(ctx context.Context, base adapter.Outbound, parameters json.RawMessage, newDialer func(string) N.Dialer, prepareDial func(context.Context) error) (adapter.Outbound, error) {
	var options struct {
		ExitNode string `json:"exit_node"`
	}
	err := json.UnmarshalContextDisallowUnknownFields(ctx, parameters, &options)
	if err != nil {
		return nil, err
	}
	if options.ExitNode == "" {
		return nil, E.New("missing exit_node")
	}
	tag := base.Tag() + "[exit_node=" + options.ExitNode + "]"
	exitDialer := newDialer(options.ExitNode)
	return NewPeerOutbound(ctx, base, tag, func(ctx context.Context) (N.Dialer, error) {
		err := prepareDial(ctx)
		if err != nil {
			return nil, err
		}
		return exitDialer, nil
	}), nil
}

func (o *peerOutbound) IPOnly(*adapter.InboundContext) bool {
	return true
}

func (o *peerOutbound) MultiplexEnabled() bool {
	return true
}

func (o *peerOutbound) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	switch network {
	case N.NetworkTCP:
		o.logger.InfoContext(ctx, "outbound connection to ", destination)
	case N.NetworkUDP:
		o.logger.InfoContext(ctx, "outbound packet connection to ", destination)
	}
	dialer, err := o.prepare(ctx)
	if err != nil {
		return nil, err
	}
	if destination.IsDomain() {
		addresses, err := o.dnsRouter.Lookup(ctx, destination.Fqdn, adapter.DNSQueryOptions{})
		if err != nil {
			return nil, err
		}
		return N.DialSerial(ctx, dialer, network, destination, addresses)
	}
	if !destination.IsIP() {
		return nil, E.New("invalid destination: ", destination)
	}
	return dialer.DialContext(ctx, network, destination)
}

func (o *peerOutbound) ListenPacketWithDestination(ctx context.Context, destination M.Socksaddr) (net.PacketConn, netip.Addr, error) {
	o.logger.InfoContext(ctx, "outbound packet connection to ", destination)
	dialer, err := o.prepare(ctx)
	if err != nil {
		return nil, netip.Addr{}, err
	}
	var conn net.PacketConn
	address := destination.Addr
	if destination.IsDomain() {
		var addresses []netip.Addr
		addresses, err = o.dnsRouter.Lookup(ctx, destination.Fqdn, adapter.DNSQueryOptions{})
		if err != nil {
			return nil, netip.Addr{}, err
		}
		conn, address, err = N.ListenSerial(ctx, dialer, destination, addresses)
	} else {
		conn, err = dialer.ListenPacket(ctx, destination)
	}
	if err != nil {
		return nil, netip.Addr{}, err
	}
	return iponly.NewPacketConn(o.logger, conn), address, nil
}

func (o *peerOutbound) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	conn, address, err := o.ListenPacketWithDestination(ctx, destination)
	if err != nil {
		return nil, err
	}
	if address.IsValid() && destination.IsDomain() {
		return bufio.NewNATPacketConn(bufio.NewPacketConn(conn), M.SocksaddrFrom(address, destination.Port), destination), nil
	}
	return conn, nil
}
