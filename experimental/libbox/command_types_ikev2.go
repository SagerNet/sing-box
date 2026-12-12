package libbox

import (
	"github.com/sagernet/sing-box/daemon"
)

type IKEv2StatusUpdate struct {
	endpoints []*IKEv2EndpointStatus
}

func (u *IKEv2StatusUpdate) Endpoints() IKEv2EndpointStatusIterator {
	return newIterator(u.endpoints)
}

type IKEv2EndpointStatusIterator interface {
	Next() *IKEv2EndpointStatus
	HasNext() bool
}

type IKEv2EndpointStatus struct {
	EndpointTag string
	State       string
	StateText   string
	Error       string
	LastError   string
	TunnelInfo  *IKEv2TunnelInfo
}

type IKEv2TunnelInfo struct {
	Server         string
	Transport      string
	LocalAddress   string
	RemoteAddress  string
	ipv4           []string
	ipv6           []string
	dns            []string
	MTU            int32
	ConnectedSince int64
}

func (i *IKEv2TunnelInfo) IPv4() StringIterator {
	return newIterator(i.ipv4)
}

func (i *IKEv2TunnelInfo) IPv6() StringIterator {
	return newIterator(i.ipv6)
}

func (i *IKEv2TunnelInfo) DNS() StringIterator {
	return newIterator(i.dns)
}

type IKEv2StatusHandler interface {
	OnStatusUpdate(status *IKEv2StatusUpdate)
	OnError(message string)
}

type IKEv2StatusSubscription struct {
	streamSession
}

func ikev2EndpointStatusFromGRPC(status *daemon.IKEv2EndpointStatus) *IKEv2EndpointStatus {
	result := &IKEv2EndpointStatus{
		EndpointTag: status.EndpointTag,
		State:       status.State,
		StateText:   status.StateText,
		Error:       status.Error,
		LastError:   status.LastError,
	}
	if status.TunnelInfo != nil {
		result.TunnelInfo = &IKEv2TunnelInfo{
			Server:         status.TunnelInfo.Server,
			Transport:      status.TunnelInfo.Transport,
			LocalAddress:   status.TunnelInfo.LocalAddress,
			RemoteAddress:  status.TunnelInfo.RemoteAddress,
			ipv4:           status.TunnelInfo.Ipv4,
			ipv6:           status.TunnelInfo.Ipv6,
			dns:            status.TunnelInfo.Dns,
			MTU:            int32(status.TunnelInfo.Mtu),
			ConnectedSince: status.TunnelInfo.ConnectedSince,
		}
	}
	return result
}
