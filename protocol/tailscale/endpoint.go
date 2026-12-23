//go:build with_tailscale

package tailscale

import (
	"cmp"
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/filelock"
	"github.com/sagernet/sing-box/common/iponly"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/tailscale/tailssh"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing-tailscale"
	"github.com/sagernet/sing-tailscale/certificate"
	"github.com/sagernet/sing-tailscale/derp"
	"github.com/sagernet/sing-tailscale/key"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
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
	endpoint.Register[option.TailscaleEndpointOptions](registry, C.TypeTailscale, NewEndpoint)
}

type Endpoint struct {
	endpoint.Adapter
	ctx               context.Context
	router            adapter.Router
	logger            logger.ContextLogger
	dnsRouter         adapter.DNSRouter
	network           adapter.NetworkManager
	platformInterface adapter.PlatformInterface
	controlDetour     string
	controlDialer     N.Dialer
	derpDialer        *option.DialerOptions
	wireGuardDialer   *option.DialerOptions
	stateDirectory    string
	systemInterface   bool
	onDemand          bool
	suspended         atomic.Bool
	keyAuth           bool
	sshOptions        *option.TailscaleSSHServerOptions
	client            *tailscale.Client
	deviceOptions     device.Options
	device            device.Device
	sshServer         *tailssh.Server
	taildrop          *taildropManager
	certificates      *certificate.Manager
	magicDNS          *DNSTransport
	resolverAccess    sync.Mutex
	resolverDNS       *tailscale.DNS
	resolvers         map[*tailscale.Resolver]*resolverTransport
	viaPingAccess     sync.Mutex
	viaPingPorts      map[tun.Port]*tailscale.ViaPingPort
	started           atomic.Bool
}

