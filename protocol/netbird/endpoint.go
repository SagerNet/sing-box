//go:build with_netbird

package netbird

import (
	"cmp"
	"context"
	"encoding/base64"
	"math"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/iponly"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing-netbird"
	"github.com/sagernet/sing-netbird/control"
	"github.com/sagernet/sing-netbird/key"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/filemanager"

	mDNS "github.com/miekg/dns"
)

var (
	_ adapter.OutboundWithPreferredRoutes = (*Endpoint)(nil)
	_ adapter.InterfaceUpdateListener     = (*Endpoint)(nil)
	_ adapter.Referrer                    = (*Endpoint)(nil)
	_ adapter.OutboundWithMultiplex       = (*Endpoint)(nil)
	_ adapter.OnDemandEndpoint            = (*Endpoint)(nil)
	_ dialer.PacketDialerWithDestination  = (*Endpoint)(nil)
	_ tun.Port                            = (*Endpoint)(nil)
)

func RegisterEndpoint(registry *endpoint.Registry) {
	endpoint.Register[option.NetBirdEndpointOptions](registry, C.TypeNetBird, NewEndpoint)
}

type Endpoint struct {
	endpoint.Adapter
	ctx             context.Context
	router          adapter.Router
	logger          logger.ContextLogger
	dnsRouter       adapter.DNSRouter
	network         adapter.NetworkManager
	controlDetour   string
	domainResolver  *option.DomainResolveOptions
	controlDialer   N.Dialer
	relayDialer     *option.DialerOptions
	wireGuardDialer *option.DialerOptions
	stateDirectory  string
	systemInterface bool
	onDemand        bool
	exitNode        string
	client          *netbird.Client
	deviceOptions   device.Options
	device          device.Device
	started         atomic.Bool
}

