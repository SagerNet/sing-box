//go:build with_tailscale

package tailscale

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/tls"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/dns/transport"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	nDNS "github.com/sagernet/tailscale/net/dns"
	nDNSResolver "github.com/sagernet/tailscale/net/dns/resolver"
	"github.com/sagernet/tailscale/net/tsaddr"
	"github.com/sagernet/tailscale/types/dnstype"
	"github.com/sagernet/tailscale/util/dnsname"
	"github.com/sagernet/tailscale/wgengine/router"
	"github.com/sagernet/tailscale/wgengine/wgcfg"

	mDNS "github.com/miekg/dns"
	"go4.org/netipx"
	"golang.org/x/net/http2"
)

func RegistryTransport(registry *dns.TransportRegistry) {
	dns.RegisterTransport[option.TailscaleDNSServerOptions](registry, C.DNSTypeTailscale, NewDNSTransport)
}

type DNSTransport struct {
	dns.TransportAdapter
	ctx                    context.Context
	logger                 logger.ContextLogger
	endpointTag            string
	acceptDefaultResolvers bool
	acceptSearchDomain     bool
	dnsRouter              adapter.DNSRouter
	outboundManager        adapter.OutboundManager
	endpoint               *Endpoint
	access                 sync.RWMutex
	routePrefixes          []netip.Prefix
	routes                 map[string][]adapter.DNSTransport
	magicHosts             nDNSResolver.MagicDNSHosts
	domains                tailnetDomains
	serverAddresses        []netip.Addr
	defaultResolvers       []adapter.DNSTransport
	resolverScope          *adapter.Scope
}

func NewDNSTransport(ctx context.Context, logger log.ContextLogger, tag string, options option.TailscaleDNSServerOptions) (adapter.DNSTransport, error) {
	if options.Endpoint == "" {
		return nil, E.New("missing tailscale endpoint tag")
	}
	return &DNSTransport{
		TransportAdapter:       dns.NewTransportAdapter(C.DNSTypeTailscale, tag, nil),
		ctx:                    ctx,
		logger:                 logger,
		endpointTag:            options.Endpoint,
		acceptDefaultResolvers: options.AcceptDefaultResolvers,
		acceptSearchDomain:     options.AcceptSearchDomain,
		dnsRouter:              service.FromContext[adapter.DNSRouter](ctx),
		outboundManager:        service.FromContext[adapter.OutboundManager](ctx),
	}, nil
}

func (t *DNSTransport) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateInitialize {
		return nil
	}
	rawOutbound, loaded := t.outboundManager.Outbound(t.endpointTag)
	if !loaded {
		return E.New("endpoint not found: ", t.endpointTag)
	}
	ep, isTailscale := rawOutbound.(*Endpoint)
	if !isTailscale {
		return E.New("endpoint is not Tailscale: ", t.endpointTag)
	}
	if ep.onReconfigHook != nil {
		return E.New("only one Tailscale DNS server is allowed for single endpoint")
	}
	ep.onReconfigHook = t.onReconfig
	t.endpoint = ep
	scope.Add(func() error {
		t.access.Lock()
		resolverScope := t.resolverScope
		t.routePrefixes = nil
		t.routes = nil
		t.magicHosts = nil
		t.domains = tailnetDomains{}
		t.serverAddresses = nil
		t.defaultResolvers = nil
		t.resolverScope = nil
		t.access.Unlock()
		if resolverScope != nil {
			return resolverScope.Close()
		}
		return nil
	})
	return nil
}

func (t *DNSTransport) References() ([]string, []string) {
	return []string{t.endpointTag}, nil
}

func (t *DNSTransport) Reset() {
	t.access.RLock()
	transports := t.collectResolversLocked()
	t.access.RUnlock()
	for _, transport := range transports {
		transport.Reset()
	}
}

func (t *DNSTransport) onReconfig(cfg *wgcfg.Config, routerCfg *router.Config, dnsCfg *nDNS.Config) {
	err := t.updateDNSServers(routerCfg, dnsCfg)
	if err != nil {
		t.logger.Error(E.Cause(err, "update DNS servers"))
	}
}

