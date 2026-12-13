package libbox

import (
	"context"
	"net/netip"
	"syscall"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/dns/transport/local"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"

	mDNS "github.com/miekg/dns"
)

type LocalDNSExchangeResult struct {
	Message []byte
	Rcode   int32
	Errno   int32
}

type LocalDNSLookupResult struct {
	Addresses []string
	Rcode     int32
	Errno     int32
}

type LocalDNSTransport interface {
	Raw() bool
	Lookup(ctx context.Context, network string, domain string) (LocalDNSLookupResult, error)
	Exchange(ctx context.Context, message []byte) (LocalDNSExchangeResult, error)
}

type platformTransport struct {
	dns.TransportAdapter
	iif               LocalDNSTransport
	preferredResolver *local.PreferredDomainResolver
	networkManager    adapter.NetworkManager
}

func newPlatformTransport(ctx context.Context, logger log.ContextLogger, iif LocalDNSTransport, tag string, options option.LocalDNSServerOptions) (*platformTransport, error) {
	preferredResolver, err := local.NewPreferredDomainResolver(ctx, logger, options)
	if err != nil {
		return nil, err
	}
	return &platformTransport{
		TransportAdapter:  dns.NewTransportAdapterWithLocalOptions(C.DNSTypeLocal, tag, options),
		iif:               iif,
		preferredResolver: preferredResolver,
		networkManager:    service.FromContext[adapter.NetworkManager](ctx),
	}, nil
}

func (p *platformTransport) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	p.preferredResolver.Start(stage)
	return nil
}

func (p *platformTransport) Reset() {
}

func (p *platformTransport) PreferredDomain(domain string) bool {
	return p.preferredResolver.PreferredDomain(domain)
}

func (p *platformTransport) ServerAddresses() []netip.Addr {
	if p.networkManager == nil {
		return nil
	}
	defaultInterface := p.networkManager.DefaultNetworkInterface()
	if defaultInterface == nil {
		return nil
	}
	var serverAddresses []netip.Addr
	for _, server := range defaultInterface.DNSServers {
		serverAddr, err := netip.ParseAddr(server)
		if err == nil {
			serverAddresses = append(serverAddresses, serverAddr)
		}
	}
	return serverAddresses
}

func (p *platformTransport) SearchDomains() []string {
	if p.networkManager == nil {
		return nil
	}
	defaultInterface := p.networkManager.DefaultNetworkInterface()
	if defaultInterface == nil {
		return nil
	}
	return normalizeSearchDomains(defaultInterface.DNSSearchDomains)
}

func (p *platformTransport) Environment() []string {
	if p.networkManager == nil {
		return nil
	}
	defaultInterface := p.networkManager.DefaultNetworkInterface()
	if defaultInterface == nil {
		return nil
	}
	searchDomains := normalizeSearchDomains(defaultInterface.DNSSearchDomains)
	environment := make([]string, 0, len(defaultInterface.DNSServers)+len(searchDomains))
	environment = append(environment, defaultInterface.DNSServers...)
	return append(environment, searchDomains...)
}

func normalizeSearchDomains(searchDomains []string) []string {
	return common.Filter(common.Map(searchDomains, mDNS.Fqdn), func(it string) bool {
		return it != "."
	})
}

func (p *platformTransport) Exchange(ctx context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	localResponse := p.preferredResolver.Lookup(message)
	if localResponse != nil {
		return localResponse, nil
	}
	if p.iif.Raw() {
		messageBytes, err := message.Copy().Pack()
		if err != nil {
			return nil, err
		}
		result, err := p.iif.Exchange(ctx, messageBytes)
		if err != nil {
			return nil, err
		}
		if result.Errno != 0 {
			return nil, syscall.Errno(result.Errno)
		}
		if result.Rcode != 0 {
			return nil, dns.RcodeError(result.Rcode)
		}
		var response mDNS.Msg
		err = response.Unpack(result.Message)
		if err != nil {
			return nil, E.Cause(err, "parse response")
		}
		return &response, nil
	} else {
		question := message.Question[0]
		var network string
		switch question.Qtype {
		case mDNS.TypeA:
			network = "ip4"
		case mDNS.TypeAAAA:
			network = "ip6"
		default:
			return nil, E.New("only IP queries are supported by current version of Android")
		}
		result, err := p.iif.Lookup(ctx, network, question.Name)
		if err != nil {
			return nil, err
		}
		if result.Errno != 0 {
			return nil, syscall.Errno(result.Errno)
		}
		if result.Rcode != 0 {
			return nil, dns.RcodeError(result.Rcode)
		}
		addresses := common.Filter(common.Map(result.Addresses, func(it string) netip.Addr {
			return M.ParseSocksaddrHostPort(it, 0).Unwrap().Addr
		}), netip.Addr.IsValid)
		return dns.FixedResponse(message.Id, question, addresses, C.DefaultDNSTTL), nil
	}
}

func (p *platformTransport) ExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	go func() {
		callback(p.Exchange(ctx, message))
	}()
}

var (
	_ adapter.DNSTransport                    = (*platformTransport)(nil)
	_ adapter.DNSTransportWithPreferredDomain = (*platformTransport)(nil)
	_ adapter.DNSTransportWithConfiguration   = (*platformTransport)(nil)
	_ adapter.DNSTransportWithEnvironment     = (*platformTransport)(nil)
)