func NewEndpoint(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.TailscaleEndpointOptions) (adapter.Endpoint, error) {
	stateDirectory := filemanager.BasePath(ctx, os.ExpandEnv(cmp.Or(options.StateDirectory, "tailscale")))
	stateDirectory, _ = filepath.Abs(stateDirectory)
	for _, it := range service.FromContext[adapter.EndpointManager](ctx).Endpoints() {
		if other, isTailscale := it.(*Endpoint); isTailscale && sameStateDirectory(ctx, stateDirectory, other.stateDirectory) {
			return nil, E.New("Tailscale `state_directory` is already used by endpoint[", other.Tag(), "]: ", stateDirectory)
		}
	}
	platformInterface := service.FromContext[adapter.PlatformInterface](ctx)
	hostname := options.Hostname
	if hostname == "" && platformInterface != nil {
		hostname = platformInterface.TailscaleHostname()
	}
	if options.SSHServer != nil && options.SSHServer.Enabled {
		err := adapter.CheckSecurityFeature(ctx, "Tailscale `ssh_server`")
		if err != nil {
			return nil, err
		}
	}
	for _, advertiseRoute := range options.AdvertiseRoutes {
		if advertiseRoute.Addr().IsUnspecified() && advertiseRoute.Bits() == 0 {
			return nil, E.New("`advertise_routes` cannot be default, use `advertise_exit_node` instead.")
		}
	}
	if options.AdvertiseExitNode && options.ExitNode != "" {
		return nil, E.New("cannot advertise an exit node and use an exit node at the same time.")
	}
	if options.DERPRegion != 0 {
		if len(options.DERPServers) > 0 {
			return nil, E.New("`derp_region` conflicts with `derp_servers`")
		}
		if options.DisableControlDERPServers {
			return nil, E.New("`derp_region` conflicts with `disable_control_derp_servers`")
		}
	}
	if options.DERPDialer != nil && len(options.DERPServers) == 0 {
		if options.DisableControlDERPServers {
			return nil, E.New("`derp_dialer` requires `derp_servers` when `disable_control_derp_servers` is enabled")
		}
		if options.DERPDialer.Detour.Tag != "" && options.DERPRegion == 0 {
			return nil, E.New("`derp_dialer.detour` requires `derp_region` or `derp_servers`")
		}
	}
	if options.WireGuardDialer != nil && options.WireGuardDialer.Detour.Tag != "" {
		if options.ListenPort != 0 {
			return nil, E.New("`wireguard_dialer.detour` conflicts with `listen_port`")
		}
		if options.RelayServerPort != nil {
			return nil, E.New("`wireguard_dialer.detour` conflicts with `relay_server_port`")
		}
	}
	for _, dialOptions := range []*option.DialerOptions{options.DERPDialer, options.WireGuardDialer} {
		if dialOptions != nil {
			err := adapter.BindOutboundReference(ctx, dialOptions.Detour, nil)
			if err != nil {
				return nil, err
			}
		}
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
	homeDERP := options.DERPRegion
	var customDERP *derp.Region
	if len(options.DERPServers) > 0 {
		homeDERP = 900
		domainResolver := options.DomainResolver
		if options.DERPDialer != nil && options.DERPDialer.DomainResolver != nil && options.DERPDialer.DomainResolver.Server != "" {
			domainResolver = options.DERPDialer.DomainResolver
		}
		customDERP, err = newDERPRegion(ctx, logger, homeDERP, options.DERPServers, domainResolver)
		if err != nil {
			return nil, err
		}
	}
	taildropDirectory := filemanager.BasePath(ctx, os.ExpandEnv(cmp.Or(options.TaildropDirectory, "Taildrop")))
	taildropDirectory, _ = filepath.Abs(taildropDirectory)
	mtu := uint32(tailscale.DefaultMTU)
	if options.SystemInterface && options.SystemInterfaceMTU != 0 {
		mtu = options.SystemInterfaceMTU
	}
	client := tailscale.NewClient(tailscale.Options{
		Hostname:                   hostname,
		AppName:                    "sing-box",
		Version:                    C.Version,
		SystemInterface:            options.SystemInterface,
		AdvertiseRoutes:            options.AdvertiseRoutes,
		AdvertiseExitNode:          options.AdvertiseExitNode,
		AdvertiseTags:              options.AdvertiseTags,
		StateDirectory:             stateDirectory,
		ControlURL:                 options.ControlURL,
		AuthKey:                    options.AuthKey,
		Ephemeral:                  options.Ephemeral,
		AcceptRoutes:               options.AcceptRoutes,
		ExitNode:                   options.ExitNode,
		ExitNodeAllowLANAccess:     options.ExitNodeAllowLANAccess,
		ListenPort:                 options.ListenPort,
		HomeDERP:                   homeDERP,
		CustomDERP:                 customDERP,
		DisableControlDERP:         options.DisableControlDERPServers,
		RelayServerPort:            options.RelayServerPort,
		RelayServerStaticEndpoints: options.RelayServerStaticEndpoints,
		MTU:                        mtu,
	})
	networkManager := service.FromContext[adapter.NetworkManager](ctx)
	tailscaleEndpoint := &Endpoint{
		Adapter:           endpoint.NewAdapterWithDialerOptions(C.TypeTailscale, tag, []string{N.NetworkTCP, N.NetworkUDP, N.NetworkICMP}, options.DialerOptions),
		ctx:               ctx,
		router:            router,
		logger:            logger,
		dnsRouter:         service.FromContext[adapter.DNSRouter](ctx),
		network:           networkManager,
		platformInterface: platformInterface,
		controlDetour:     options.Detour.Tag,
		controlDialer:     controlDialer,
		derpDialer:        options.DERPDialer,
		wireGuardDialer:   options.WireGuardDialer,
		stateDirectory:    stateDirectory,
		systemInterface:   options.SystemInterface,
		onDemand:          options.OnDemand,
		keyAuth:           options.AuthKey != "",
		sshOptions:        options.SSHServer,
		client:            client,
		taildrop:          newTaildropManager(ctx, logger, tag, taildropDirectory, platformInterface),
		resolvers:         make(map[*tailscale.Resolver]*resolverTransport),
		viaPingPorts:      make(map[tun.Port]*tailscale.ViaPingPort),
	}
	tailscaleEndpoint.magicDNS = &DNSTransport{
		TransportAdapter:       dns.NewTransportAdapter(C.DNSTypeTailscale, tag, nil),
		logger:                 logger,
		acceptDefaultResolvers: true,
		endpoint:               tailscaleEndpoint,
	}
	tailscaleEndpoint.deviceOptions = device.Options{
		Context:             ctx,
		Logger:              logger,
		System:              options.SystemInterface,
		Handler:             tailscaleEndpoint,
		UDPTimeout:          cmp.Or(time.Duration(options.UDPTimeout), C.UDPTimeout),
		ICMPTimeout:         C.ICMPTimeout,
		InterfaceFinder:     networkManager.InterfaceFinder(),
		Name:                options.SystemInterfaceName,
		NamePrefix:          "tailscale",
		MTU:                 mtu,
		PacketFrontHeadroom: tailscale.PacketFrontHeadroom,
		PacketRearHeadroom:  tailscale.PacketRearHeadroom,
		RouteByDestination:  client.OutboundQueue,
		StackFlow:           tailscaleEndpoint.isStackFlow,
		InterfaceRoute:      true,
		Configuration:       device.Configuration{MTU: mtu},
	}
	return tailscaleEndpoint, nil
}

func sameStateDirectory(ctx context.Context, first, second string) bool {
	if first == second {
		return true
	}
	firstInfo, err := filemanager.Stat(ctx, first)
	if err != nil {
		return false
	}
	secondInfo, err := filemanager.Stat(ctx, second)
	return err == nil && os.SameFile(firstInfo, secondInfo)
}

func (t *Endpoint) References() ([]string, []string) {
	var references []string
	if t.controlDetour != "" {
		references = append(references, t.controlDetour)
	}
	for _, options := range []*option.DialerOptions{t.derpDialer, t.wireGuardDialer} {
		if options != nil && options.Detour.Tag != "" {
			references = append(references, options.Detour.Tag)
		}
	}
	if t.derpDialer != nil && t.derpDialer.DomainResolver != nil && t.derpDialer.DomainResolver.Server != "" {
		return references, []string{t.derpDialer.DomainResolver.Server}
	}
	return references, nil
}

func (t *Endpoint) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	switch stage {
	case adapter.StartStateInitialize:
		err := filemanager.MkdirAll(t.ctx, t.stateDirectory, 0o700)
		if err != nil {
			return E.Cause(err, "create state directory")
		}
		if !C.IsTvOS {
			err = filemanager.MkdirAll(t.ctx, t.taildrop.directory, 0o700)
			if err != nil {
				return E.Cause(err, "create taildrop directory")
			}
		}
		deviceOptions := t.deviceOptions
		deviceOptions.MemoryPressure = oomkiller.MemoryPressure(t.ctx)
		tunnelDevice, err := device.New(deviceOptions)
		if err != nil {
			return E.Cause(err, "create tunnel device")
		}
		scope.Add(tunnelDevice.Close)
		tunnelDevice.SetPacketWriter(func(packetBuffers []*buf.Buffer) error {
			if t.suspended.Load() {
				buf.ReleaseMulti(packetBuffers)
				return nil
			}
			t.client.WriteBuffers(packetBuffers)
			return nil
		})
		t.device = tunnelDevice
	case adapter.StartStateStart:
		return t.device.Start()
	case adapter.StartStatePostStart:
		return t.start(scope)
	}
	return nil
}