func (t *DNSTransport) updateDNSServers(routeConfig *router.Config, dnsConfig *nDNS.Config) error {
	routePrefixes := buildRoutePrefixes(routeConfig)
	directDialerOnce := sync.OnceValue(func() N.Dialer {
		directDialer := common.Must1(dialer.NewDefault(t.ctx, option.DialerOptions{}))
		return &DNSDialer{transport: t, fallbackDialer: directDialer}
	})
	resolverScope := adapter.NewScope(t.ctx, t.logger)
	routes := make(map[string][]adapter.DNSTransport)
	var serverAddresses []netip.Addr
	for domain, resolvers := range dnsConfig.Routes {
		var myResolvers []adapter.DNSTransport
		for _, resolver := range resolvers {
			myResolver, err := t.createResolver(resolverScope, directDialerOnce, resolver)
			if err != nil {
				return E.Errors(err, resolverScope.Close())
			}
			myResolvers = append(myResolvers, myResolver)
			serverAddrPort, isIPResolver := resolver.IPPort()
			if isIPResolver {
				serverAddresses = append(serverAddresses, serverAddrPort.Addr())
			}
		}
		routes[mDNS.CanonicalName(domain.WithTrailingDot())] = myResolvers
	}
	domains := newTailnetDomains(dnsConfig)
	var defaultResolvers []adapter.DNSTransport
	for _, resolver := range dnsConfig.DefaultResolvers {
		myResolver, err := t.createResolver(resolverScope, directDialerOnce, resolver)
		if err != nil {
			return E.Errors(err, resolverScope.Close())
		}
		defaultResolvers = append(defaultResolvers, myResolver)
		serverAddrPort, isIPResolver := resolver.IPPort()
		if isIPResolver {
			serverAddresses = append(serverAddresses, serverAddrPort.Addr())
		}
	}

	t.access.Lock()
	oldResolverScope := t.resolverScope
	t.routePrefixes = routePrefixes
	t.routes = routes
	t.magicHosts = t.endpoint.server.ExportLocalBackend().ExportMagicDNSHosts()
	t.domains = domains
	t.serverAddresses = common.Uniq(serverAddresses)
	t.defaultResolvers = defaultResolvers
	t.resolverScope = resolverScope
	t.access.Unlock()

	if oldResolverScope != nil {
		oldResolverScope.Close()
	}

	if len(defaultResolvers) > 0 {
		t.logger.Info("updated ", len(routes), " routes, ", len(dnsConfig.Hosts), " hosts, ", len(domains.searchDomains), " search domains, default resolvers: ",
			strings.Join(common.Map(dnsConfig.DefaultResolvers, func(it *dnstype.Resolver) string { return it.Addr }), " "))
	} else {
		t.logger.Info("updated ", len(routes), " routes, ", len(dnsConfig.Hosts), " hosts, ", len(domains.searchDomains), " search domains")
	}
	return nil
}

func (t *DNSTransport) createResolver(resolverScope *adapter.Scope, directDialer func() N.Dialer, resolver *dnstype.Resolver) (adapter.DNSTransport, error) {
	serverURL, parseURLErr := url.Parse(resolver.Addr)
	isHTTPScheme := parseURLErr == nil && (serverURL.Scheme == "http" || serverURL.Scheme == "https")
	var myDialer N.Dialer
	if isHTTPScheme && serverURL.Scheme == "http" {
		myDialer = t.endpoint
	} else {
		myDialer = directDialer()
	}
	if len(resolver.BootstrapResolution) > 0 {
		bootstrapTransport := transport.NewUDPRaw(t.logger, t.TransportAdapter, myDialer, M.SocksaddrFrom(resolver.BootstrapResolution[0], 53))
		err := bootstrapTransport.Start(adapter.StartStateStart, resolverScope)
		if err != nil {
			return nil, err
		}
		myDialer = dialer.NewResolveDialer(t.ctx, myDialer, false, "", adapter.DNSQueryOptions{Transport: bootstrapTransport}, 0)
	} else {
		myDialer = dialer.NewResolveDialer(t.ctx, myDialer, false, "", t.endpoint.queryOptions, 0)
	}
	if isHTTPScheme {
		if serverURL.Hostname() == "" {
			return nil, E.New("missing host in resolver address: ", resolver.Addr)
		}
		serverAddr := M.ParseSocksaddrHostPortStr(serverURL.Hostname(), serverURL.Port())
		switch serverURL.Scheme {
		case "https":
			if serverAddr.Port == 0 {
				serverAddr.Port = 443
			}
			tlsConfig, err := tls.NewClient(t.ctx, t.logger, serverAddr.AddrString(), option.OutboundTLSOptions{
				Enabled: true,
				ALPN:    []string{http2.NextProtoTLS, "http/1.1"},
			})
			if err != nil {
				return nil, E.Cause(err, "create TLS config for resolver ", resolver.Addr)
			}
			httpsTransport := transport.NewHTTPSRaw(t.TransportAdapter, t.logger, myDialer, serverURL, http.Header{}, serverAddr, tlsConfig)
			err = httpsTransport.Start(adapter.StartStateStart, resolverScope)
			if err != nil {
				return nil, err
			}
			return httpsTransport, nil
		case "http":
			if serverAddr.Port == 0 {
				serverAddr.Port = 80
			}
			httpTransport := transport.NewHTTPSRaw(t.TransportAdapter, t.logger, myDialer, serverURL, http.Header{}, serverAddr, nil)
			err := httpTransport.Start(adapter.StartStateStart, resolverScope)
			if err != nil {
				return nil, err
			}
			return httpTransport, nil
		}
	}
	serverAddr := M.ParseSocksaddr(resolver.Addr)
	if !serverAddr.IsValid() {
		if parseURLErr != nil {
			return nil, E.Cause(parseURLErr, "parse resolver address")
		}
		return nil, E.New("invalid resolver address: ", resolver.Addr)
	}
	if serverAddr.Port == 0 {
		serverAddr.Port = 53
	}
	udpTransport := transport.NewUDPRaw(t.logger, t.TransportAdapter, myDialer, serverAddr)
	err := udpTransport.Start(adapter.StartStateStart, resolverScope)
	if err != nil {
		return nil, err
	}
	return udpTransport, nil
}

