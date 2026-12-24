//go:build with_netbird

package netbird

import (
	"context"
	"net/netip"
	"strings"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-netbird"
	"github.com/sagernet/sing-netbird/control"
	"github.com/sagernet/sing-netbird/key"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
)

var _ adapter.NetBirdEndpoint = (*Endpoint)(nil)

func (e *Endpoint) SubscribeNetBirdStatus(ctx context.Context, fn func(*adapter.NetBirdStatus) error) error {
	for {
		snapshot := e.client.Snapshot()
		err := fn(e.convertStatus(snapshot))
		if err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-snapshot.Changed:
		}
	}
}

func (e *Endpoint) SetNetBirdExitNode(ctx context.Context, selection adapter.NetBirdExitSelection) error {
	var exit netbird.ExitSelection
	switch selection.Mode {
	case adapter.NetBirdExitDefault:
		exit.Mode = netbird.ExitDefault
	case adapter.NetBirdExitDisabled:
		exit.Mode = netbird.ExitDisabled
	case adapter.NetBirdExitNetwork:
		exit.Mode = netbird.ExitNetwork
		exit.Name = selection.NetworkID
	case adapter.NetBirdExitPeer:
		peerKey, err := key.ParsePublic(selection.PublicKey)
		if err != nil {
			return E.Cause(err, "parse public key")
		}
		exit.Mode = netbird.ExitPeer
		exit.Peer = peerKey
	default:
		return E.New("unknown exit node mode: ", selection.Mode)
	}
	return e.client.SetExitNode(ctx, exit)
}

func (e *Endpoint) SetNetBirdNetworks(ctx context.Context, networkIDs []string, enabled bool) error {
	return e.client.SetNetworks(ctx, networkIDs, enabled)
}

func (e *Endpoint) Login(ctx context.Context) error {
	return e.client.Login(ctx)
}

func (e *Endpoint) Logout(ctx context.Context) error {
	err := e.client.Logout(ctx)
	if err != nil {
		return E.Cause(err, "netbird logout")
	}
	return nil
}

func (e *Endpoint) convertStatus(snapshot *netbird.Snapshot) *adapter.NetBirdStatus {
	result := &adapter.NetBirdStatus{VPN: e.vpnStatus(snapshot)}
	if snapshot.Suspended {
		return result
	}
	result.Registered = snapshot.Registered
	result.ExitNode = e.convertExitStatus(snapshot)
	result.ExitNodes = common.Map(snapshot.ExitNodes(), convertNetwork)
	result.Networks = common.Map(snapshot.Networks(), convertNetwork)
	network := snapshot.Network
	if network == nil {
		return result
	}
	result.Self = &adapter.NetBirdPeer{
		PublicKey: network.Self.Key.String(),
		HostName:  hostNameFromFQDN(network.Self.FQDN),
		FQDN:      network.Self.FQDN,
		NetBirdIPs: common.Map(network.Self.Addresses(), func(prefix netip.Prefix) string {
			return prefix.Addr().String()
		}),
	}
	exitNodePeers := make(map[string]bool)
	for _, exitNode := range result.ExitNodes {
		for _, route := range exitNode.Routes {
			for _, publicKey := range route.Peers {
				exitNodePeers[publicKey] = true
			}
		}
	}
	for _, peer := range network.Peers {
		if peer.Key == network.Self.Key {
			continue
		}
		peerStatus := e.convertPeer(snapshot, peer)
		peerStatus.ExitNodeOption = exitNodePeers[peerStatus.PublicKey]
		peerStatus.ExitNode = common.Any([]*adapter.NetBirdActiveExitNode{result.ExitNode.IPv4, result.ExitNode.IPv6}, func(active *adapter.NetBirdActiveExitNode) bool {
			return active != nil && active.PublicKey == peerStatus.PublicKey
		})
		result.Peers = append(result.Peers, peerStatus)
	}
	for _, peer := range network.OfflinePeers {
		peerStatus := e.convertPeer(snapshot, peer)
		peerStatus.Connection = netbird.ConnectionDisconnected.String()
		peerStatus.Expired = true
		result.Peers = append(result.Peers, peerStatus)
	}
	return result
}

func (e *Endpoint) convertExitStatus(snapshot *netbird.Snapshot) adapter.NetBirdExitStatus {
	result := adapter.NetBirdExitStatus{
		DefaultExitNode: e.exitNode,
		IPv4:            convertActiveExitNode(snapshot.ActiveExitNode(false)),
		IPv6:            convertActiveExitNode(snapshot.ActiveExitNode(true)),
		Error:           snapshot.ExitProblem(),
	}
	switch selection := snapshot.ExitSelection; selection.Mode {
	case netbird.ExitDefault:
		result.Selection.Mode = adapter.NetBirdExitDefault
	case netbird.ExitDisabled:
		result.Selection.Mode = adapter.NetBirdExitDisabled
	case netbird.ExitNetwork:
		result.Selection.Mode = adapter.NetBirdExitNetwork
		result.Selection.NetworkID = selection.Name
	case netbird.ExitPeer:
		result.Selection.Mode = adapter.NetBirdExitPeer
		result.Selection.PublicKey = selection.Peer.String()
	}
	return result
}

func convertActiveExitNode(networkID string, peer key.Public, active bool) *adapter.NetBirdActiveExitNode {
	if !active {
		return nil
	}
	return &adapter.NetBirdActiveExitNode{NetworkID: networkID, PublicKey: peer.String()}
}

func convertNetwork(network netbird.Network) *adapter.NetBirdNetwork {
	return &adapter.NetBirdNetwork{
		ID:      network.ID,
		Enabled: network.Selected,
		Routes: common.Map(network.Routes, func(route netbird.NetworkRoute) *adapter.NetBirdNetworkRoute {
			result := &adapter.NetBirdNetworkRoute{
				Domains:   route.Domains,
				Addresses: common.Map(route.Addresses, netip.Prefix.String),
				Peers:     common.Map(route.Peers, key.Public.String),
			}
			if route.Prefix.IsValid() {
				result.Prefix = route.Prefix.String()
			}
			if !route.ActivePeer.IsZero() {
				result.ActivePeer = route.ActivePeer.String()
			}
			return result
		}),
	}
}

func (e *Endpoint) convertPeer(snapshot *netbird.Snapshot, peer *control.RemotePeer) *adapter.NetBirdPeer {
	stats := e.client.Stats(peer.Key)
	connection := snapshot.PeerConnection(peer.Key)
	result := &adapter.NetBirdPeer{
		PublicKey:    peer.Key.String(),
		HostName:     hostNameFromFQDN(peer.FQDN),
		FQDN:         peer.FQDN,
		AgentVersion: peer.AgentVersion,
		NetBirdIPs: common.Map(common.Filter(peer.AllowedIPs, netip.Prefix.IsSingleIP), func(prefix netip.Prefix) string {
			return prefix.Addr().Unmap().String()
		}),
		Connection:  connection.State.String(),
		Relayed:     connection.Relayed,
		RelayServer: connection.RelayServer,
		RxBytes:     stats.RxBytes,
		TxBytes:     stats.TxBytes,
	}
	if connection.Endpoint.IsValid() {
		result.Endpoint = connection.Endpoint.String()
	}
	return result
}

func hostNameFromFQDN(fqdn string) string {
	hostName, _, _ := strings.Cut(strings.TrimSuffix(fqdn, "."), ".")
	return hostName
}
