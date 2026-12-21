package main

import (
	"github.com/sagernet/sing-box/daemon"

	"github.com/spf13/cobra"
)

var commandAPITailscalePeer = &cobra.Command{
	Use:   "peer",
	Short: "Manage Tailscale peers",
}

func init() {
	commandAPITailscalePeer.PersistentFlags().StringVar(&commandAPITailscaleFlagEndpoint, "endpoint", "", commandAPITailscaleEndpointUsage)
	commandAPITailscale.AddCommand(commandAPITailscalePeer)
}

type tailscalePeerEntry struct {
	peer  *daemon.TailscalePeer
	group *daemon.TailscaleUserGroup
	self  bool
}

func tailscalePeerEntries(endpoint *daemon.TailscaleEndpointStatus) []tailscalePeerEntry {
	var entries []tailscalePeerEntry
	if endpoint.GetSelf() != nil {
		entries = append(entries, tailscalePeerEntry{peer: endpoint.GetSelf(), self: true})
	}
	for _, group := range endpoint.GetUserGroups() {
		for _, peer := range group.GetPeers() {
			entries = append(entries, tailscalePeerEntry{peer: peer, group: group})
		}
	}
	return entries
}

func (e tailscalePeerEntry) identity() peerIdentity {
	return peerIdentity{
		id:        e.peer.GetStableID(),
		addresses: e.peer.GetTailscaleIPs(),
		dnsName:   e.peer.GetDnsName(),
		hostName:  e.peer.GetHostName(),
	}
}

func formatYesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}
