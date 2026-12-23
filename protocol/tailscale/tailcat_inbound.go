//go:build with_tailscale

package tailscale

import (
	"context"
	"net"
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/common/dialer"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tailscale/key"
	"github.com/sagernet/sing-tailscale/tailcat"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

var (
	_ adapter.Inbound  = (*TailcatInbound)(nil)
	_ adapter.Referrer = (*TailcatInbound)(nil)
	_ tun.Handler      = (*TailcatInbound)(nil)
)

func RegisterTailcatInbound(registry *inbound.Registry) {
	inbound.Register[option.TailcatInboundOptions](registry, C.TypeTailcat, NewTailcatInbound)
}

type TailcatInbound struct {
	inbound.Adapter
	ctx     context.Context
	router  adapter.Router
	logger  log.ContextLogger
	dialer  N.Dialer
	detour  string
	options tailcat.ServerOptions
	server  *tailcat.Server
}

func NewTailcatInbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.TailcatInboundOptions) (adapter.Inbound, error) {
	privateKey, err := DecodeTailcatKey(options.PrivateKey)
	if err != nil {
		return nil, E.Cause(err, "parse private_key")
	}
	var presharedKey [32]byte
	if options.PreSharedKey != "" {
		presharedKey, err = DecodeTailcatKey(options.PreSharedKey)
		if err != nil {
			return nil, E.Cause(err, "parse pre_shared_key")
		}
	}
	users := make([]tailcat.User, 0, len(options.Users))
	for index, user := range options.Users {
		publicKey, err := DecodeTailcatKey(user.PublicKey)
		if err != nil {
			return nil, E.Cause(err, "parse users[", index, "].public_key")
		}
		users = append(users, tailcat.User{Name: user.Name, PublicKey: publicKey})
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
	return &TailcatInbound{
		Adapter: inbound.NewAdapter(C.TypeTailcat, tag),
		ctx:     ctx,
		router:  router,
		logger:  logger,
		dialer:  outboundDialer,
		detour:  options.Detour.Tag,
		options: tailcat.ServerOptions{
			PrivateKey:   privateKey,
			PresharedKey: presharedKey,
			DERP:         derpOptions,
			Users:        users,
		},
	}, nil
}

func (i *TailcatInbound) PublicKey() key.NodePublic {
	return i.options.PrivateKey.Public()
}

func (i *TailcatInbound) UserPublicKeys() []key.NodePublic {
	return common.Map(i.options.Users, func(it tailcat.User) key.NodePublic {
		return it.PublicKey
	})
}

func (i *TailcatInbound) References() ([]string, []string) {
	if i.detour == "" {
		return nil, nil
	}
	return []string{i.detour}, nil
}

func (i *TailcatInbound) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStatePostStart {
		return nil
	}
	environment, err := newEnvironment(i.ctx, i.logger, i.dialer, i.dialer.(dialer.ResolveDialer).QueryOptions(), nil)
	if err != nil {
		return err
	}
	options := i.options
	options.Context = scope.Context()
	options.Environment = environment
	options.NewStack = newTailcatStack(i.ctx, i.logger, i)
	server, err := tailcat.NewServer(options)
	if err != nil {
		return err
	}
	i.server = server
	err = server.Start(scope.Context())
	if err != nil {
		return err
	}
	scope.Add(server.Close)
	return nil
}

func (i *TailcatInbound) JudgeFlow(network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	if i.server.InboundDestination(destination.Addr()) != destination.Addr() {
		return tun.FlowVerdict{Action: tun.ActionAccept}
	}
	return adapter.JudgeFlow(i.router, adapter.InboundContext{
		Inbound:     i.Tag(),
		InboundType: i.Type(),
		User:        i.server.UserName(source.Addr()),
	}, network, source, destination, firstPacket)
}

func (i *TailcatInbound) NewDNSPacket(payload []byte, source M.Socksaddr, destination M.Socksaddr, writer N.PacketWriter) {
	ctx := log.ContextWithNewID(i.ctx)
	var metadata adapter.InboundContext
	metadata.Inbound = i.Tag()
	metadata.InboundType = i.Type()
	metadata.Network = N.NetworkUDP
	metadata.Source = source
	metadata.Destination = destination
	metadata.User = i.server.UserName(source.Addr)
	metadata.Protocol = C.ProtocolDNS
	i.logger.InfoContext(ctx, "inbound DNS packet from ", source)
	i.router.HijackDNSPacket(ctx, payload, writer, metadata)
}

func (i *TailcatInbound) NewConnectionEx(ctx context.Context, conn net.Conn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	ctx = log.ContextWithNewID(ctx)
	var metadata adapter.InboundContext
	metadata.Inbound = i.Tag()
	metadata.InboundType = i.Type()
	metadata.Source = source
	metadata.User = i.server.UserName(source.Addr)
	rewritten := i.server.InboundDestination(destination.Addr)
	if rewritten != destination.Addr {
		metadata.OriginDestination = destination
		destination.Addr = rewritten
	}
	metadata.Destination = destination
	i.logger.InfoContext(ctx, "inbound connection from ", source)
	i.logger.InfoContext(ctx, "inbound connection to ", metadata.Destination)
	i.router.RouteConnectionEx(ctx, conn, metadata, onClose)
}

func (i *TailcatInbound) NewPacketConnectionEx(ctx context.Context, conn N.PacketConn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	ctx = log.ContextWithNewID(ctx)
	var metadata adapter.InboundContext
	metadata.Inbound = i.Tag()
	metadata.InboundType = i.Type()
	metadata.Source = source
	metadata.User = i.server.UserName(source.Addr)
	rewritten := i.server.InboundDestination(destination.Addr)
	if rewritten != destination.Addr {
		metadata.OriginDestination = destination
		destination.Addr = rewritten
		conn = bufio.NewNATPacketConn(bufio.NewNetPacketConn(conn), metadata.OriginDestination, destination)
	}
	metadata.Destination = destination
	i.logger.InfoContext(ctx, "inbound packet connection from ", source)
	i.logger.InfoContext(ctx, "inbound packet connection to ", metadata.Destination)
	i.router.RoutePacketConnectionEx(ctx, conn, metadata, onClose)
}