func (t *Endpoint) start(scope *adapter.Scope) error {
	lockFile, err := filemanager.OpenFile(t.ctx, filepath.Join(t.stateDirectory, "tailscaled.state.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return E.Cause(err, "open Tailscale state directory lock")
	}
	err = filelock.TryLock(lockFile)
	if err != nil {
		lockFile.Close()
		if errors.Is(err, filelock.ErrLocked) {
			return E.New("Tailscale state directory is already in use: ", t.stateDirectory)
		}
		return E.Cause(err, "lock Tailscale state directory ", t.stateDirectory)
	}
	scope.Add(func() error {
		return E.Errors(filelock.Unlock(lockFile), lockFile.Close())
	})
	var derpDialer N.Dialer
	queryOptions := t.controlDialer.(dialer.ResolveDialer).QueryOptions()
	if t.derpDialer != nil {
		derpDialer, err = dialer.NewWithOptions(dialer.Options{
			Context: t.ctx,
			Options: *t.derpDialer,
		})
		if err != nil {
			return E.Cause(err, "create DERP dialer")
		}
		if resolver := t.derpDialer.DomainResolver; resolver != nil && resolver.Server != "" {
			queryOptions, err = dialer.NewDNSQueryOptions(t.ctx, resolver, true)
			if err != nil {
				return E.Cause(err, "create DERP domain resolver")
			}
		}
	}
	environment, err := newEnvironment(t.ctx, t.logger, derpDialer, queryOptions, t.wireGuardDialer)
	if err != nil {
		return err
	}
	scope.Add(t.closeResolvers)
	scope.Add(t.closeViaPingPorts)
	t.certificates = certificate.New(certificate.Options{
		Context:   scope.Context(),
		Logger:    t.logger,
		Client:    t.client,
		Directory: filepath.Join(t.stateDirectory, "certs"),
		HTTPClient: &http.Client{
			Transport: &http.Transport{
				ForceAttemptHTTP2: true,
				DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
					return t.controlDialer.DialContext(ctx, network, M.ParseSocksaddr(address))
				},
				TLSClientConfig: environment.TLSConfig.Clone(),
			},
		},
	})
	scope.Add(t.certificates.Close)
	var sshHostKeys []string
	if t.sshOptions != nil && t.sshOptions.Enabled {
		degraded, fatal := tailssh.CheckServerSupport(t.platformInterface)
		if fatal != nil {
			t.logger.Warn(E.Cause(fatal, "SSH server unavailable"))
		} else {
			if degraded != "" {
				t.logger.Warn("SSH server degraded: ", degraded)
			}
			sshServer, err := tailssh.New(t.ctx, t.client, t.platformInterface, t.stateDirectory, t.sshOptions, t.logger)
			if err != nil {
				return E.Cause(err, "create SSH server")
			}
			scope.Add(sshServer.Close)
			t.sshServer = sshServer
			sshHostKeys = sshServer.HostKeys()
		}
	}
	if t.onDemand {
		t.SetKeepIdleConnections(false)
	}
	err = t.client.Start(t.ctx, tailscale.StartOptions{
		Environment:      environment,
		ControlDialer:    &loggingDialer{Dialer: t.controlDialer, logger: t.logger},
		PeerDialer:       t.device,
		InboundHeadroom:  tun.MaxReturnHeadroom,
		SSHHostKeys:      sshHostKeys,
		ExchangePeerDNS:  t.exchangePeerDNS,
		ExchangeMagicDNS: t.magicDNS.Exchange,
		OnBrowseURL:      t.notifyAuthentication,
		Configure:        t.configure,
		WriteInbound:     t.device.WriteInboundBuffers,
		NewOutboundQueue: t.device.NewOutboundQueue,
		NewExitNodeStack: t.newExitNodeStack,
	})
	if err != nil {
		return err
	}
	scope.Add(t.client.Close)
	t.taildrop.start(t.client)
	scope.Add(t.taildrop.close)
	t.started.Store(true)
	scope.Add(func() error {
		t.started.Store(false)
		return nil
	})
	return nil
}

