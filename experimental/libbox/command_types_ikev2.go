package libbox

import (
	"github.com/sagernet/sing-box/daemon"
)

type IKEv2StatusUpdate struct {
	Endpoints []IKEv2EndpointStatus
}

type IKEv2EndpointStatus struct {
	EndpointTag   string
	State         string
	StateText     string
	Error         string
	LastError     string
	HasTunnelInfo bool
	TunnelInfo    IKEv2TunnelInfo
}

type IKEv2TunnelInfo struct {
	Server         string
	Transport      string
	LocalAddress   string
	RemoteAddress  string
	IPv4           []string
	IPv6           []string
	DNS            []string
	MTU            int32
	ConnectedSince int64
}

type IKEv2StatusHandler interface {
	OnStatusUpdate(status IKEv2StatusUpdate)
	OnError(message string)
}

type IKEv2StatusSubscription struct {
	streamSession
}

func ikev2EndpointStatusFromGRPC(status *daemon.IKEv2EndpointStatus) IKEv2EndpointStatus {
	result := IKEv2EndpointStatus{
		EndpointTag: status.EndpointTag,
		State:       status.State,
		StateText:   status.StateText,
		Error:       status.Error,
		LastError:   status.LastError,
	}
	if status.TunnelInfo != nil {
		result.HasTunnelInfo = true
		result.TunnelInfo = IKEv2TunnelInfo{
			Server:         status.TunnelInfo.Server,
			Transport:      status.TunnelInfo.Transport,
			LocalAddress:   status.TunnelInfo.LocalAddress,
			RemoteAddress:  status.TunnelInfo.RemoteAddress,
			IPv4:           status.TunnelInfo.Ipv4,
			IPv6:           status.TunnelInfo.Ipv6,
			DNS:            status.TunnelInfo.Dns,
			MTU:            int32(status.TunnelInfo.Mtu),
			ConnectedSince: status.TunnelInfo.ConnectedSince,
		}
	}
	return result
}
