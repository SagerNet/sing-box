package main

import (
	"net/netip"
	"slices"
	"strings"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"

	"github.com/spf13/cobra"
)

var commandAPINetBirdPeer = &cobra.Command{
	Use:   "peer",
	Short: "Manage NetBird peers",
}

func init() {
	commandAPINetBirdPeer.PersistentFlags().StringVar(&commandAPINetBirdFlagEndpoint, "endpoint", "", commandAPINetBirdEndpointUsage)
	commandAPINetBird.AddCommand(commandAPINetBirdPeer)
}

const netbirdConnected = "connected"

type netbirdPeerEntry struct {
	peer *daemon.NetBirdPeer
	self bool
}

func netbirdPeerEntries(endpoint *daemon.NetBirdEndpointStatus) []netbirdPeerEntry {
	var entries []netbirdPeerEntry
	if endpoint.GetSelf() != nil {
		entries = append(entries, netbirdPeerEntry{peer: endpoint.GetSelf(), self: true})
	}
	for _, peer := range endpoint.GetPeers() {
		entries = append(entries, netbirdPeerEntry{peer: peer})
	}
	return entries
}

func resolveNetBirdPeer(entries []netbirdPeerEntry, selector string) (netbirdPeerEntry, error) {
	selectorAddress, addressErr := netip.ParseAddr(selector)
	matchers := []func(peer *daemon.NetBirdPeer) bool{
		func(peer *daemon.NetBirdPeer) bool {
			return peer.GetPublicKey() == selector
		},
		func(peer *daemon.NetBirdPeer) bool {
			if addressErr != nil {
				return false
			}
			return slices.ContainsFunc(peer.GetNetBirdIPs(), func(it string) bool {
				address, parseErr := netip.ParseAddr(it)
				if parseErr != nil {
					return false
				}
				return address.Unmap() == selectorAddress.Unmap()
			})
		},
		func(peer *daemon.NetBirdPeer) bool {
			fqdn := peer.GetFqdn()
			if fqdn == "" {
				return false
			}
			return strings.EqualFold(fqdn, selector) || strings.EqualFold(dns.FqdnToDomain(fqdn), selector)
		},
		func(peer *daemon.NetBirdPeer) bool {
			label, _, _ := strings.Cut(peer.GetFqdn(), ".")
			if label == "" {
				return false
			}
			return strings.EqualFold(label, selector)
		},
		func(peer *daemon.NetBirdPeer) bool {
			hostName := peer.GetHostName()
			if hostName == "" {
				return false
			}
			return strings.EqualFold(hostName, selector)
		},
	}
	for _, matcher := range matchers {
		matches := common.Filter(entries, func(it netbirdPeerEntry) bool {
			return matcher(it.peer)
		})
		if len(matches) == 1 {
			return matches[0], nil
		}
		if len(matches) > 1 {
			return netbirdPeerEntry{}, newNetBirdAmbiguousPeerError(selector, matches)
		}
	}
	return netbirdPeerEntry{}, E.New("peer not found: ", selector)
}

func newNetBirdAmbiguousPeerError(selector string, matches []netbirdPeerEntry) error {
	sortNetBirdPeerEntries(matches)
	names := common.Map(matches, func(it netbirdPeerEntry) string {
		return netbirdPeerName(it.peer)
	})
	addresses := common.Map(matches, func(it netbirdPeerEntry) string {
		address := netbirdPeerAddress(it.peer)
		if address == "" {
			return "-"
		}
		return address
	})
	nameWidth := len(common.MaxBy(names, func(it string) int {
		return len(it)
	}))
	addressWidth := len(common.MaxBy(addresses, func(it string) int {
		return len(it)
	}))
	var builder strings.Builder
	builder.WriteString("ambiguous peer: ")
	builder.WriteString(selector)
	for index, entry := range matches {
		builder.WriteString("\n  ")
		builder.WriteString(names[index])
		builder.WriteString(strings.Repeat(" ", nameWidth-len(names[index])+3))
		builder.WriteString(addresses[index])
		builder.WriteString(strings.Repeat(" ", addressWidth-len(addresses[index])+3))
		builder.WriteString(entry.peer.GetPublicKey())
	}
	return E.New(builder.String())
}

func sortNetBirdPeerEntries(entries []netbirdPeerEntry) {
	common.SortBy(entries, func(it netbirdPeerEntry) string {
		return strings.ToLower(netbirdPeerName(it.peer))
	})
}

func netbirdPeerName(peer *daemon.NetBirdPeer) string {
	name := dns.FqdnToDomain(peer.GetFqdn())
	if name == "" {
		name = peer.GetHostName()
	}
	if name == "" {
		name = peer.GetPublicKey()
	}
	return name
}

func findNetBirdPeer(endpoint *daemon.NetBirdEndpointStatus, publicKey string) *daemon.NetBirdPeer {
	return common.Find(endpoint.GetPeers(), func(it *daemon.NetBirdPeer) bool {
		return it.GetPublicKey() == publicKey
	})
}

func netbirdPeerNameByKey(endpoint *daemon.NetBirdEndpointStatus, publicKey string) string {
	peer := findNetBirdPeer(endpoint, publicKey)
	if peer == nil {
		return publicKey
	}
	return netbirdPeerName(peer)
}

func netbirdPeerAddress(peer *daemon.NetBirdPeer) string {
	addresses := peer.GetNetBirdIPs()
	if len(addresses) == 0 {
		return ""
	}
	return addresses[0]
}

func formatNetBirdConnection(entry netbirdPeerEntry) string {
	switch {
	case entry.self:
		return ""
	case entry.peer.GetConnection() != netbirdConnected:
		return entry.peer.GetConnection()
	case entry.peer.GetRelayed():
		return "relayed"
	default:
		return "direct"
	}
}