func NewEndpoint(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.NetBirdEndpointOptions) (adapter.Endpoint, error) {
	stateDirectory := filemanager.BasePath(ctx, os.ExpandEnv(cmp.Or(options.StateDirectory, "netbird")))
	stateDirectory, _ = filepath.Abs(stateDirectory)
	platformInterface := service.FromContext[adapter.PlatformInterface](ctx)
	hostname := options.Hostname
	if hostname == "" && platformInterface != nil {
		hostname = platformInterface.TailscaleHostname()
	}

	if options.WireGuardDialer != nil && options.WireGuardDialer.Detour.Tag != "" && options.ListenPort != 0 {
		return nil, E.New("`wireguard_dialer.detour` conflicts with `listen_port`")
	}
	for _, dialOptions := range []*option.DialerOptions{options.RelayDialer, options.WireGuardDialer} {
		if dialOptions != nil {
			err := adapter.BindOutboundReference(ctx, dialOptions.Detour, nil)
			if err != nil {
				return nil, err
			}
		}
	}

	var preSharedKey []byte
	if options.PreSharedKey != "" {
		var err error
		preSharedKey, err = base64.StdEncoding.DecodeString(options.PreSharedKey)
		if err != nil {
			return nil, E.Cause(err, "decode pre_shared_key")
		}
		if len(preSharedKey) != key.Size {
			return nil, E.New("invalid pre_shared_key length: expected ", key.Size, " bytes, got ", len(preSharedKey))
		}
	}

	var pqMode control.PQMode
	switch options.PostQuantum {
	case "":
		pqMode = control.PQModeOff
	case "preferred":
		pqMode = control.PQModePermissive
	case "required":
		pqMode = control.PQModeStrict
	default:
		return nil, E.New("unknown post_quantum: ", options.PostQuantum)
	}

	controlDialer, err := dialer.NewWithOptions(dialer.Options{
		Context:          ctx,
		Options:          options.DialerOptions,
		RemoteIsDomain:   true,
		ResolverOnDetour: true,
		NewDialer:        true,
	})
	if err != nil {
		return nil, err
	}

	if options.MTU > math.MaxUint16 {
		return nil, E.New("invalid mtu: ", options.MTU)
	}
	mtu := cmp.Or(options.MTU, uint32(netbird.DefaultMTU))
	managementURL := cmp.Or(options.ManagementURL, netbird.DefaultManagementURL)
	_, err = url.Parse(managementURL)
	if err != nil {
		return nil, E.Cause(err, "parse management_url")
	}

	deviceLogin := netbird.DeviceLoginOnDemand
	if platformInterface == nil {
		if runtime.GOOS == "darwin" || runtime.GOOS == "windows" || os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" {
			deviceLogin = netbird.DeviceLoginFallback
		} else {
			deviceLogin = netbird.DeviceLoginAutomatic
		}
	}

	client := netbird.NewClient(netbird.Options{
		Hostname:        hostname,
		AppName:         "sing-box",
		AppVersion:      C.Version,
		SystemInterface: options.System,
		StateDirectory:  stateDirectory,
		ManagementURL:   managementURL,
		SetupKey:        options.SetupKey,
		DeviceLogin:     deviceLogin,
		PreSharedKey:    preSharedKey,
		PQMode:          pqMode,
		ExitNode:        options.ExitNode,
		ListenPort:      options.ListenPort,
		MTU:             uint16(options.MTU),
		DNSLabels:       options.ExtraDNSLabels,
	})

	networkManager := service.FromContext[adapter.NetworkManager](ctx)
	netbirdEndpoint := &Endpoint{
		Adapter:         endpoint.NewAdapter(C.TypeNetBird, tag, []string{N.NetworkTCP, N.NetworkUDP, N.NetworkICMP}, nil),
		ctx:             ctx,
		router:          router,
		logger:          logger,
		dnsRouter:       service.FromContext[adapter.DNSRouter](ctx),
		network:         networkManager,
		controlDetour:   options.Detour.Tag,
		domainResolver:  options.DomainResolver,
		controlDialer:   controlDialer,
		relayDialer:     options.RelayDialer,
		wireGuardDialer: options.WireGuardDialer,
		stateDirectory:  stateDirectory,
		systemInterface: options.System,
		onDemand:        options.OnDemand,
		exitNode:        options.ExitNode,
		client:          client,
	}
	netbirdEndpoint.deviceOptions = device.Options{
		Context:             ctx,
		Logger:              logger,
		System:              options.System,
		Handler:             netbirdEndpoint,
		UDPTimeout:          cmp.Or(time.Duration(options.UDPTimeout), C.UDPTimeout),
		ICMPTimeout:         C.ICMPTimeout,
		UDPMapping:          tun.NATMapping(options.UDPMapping),
		UDPFiltering:        tun.NATFiltering(options.UDPFiltering),
		UDPNATMax:           options.UDPNATMax,
		InterfaceFinder:     networkManager.InterfaceFinder(),
		Name:                options.Name,
		NamePrefix:          "netbird",
		MTU:                 mtu,
		PacketFrontHeadroom: netbird.PacketFrontHeadroom,
		PacketRearHeadroom:  netbird.PacketRearHeadroom,
		RouteByDestination:  client.OutboundQueue,
		StackFlow:           netbirdEndpoint.isStackFlow,
		InterfaceRoute:      true,
		Configuration:       device.Configuration{MTU: mtu},
	}
	return netbirdEndpoint, nil
}

func (e *Endpoint) References() ([]string, []string) {
	var outbounds []string
	var dnsServers []string
	if e.controlDetour != "" {
		outbounds = append(outbounds, e.controlDetour)
	}
	if e.domainResolver != nil && e.domainResolver.Server != "" {
		dnsServers = append(dnsServers, e.domainResolver.Server)
	}
	for _, options := range []*option.DialerOptions{e.relayDialer, e.wireGuardDialer} {
		if options == nil {
			continue
		}
		if options.Detour.Tag != "" {
			outbounds = append(outbounds, options.Detour.Tag)
		}
		if options.DomainResolver != nil && options.DomainResolver.Server != "" {
			dnsServers = append(dnsServers, options.DomainResolver.Server)
		}
	}
	return common.Uniq(outbounds), common.Uniq(dnsServers)
}