func buildRoutePrefixes(routeConfig *router.Config) []netip.Prefix {
	var builder netipx.IPSetBuilder
	for _, localAddr := range routeConfig.LocalAddrs {
		builder.AddPrefix(localAddr)
	}
	for _, route := range routeConfig.Routes {
		builder.AddPrefix(route)
	}
	for _, route := range routeConfig.LocalRoutes {
		builder.AddPrefix(route)
	}
	for _, route := range routeConfig.SubnetRoutes {
		builder.AddPrefix(route)
	}
	ipSet, err := builder.IPSet()
	if err != nil {
		return nil
	}
	return ipSet.Prefixes()
}

func (t *DNSTransport) Raw() bool {
	return true
}

func (t *DNSTransport) ServerAddresses() []netip.Addr {
	t.access.RLock()
	defer t.access.RUnlock()
	return t.serverAddresses
}

func (t *DNSTransport) SearchDomains() []string {
	t.access.RLock()
	defer t.access.RUnlock()
	return t.domains.searchDomains
}

func (t *DNSTransport) PreferredDomain(domain string) bool {
	t.access.RLock()
	domains := t.domains
	magicHosts := t.magicHosts
	t.access.RUnlock()
	return domains.match(magicHosts, mDNS.CanonicalName(domain), t.acceptSearchDomain)
}

type tailnetDomains struct {
	hosts             map[string][]netip.Addr
	searchDomains     []string
	localSuffixes     []string
	forwardedSuffixes []string
}

func newTailnetDomains(dnsConfig *nDNS.Config) tailnetDomains {
	domains := tailnetDomains{
		hosts: make(map[string][]netip.Addr, len(dnsConfig.Hosts)),
		searchDomains: common.Map(dnsConfig.SearchDomains, func(it dnsname.FQDN) string {
			return mDNS.CanonicalName(it.WithTrailingDot())
		}),
	}
	for domain, addresses := range dnsConfig.Hosts {
		domains.hosts[mDNS.CanonicalName(domain.WithTrailingDot())] = addresses
	}
	for domain, resolvers := range dnsConfig.Routes {
		suffix := mDNS.CanonicalName(domain.WithTrailingDot())
		if len(resolvers) == 0 {
			domains.localSuffixes = append(domains.localSuffixes, suffix)
		} else {
			domains.forwardedSuffixes = append(domains.forwardedSuffixes, suffix)
		}
	}
	common.SortBy(domains.forwardedSuffixes, func(it string) int {
		return -mDNS.CountLabel(it)
	})
	return domains
}

func (d tailnetDomains) match(magicHosts nDNSResolver.MagicDNSHosts, domain string, expandSearchDomains bool) bool {
	routeSuffix, _ := d.matchRoute(domain)
	if routeSuffix != "" {
		return true
	}
	_, loaded := lookupHosts(d.hosts, magicHosts, domain)
	if loaded {
		return true
	}
	if !expandSearchDomains || mDNS.CountLabel(domain) != 1 {
		return false
	}
	for _, searchDomain := range d.searchDomains {
		expandedDomain := domain + searchDomain
		_, loaded = lookupHosts(d.hosts, magicHosts, expandedDomain)
		if loaded {
			return true
		}
		_, forwarded := d.matchRoute(expandedDomain)
		if forwarded {
			return true
		}
	}
	return false
}

