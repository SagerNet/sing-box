//go:build with_tailscale

package tailscale

import (
	"context"
	"maps"
	"net/netip"
	"slices"
	"strings"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-tailscale"
	"github.com/sagernet/sing-tailscale/control"
	"github.com/sagernet/sing/common"
)

var _ adapter.TailscaleEndpoint = (*Endpoint)(nil)

func (t *Endpoint) SubscribeTailscaleStatus(ctx context.Context, fn func(*adapter.TailscaleEndpointStatus)) error {
	for {
		snapshot := t.client.Snapshot()
		taildropChanged := t.taildrop.statusChanged()
		fn(t.convertStatus(snapshot))
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-snapshot.Changed:
		case <-taildropChanged:
		}
	}
}

func (t *Endpoint) convertStatus(snapshot *tailscale.Snapshot) *adapter.TailscaleEndpointStatus {
	if snapshot.State == tailscale.StateStopped {
		return &adapter.TailscaleEndpointStatus{BackendState: snapshot.State}
	}
	result := &adapter.TailscaleEndpointStatus{
		BackendState: snapshot.State,
		AuthURL:      snapshot.AuthURL,
		KeyAuth:      t.keyAuth,
	}
	result.WaitingFileCount, result.ReceivingFileCount, result.UnreadFileCount = t.taildrop.fileCounts()
	network := snapshot.Network
	if network == nil {
		return result
	}
	result.NetworkName = network.Domain
	result.MagicDNSSuffix = snapshot.DNS.Suffix
	result.CertDomains = t.client.CertificateDomains()
	canShareFiles, taildropTargets := taildropTargets(snapshot)
	result.CanShareFiles = canShareFiles
	result.Self = t.convertPeer(snapshot, network.Self)
	result.Self.Online = snapshot.Online
	peers := slices.SortedFunc(maps.Values(network.Peers), func(a, b *control.Node) int {
		return strings.Compare(a.Name, b.Name)
	})
	groupIndex := make(map[int64]*adapter.TailscaleUserGroup)
	for _, peer := range peers {
		group, loaded := groupIndex[peer.User]
		if !loaded {
			group = &adapter.TailscaleUserGroup{UserID: peer.User}
			if profile, hasProfile := network.UserProfiles[peer.User]; hasProfile {
				group.LoginName = profile.LoginName
				group.DisplayName = profile.DisplayName
				group.ProfilePicURL = profile.ProfilePicURL
			}
			groupIndex[peer.User] = group
			result.UserGroups = append(result.UserGroups, group)
		}
		status := t.convertPeer(snapshot, peer)
		status.CanReceiveFiles = taildropTargets[peer.StableID]
		group.Peers = append(group.Peers, status)
		if status.ExitNode {
			result.ExitNode = status
		}
	}
	for _, group := range result.UserGroups {
		slices.SortStableFunc(group.Peers, func(a, b *adapter.TailscalePeer) int {
			if a.Online != b.Online {
				if a.Online {
					return -1
				}
				return 1
			}
			return 0
		})
	}
	return result
}

func (t *Endpoint) convertPeer(snapshot *tailscale.Snapshot, node *control.Node) *adapter.TailscalePeer {
	stats := t.client.Stats(node.Key)
	peer := &adapter.TailscalePeer{
		StableID: node.StableID,
		HostName: node.Hostinfo.Hostname,
		DNSName:  node.Name,
		OS:       node.Hostinfo.OS,
		TailscaleIPs: common.Map(node.Addresses, func(prefix netip.Prefix) string {
			return prefix.Addr().String()
		}),
		SSHHostKeys:    node.Hostinfo.SSHHostKeys,
		Online:         node.Online != nil && *node.Online,
		ExitNode:       node == snapshot.ExitNode,
		ExitNodeOption: node.ExitNodeOption(),
		ShareeNode:     node.Hostinfo.ShareeNode,
		Expired:        node.Expired,
		Active:         stats.Active,
		RxBytes:        stats.RxBytes,
		TxBytes:        stats.TxBytes,
		UserID:         node.User,
	}
	if !node.KeyExpiry.IsZero() {
		peer.KeyExpiry = node.KeyExpiry.Unix()
	}
	if node.LastSeen != nil {
		peer.LastSeen = node.LastSeen.Unix()
	}
	return peer
}
