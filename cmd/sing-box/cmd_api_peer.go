package main

import (
	"cmp"
	"net/netip"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
)

type peerEntry interface {
	identity() peerIdentity
}

type peerIdentity struct {
	id        string
	addresses []string
	dnsName   string
	hostName  string
}

func (p peerIdentity) name() string {
	return cmp.Or(dns.FqdnToDomain(p.dnsName), p.hostName, p.id)
}

func (p peerIdentity) address() string {
	if len(p.addresses) == 0 {
		return ""
	}
	return p.addresses[0]
}

func sortPeerEntries[T peerEntry](entries []T) {
	common.SortBy(entries, func(it T) string {
		return strings.ToLower(it.identity().name())
	})
}

func resolvePeer[T peerEntry](entries []T, selector string) (T, error) {
	selectorAddress, _ := netip.ParseAddr(selector)
	matchers := []func(peerIdentity) bool{
		func(peer peerIdentity) bool {
			return peer.id == selector
		},
		func(peer peerIdentity) bool {
			return selectorAddress.IsValid() && slices.ContainsFunc(peer.addresses, func(it string) bool {
				address, err := netip.ParseAddr(it)
				return err == nil && address.Unmap() == selectorAddress.Unmap()
			})
		},
		func(peer peerIdentity) bool {
			return peer.dnsName != "" && (strings.EqualFold(peer.dnsName, selector) || strings.EqualFold(dns.FqdnToDomain(peer.dnsName), selector))
		},
		func(peer peerIdentity) bool {
			label, _, _ := strings.Cut(peer.dnsName, ".")
			return label != "" && strings.EqualFold(label, selector)
		},
		func(peer peerIdentity) bool {
			return peer.hostName != "" && strings.EqualFold(peer.hostName, selector)
		},
	}
	var zero T
	for _, match := range matchers {
		matches := common.Filter(entries, func(it T) bool {
			return match(it.identity())
		})
		switch len(matches) {
		case 0:
			continue
		case 1:
			return matches[0], nil
		}
		sortPeerEntries(matches)
		var message strings.Builder
		message.WriteString("ambiguous peer: ")
		message.WriteString(selector)
		message.WriteByte('\n')
		table := tabwriter.NewWriter(&message, 0, 0, 3, ' ', 0)
		for index, entry := range matches {
			if index > 0 {
				table.Write([]byte("\n"))
			}
			peer := entry.identity()
			table.Write([]byte("  " + peer.name() + "\t" + cmp.Or(peer.address(), "-") + "\t" + peer.id))
		}
		table.Flush()
		return zero, E.New(message.String())
	}
	return zero, E.New("peer not found: ", selector)
}
