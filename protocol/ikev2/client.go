package ikev2

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"sync"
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
	"github.com/sagernet/sing-ikev2"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/ntp"
	"github.com/sagernet/sing/service"

	mDNS "github.com/miekg/dns"
	"go4.org/netipx"
)

var (
	_ adapter.OutboundWithPreferredRoutes = (*ClientEndpoint)(nil)
	_ adapter.FlowOutbound                = (*ClientEndpoint)(nil)
	_ adapter.InterfaceUpdateListener     = (*ClientEndpoint)(nil)
	_ adapter.OnDemandEndpoint            = (*ClientEndpoint)(nil)
	_ dialer.PacketDialerWithDestination  = (*ClientEndpoint)(nil)
	_ tun.Port                            = (*ClientEndpoint)(nil)
)

type ClientEndpoint struct {
	endpointBase
	ctx                 context.Context
	loopContext         context.Context
	cancelLoop          context.CancelFunc
	dnsRouter           adapter.DNSRouter
	queryOptions        adapter.DNSQueryOptions
	server              string
	client              *ikev2.Client
	deviceOptions       *device.Options
	device              device.Device
	onDemand            bool
	stateAccess         sync.Mutex
	state               atomic.Pointer[clientState]
	dnsTransport        *DNSTransport
	deviceStarted       bool
	deviceConfiguration device.Configuration
}

type clientState struct {
	started          bool
	tunnelConfigured bool
	routeSet         *netipx.IPSet
	preferredDomains []string
	configuration    ikev2.TunnelConfiguration
}

func NewClientEndpoint(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.IKEv2ClientEndpointOptions) (adapter.Endpoint, error) {
	loopContext, cancelLoop := context.WithCancel(ctx)
	clientEndpoint := &ClientEndpoint{
		endpointBase: endpointBase{
			Adapter: endpoint.NewAdapterWithDialerOptions(C.TypeIKEv2Client, tag, []string{N.NetworkTCP, N.NetworkUDP, N.NetworkICMP}, options.DialerOptions),
			router:  router,
			logger:  logger,
			system:  options.System,
			network: service.FromContext[adapter.NetworkManager](ctx),
		},
		ctx:         ctx,
		loopContext: loopContext,
		cancelLoop:  cancelLoop,
		dnsRouter:   service.FromContext[adapter.DNSRouter](ctx),
		server:      options.Server,
		onDemand:    options.OnDemand,
	}
	clientEndpoint.state.Store(new(clientState))
	success := false
	defer func() {
		if success {
			return
		}
		cancelLoop()
	}()
	outboundDialer, err := dialer.NewWithOptions(dialer.Options{
		Context:          ctx,
		Options:          options.DialerOptions,
		RemoteIsDomain:   options.ServerIsDomain(),
		ResolverOnDetour: true,
		NewDialer:        true,
	})
	if err != nil {
		return nil, err
	}
	resolveDialer, isResolveDialer := outboundDialer.(dialer.ResolveDialer)
	if isResolveDialer {
		clientEndpoint.queryOptions = resolveDialer.QueryOptions()
	}
	clientOptions, err := clientEndpoint.buildClientOptions(options, outboundDialer)
	if err != nil {
		return nil, err
	}
	packetFrontHeadroom, packetRearHeadroom := clientOptions.DataPacketHeadroom()
	clientEndpoint.deviceOptions = newDeviceOptions(ctx, logger, clientEndpoint, options.IKEv2EndpointOptions, time.Duration(options.UDPTimeout), clientOptions.TunnelMTU(), nil)
	clientEndpoint.deviceOptions.PacketFrontHeadroom = packetFrontHeadroom
	clientEndpoint.deviceOptions.PacketRearHeadroom = packetRearHeadroom
	client, err := ikev2.NewClient(clientOptions)
	if err != nil {
		return nil, err
	}
	clientEndpoint.client = client
	success = true
	return clientEndpoint, nil
}