func (e *Endpoint) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	switch stage {
	case adapter.StartStateInitialize:
		err := filemanager.MkdirAll(e.ctx, e.stateDirectory, 0o700)
		if err != nil {
			return E.Cause(err, "create state directory")
		}
		deviceOptions := e.deviceOptions
		deviceOptions.MemoryPressure = oomkiller.MemoryPressure(e.ctx)
		tunnelDevice, err := device.New(deviceOptions)
		if err != nil {
			return E.Cause(err, "create tunnel device")
		}
		scope.Add(tunnelDevice.Close)
		tunnelDevice.SetPacketWriter(func(packetBuffers []*buf.Buffer) error {
			e.client.WriteBuffers(packetBuffers)
			return nil
		})
		e.device = tunnelDevice
	case adapter.StartStateStart:
		return e.device.Start()
	case adapter.StartStatePostStart:
		return e.start(scope)
	}
	return nil
}

func (e *Endpoint) start(scope *adapter.Scope) error {
	queryOptions := e.controlDialer.(dialer.ResolveDialer).QueryOptions()

	var relayDialer N.Dialer
	if e.relayDialer != nil {
		relayOptions := *e.relayDialer
		if relayOptions.DomainResolver == nil {
			relayOptions.DomainResolver = e.domainResolver
		}
		var err error
		relayDialer, err = dialer.NewWithOptions(dialer.Options{
			Context:          e.ctx,
			Options:          relayOptions,
			RemoteIsDomain:   true,
			ResolverOnDetour: true,
			NewDialer:        true,
		})
		if err != nil {
			return E.Cause(err, "create Relay dialer")
		}
	}

	environment, err := newEnvironment(e.ctx, e.logger, e.controlDialer, relayDialer, queryOptions, e.wireGuardDialer)
	if err != nil {
		return err
	}
	err = e.client.Start(e.ctx, netbird.StartOptions{
		Environment:      environment,
		PeerDialer:       e.device,
		InboundHeadroom:  tun.MaxReturnHeadroom,
		ExchangeDNS:      e.exchangePeerDNS,
		Configure:        e.configure,
		WriteInbound:     e.device.WriteInboundBuffers,
		NewOutboundQueue: e.device.NewOutboundQueue,
		NewExitNodeStack: e.newExitNodeStack,
	})
	if err != nil {
		return err
	}
	scope.Add(e.client.Close)
	e.started.Store(true)
	scope.Add(func() error {
		e.started.Store(false)
		return nil
	})
	return nil
}

func (e *Endpoint) configure(config netbird.InterfaceConfig) error {
	mtu := uint32(config.MTU)
	if mtu == 0 {
		mtu = e.device.PortMTU()
	}
	return e.device.UpdateConfiguration(device.Configuration{
		MTU:     mtu,
		Address: config.Addresses,
		Routes:  config.Routes,
	})
}

func (e *Endpoint) exchangePeerDNS(ctx context.Context, query *mDNS.Msg) (*mDNS.Msg, error) {
	var metadata adapter.InboundContext
	metadata.Inbound = e.Tag()
	metadata.InboundType = e.Type()
	return e.dnsRouter.Exchange(adapter.WithContext(ctx, &metadata), query, adapter.DNSQueryOptions{})
}

func (e *Endpoint) MultiplexEnabled() bool {
	return true
}

func (e *Endpoint) InterfaceUpdated(ctx context.Context) {
	if !e.started.Load() {
		return
	}
	e.client.Reconnect()
}

func (e *Endpoint) OnDemand() bool {
	return e.onDemand
}

func (e *Endpoint) SetKeepIdleConnections(keep bool) {
	e.client.SetSuspended(!keep)
}

func (e *Endpoint) resume(ctx context.Context) error {
	if !e.onDemand {
		return nil
	}
	return e.client.Resume(ctx)
}

