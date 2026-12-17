package sstp

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/tls"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing-sstp"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	mDNS "github.com/miekg/dns"
	"go4.org/netipx"
)

var (
	_ adapter.OutboundWithPreferredRoutes = (*ClientEndpoint)(nil)
	_ adapter.FlowOutbound                = (*ClientEndpoint)(nil)
	_ adapter.InterfaceUpdateListener     = (*ClientEndpoint)(nil)
	_ adapter.OnDemandEndpoint            = (*ClientEndpoint)(nil)
	_ dialer.PacketDialerWithDestination  = (*ClientEndpoint)(nil)
)

type ClientEndpoint struct {
	*endpointBase
	client        *sstp.Client
	server        string
	onDemand      bool
	deviceStarted bool
	configuration common.TypedValue[tunnelConfiguration]
}

type tunnelConfiguration struct {
	ipv4Pending    bool
	ipv6Pending    bool
	dnsPending     bool
	dns            []netip.Addr
	dnsEnvironment []string
	searchDomains  []string
	routes         netipx.IPSet
}

func NewClientEndpoint(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.SSTPClientEndpointOptions) (adapter.Endpoint, error) {
	if options.TLS == nil || !options.TLS.Enabled {
		return nil, C.ErrTLSRequired
	}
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
	tlsOptions := *options.TLS
	if len(tlsOptions.ALPN) == 0 {
		tlsOptions.ALPN = []string{"http/1.1"}
	}
	tlsConfig, err := tls.NewClientWithOptions(tls.ClientOptions{
		Context:        ctx,
		Logger:         logger,
		ServerAddress:  options.Server,
		Options:        tlsOptions,
		DomainResolver: options.DomainResolver,
	})
	if err != nil {
		return nil, err
	}
	eapTLS, err := clientEAPTLS(ctx, logger, tlsConfig.ServerName(), tlsOptions, options.EAPTLS)
	if err != nil {
		return nil, E.Cause(err, "eap_tls")
	}
	identity := endpoint.NewAdapterWithDialerOptions(C.TypeSSTPClient, tag, []string{N.NetworkTCP, N.NetworkUDP, N.NetworkICMP}, options.DialerOptions)
	c := &ClientEndpoint{
		server:   options.Server,
		onDemand: options.OnDemand,
	}
	c.endpointBase = newEndpointBase(ctx, router, logger, identity, c, options.SSTPEndpointOptions, time.Duration(options.UDPTimeout))
	clientOptions := sstp.ClientOptions{
		Context:                ctx,
		Logger:                 logger,
		Server:                 options.ServerOptions.Build(),
		Dialer:                 outboundDialer,
		TLS:                    tlsConfig,
		Host:                   options.Host,
		Username:               options.Username,
		Password:               options.Password,
		Identity:               options.Identity,
		AuthMethods:            options.AuthMethods,
		MPPE:                   options.MPPE,
		EAPTLS:                 eapTLS,
		MTU:                    options.MTU,
		IncomingPacketHeadroom: func() int { return c.device.FrontHeadroom() },
		OnTunnelConfiguration:  c.configureTunnel,
		OnTunnelClosed: func() {
			c.configuration.Store(tunnelConfiguration{})
		},
	}
	c.client, err = sstp.NewClient(clientOptions)
	if err != nil {
		return nil, err
	}
	c.deviceOptions.MTU = c.client.MTU()
	return c, nil
}

func (c *ClientEndpoint) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	switch stage {
	case adapter.StartStateInitialize:
		return c.initializeDevice(scope, c.writePacketBuffers)
	case adapter.StartStatePostStart:
		if c.onDemand {
			c.client.Suspend()
		}
		err := c.client.Start()
		if err != nil {
			return err
		}
		c.startReading(scope, c.client)
	}
	return nil
}