func (t *Endpoint) configure(config tailscale.InterfaceConfig) error {
	return t.device.UpdateConfiguration(device.Configuration{
		MTU:     t.deviceOptions.MTU,
		Address: config.Addresses,
		Routes:  config.Routes,
	})
}

const authenticationNotificationTypeID = 10

func (t *Endpoint) notifyAuthentication(url string) {
	if t.suspended.Load() || t.platformInterface == nil || !t.platformInterface.UsePlatformNotification() {
		return
	}
	err := t.platformInterface.SendNotification(&adapter.Notification{
		Identifier: "tailscale-authentication/" + t.Tag(),
		TypeName:   "Tailscale Authentication Notifications",
		TypeID:     authenticationNotificationTypeID,
		Title:      "Tailscale Authentication",
		Body:       F.ToString("Tailscale outbound[", t.Tag(), "] is waiting for authentication."),
		OpenURL:    url,
	})
	if err != nil {
		t.logger.Error("send authentication notification: ", err)
	}
}

func (t *Endpoint) exchangePeerDNS(ctx context.Context, source netip.AddrPort, query *mDNS.Msg) (*mDNS.Msg, error) {
	var metadata adapter.InboundContext
	metadata.Inbound = t.Tag()
	metadata.InboundType = t.Type()
	metadata.Source = M.SocksaddrFromNetIP(source)
	return t.dnsRouter.Exchange(adapter.WithContext(ctx, &metadata), query, adapter.DNSQueryOptions{})
}

func (t *Endpoint) SetTailscaleExitNode(ctx context.Context, stableID string) error {
	return t.client.SetExitNode(ctx, stableID)
}

func (t *Endpoint) Logout(ctx context.Context) error {
	err := t.client.Logout(ctx)
	if err != nil {
		return E.Cause(err, "tailscale logout")
	}
	return nil
}

func (t *Endpoint) Reauthenticate(ctx context.Context) error {
	err := t.client.Reauthenticate(ctx)
	if err != nil {
		return E.Cause(err, "start interactive login")
	}
	return nil
}

func (t *Endpoint) HasNodeKey(publicKey key.NodePublic) bool {
	return t.client.HasNodeKey(publicKey)
}

func (t *Endpoint) MultiplexEnabled() bool {
	return true
}

func (t *Endpoint) InterfaceUpdated(ctx context.Context) {
	if !t.started.Load() {
		return
	}
	t.client.Rebind()
}