func (c *ClientEndpoint) buildClientOptions(options option.IKEv2ClientEndpointOptions, outboundDialer N.Dialer) (ikev2.ClientOptions, error) {
	certificateAuthority, err := materialSource(c.ctx, "certificate", options.Certificate, options.CertificatePath)
	if err != nil {
		return ikev2.ClientOptions{}, err
	}
	clientCertificate, err := materialSource(c.ctx, "client_certificate", options.ClientCertificate, options.ClientCertificatePath)
	if err != nil {
		return ikev2.ClientOptions{}, err
	}
	clientKey, err := materialSource(c.ctx, "client_key", options.ClientKey, options.ClientKeyPath)
	if err != nil {
		return ikev2.ClientOptions{}, err
	}
	authentication := ikev2.ClientAuthenticationOptions{
		Certificate: clientCertificate,
		Key:         clientKey,
		Username:    options.Username,
		Password:    options.Password,
	}
	if options.PreSharedKey != "" {
		authentication.PresharedKey = []byte(options.PreSharedKey)
	}
	if options.EAPTLS != nil {
		authentication.EAPTLS, err = buildClientEAPTLSOptions(c.ctx, *options.EAPTLS)
		if err != nil {
			return ikev2.ClientOptions{}, err
		}
	}
	return ikev2.ClientOptions{
		Context:          c.loopContext,
		Logger:           c.logger,
		Time:             ntp.TimeFuncFromContext(c.ctx),
		Server:           options.ServerOptions.Build(),
		Transport:        ikev2.Transport(options.Transport),
		NATTraversalPort: options.NATTraversalPort,
		TCPFallback:      options.TCPFallback,
		TCPFallbackPort:  options.TCPFallbackPort,
		Dialer:           outboundDialer,
		LookupAddresses: func(ctx context.Context, domain string) ([]netip.Addr, error) {
			return c.dnsRouter.Lookup(ctx, domain, c.queryOptions)
		},
		LocalID:              options.LocalID,
		RemoteID:             options.RemoteID,
		RootCAs:              adapter.RootPoolFromContext(c.ctx),
		CertificateAuthority: certificateAuthority,
		Authentication:       authentication,
		IKEProposals:         options.IKEProposals,
		ESPProposals:         options.ESPProposals,
		PostQuantum:          ikev2.PostQuantumKeyExchangeMode(options.PostQuantum),
		MTU:                  options.MTU,
		Timing:               buildTimingOptions(options.IKEv2ProtocolOptions),
		IncomingPacketHeadroom: func() int {
			return c.device.FrontHeadroom()
		},
		OnTunnelConfiguration: c.handleTunnelConfiguration,
	}, nil
}

func buildClientEAPTLSOptions(ctx context.Context, options option.IKEv2ClientEAPTLSOptions) (*ikev2.ClientEAPTLSOptions, error) {
	certificateAuthority, err := materialSource(ctx, "eap_tls.certificate", options.Certificate, options.CertificatePath)
	if err != nil {
		return nil, err
	}
	clientCertificate, err := materialSource(ctx, "eap_tls.client_certificate", options.ClientCertificate, options.ClientCertificatePath)
	if err != nil {
		return nil, err
	}
	clientKey, err := materialSource(ctx, "eap_tls.client_key", options.ClientKey, options.ClientKeyPath)
	if err != nil {
		return nil, err
	}
	return &ikev2.ClientEAPTLSOptions{
		Identity:             options.Identity,
		Certificate:          clientCertificate,
		Key:                  clientKey,
		CertificateAuthority: certificateAuthority,
		ServerName:           options.ServerName,
	}, nil
}

