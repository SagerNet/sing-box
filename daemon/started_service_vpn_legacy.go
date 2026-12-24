package daemon

import (
	"context"
	"net/netip"
	"slices"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/locale"
	"github.com/sagernet/sing/common"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

func (s *StartedService) SubscribeOpenConnectStatus(_ *emptypb.Empty, server grpc.ServerStreamingServer[OpenConnectStatusUpdate]) error {
	return subscribeVPNStatus(s, server.Context(), C.TypeOpenConnect, legacyOpenConnectStatus, func(endpoints []*OpenConnectEndpointStatus) error {
		return server.Send(&OpenConnectStatusUpdate{Endpoints: endpoints})
	})
}

func legacyOpenConnectStatus(endpoint adapter.VPNEndpoint, selectedLocale *locale.Locale) *OpenConnectEndpointStatus {
	current := endpoint.VPNStatus()
	state := current.State()
	result := &OpenConnectEndpointStatus{
		EndpointTag: endpoint.Tag(),
		State:       state,
		StateText:   selectedLocale.VPNStateText(state),
		Error:       current.Error,
	}
	if state == adapter.VPNStateAuthPending {
		pending := current.AuthChallenge
		challenge := &OpenConnectAuthChallenge{
			Id: pending.ID, Banner: pending.Banner, Message: pending.Message, Error: pending.Error,
		}
		if pending.Form != nil {
			challenge.Challenge = &OpenConnectAuthChallenge_Form{Form: vpnAuthFormToProto(pending.Form, selectedLocale)}
		} else if browser := pending.Browser; browser != nil {
			request := &OpenConnectBrowserRequest{Url: browser.URL, CacheID: browser.CacheID}
			switch {
			case browser.Callback != nil:
				request.CallbackURLPrefixes = browser.Callback.Prefixes
			case browser.Cookies != nil:
				request.FinalURL = browser.Cookies.FinalURL
				request.CookieNames = browser.Cookies.Names
				request.EarlyCookieNames = browser.Cookies.EarlyNames
			case browser.Headers != nil:
				request.HeaderNames = slices.Concat(browser.Headers.Required, browser.Headers.Alternatives)
			}
			challenge.Challenge = &OpenConnectAuthChallenge_Browser{Browser: request}
		}
		result.AuthChallenge = challenge
	}
	if state == adapter.VPNStateConnected {
		info := current.TunnelInfo
		result.TunnelInfo = &OpenConnectTunnelInfo{
			Server: info.Server, Flavor: info.Flavor, Transport: info.Transport,
			Ipv4: common.Map(info.IPv4, netip.Prefix.String), Ipv6: common.Map(info.IPv6, netip.Prefix.String),
			Dns: common.Map(info.DNS, netip.Addr.String), Mtu: info.MTU,
		}
		if !info.ConnectedSince.IsZero() {
			result.TunnelInfo.ConnectedSince = info.ConnectedSince.Unix()
		}
	}
	return result
}

func (s *StartedService) SubmitOpenConnectAuthResponse(ctx context.Context, request *VPNAuthResponseSubmission) (*emptypb.Empty, error) {
	return s.SubmitVPNAuthResponse(ctx, request)
}

func (s *StartedService) CancelOpenConnectAuthChallenge(ctx context.Context, request *VPNAuthTarget) (*emptypb.Empty, error) {
	return s.CancelVPNAuthChallenge(ctx, request)
}

func (s *StartedService) SubscribeOpenVPNStatus(_ *emptypb.Empty, server grpc.ServerStreamingServer[OpenVPNStatusUpdate]) error {
	return subscribeVPNStatus(s, server.Context(), C.TypeOpenVPNClient, legacyOpenVPNStatus, func(endpoints []*OpenVPNEndpointStatus) error {
		return server.Send(&OpenVPNStatusUpdate{Endpoints: endpoints})
	})
}

func legacyOpenVPNStatus(provider adapter.VPNEndpoint, selectedLocale *locale.Locale) *OpenVPNEndpointStatus {
	endpoint := vpnEndpointStatusToProto(provider.Tag(), provider.Type(), provider.VPNStatus(), selectedLocale)
	result := &OpenVPNEndpointStatus{
		EndpointTag: endpoint.EndpointTag,
		State:       endpoint.State,
		StateText:   endpoint.StateText,
		Error:       endpoint.Error,
	}
	if pending := endpoint.AuthChallenge; pending != nil {
		challenge := &OpenVPNChallenge{
			Id:            pending.Id,
			Username:      pending.Username,
			Message:       pending.Message,
			Url:           pending.GetOpenURL(),
			PreviousError: pending.Error,
			Deadline:      pending.Deadline,
		}
		switch {
		case challenge.Url != "":
			challenge.Kind = "open-url"
		case pending.GetForm() != nil:
			challenge.Kind = "secret"
			for _, field := range pending.GetForm().Fields {
				switch field.SubmissionKey {
				case C.VPNFieldUsername:
					challenge.Kind = "credentials"
					challenge.Username = field.Value
				case C.VPNFieldSecret:
					challenge.SecretMessage = field.Label
					challenge.Echo = field.Kind == C.VPNFieldKindText
				}
			}
		default:
			challenge.Kind = "message"
		}
		result.Challenge = challenge
	}
	if info := endpoint.TunnelInfo; info != nil {
		result.TunnelInfo = &OpenVPNTunnelInfo{
			Server: info.Server, Network: info.Network, Cipher: info.Cipher,
			Ipv4: info.Ipv4, Ipv6: info.Ipv6, Dns: info.Dns, Mtu: info.Mtu, ConnectedSince: info.ConnectedSince,
		}
	}
	return result
}

func (s *StartedService) SubmitOpenVPNChallengeResponse(ctx context.Context, request *OpenVPNChallengeSubmission) (*emptypb.Empty, error) {
	return s.SubmitVPNAuthResponse(ctx, &VPNAuthResponseSubmission{
		EndpointTag: request.EndpointTag,
		ChallengeID: request.ChallengeID,
		Response: &VPNAuthResponseSubmission_Form{Form: &VPNAuthFormResponse{Values: map[string]string{
			C.VPNFieldUsername: request.Username,
			C.VPNFieldPassword: request.Password,
			C.VPNFieldSecret:   request.Secret,
		}}},
	})
}

func (s *StartedService) CancelOpenVPNChallenge(ctx context.Context, request *VPNAuthTarget) (*emptypb.Empty, error) {
	return s.CancelVPNAuthChallenge(ctx, request)
}

type legacyVPNAuthCanceler interface {
	adapter.VPNEndpoint
	CancelAuthChallenge(challengeID string) error
}

func (s *StartedService) CancelVPNAuthChallenge(ctx context.Context, request *VPNAuthTarget) (*emptypb.Empty, error) {
	endpoint, err := vpnAuthEndpoint[legacyVPNAuthCanceler](ctx, s, request.EndpointTag)
	if err != nil {
		return nil, err
	}
	return vpnAuthResult(endpoint.CancelAuthChallenge(request.ChallengeID))
}