func (e *Endpoint) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	switch network {
	case N.NetworkTCP:
		e.logger.InfoContext(ctx, "outbound connection to ", destination)
	case N.NetworkUDP:
		e.logger.InfoContext(ctx, "outbound packet connection to ", destination)
	}
	if !e.started.Load() {
		return nil, netbird.ErrNotReady
	}
	err := e.resume(ctx)
	if err != nil {
		return nil, err
	}
	if destination.IsDomain() {
		destinationAddresses, err := e.dnsRouter.Lookup(ctx, destination.Fqdn, adapter.DNSQueryOptions{})
		if err != nil {
			return nil, err
		}
		return N.DialSerial(ctx, e.device, network, destination, destinationAddresses)
	}
	return e.device.DialContext(ctx, network, destination)
}

func (e *Endpoint) ListenPacketWithDestination(ctx context.Context, destination M.Socksaddr) (net.PacketConn, netip.Addr, error) {
	e.logger.InfoContext(ctx, "outbound packet connection to ", destination)
	if !e.started.Load() {
		return nil, netip.Addr{}, netbird.ErrNotReady
	}
	err := e.resume(ctx)
	if err != nil {
		return nil, netip.Addr{}, err
	}
	if destination.IsDomain() {
		destinationAddresses, err := e.dnsRouter.Lookup(ctx, destination.Fqdn, adapter.DNSQueryOptions{})
		if err != nil {
			return nil, netip.Addr{}, err
		}
		packetConn, destinationAddress, err := N.ListenSerial(ctx, e.device, destination, destinationAddresses)
		if err != nil {
			return nil, netip.Addr{}, err
		}
		return iponly.NewPacketConn(e.logger, packetConn), destinationAddress, nil
	}
	packetConn, err := e.device.ListenPacket(ctx, destination)
	if err != nil {
		return nil, netip.Addr{}, err
	}
	if destination.IsIP() {
		return iponly.NewPacketConn(e.logger, packetConn), destination.Addr, nil
	}
	return iponly.NewPacketConn(e.logger, packetConn), netip.Addr{}, nil
}

func (e *Endpoint) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	packetConn, destinationAddress, err := e.ListenPacketWithDestination(ctx, destination)
	if err != nil {
		return nil, err
	}
	if destinationAddress.IsValid() && destination != M.SocksaddrFrom(destinationAddress, destination.Port) {
		return bufio.NewNATPacketConn(bufio.NewPacketConn(packetConn), M.SocksaddrFrom(destinationAddress, destination.Port), destination), nil
	}
	return packetConn, nil
}

func (e *Endpoint) PreferredDomain(metadata *adapter.InboundContext, domain string) bool {
	return e.client.PreferredDomain(domain, !strings.Contains(domain, "."))
}

func (e *Endpoint) PreferredAddress(metadata *adapter.InboundContext, address netip.Addr) bool {
	return e.client.PreferredAddress(address)
}

func (e *Endpoint) isDNSForwarder(destination netip.AddrPort) bool {
	return e.client.Snapshot().IsDNSForwarder(destination)
}

func (e *Endpoint) isStackFlow(network uint8, source netip.AddrPort, destination netip.AddrPort) bool {
	switch network {
	case uint8(header.TCPProtocolNumber), uint8(header.UDPProtocolNumber):
		return e.isDNSForwarder(destination)
	default:
		return false
	}
}

func (e *Endpoint) PreMatchFlow(network string, destination netip.Addr) adapter.PreMatchAction {
	return adapter.PreMatchFlow
}

func (e *Endpoint) PortAddresses() (netip.Addr, netip.Addr) {
	return e.device.PortAddresses()
}

func (e *Endpoint) PortMTU() uint32 {
	return e.device.PortMTU()
}

func (e *Endpoint) UpstreamPort() any {
	return e.device
}

func (e *Endpoint) AttachReturn(returnPath tun.Return) error {
	return e.device.AttachReturn(returnPath)
}

func (e *Endpoint) DetachReturn(returnPath tun.Return) error {
	return e.device.DetachReturn(returnPath)
}

