package ikev2

import (
	"context"
	"net/netip"
	"slices"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/dns/transport"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-ikev2"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"

	mDNS "github.com/miekg/dns"
)

var (
	_ adapter.DNSTransportWithPreferredDomain = (*DNSTransport)(nil)
	_ adapter.DNSTransportWithConfiguration   = (*DNSTransport)(nil)
	_ adapter.DNSTransportWithEnvironment     = (*DNSTransport)(nil)
)

func RegisterDNSTransport(registry *dns.TransportRegistry) {
	dns.RegisterTransport[option.IKEv2DNSServerOptions](registry, C.DNSTypeIKEv2, NewDNSTransport)
}

type DNSTransport struct {
	dns.TransportAdapter
	ctx                    context.Context
	logger                 logger.ContextLogger
	endpointTag            string
	acceptDefaultResolvers bool
	acceptSearchDomain     bool
	outboundManager        adapter.OutboundManager
	endpoint               *ClientEndpoint
	updateAccess           sync.Mutex
	access                 sync.RWMutex
	closed                 bool
	resolvers              []adapter.DNSTransport
	defaultResolvers       []adapter.DNSTransport
	resolverScope          *adapter.Scope
	serverAddresses        []netip.Addr
	domains                []string
	environment            []string
}

func NewDNSTransport(ctx context.Context, logger log.ContextLogger, tag string, options option.IKEv2DNSServerOptions) (adapter.DNSTransport, error) {
	if options.Endpoint == "" {
		return nil, E.New("missing endpoint tag")
	}
	return &DNSTransport{
		TransportAdapter:       dns.NewTransportAdapter(C.DNSTypeIKEv2, tag, nil),
		ctx:                    ctx,
		logger:                 logger,
		endpointTag:            options.Endpoint,
		acceptDefaultResolvers: options.AcceptDefaultResolvers,
		acceptSearchDomain:     options.AcceptSearchDomain,
		outboundManager:        service.FromContext[adapter.OutboundManager](ctx),
	}, nil
}

func (t *DNSTransport) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateInitialize {
		return nil
	}
	rawEndpoint, loaded := t.outboundManager.Outbound(t.endpointTag)
	if !loaded {
		return E.New("endpoint not found: ", t.endpointTag)
	}
	clientEndpoint, isClientEndpoint := rawEndpoint.(*ClientEndpoint)
	if !isClientEndpoint {
		return E.New("endpoint is not an IKEv2 client: ", t.endpointTag)
	}
	t.endpoint = clientEndpoint
	scope.Add(func() error {
		t.updateAccess.Lock()
		t.access.Lock()
		resolverScope := t.resolverScope
		t.closed = true
		t.resolvers = nil
		t.defaultResolvers = nil
		t.resolverScope = nil
		t.serverAddresses = nil
		t.domains = nil
		t.environment = nil
		t.access.Unlock()
		t.updateAccess.Unlock()
		if resolverScope != nil {
			return resolverScope.Close()
		}
		return nil
	})
	err := clientEndpoint.installDNSTransport(t)
	if err != nil {
		return err
	}
	scope.Add(func() error {
		clientEndpoint.uninstallDNSTransport(t)
		return nil
	})
	return nil
}

func (t *DNSTransport) updateConfiguration(configuration ikev2.TunnelConfiguration) {
	t.updateAccess.Lock()
	defer t.updateAccess.Unlock()
	t.access.RLock()
	closed := t.closed
	t.access.RUnlock()
	if closed {
		return
	}
	resolverScope := adapter.NewScope(t.ctx, t.logger)
	resolvers := make([]adapter.DNSTransport, 0, len(configuration.DNS))
	for _, serverAddress := range configuration.DNS {
		resolver := transport.NewUDPRaw(
			t.logger,
			dns.NewTransportAdapter(C.DNSTypeUDP, t.Tag()+"/"+serverAddress.String(), nil),
			t.endpoint,
			M.SocksaddrFrom(serverAddress, 53),
		)
		err := resolver.Start(adapter.StartStateStart, resolverScope)
		if err != nil {
			t.logger.Error(E.Cause(E.Errors(err, resolverScope.Close()), "start DNS resolver"))
			return
		}
		resolvers = append(resolvers, resolver)
	}
	domains := canonicalDomains(configuration.SplitDNSDomains)
	var defaultResolvers []adapter.DNSTransport
	if len(domains) == 0 {
		defaultResolvers = resolvers
	}
	t.access.Lock()
	oldResolverScope := t.resolverScope
	t.resolvers = resolvers
	t.defaultResolvers = defaultResolvers
	t.resolverScope = resolverScope
	t.serverAddresses = slices.Clone(configuration.DNS)
	t.domains = domains
	t.environment = append(common.Map(configuration.DNS, netip.Addr.String), domains...)
	t.access.Unlock()
	if oldResolverScope != nil {
		oldResolverScope.Close()
	}
	t.logger.Info("updated ", len(resolvers), " DNS servers and ", len(domains), " DNS domains")
}

func (t *DNSTransport) References() ([]string, []string) {
	return []string{t.endpointTag}, nil
}

func (t *DNSTransport) Reset() {
	t.access.RLock()
	resolvers := t.resolvers
	t.access.RUnlock()
	for _, resolver := range resolvers {
		resolver.Reset()
	}
}

func (t *DNSTransport) ServerAddresses() []netip.Addr {
	t.access.RLock()
	defer t.access.RUnlock()
	return t.serverAddresses
}

func (t *DNSTransport) SearchDomains() []string {
	t.access.RLock()
	defer t.access.RUnlock()
	return t.domains
}

func (t *DNSTransport) Environment() []string {
	t.access.RLock()
	defer t.access.RUnlock()
	return t.environment
}

func (t *DNSTransport) PreferredDomain(domain string) bool {
	canonicalDomain := mDNS.CanonicalName(domain)
	t.access.RLock()
	defer t.access.RUnlock()
	return slices.ContainsFunc(t.domains, func(splitDomain string) bool {
		return mDNS.IsSubDomain(splitDomain, canonicalDomain)
	})
}

func (t *DNSTransport) Exchange(ctx context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	return transport.ExchangeSync(ctx, t, message)
}

func (t *DNSTransport) ExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	var searchDomains []string
	if t.acceptSearchDomain {
		searchDomains = t.SearchDomains()
	}
	transport.ExchangeWithSearchDomains(ctx, message, searchDomains, t.selectResolvers, callback)
}

func (t *DNSTransport) selectResolvers(name string, expanded bool) []adapter.DNSTransport {
	t.access.RLock()
	defer t.access.RUnlock()
	if slices.ContainsFunc(t.domains, func(splitDomain string) bool {
		return mDNS.IsSubDomain(splitDomain, name)
	}) {
		return t.resolvers
	}
	if !expanded && t.acceptDefaultResolvers {
		return t.defaultResolvers
	}
	return nil
}