// Tailscale's resolver answers names under resolver-less routes from hosts only
// and returns NXDOMAIN for the rest without forwarding, even when a forwarded
// route such as ts.net also matches; otherwise the longest forwarded route wins.
func (d tailnetDomains) matchRoute(domain string) (suffix string, forwarded bool) {
	for _, localSuffix := range d.localSuffixes {
		if matchDomainSuffix(domain, localSuffix) {
			return localSuffix, false
		}
	}
	for _, forwardedSuffix := range d.forwardedSuffixes {
		if matchDomainSuffix(domain, forwardedSuffix) {
			return forwardedSuffix, true
		}
	}
	return "", false
}

func matchDomainSuffix(domain string, suffix string) bool {
	if suffix == "." || suffix == "" {
		return true
	}
	if !strings.HasSuffix(domain, suffix) {
		return false
	}
	return len(domain) == len(suffix) || domain[len(domain)-len(suffix)-1] == '.'
}

func (t *DNSTransport) Exchange(ctx context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	done := make(chan struct{})
	var (
		response *mDNS.Msg
		err      error
	)
	t.ExchangeAsync(ctx, message, func(callbackResponse *mDNS.Msg, callbackErr error) {
		response = callbackResponse
		err = callbackErr
		close(done)
	})
	<-done
	return response, err
}

func (t *DNSTransport) ExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	if len(message.Question) != 1 {
		callback(nil, os.ErrInvalid)
		return
	}
	if t.acceptSearchDomain && mDNS.CountLabel(message.Question[0].Name) == 1 {
		t.exchangeWithSearchDomains(ctx, message, callback)
		return
	}
	t.access.RLock()
	acceptDefaultResolvers := t.acceptDefaultResolvers
	t.access.RUnlock()
	t.exchangeOnce(ctx, message, acceptDefaultResolvers, callback)
}

func (t *DNSTransport) exchangeWithSearchDomains(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	t.access.RLock()
	searchDomains := t.domains.searchDomains
	t.access.RUnlock()
	if len(searchDomains) == 0 {
		callback(nil, dns.RcodeNameError)
		return
	}
	originalQuestion := message.Question[0]
	singleLabel := strings.TrimSuffix(originalQuestion.Name, ".")
	domainExchangers := make([]transport.AsyncExchanger, 0, len(searchDomains))
	for _, searchDomain := range searchDomains {
		expandedName := singleLabel + "." + searchDomain
		domainExchangers = append(domainExchangers, func(exchangeCtx context.Context, exchangeCallback func(response *mDNS.Msg, err error)) {
			question := originalQuestion
			question.Name = expandedName
			rewritten := *message
			rewritten.Question = []mDNS.Question{question}
			t.exchangeOnce(exchangeCtx, &rewritten, false, func(response *mDNS.Msg, err error) {
				if err == nil {
					restoreOriginalQuestion(response, expandedName, originalQuestion)
				}
				exchangeCallback(response, err)
			})
		})
	}
	transport.ExchangeSequential(ctx, domainExchangers, func(response *mDNS.Msg, err error) bool {
		return err == nil && response.Rcode != mDNS.RcodeNameError
	}, callback)
}

// RFC 1035 §4.1.1 requires the response Question to match the request byte-for-byte,
// and stub resolvers discard Answer RRs whose owner name does not match the question.
func restoreOriginalQuestion(response *mDNS.Msg, expandedName string, originalQuestion mDNS.Question) {
	response.Question = []mDNS.Question{originalQuestion}
	for _, rr := range response.Answer {
		if strings.EqualFold(rr.Header().Name, expandedName) {
			rr.Header().Name = originalQuestion.Name
		}
	}
}

func (t *DNSTransport) exchangeOnce(ctx context.Context, message *mDNS.Msg, allowDefaultResolvers bool, callback func(response *mDNS.Msg, err error)) {
	question := message.Question[0]

	t.access.RLock()
	domains := t.domains
	magicHosts := t.magicHosts
	routes := t.routes
	defaultResolvers := t.defaultResolvers
	t.access.RUnlock()

	canonicalName := mDNS.CanonicalName(question.Name)
	addresses, hostsLoaded := lookupHosts(domains.hosts, magicHosts, canonicalName)
	if hostsLoaded {
		switch question.Qtype {
		case mDNS.TypeA, mDNS.TypeAAAA:
			callback(dns.FixedResponse(message.Id, question, addresses, C.DefaultDNSTTL), nil)
		default:
			callback(dns.FixedResponseStatus(message, mDNS.RcodeSuccess), nil)
		}
		return
	}
	routeSuffix, forwarded := domains.matchRoute(canonicalName)
	if forwarded {
		transport.ExchangeSequential(ctx, resolverExchangers(routes[routeSuffix], message), nil, callback)
		return
	}
	if routeSuffix != "" {
		callback(&mDNS.Msg{
			MsgHdr: mDNS.MsgHdr{
				Id:       message.Id,
				Rcode:    mDNS.RcodeNameError,
				Response: true,
			},
			Question: []mDNS.Question{question},
		}, nil)
		return
	}
	if allowDefaultResolvers {
		if len(defaultResolvers) > 0 {
			transport.ExchangeSequential(ctx, resolverExchangers(defaultResolvers, message), nil, callback)
		} else {
			callback(nil, E.New("missing default resolvers"))
		}
		return
	}
	callback(nil, dns.RcodeNameError)
}

