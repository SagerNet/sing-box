package libbox

import (
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing/common"
)

const (
	NetBirdExitNodeDefault  = adapter.NetBirdExitDefault
	NetBirdExitNodeDisabled = adapter.NetBirdExitDisabled
	NetBirdExitNodeNetwork  = adapter.NetBirdExitNetwork
	NetBirdExitNodePeer     = adapter.NetBirdExitPeer
)

type NetBirdEndpointStatus struct {
	Status       VPNEndpointStatus
	Registered   bool
	HasLocalPeer bool
	LocalPeer    NetBirdPeer
	Peers        []NetBirdPeer
	ExitNode     NetBirdExitNodeStatus
	ExitNodes    []NetBirdNetwork
	Networks     []NetBirdNetwork
}

type NetBirdPeer struct {
	PublicKey      string
	HostName       string
	FQDN           string
	AgentVersion   string
	NetBirdIPs     []string
	Connection     string
	Relayed        bool
	Endpoint       string
	RelayServer    string
	Expired        bool
	ExitNode       bool
	ExitNodeOption bool
	RxBytes        int64
	TxBytes        int64
}

type NetBirdExitNodeSelection struct {
	Mode      string
	NetworkID string
	PublicKey string
}

type NetBirdExitNodeStatus struct {
	Selection       NetBirdExitNodeSelection
	DefaultExitNode string
	HasIPv4         bool
	IPv4            NetBirdActiveExitNode
	HasIPv6         bool
	IPv6            NetBirdActiveExitNode
	Error           string
}

type NetBirdActiveExitNode struct {
	NetworkID string
	PublicKey string
}

type NetBirdNetwork struct {
	ID      string
	Enabled bool
	Routes  []NetBirdNetworkRoute
}

type NetBirdNetworkRoute struct {
	Prefix     string
	Domains    []string
	Addresses  []string
	Peers      []string
	ActivePeer string
}

type NetBirdStatusHandler interface {
	OnStatusUpdate(status NetBirdEndpointStatus)
	OnError(message string)
}

type NetBirdStatusSubscription struct {
	streamSession
}

func netbirdEndpointStatusFromGRPC(status *daemon.NetBirdEndpointStatus) NetBirdEndpointStatus {
	exitNode := status.GetExitNode()
	result := NetBirdEndpointStatus{
		Status:     vpnEndpointStatusFromGRPC(status.Status),
		Registered: status.Registered,
		Peers:      common.Map(status.Peers, netbirdPeerFromGRPC),
		ExitNode: NetBirdExitNodeStatus{
			Selection: NetBirdExitNodeSelection{
				Mode:      exitNode.GetSelection().GetMode(),
				NetworkID: exitNode.GetSelection().GetNetworkID(),
				PublicKey: exitNode.GetSelection().GetPublicKey(),
			},
			DefaultExitNode: exitNode.GetDefaultExitNode(),
			Error:           exitNode.GetError(),
		},
		ExitNodes: common.Map(status.ExitNodes, netbirdNetworkFromGRPC),
		Networks:  common.Map(status.Networks, netbirdNetworkFromGRPC),
	}
	if status.Self != nil {
		result.HasLocalPeer = true
		result.LocalPeer = netbirdPeerFromGRPC(status.Self)
	}
	if active := exitNode.GetIpv4(); active != nil {
		result.ExitNode.HasIPv4 = true
		result.ExitNode.IPv4 = NetBirdActiveExitNode{NetworkID: active.NetworkID, PublicKey: active.PublicKey}
	}
	if active := exitNode.GetIpv6(); active != nil {
		result.ExitNode.HasIPv6 = true
		result.ExitNode.IPv6 = NetBirdActiveExitNode{NetworkID: active.NetworkID, PublicKey: active.PublicKey}
	}
	return result
}

func netbirdNetworkFromGRPC(network *daemon.NetBirdNetwork) NetBirdNetwork {
	return NetBirdNetwork{
		ID:      network.Id,
		Enabled: network.Enabled,
		Routes: common.Map(network.Routes, func(route *daemon.NetBirdNetworkRoute) NetBirdNetworkRoute {
			return NetBirdNetworkRoute{
				Prefix:     route.Prefix,
				Domains:    route.Domains,
				Addresses:  route.Addresses,
				Peers:      route.Peers,
				ActivePeer: route.ActivePeer,
			}
		}),
	}
}

func netbirdPeerFromGRPC(peer *daemon.NetBirdPeer) NetBirdPeer {
	return NetBirdPeer{
		PublicKey:      peer.PublicKey,
		HostName:       peer.HostName,
		FQDN:           peer.Fqdn,
		AgentVersion:   peer.AgentVersion,
		NetBirdIPs:     peer.NetBirdIPs,
		Connection:     peer.Connection,
		Relayed:        peer.Relayed,
		Endpoint:       peer.Endpoint,
		RelayServer:    peer.RelayServer,
		Expired:        peer.Expired,
		ExitNode:       peer.ExitNode,
		ExitNodeOption: peer.ExitNodeOption,
		RxBytes:        peer.RxBytes,
		TxBytes:        peer.TxBytes,
	}
}
