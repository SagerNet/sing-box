package rule

import (
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/domain"
)

var _ RuleItem = (*AdGuardDomainItem)(nil)

type AdGuardDomainItem struct {
	matcher *domain.AdGuardMatcher
}

func NewAdGuardDomainItem(ruleLines []string) *AdGuardDomainItem {
	return &AdGuardDomainItem{
		domain.NewAdGuardMatcher(ruleLines),
	}
}

func NewRawAdGuardDomainItem(matcher *domain.AdGuardMatcher) *AdGuardDomainItem {
	return &AdGuardDomainItem{
		matcher,
	}
}

func (r *AdGuardDomainItem) Match(metadata *adapter.InboundContext) bool {
	domainHost := metadata.DomainForMatch()
	if domainHost == "" {
		return false
	}
	return r.matcher.Match(domainHost)
}

func (r *AdGuardDomainItem) String() string {
	return "!adguard_domain_rules=<binary>"
}