func (c *ClientEndpoint) configureTunnel(configuration sstp.TunnelConfiguration) error {
	var routes netipx.IPSetBuilder
	for _, route := range configuration.Routes {
		routes.AddPrefix(route)
	}
	for _, peer := range []netip.Addr{configuration.Peer4, configuration.Peer6} {
		if peer.IsValid() {
			routes.Add(peer)
		}
	}
	for _, resolver := range configuration.DNS {
		routes.Add(resolver)
	}
	if configuration.RemoteAddress.IsValid() {
		routes.Remove(configuration.RemoteAddress)
	}
	routeSet, err := routes.IPSet()
	if err != nil {
		return E.Cause(err, "build route set")
	}
	err = c.device.UpdateConfiguration(device.Configuration{
		MTU:     configuration.MTU,
		Address: configuration.Addresses,
	})
	if err != nil {
		return E.Cause(err, "update device configuration")
	}
	if !c.deviceStarted {
		err = c.device.Start()
		if err != nil {
			return E.Cause(err, "start device")
		}
		c.deviceStarted = true
	}
	searchDomains := common.Map(configuration.SearchDomains, mDNS.CanonicalName)
	c.configuration.Store(tunnelConfiguration{
		ipv4Pending:    configuration.IPv4Pending,
		ipv6Pending:    configuration.IPv6Pending,
		dnsPending:     configuration.DNSPending,
		dns:            configuration.DNS,
		dnsEnvironment: append(common.Map(configuration.DNS, netip.Addr.String), searchDomains...),
		searchDomains:  searchDomains,
		routes:         *routeSet,
	})
	return nil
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

func (c *ClientEndpoint) waitForTunnel(ctx context.Context) error {
	if c.client.Ready() {
		return nil
	}
	if c.onDemand {
		c.client.Resume()
		waitCtx, cancel := context.WithTimeout(ctx, C.TCPTimeout)
		defer cancel()
		return c.client.WaitReady(waitCtx)
	}
	status := c.client.Status()
	if status.TerminalError != nil {
		return status.TerminalError
	}
	if status.LastError != nil {
		return E.Cause(status.LastError, "endpoint is not ready yet")
	}
	return E.New("endpoint is not ready yet")
}

func (c *ClientEndpoint) inboundContext(source netip.Addr) adapter.InboundContext {
	return adapter.InboundContext{Inbound: c.Tag(), InboundType: c.Type()}
}

func (c *ClientEndpoint) outboundDialer(ctx context.Context) (N.Dialer, error) {
	err := c.waitForTunnel(ctx)
	if err != nil {
		return nil, err
	}
	return clientDialer{c}, nil
}

type clientDialer struct {
	endpoint *ClientEndpoint
}

func (d clientDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	err := d.endpoint.client.WaitAddress(ctx, destination.Addr)
	if err != nil {
		return nil, err
	}
	return d.endpoint.device.DialContext(ctx, network, destination)
}

func (d clientDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	if destination.IsIP() {
		err := d.endpoint.client.WaitAddress(ctx, destination.Addr)
		if err != nil {
			return nil, err
		}
	}
	return d.endpoint.device.ListenPacket(ctx, destination)
}

func (c *ClientEndpoint) PreMatchFlow(network string, destination netip.Addr) adapter.PreMatchAction {
	if c.onDemand && !c.client.Ready() {
		c.client.Resume()
		if network != N.NetworkICMP {
			return adapter.PreMatchContinue
		}
	}
	if network != N.NetworkICMP {
		current := c.configuration.Load()
		if destination.Is4() && current.ipv4Pending || destination.Is6() && current.ipv6Pending {
			return adapter.PreMatchContinue
		}
	}
	return adapter.PreMatchFlow
}

func (c *ClientEndpoint) WritePackets(packets [][]byte) error {
	if !c.client.Ready() {
		c.client.Resume()
	}
	rejected, err := c.client.WriteDataPackets(packets)
	c.writeRejectedPackets(rejected)
	return err
}

func (c *ClientEndpoint) writePacketBuffers(buffers []*buf.Buffer) error {
	if c.system && !c.client.Ready() {
		c.client.Resume()
	}
	rejected, err := c.client.WriteDataPacketBuffers(buffers)
	c.writeRejectedPackets(rejected)
	return err
}

func (c *ClientEndpoint) PreferredAddress(metadata *adapter.InboundContext, address netip.Addr) bool {
	current := c.configuration.Load()
	return current.routes.Contains(address)
}

func (c *ClientEndpoint) PreferredDomain(metadata *adapter.InboundContext, domain string) bool {
	return matchesSearchDomain(domain, c.configuration.Load().searchDomains)
}

func matchesSearchDomain(domain string, searchDomains []string) bool {
	canonical := mDNS.CanonicalName(domain)
	return slices.ContainsFunc(searchDomains, func(suffix string) bool {
		return mDNS.IsSubDomain(suffix, canonical)
	})
}