func lookupHosts(hosts map[string][]netip.Addr, magicHosts nDNSResolver.MagicDNSHosts, name string) ([]netip.Addr, bool) {
	fqdn, err := dnsname.ToFQDN(name)
	if err != nil {
		return nil, false
	}
	viaAddress, isVia := lookupViaHost(fqdn)
	if isVia {
		return []netip.Addr{viaAddress}, true
	}
	addresses, loaded := hosts[name]
	if loaded {
		return addresses, true
	}
	if magicHosts == nil {
		return nil, false
	}
	addresses, loaded = magicHosts.LookupHost(fqdn)
	if loaded {
		return addresses, true
	}
	for parent := fqdn.Parent(); parent != ""; parent = parent.Parent() {
		if magicHosts.SubdomainHost(parent) {
			return magicHosts.LookupHost(parent)
		}
	}
	return nil, false
}

// Tailscale's resolver answers <a-b-c-d>-via-<site ID>, bare or under ts.net or
// tailscale.net, with its 4via6 address ahead of hosts and routes.
func lookupViaHost(fqdn dnsname.FQDN) (netip.Addr, bool) {
	firstLabel, parent, _ := strings.Cut(fqdn.WithoutTrailingDot(), ".")
	addressLabel, siteIDLabel, isVia := strings.Cut(firstLabel, "-via-")
	if !isVia || parent != "" && !dnsname.HasSuffix(parent, "ts.net") && !dnsname.HasSuffix(parent, "tailscale.net") {
		return netip.Addr{}, false
	}
	address, err := netip.ParseAddr(strings.ReplaceAll(addressLabel, "-", "."))
	if err != nil || !address.Is4() {
		return netip.Addr{}, false
	}
	siteID, err := strconv.ParseUint(siteIDLabel, 0, 32)
	if err != nil {
		return netip.Addr{}, false
	}
	viaPrefix := common.Must1(tsaddr.MapVia(uint32(siteID), netip.PrefixFrom(address, 32)))
	return viaPrefix.Addr(), true
}

func resolverExchangers(resolvers []adapter.DNSTransport, message *mDNS.Msg) []transport.AsyncExchanger {
	return common.Map(resolvers, func(resolver adapter.DNSTransport) transport.AsyncExchanger {
		return func(ctx context.Context, callback func(response *mDNS.Msg, err error)) {
			resolver.ExchangeAsync(ctx, message, callback)
		}
	})
}

func (t *DNSTransport) collectResolversLocked() []adapter.DNSTransport {
	var transports []adapter.DNSTransport
	for _, resolvers := range t.routes {
		transports = append(transports, resolvers...)
	}
	transports = append(transports, t.defaultResolvers...)
	return transports
}

type DNSDialer struct {
	transport      *DNSTransport
	fallbackDialer N.Dialer
}

func (d *DNSDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if destination.IsDomain() {
		panic("invalid request here")
	}
	routePrefixes := d.transport.routePrefixesSnapshot()
	for _, prefix := range routePrefixes {
		if prefix.Contains(destination.Addr) {
			return d.transport.endpoint.DialContext(ctx, network, destination)
		}
	}
	return d.fallbackDialer.DialContext(ctx, network, destination)
}

func (d *DNSDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	if destination.IsDomain() {
		panic("invalid request here")
	}
	routePrefixes := d.transport.routePrefixesSnapshot()
	for _, prefix := range routePrefixes {
		if prefix.Contains(destination.Addr) {
			return d.transport.endpoint.ListenPacket(ctx, destination)
		}
	}
	return d.fallbackDialer.ListenPacket(ctx, destination)
}

func (t *DNSTransport) routePrefixesSnapshot() []netip.Prefix {
	t.access.RLock()
	defer t.access.RUnlock()
	return append([]netip.Prefix(nil), t.routePrefixes...)
}

var (
	_ adapter.DNSTransportWithPreferredDomain = (*DNSTransport)(nil)
	_ adapter.DNSTransportWithConfiguration   = (*DNSTransport)(nil)
)