func (c *ClientEndpoint) handleTunnelConfiguration(event ikev2.TunnelConfigurationEvent) error {
	configuration := event.Configuration
	routeSet, err := buildRouteSet(configuration)
	if err != nil {
		return E.Cause(err, "build route set")
	}
	deviceConfiguration := device.Configuration{
		MTU:     configuration.MTU,
		Address: configuration.Addresses,
	}
	c.stateAccess.Lock()
	if !c.deviceStarted || deviceConfiguration.MTU != c.deviceConfiguration.MTU || !slices.Equal(deviceConfiguration.Address, c.deviceConfiguration.Address) {
		err = c.device.UpdateConfiguration(deviceConfiguration)
		if err != nil {
			c.deviceConfiguration = device.Configuration{}
			c.stateAccess.Unlock()
			return E.Cause(err, "update device configuration")
		}
		c.deviceConfiguration = deviceConfiguration
	}
	if !c.deviceStarted {
		err = c.device.Start()
		if err != nil {
			c.stateAccess.Unlock()
			return E.Cause(err, "start device")
		}
		c.deviceStarted = true
	}
	previousState := c.state.Load()
	dnsUpdated := !previousState.tunnelConfigured ||
		!slices.Equal(previousState.configuration.DNS, configuration.DNS) ||
		!slices.Equal(previousState.configuration.SplitDNSDomains, configuration.SplitDNSDomains)
	c.updateState(func(state *clientState) {
		state.tunnelConfigured = true
		state.routeSet = routeSet
		state.preferredDomains = canonicalDomains(configuration.SplitDNSDomains)
		state.configuration = configuration
	})
	dnsTransport := c.dnsTransport
	c.stateAccess.Unlock()
	if dnsUpdated && dnsTransport != nil {
		dnsTransport.updateConfiguration(configuration)
	}
	switch event.Reason {
	case ikev2.TunnelConfigurationEventMobility:
		if configuration.RemoteAddress.IsValid() {
			c.logger.Info("tunnel path changed to ", configuration.RemoteAddress, ", MTU ", configuration.MTU)
		} else {
			c.logger.Info("tunnel path changed, MTU ", configuration.MTU)
		}
	case ikev2.TunnelConfigurationEventPathMTU:
		c.logger.Info("tunnel MTU updated to ", configuration.MTU)
	}
	return nil
}

func buildRouteSet(configuration ikev2.TunnelConfiguration) (*netipx.IPSet, error) {
	var builder netipx.IPSetBuilder
	for _, route := range configuration.Routes {
		builder.AddPrefix(route)
	}
	if configuration.RemoteAddress.IsValid() {
		remoteAddress := configuration.RemoteAddress.Unmap().WithZone("")
		builder.Remove(remoteAddress)
	}
	return builder.IPSet()
}

func canonicalDomains(domains []string) []string {
	var canonical []string
	for _, domain := range domains {
		if domain == "" {
			continue
		}
		fqdn := mDNS.CanonicalName(domain)
		if !slices.Contains(canonical, fqdn) {
			canonical = append(canonical, fqdn)
		}
	}
	return canonical
}

func (c *ClientEndpoint) updateState(update func(state *clientState)) {
	newState := *c.state.Load()
	update(&newState)
	c.state.Store(&newState)
}

func (c *ClientEndpoint) installDNSTransport(dnsTransport *DNSTransport) error {
	c.stateAccess.Lock()
	if c.dnsTransport != nil && c.dnsTransport != dnsTransport && c.dnsTransport.Tag() != dnsTransport.Tag() {
		c.stateAccess.Unlock()
		return E.New("only one DNS server is allowed for an endpoint")
	}
	c.dnsTransport = dnsTransport
	state := *c.state.Load()
	c.stateAccess.Unlock()
	if state.tunnelConfigured {
		dnsTransport.updateConfiguration(state.configuration)
	}
	return nil
}

func (c *ClientEndpoint) uninstallDNSTransport(dnsTransport *DNSTransport) {
	c.stateAccess.Lock()
	if c.dnsTransport == dnsTransport {
		c.dnsTransport = nil
	}
	c.stateAccess.Unlock()
}

func (c *ClientEndpoint) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	switch stage {
	case adapter.StartStateInitialize:
		scope.Add(func() error {
			c.cancelLoop()
			return nil
		})
		c.deviceOptions.MemoryPressure = oomkiller.MemoryPressure(c.ctx)
		tunnelDevice, err := device.New(*c.deviceOptions)
		if err != nil {
			return err
		}
		scope.Add(tunnelDevice.Close)
		tunnelDevice.SetPacketWriter(c.writePacketBuffers)
		c.device = tunnelDevice
		c.deviceOptions = nil
	case adapter.StartStatePostStart:
		var loopGroup sync.WaitGroup
		scope.Add(func() error {
			loopGroup.Wait()
			return nil
		})
		err := c.client.Start()
		if err != nil {
			return err
		}
		scope.Add(c.client.Close)
		c.stateAccess.Lock()
		c.updateState(func(state *clientState) {
			state.started = true
		})
		c.stateAccess.Unlock()
		scope.Add(func() error {
			c.stateAccess.Lock()
			c.updateState(func(state *clientState) {
				state.started = false
			})
			c.stateAccess.Unlock()
			return nil
		})
		loopGroup.Go(func() {
			c.readLoop(scope.Context())
		})
	}
	return nil
}