func (t *Endpoint) OnDemand() bool {
	return t.onDemand
}

func (t *Endpoint) SetKeepIdleConnections(keep bool) {
	if t.suspended.Swap(!keep) == !keep {
		return
	}
	t.client.SetSuspended(!keep)
	if keep || !t.started.Load() {
		return
	}
	t.resetResolvers()
	if t.platformInterface != nil && t.platformInterface.UsePlatformNotification() {
		if err := t.platformInterface.CancelNotification("tailscale-authentication/"+t.Tag(), authenticationNotificationTypeID); err != nil {
			t.logger.Error("cancel authentication notification: ", err)
		}
	}
}

func (t *Endpoint) prepareDial(ctx context.Context) error {
	if !t.started.Load() {
		return tailscale.ErrNotReady
	}
	if t.suspended.Load() {
		return endpoint.ErrSuspended
	}
	if !t.onDemand || t.client.Snapshot().Online {
		return nil
	}
	waitCtx, cancel := context.WithTimeout(ctx, C.TCPTimeout)
	defer cancel()
	return t.client.WaitReady(waitCtx)
}

func (t *Endpoint) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	switch network {
	case N.NetworkTCP:
		t.logger.InfoContext(ctx, "outbound connection to ", destination)
	case N.NetworkUDP:
		t.logger.InfoContext(ctx, "outbound packet connection to ", destination)
	}
	err := t.prepareDial(ctx)
	if err != nil {
		return nil, err
	}
	if destination.IsDomain() {
		destinationAddresses, err := t.dnsRouter.Lookup(ctx, destination.Fqdn, adapter.DNSQueryOptions{})
		if err != nil {
			return nil, err
		}
		return N.DialSerial(ctx, t.client.PeerDialer(), network, destination, destinationAddresses)
	}
	if tailscale.IsMagicDNS(destination.AddrPort()) {
		return t.client.DialMagicDNS(network)
	}
	return t.client.PeerDialer().DialContext(ctx, network, destination)
}

func (t *Endpoint) ListenPacketWithDestination(ctx context.Context, destination M.Socksaddr) (net.PacketConn, netip.Addr, error) {
	t.logger.InfoContext(ctx, "outbound packet connection to ", destination)
	err := t.prepareDial(ctx)
	if err != nil {
		return nil, netip.Addr{}, err
	}
	if destination.IsDomain() {
		destinationAddresses, err := t.dnsRouter.Lookup(ctx, destination.Fqdn, adapter.DNSQueryOptions{})
		if err != nil {
			return nil, netip.Addr{}, err
		}
		packetConn, destinationAddress, err := N.ListenSerial(ctx, t.client.PeerDialer(), destination, destinationAddresses)
		if err != nil {
			return nil, netip.Addr{}, err
		}
		return iponly.NewPacketConn(t.logger, packetConn), destinationAddress, nil
	}
	if tailscale.IsMagicDNS(destination.AddrPort()) {
		conn, err := t.client.DialMagicDNS(N.NetworkUDP)
		if err != nil {
			return nil, netip.Addr{}, err
		}
		return bufio.NewUnbindPacketConnWithAddr(conn, destination), destination.Addr, nil
	}
	packetConn, err := t.client.PeerDialer().ListenPacket(ctx, destination)
	if err != nil {
		return nil, netip.Addr{}, err
	}
	if destination.IsIP() {
		return iponly.NewPacketConn(t.logger, packetConn), destination.Addr, nil
	}
	return iponly.NewPacketConn(t.logger, packetConn), netip.Addr{}, nil
}

func (t *Endpoint) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	packetConn, destinationAddress, err := t.ListenPacketWithDestination(ctx, destination)
	if err != nil {
		return nil, err
	}
	if destinationAddress.IsValid() && destination != M.SocksaddrFrom(destinationAddress, destination.Port) {
		return bufio.NewNATPacketConn(bufio.NewPacketConn(packetConn), M.SocksaddrFrom(destinationAddress, destination.Port), destination), nil
	}
	return packetConn, nil
}

func (t *Endpoint) PreferredDomain(metadata *adapter.InboundContext, domain string) bool {
	return t.client.Snapshot().DNS.Preferred(domain, !strings.Contains(domain, "."))
}

func (t *Endpoint) PreferredAddress(metadata *adapter.InboundContext, address netip.Addr) bool {
	snapshot := t.client.Snapshot()
	peer, prefix := snapshot.Route(address)
	return peer != nil && peer != snapshot.Network.Self && prefix.Bits() > 0
}
