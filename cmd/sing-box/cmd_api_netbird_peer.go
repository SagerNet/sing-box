package main

import (
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing/common"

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

func (e netbirdPeerEntry) identity() peerIdentity {
	return peerIdentity{
		id:        e.peer.GetPublicKey(),
		addresses: e.peer.GetNetBirdIPs(),
		dnsName:   e.peer.GetFqdn(),
		hostName:  e.peer.GetHostName(),
	}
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
	return netbirdPeerEntry{peer: peer}.identity().name()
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
