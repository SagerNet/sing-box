package libbox

import (
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing/common"
)

type OpenVPNStatusUpdate struct {
	Endpoints []OpenVPNEndpointStatus
}

type OpenVPNEndpointStatus struct {
	EndpointTag   string
	State         string
	StateText     string
	HasChallenge  bool
	Challenge     OpenVPNChallenge
	Error         string
	HasTunnelInfo bool
	TunnelInfo    OpenVPNTunnelInfo
}

type OpenVPNTunnelInfo struct {
	Server         string
	Network        string
	Cipher         string
	IPv4           []string
	IPv6           []string
	DNS            []string
	MTU            int32
	ConnectedSince int64
}

type OpenVPNChallenge struct {
	ID            string
	Kind          string
	Username      string
	Message       string
	URL           string
	SecretMessage string
	Echo          bool
	PreviousError string
	Deadline      int64
}

type OpenVPNChallengeResponse struct {
	Username string
	Password string
	Secret   string
}

type OpenVPNStatusHandler interface {
	OnStatusUpdate(status OpenVPNStatusUpdate)
	OnError(message string)
}

type OpenVPNStatusSubscription struct {
	streamSession
}

func openVPNStatusUpdateFromGRPC(update *daemon.OpenVPNStatusUpdate) OpenVPNStatusUpdate {
	return OpenVPNStatusUpdate{
		Endpoints: common.Map(update.Endpoints, openVPNEndpointStatusFromGRPC),
	}
}

func openVPNEndpointStatusFromGRPC(status *daemon.OpenVPNEndpointStatus) OpenVPNEndpointStatus {
	result := OpenVPNEndpointStatus{
		EndpointTag: status.EndpointTag,
		State:       status.State,
		StateText:   status.StateText,
		Error:       status.Error,
	}
	if status.Challenge != nil {
		result.HasChallenge = true
		result.Challenge = OpenVPNChallenge{
			ID:            status.Challenge.Id,
			Kind:          status.Challenge.Kind,
			Username:      status.Challenge.Username,
			Message:       status.Challenge.Message,
			URL:           status.Challenge.Url,
			SecretMessage: status.Challenge.SecretMessage,
			Echo:          status.Challenge.Echo,
			PreviousError: status.Challenge.PreviousError,
			Deadline:      status.Challenge.Deadline,
		}
	}
	if status.TunnelInfo != nil {
		result.HasTunnelInfo = true
		result.TunnelInfo = OpenVPNTunnelInfo{
			Server:         status.TunnelInfo.Server,
			Network:        status.TunnelInfo.Network,
			Cipher:         status.TunnelInfo.Cipher,
			IPv4:           status.TunnelInfo.Ipv4,
			IPv6:           status.TunnelInfo.Ipv6,
			DNS:            status.TunnelInfo.Dns,
			MTU:            int32(status.TunnelInfo.Mtu),
			ConnectedSince: status.TunnelInfo.ConnectedSince,
		}
	}
	return result
}