func (c *ClientEndpoint) readLoop(ctx context.Context) {
	for {
		packetBuffers, err := c.client.ReadDataPackets(ctx)
		if err != nil {
			return
		}
		err = c.device.WriteInboundBuffers(packetBuffers)
		buf.ReleaseMulti(packetBuffers)
		if err != nil {
			if E.IsCanceled(err) || ctx.Err() != nil {
				return
			}
			c.logger.Debug(E.Cause(err, "write packet to device"))
		}
	}
}

func (c *ClientEndpoint) InterfaceUpdated(ctx context.Context) {
	c.client.UpdateNetwork()
}

func (c *ClientEndpoint) OnDemand() bool {
	return c.onDemand
}

func (c *ClientEndpoint) SetKeepIdleConnections(keep bool) {
	if keep {
		c.client.Resume()
	} else {
		c.client.Suspend()
	}
}

func (c *ClientEndpoint) waitReady(ctx context.Context) error {
	if c.onDemand {
		c.client.Resume()
		waitCtx, cancel := context.WithTimeout(ctx, C.TCPTimeout)
		defer cancel()
		err := c.client.WaitReady(waitCtx)
		if err != nil {
			return err
		}
	}
	if c.ready() && c.client.Ready() {
		return nil
	}
	clientStatus := c.client.Status()
	if clientStatus.TerminalError != nil {
		return clientStatus.TerminalError
	}
	if clientStatus.LastError != nil {
		return E.Cause(clientStatus.LastError, "endpoint is not ready yet")
	}
	return E.New("endpoint is not ready yet")
}

func (c *ClientEndpoint) ready() bool {
	state := c.state.Load()
	return state.started && state.tunnelConfigured
}

func (c *ClientEndpoint) PreMatchFlow(network string, destination netip.Addr) adapter.PreMatchAction {
	return adapter.PreMatchFlow
}

func (c *ClientEndpoint) PortAddresses() (netip.Addr, netip.Addr) {
	return c.device.PortAddresses()
}

func (c *ClientEndpoint) PortMTU() uint32 {
	return c.device.PortMTU()
}

func (c *ClientEndpoint) UpstreamPort() any {
	return c.device
}

func (c *ClientEndpoint) AttachReturn(returnPath tun.Return) error {
	return c.device.AttachReturn(returnPath)
}

func (c *ClientEndpoint) DetachReturn(returnPath tun.Return) error {
	return c.device.DetachReturn(returnPath)
}

func (c *ClientEndpoint) JudgeFlow(network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	return c.judgeFlow(c.ctx, "", c.state.Load().configuration.Addresses, network, source, destination, firstPacket)
}

func (c *ClientEndpoint) NewDNSPacket(payload []byte, source M.Socksaddr, destination M.Socksaddr, writer N.PacketWriter) {
	c.newDNSPacket(log.ContextWithNewID(c.ctx), "", payload, source, destination, writer)
}

func (c *ClientEndpoint) WritePackets(packets [][]byte) error {
	if c.onDemand {
		c.client.Resume()
	}
	if !c.ready() {
		return E.New("endpoint is not ready yet")
	}
	rejectedPackets, err := c.client.WriteDataPackets(packets)
	if len(rejectedPackets) > 0 {
		writeRejectedPackets(c.device, c.logger, rejectedPackets)
	}
	if E.IsMulti(err, ikev2.ErrClientNotReady) {
		return E.New("endpoint is not ready yet")
	}
	return err
}

