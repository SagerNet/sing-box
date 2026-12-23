//go:build with_tailscale

package tailscale

import (
	"context"
	"net"
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/iponly"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tailscale/tailcat"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

var (
	_ adapter.IPOnlyOutbound             = (*TailcatOutbound)(nil)
	_ adapter.IdleConnectionKeeper       = (*TailcatOutbound)(nil)
	_ adapter.OutboundWithMultiplex      = (*TailcatOutbound)(nil)
	_ dialer.PacketDialerWithDestination = (*TailcatOutbound)(nil)
)

func RegisterTailcatOutbound(registry *outbound.Registry) {
	outbound.Register[option.TailcatOutboundOptions](registry, C.TypeTailcat, NewTailcatOutbound)
}

type TailcatOutbound struct {
	outbound.Adapter
	ctx       context.Context
	logger    logger.ContextLogger
	dnsRouter adapter.DNSRouter
	dialer    N.Dialer
	options   tailcat.ClientOptions
	client    *tailcat.Client
}

func NewTailcatOutbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.TailcatOutboundOptions) (adapter.Outbound, error) {
	var privateKey [32]byte
	if options.PrivateKey != "" {
		var err error
		privateKey, err = DecodeTailcatKey(options.PrivateKey)
		if err != nil {
			return nil, E.Cause(err, "parse private_key")
		}
	}
	serverPublicKey, err := DecodeTailcatKey(options.ServerPublicKey)
	if err != nil {
		return nil, E.Cause(err, "parse server_public_key")
	}
	serverDiscoKey, err := DecodeTailcatKey(options.ServerDiscoKey)
	if err != nil {
		return nil, E.Cause(err, "parse server_disco_key")
	}
	var presharedKey [32]byte
	if options.PreSharedKey != "" {
		presharedKey, err = DecodeTailcatKey(options.PreSharedKey)
		if err != nil {
			return nil, E.Cause(err, "parse pre_shared_key")
		}
	}
	derpOptions, err := newTailcatDERPOptions(ctx, logger, options.TailcatDERPOptions, options.DomainResolver)
	if err != nil {
		return nil, err
	}
	outboundDialer, err := dialer.NewWithOptions(dialer.Options{
		Context:          ctx,
		Options:          options.DialerOptions,
		RemoteIsDomain:   true,
		ResolverOnDetour: true,
		NewDialer:        true,
	})
	if err != nil {
		return nil, err
	}
	return &TailcatOutbound{
		Adapter:   outbound.NewAdapterWithDialerOptions(C.TypeTailcat, tag, []string{N.NetworkTCP, N.NetworkUDP}, options.DialerOptions),
		ctx:       ctx,
		logger:    logger,
		dnsRouter: service.FromContext[adapter.DNSRouter](ctx),
		dialer:    outboundDialer,
		options: tailcat.ClientOptions{
			PrivateKey:      privateKey,
			PresharedKey:    presharedKey,
			DERP:            derpOptions,
			ServerPublicKey: serverPublicKey,
			ServerDiscoKey:  serverDiscoKey,
			KeepSession:     adapter.KeepSessionFromContext,
		},
	}, nil
}

func (o *TailcatOutbound) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateInitialize {
		return nil
	}
	environment, err := newEnvironment(o.ctx, o.logger, o.dialer, o.dialer.(dialer.ResolveDialer).QueryOptions(), nil)
	if err != nil {
		return err
	}
	options := o.options
	options.Context = scope.Context()
	options.Environment = environment
	options.NewStack = newTailcatStack(o.ctx, o.logger, nil)
	client, err := tailcat.NewClient(options)
	if err != nil {
		return err
	}
	o.client = client
	scope.Add(client.Close)
	return nil
}

func (o *TailcatOutbound) MultiplexEnabled() bool {
	return true
}

func (o *TailcatOutbound) SetKeepIdleConnections(keep bool) {
	o.client.SetKeepIdleConnections(keep)
}

func (o *TailcatOutbound) CloseIdleConnections() {
	o.client.CloseIdleConnections()
}

func (o *TailcatOutbound) IPOnly(metadata *adapter.InboundContext) bool {
	return true
}

func (o *TailcatOutbound) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	switch N.NetworkName(network) {
	case N.NetworkTCP:
		o.logger.InfoContext(ctx, "outbound connection to ", destination)
	case N.NetworkUDP:
		o.logger.InfoContext(ctx, "outbound packet connection to ", destination)
	default:
		return nil, E.Extend(N.ErrUnknownNetwork, network)
	}
	if destination.IsDomain() {
		destinationAddresses, err := o.dnsRouter.Lookup(ctx, destination.Fqdn, adapter.DNSQueryOptions{})
		if err != nil {
			return nil, err
		}
		return N.DialSerial(ctx, o.client, network, destination, destinationAddresses)
	} else if !destination.Addr.IsValid() {
		return nil, E.New("invalid destination: ", destination)
	}
	return o.client.DialContext(ctx, network, destination)
}

func (o *TailcatOutbound) ListenPacketWithDestination(ctx context.Context, destination M.Socksaddr) (net.PacketConn, netip.Addr, error) {
	o.logger.InfoContext(ctx, "outbound packet connection to ", destination)
	if destination.IsDomain() {
		destinationAddresses, err := o.dnsRouter.Lookup(ctx, destination.Fqdn, adapter.DNSQueryOptions{})
		if err != nil {
			return nil, netip.Addr{}, err
		}
		packetConn, destinationAddress, err := N.ListenSerial(ctx, o.client, destination, destinationAddresses)
		if err != nil {
			return nil, netip.Addr{}, err
		}
		return iponly.NewPacketConn(o.logger, packetConn), destinationAddress, nil
	}
	packetConn, err := o.client.ListenPacket(ctx, destination)
	if err != nil {
		return nil, netip.Addr{}, err
	}
	if destination.IsIP() {
		return iponly.NewPacketConn(o.logger, packetConn), destination.Addr, nil
	}
	return iponly.NewPacketConn(o.logger, packetConn), netip.Addr{}, nil
}

func (o *TailcatOutbound) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	packetConn, destinationAddress, err := o.ListenPacketWithDestination(ctx, destination)
	if err != nil {
		return nil, err
	}
	if destinationAddress.IsValid() && destination != M.SocksaddrFrom(destinationAddress, destination.Port) {
		return bufio.NewNATPacketConn(bufio.NewPacketConn(packetConn), M.SocksaddrFrom(destinationAddress, destination.Port), destination), nil
	}
	return packetConn, nil
}
