package sstp

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/dns/transport"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-sstp"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"

	mDNS "github.com/miekg/dns"
)

var (
	_ adapter.DNSTransportWithConfiguration   = (*DNSTransport)(nil)
	_ adapter.DNSTransportWithEnvironment     = (*DNSTransport)(nil)
	_ adapter.DNSTransportWithPreferredDomain = (*DNSTransport)(nil)
)

func RegisterDNSTransport(registry *dns.TransportRegistry) {
	dns.RegisterTransport[option.SSTPDNSServerOptions](registry, C.DNSTypeSSTP, NewDNSTransport)
}

type DNSTransport struct {
	dns.TransportAdapter
	ctx                    context.Context
	logger                 log.ContextLogger
	endpointTag            string
	acceptDefaultResolvers bool
	acceptSearchDomain     bool
	endpoint               *ClientEndpoint
	access                 sync.Mutex
	resolvers              []adapter.DNSTransport
	servers                []netip.Addr
	local4                 netip.Addr
	local6                 netip.Addr
	resolverScope          *adapter.Scope
}

func NewDNSTransport(ctx context.Context, logger log.ContextLogger, tag string, options option.SSTPDNSServerOptions) (adapter.DNSTransport, error) {
	if options.Endpoint == "" {
		return nil, E.New("missing endpoint tag")
	}
	return &DNSTransport{
		TransportAdapter:       dns.NewTransportAdapter(C.DNSTypeSSTP, tag, nil),
		ctx:                    ctx,
		logger:                 logger,
		endpointTag:            options.Endpoint,
		acceptDefaultResolvers: options.AcceptDefaultResolvers,
		acceptSearchDomain:     options.AcceptSearchDomain,
	}, nil
}

func (t *DNSTransport) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateInitialize {
		return nil
	}
	rawEndpoint, found := service.FromContext[adapter.OutboundManager](t.ctx).Outbound(t.endpointTag)
	if !found {
		return E.New("endpoint not found: ", t.endpointTag)
	}
	client, isClient := rawEndpoint.(*ClientEndpoint)
	if !isClient {
		return E.New("endpoint is not an SSTP client: ", t.endpointTag)
	}
	t.endpoint = client
	t.ctx = scope.Context()
	scope.Add(func() error {
		t.access.Lock()
		current := t.resolverScope
		t.resolvers = nil
		t.resolverScope = nil
		t.access.Unlock()
		if current != nil {
			return current.Close()
		}
		return nil
	})
	return nil
}

func (t *DNSTransport) References() ([]string, []string) {
	return []string{t.endpointTag}, nil
}

func (t *DNSTransport) Reset() {
	t.access.Lock()
	resolvers := t.resolvers
	t.access.Unlock()
	for _, resolver := range resolvers {
		resolver.Reset()
	}
}

func (t *DNSTransport) ServerAddresses() []netip.Addr {
	return t.endpoint.configuration.Load().dns
}

func (t *DNSTransport) SearchDomains() []string {
	return t.endpoint.configuration.Load().searchDomains
}

func (t *DNSTransport) Environment() []string {
	return t.endpoint.configuration.Load().dnsEnvironment
}

func (t *DNSTransport) PreferredDomain(domain string) bool {
	domains := t.SearchDomains()
	if t.acceptSearchDomain && mDNS.CountLabel(domain) == 1 && len(domains) > 0 {
		return true
	}
	return matchesSearchDomain(domain, domains)
}

func (t *DNSTransport) currentResolvers() ([]adapter.DNSTransport, []string, error) {
	t.access.Lock()
	if t.ctx.Err() != nil {
		t.access.Unlock()
		return nil, nil, net.ErrClosed
	}
	configuration := t.endpoint.configuration.Load()
	local4, local6 := t.endpoint.PortAddresses()
	if local4 == t.local4 && local6 == t.local6 && slices.Equal(t.servers, configuration.dns) {
		resolvers := t.resolvers
		t.access.Unlock()
		return resolvers, configuration.searchDomains, nil
	}
	resolverScope := adapter.NewScope(t.ctx, t.logger)
	resolvers := make([]adapter.DNSTransport, 0, len(configuration.dns))
	for _, address := range configuration.dns {
		resolver := transport.NewUDPRaw(t.logger, dns.NewTransportAdapter(C.DNSTypeUDP, t.Tag()+"/"+address.String(), nil), t.endpoint, M.SocksaddrFrom(address, 53))
		err := resolver.Start(adapter.StartStateStart, resolverScope)
		if err != nil {
			t.access.Unlock()
			return nil, nil, E.Cause(E.Errors(err, resolverScope.Close()), "start DNS resolver")
		}
		resolvers = append(resolvers, resolver)
	}
	previous := t.resolverScope
	t.resolverScope = resolverScope
	t.local4, t.local6 = local4, local6
	t.servers = configuration.dns
	t.resolvers = resolvers
	t.access.Unlock()
	if previous != nil {
		previous.Close()
	}
	return resolvers, configuration.searchDomains, nil
}

func (t *DNSTransport) Exchange(ctx context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	return transport.ExchangeSync(ctx, t, message)
}

func (t *DNSTransport) ExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	if !t.endpoint.suspended.Load() && t.endpoint.client.Ready() && !t.pending(message) {
		t.exchange(ctx, message, callback)
		return
	}
	go func() {
		err := t.waitConfiguration(ctx, message)
		if err != nil {
			callback(nil, err)
			return
		}
		t.exchange(ctx, message, callback)
	}()
}

func (t *DNSTransport) pending(message *mDNS.Msg) bool {
	configuration := t.endpoint.configuration.Load()
	if !configuration.dnsPending || len(message.Question) != 1 {
		return false
	}
	if len(configuration.dns) == 0 {
		return true
	}
	name := message.Question[0].Name
	if t.acceptSearchDomain && mDNS.CountLabel(name) == 1 {
		return len(configuration.searchDomains) == 0
	}
	return !t.acceptDefaultResolvers && !matchesSearchDomain(name, configuration.searchDomains)
}

func (t *DNSTransport) waitConfiguration(ctx context.Context, message *mDNS.Msg) error {
	err := t.endpoint.waitForTunnel(ctx)
	if err != nil {
		return err
	}
	for {
		updated := t.endpoint.client.StatusUpdated()
		if t.endpoint.suspended.Load() || !t.endpoint.client.Ready() {
			return sstp.ErrClientNotReady
		}
		if !t.pending(message) {
			return nil
		}
		select {
		case <-updated:
		case <-ctx.Done():
			return ctx.Err()
		case <-t.ctx.Done():
			return net.ErrClosed
		}
	}
}

func (t *DNSTransport) exchange(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	resolvers, domains, err := t.currentResolvers()
	if err != nil {
		callback(nil, err)
		return
	}
	var searchDomains []string
	if t.acceptSearchDomain {
		searchDomains = domains
	}
	transport.ExchangeWithSearchDomains(ctx, message, searchDomains, func(name string, expanded bool) []adapter.DNSTransport {
		if expanded || t.acceptDefaultResolvers || matchesSearchDomain(name, domains) {
			return resolvers
		}
		return nil
	}, callback)
}
