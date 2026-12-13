package libbox

import "github.com/sagernet/sing-box/daemon"

type TailscaleStatusUpdate struct {
	Endpoints []TailscaleEndpointStatus
}

type TailscaleEndpointStatus struct {
	EndpointTag        string
	BackendState       string
	StateText          string
	AuthURL            string
	NetworkName        string
	MagicDNSSuffix     string
	HasLocalPeer       bool
	LocalPeer          TailscalePeer
	HasExitNode        bool
	ExitNode           TailscalePeer
	KeyAuth            bool
	CanShareFiles      bool
	WaitingFileCount   int32
	ReceivingFileCount int32
	UnreadFileCount    int32
	UserGroups         []TailscaleUserGroup
}

type TailscaleUserGroup struct {
	UserID        int64
	LoginName     string
	DisplayName   string
	ProfilePicURL string
	Peers         []TailscalePeer
}

type TailscalePeer struct {
	StableID        string
	HostName        string
	DNSName         string
	OS              string
	TailscaleIPs    []string
	SSHHostKeys     []string
	Online          bool
	ExitNode        bool
	ExitNodeOption  bool
	ShareeNode      bool
	Expired         bool
	Active          bool
	CanReceiveFiles bool
	RxBytes         int64
	TxBytes         int64
	KeyExpiry       int64
	LastSeen        int64
}

type TailscaleStatusHandler interface {
	OnStatusUpdate(status TailscaleStatusUpdate)
	OnError(message string)
}

type TailscaleStatusSubscription struct {
	streamSession
}

func tailscaleStatusUpdateFromGRPC(update *daemon.TailscaleStatusUpdate) TailscaleStatusUpdate {
	endpoints := make([]TailscaleEndpointStatus, len(update.Endpoints))
	for i, endpoint := range update.Endpoints {
		endpoints[i] = tailscaleEndpointStatusFromGRPC(endpoint)
	}
	return TailscaleStatusUpdate{Endpoints: endpoints}
}

func tailscaleEndpointStatusFromGRPC(status *daemon.TailscaleEndpointStatus) TailscaleEndpointStatus {
	userGroups := make([]TailscaleUserGroup, len(status.UserGroups))
	for i, group := range status.UserGroups {
		userGroups[i] = tailscaleUserGroupFromGRPC(group)
	}
	result := TailscaleEndpointStatus{
		EndpointTag:        status.EndpointTag,
		BackendState:       status.BackendState,
		StateText:          status.StateText,
		AuthURL:            status.AuthURL,
		NetworkName:        status.NetworkName,
		MagicDNSSuffix:     status.MagicDNSSuffix,
		KeyAuth:            status.GetKeyAuth(),
		CanShareFiles:      status.CanShareFiles,
		WaitingFileCount:   status.WaitingFileCount,
		ReceivingFileCount: status.ReceivingFileCount,
		UnreadFileCount:    status.UnreadFileCount,
		UserGroups:         userGroups,
	}
	if status.Self != nil {
		result.HasLocalPeer = true
		result.LocalPeer = tailscalePeerFromGRPC(status.Self)
	}
	if status.ExitNode != nil {
		result.HasExitNode = true
		result.ExitNode = tailscalePeerFromGRPC(status.ExitNode)
	}
	return result
}

func tailscaleUserGroupFromGRPC(group *daemon.TailscaleUserGroup) TailscaleUserGroup {
	peers := make([]TailscalePeer, len(group.Peers))
	for i, peer := range group.Peers {
		peers[i] = tailscalePeerFromGRPC(peer)
	}
	return TailscaleUserGroup{
		UserID:        group.UserID,
		LoginName:     group.LoginName,
		DisplayName:   group.DisplayName,
		ProfilePicURL: group.ProfilePicURL,
		Peers:         peers,
	}
}

func tailscalePeerFromGRPC(peer *daemon.TailscalePeer) TailscalePeer {
	return TailscalePeer{
		StableID:        peer.StableID,
		HostName:        peer.HostName,
		DNSName:         peer.DnsName,
		OS:              peer.Os,
		TailscaleIPs:    peer.TailscaleIPs,
		SSHHostKeys:     peer.SshHostKeys,
		Online:          peer.Online,
		ExitNode:        peer.ExitNode,
		ExitNodeOption:  peer.ExitNodeOption,
		ShareeNode:      peer.ShareeNode,
		Expired:         peer.Expired,
		Active:          peer.Active,
		CanReceiveFiles: peer.CanReceiveFiles,
		RxBytes:         peer.RxBytes,
		TxBytes:         peer.TxBytes,
		KeyExpiry:       peer.KeyExpiry,
		LastSeen:        peer.LastSeen,
	}
}
