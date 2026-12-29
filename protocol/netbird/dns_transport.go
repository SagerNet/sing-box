//go:build with_netbird

package netbird

import (
	"context"
	"net/netip"
	"os"
	"strings"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/dns/transport"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-netbird"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"

	mDNS "github.com/miekg/dns"
)

var (
	_ adapter.DNSTransportWithPreferredDomain = (*DNSTransport)(nil)
	_ adapter.DNSTransportWithConfiguration   = (*DNSTransport)(nil)
	_ adapter.DNSTransportWithEnvironment     = (*DNSTransport)(nil)
)

func RegisterTransport(registry *dns.TransportRegistry) {
	dns.RegisterTransport[option.NetBirdDNSServerOptions](registry, C.DNSTypeNetBird, NewDNSTransport)
}

type DNSTransport struct {
	dns.TransportAdapter
	logger                 logger.ContextLogger
	endpointTag            string
	acceptDefaultResolvers bool
	acceptSearchDomain     bool
	outboundManager        adapter.OutboundManager
	endpoint               *Endpoint
}

func NewDNSTransport(ctx context.Context, logger log.ContextLogger, tag string, options option.NetBirdDNSServerOptions) (adapter.DNSTransport, error) {
	if options.Endpoint == "" {
		return nil, E.New("missing netbird endpoint tag")
	}
	return &DNSTransport{
		TransportAdapter:       dns.NewTransportAdapter(C.DNSTypeNetBird, tag, nil),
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
	endpoint, isNetBird := rawEndpoint.(*Endpoint)
	if !isNetBird {
		return E.New("endpoint is not NetBird: ", t.endpointTag)
	}
	t.endpoint = endpoint
	return nil
}

func (t *DNSTransport) References() ([]string, []string) {
	return []string{t.endpointTag}, nil
}

func (t *DNSTransport) Reset() {
}

func (t *DNSTransport) ServerAddresses() []netip.Addr {
	config := t.endpoint.client.Snapshot().DNS
	if config == nil {
		return nil
	}
	var addresses []netip.Addr
	for _, resolver := range config.Resolvers() {
		if resolver.Server.IsIP() {
			addresses = append(addresses, resolver.Server.Addr)
		}
	}
	return common.Uniq(addresses)
}

func (t *DNSTransport) SearchDomains() []string {
	config := t.endpoint.client.Snapshot().DNS
	if config == nil {
		return nil
	}
	return config.SearchDomains
}

func (t *DNSTransport) Environment() []string {
	return t.endpoint.client.Snapshot().DNS.Environment()
}

func (t *DNSTransport) PreferredDomain(domain string) bool {
	return t.endpoint.client.PreferredDomain(domain, t.acceptSearchDomain)
}

func (t *DNSTransport) Exchange(ctx context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	return transport.ExchangeSync(ctx, t, message)
}

func (t *DNSTransport) ExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	if len(message.Question) != 1 {
		callback(nil, os.ErrInvalid)
		return
	}
	config := t.endpoint.client.Snapshot().DNS
	if config == nil {
		callback(nil, netbird.ErrNotReady)
		return
	}
	if t.acceptSearchDomain && mDNS.CountLabel(message.Question[0].Name) == 1 {
		t.exchangeWithSearchDomains(ctx, config, message, callback)
		return
	}
	go func() {
		callback(t.endpoint.client.ExchangeDNS(ctx, message, t.acceptDefaultResolvers))
	}()
}

func (t *DNSTransport) exchangeWithSearchDomains(ctx context.Context, config *netbird.DNS, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	originalQuestion := message.Question[0]
	searchNames := config.SearchNames(originalQuestion.Name, true)
	if len(searchNames) == 0 {
		callback(nil, dns.RcodeNameError)
		return
	}
	exchangers := common.Map(searchNames, func(expandedName string) transport.AsyncExchanger {
		return func(exchangeCtx context.Context, exchangeCallback func(response *mDNS.Msg, err error)) {
			question := originalQuestion
			question.Name = expandedName
			rewritten := *message
			rewritten.Question = []mDNS.Question{question}
			go func() {
				response, err := t.endpoint.client.ExchangeDNS(exchangeCtx, &rewritten, false)
				if err == nil {
					restoreOriginalQuestion(response, expandedName, originalQuestion)
				}
				exchangeCallback(response, err)
			}()
		}
	})
	transport.ExchangeSequential(ctx, exchangers, func(response *mDNS.Msg, err error) bool {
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