func (c *ClientEndpoint) writePacketBuffers(packetBuffers []*buf.Buffer) error {
	if c.onDemand {
		c.client.Resume()
	}
	if !c.ready() {
		buf.ReleaseMulti(packetBuffers)
		return nil
	}
	rejectedPackets, err := c.client.WriteDataPacketBuffers(packetBuffers)
	if len(rejectedPackets) > 0 {
		writeRejectedPackets(c.device, c.logger, rejectedPackets)
	}
	if E.IsMulti(err, ikev2.ErrClientNotReady) {
		return nil
	}
	return err
}

func (c *ClientEndpoint) NewConnectionEx(ctx context.Context, conn net.Conn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	c.newConnection(ctx, "", c.state.Load().configuration.Addresses, conn, source, destination, onClose)
}

func (c *ClientEndpoint) NewPacketConnectionEx(ctx context.Context, conn N.PacketConn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	c.newPacketConnection(ctx, "", c.state.Load().configuration.Addresses, conn, source, destination, onClose)
}

func (c *ClientEndpoint) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	switch network {
	case N.NetworkTCP:
		c.logger.InfoContext(ctx, "outbound connection to ", destination)
	case N.NetworkUDP:
		c.logger.InfoContext(ctx, "outbound packet connection to ", destination)
	}
	readyErr := c.waitReady(ctx)
	if readyErr != nil {
		return nil, readyErr
	}
	if destination.IsDomain() {
		destinationAddresses, err := c.dnsRouter.Lookup(ctx, destination.Fqdn, adapter.DNSQueryOptions{})
		if err != nil {
			return nil, err
		}
		return N.DialSerial(ctx, c.device, network, destination, destinationAddresses)
	}
	if !destination.Addr.IsValid() {
		return nil, E.New("invalid destination: ", destination)
	}
	return c.device.DialContext(ctx, network, destination)
}

func (c *ClientEndpoint) ListenPacketWithDestination(ctx context.Context, destination M.Socksaddr) (net.PacketConn, netip.Addr, error) {
	c.logger.InfoContext(ctx, "outbound packet connection to ", destination)
	readyErr := c.waitReady(ctx)
	if readyErr != nil {
		return nil, netip.Addr{}, readyErr
	}
	if destination.IsDomain() {
		destinationAddresses, err := c.dnsRouter.Lookup(ctx, destination.Fqdn, adapter.DNSQueryOptions{})
		if err != nil {
			return nil, netip.Addr{}, err
		}
		packetConn, destinationAddress, err := N.ListenSerial(ctx, c.device, destination, destinationAddresses)
		if err != nil {
			return nil, netip.Addr{}, err
		}
		return iponly.NewPacketConn(c.logger, packetConn), destinationAddress, nil
	}
	packetConn, err := c.device.ListenPacket(ctx, destination)
	if err != nil {
		return nil, netip.Addr{}, err
	}
	if destination.IsIP() {
		return iponly.NewPacketConn(c.logger, packetConn), destination.Addr, nil
	}
	return iponly.NewPacketConn(c.logger, packetConn), netip.Addr{}, nil
}

func (c *ClientEndpoint) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	packetConn, destinationAddress, err := c.ListenPacketWithDestination(ctx, destination)
	if err != nil {
		return nil, err
	}
	if destinationAddress.IsValid() && destination != M.SocksaddrFrom(destinationAddress, destination.Port) {
		return bufio.NewNATPacketConn(bufio.NewPacketConn(packetConn), M.SocksaddrFrom(destinationAddress, destination.Port), destination), nil
	}
	return packetConn, nil
}

func (c *ClientEndpoint) PreferredDomain(metadata *adapter.InboundContext, domain string) bool {
	state := c.state.Load()
	if !state.started || !state.tunnelConfigured || !c.client.Ready() {
		return false
	}
	canonicalDomain := mDNS.CanonicalName(domain)
	return slices.ContainsFunc(state.preferredDomains, func(preferredDomain string) bool {
		return mDNS.IsSubDomain(preferredDomain, canonicalDomain)
	})
}

func (c *ClientEndpoint) PreferredAddress(metadata *adapter.InboundContext, address netip.Addr) bool {
	state := c.state.Load()
	if !state.started || !state.tunnelConfigured || !c.client.Ready() {
		return false
	}
	return state.routeSet.Contains(address)
}