func (e *Endpoint) WritePackets(packets [][]byte) error {
	if !e.started.Load() {
		return netbird.ErrNotReady
	}
	e.client.SetSuspended(false)
	e.client.WritePackets(packets)
	return nil
}

func (e *Endpoint) JudgeFlow(network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	if e.isStackFlow(network, source, destination) {
		return tun.FlowVerdict{Action: tun.ActionAccept}
	}
	if e.client.Snapshot().IsLocalAddress(destination.Addr()) {
		if e.systemInterface {
			return tun.FlowVerdict{Action: tun.ActionAccept}
		}
		return adapter.JudgeHostFlow(e.ctx, e.network, e.logger, network, source, destination)
	}
	return adapter.JudgeFlow(e.router, adapter.InboundContext{Inbound: e.Tag(), InboundType: e.Type()}, network, source, destination, firstPacket)
}

func (e *Endpoint) NewDNSPacket(payload []byte, source M.Socksaddr, destination M.Socksaddr, writer N.PacketWriter) {
	ctx := log.ContextWithNewID(e.ctx)
	var metadata adapter.InboundContext
	metadata.Inbound = e.Tag()
	metadata.InboundType = e.Type()
	metadata.Network = N.NetworkUDP
	metadata.Source = source
	metadata.Destination = destination
	metadata.Protocol = C.ProtocolDNS
	e.logger.InfoContext(ctx, "inbound DNS packet from ", source)
	e.router.HijackDNSPacket(ctx, payload, writer, metadata)
}

func (e *Endpoint) NewConnectionEx(_ context.Context, conn net.Conn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	ctx := log.ContextWithNewID(e.ctx)
	if e.isDNSForwarder(destination.AddrPort()) {
		err := N.ReportConnHandshakeSuccess(conn, conn)
		if err != nil {
			N.CloseOnHandshakeFailure(conn, onClose, E.Cause(err, "report handshake success"))
			return
		}
		e.logger.InfoContext(ctx, "inbound DNS connection from ", source)
		e.client.ServeDNS(conn)
		if onClose != nil {
			onClose(nil)
		}
		return
	}
	metadata := e.inboundMetadata(source, destination)
	metadata.Destination.Addr = e.client.InboundDestination(destination.Addr)
	if metadata.Destination != destination {
		metadata.OriginDestination = destination
	}
	e.logger.InfoContext(ctx, "inbound connection from ", source)
	e.logger.InfoContext(ctx, "inbound connection to ", metadata.Destination)
	e.router.RouteConnectionEx(ctx, conn, metadata, onClose)
}

func (e *Endpoint) NewPacketConnectionEx(_ context.Context, conn N.PacketConn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	ctx := log.ContextWithNewID(e.ctx)
	if e.isDNSForwarder(destination.AddrPort()) {
		e.logger.InfoContext(ctx, "inbound DNS packet connection from ", source)
		err := N.ReportPacketConnHandshakeSuccess(conn, nil)
		if err == nil {
			e.client.ServeDNSPacket(conn)
		} else {
			conn.Close()
		}
		if onClose != nil {
			onClose(err)
		}
		return
	}
	metadata := e.inboundMetadata(source, destination)
	metadata.Destination.Addr = e.client.InboundDestination(destination.Addr)
	if metadata.Destination != destination {
		metadata.OriginDestination = destination
		conn = bufio.NewNATPacketConn(bufio.NewNetPacketConn(conn), destination, metadata.Destination)
	}
	e.logger.InfoContext(ctx, "inbound packet connection from ", source)
	e.logger.InfoContext(ctx, "inbound packet connection to ", metadata.Destination)
	e.router.RoutePacketConnectionEx(ctx, conn, metadata, onClose)
}

func (e *Endpoint) inboundMetadata(source M.Socksaddr, destination M.Socksaddr) adapter.InboundContext {
	var metadata adapter.InboundContext
	metadata.Inbound = e.Tag()
	metadata.InboundType = e.Type()
	metadata.Source = source
	metadata.Destination = destination
	return metadata
}
