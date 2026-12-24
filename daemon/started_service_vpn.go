package daemon

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/experimental/locale"
	"github.com/sagernet/sing/common"
	M "github.com/sagernet/sing/common/metadata"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

func (s *StartedService) SubscribeVPNStatus(_ *emptypb.Empty, server grpc.ServerStreamingServer[VPNStatusUpdate]) error {
	remote := isRemoteClient(server.Context())
	return subscribeVPNStatus(s, server.Context(), "", func(endpoint adapter.VPNEndpoint, selectedLocale *locale.Locale) *VPNEndpointStatus {
		return vpnEndpointStatusToProto(endpoint.Tag(), endpoint.Type(), endpoint.VPNStatus(), selectedLocale, remote)
	}, func(endpoints []*VPNEndpointStatus) error {
		return server.Send(&VPNStatusUpdate{Endpoints: endpoints})
	})
}

func isRemoteClient(ctx context.Context) bool {
	client, loaded := peer.FromContext(ctx)
	if !loaded || client.Addr == nil {
		return false
	}
	address := M.ParseSocksaddr(client.Addr.String()).Addr
	return address.IsValid() && !address.Unmap().IsLoopback()
}

func subscribeVPNStatus[T any](s *StartedService, ctx context.Context, endpointType string, convert func(adapter.VPNEndpoint, *locale.Locale) *T, send func([]*T) error) error {
	err := s.waitForStarted(ctx)
	if err != nil {
		return err
	}
	selectedLocale := locale.FromContext(ctx)
	return s.followInstance(ctx, func(ctx context.Context, instance *Instance) error {
		var sources []taggedStatusSource[*T]
		if instance != nil {
			for _, endpoint := range instance.endpointManager.Endpoints() {
				provider, loaded := endpoint.(adapter.VPNEndpoint)
				if !loaded || endpointType != "" && endpoint.Type() != endpointType {
					continue
				}
				sources = append(sources, taggedStatusSource[*T]{
					tag: endpoint.Tag(),
					subscribe: func(ctx context.Context, listener func(*T)) {
						for {
							updated := provider.StatusUpdated()
							listener(convert(provider, selectedLocale))
							select {
							case <-ctx.Done():
								return
							case <-updated:
							}
						}
					},
				})
			}
		}
		return streamTaggedStatus(ctx, sources, func(statuses map[string]*T) error {
			return send(common.Map(sources, func(source taggedStatusSource[*T]) *T {
				return statuses[source.tag]
			}))
		})
	})
}

func vpnEndpointStatusToProto(endpointTag string, endpointType string, current adapter.VPNStatus, selectedLocale *locale.Locale, remote bool) *VPNEndpointStatus {
	state := current.State()
	result := &VPNEndpointStatus{
		EndpointTag:  endpointTag,
		EndpointType: endpointType,
		ProtocolName: current.ProtocolName,
		State:        state,
		StateText:    selectedLocale.VPNStateText(state),
		Error:        current.Error,
		LastError:    current.LastError,
	}
	if state == adapter.VPNStateConnected {
		info := current.TunnelInfo
		tunnel := &VPNTunnelInfo{
			Server:     info.Server,
			Flavor:     info.Flavor,
			Transport:  info.Transport,
			Network:    info.Network,
			Cipher:     info.Cipher,
			AuthMethod: info.AuthMethod,
			Ipv4:       common.Map(info.IPv4, netip.Prefix.String),
			Ipv6:       common.Map(info.IPv6, netip.Prefix.String),
			Dns:        common.Map(info.DNS, netip.Addr.String),
			Mtu:        info.MTU,
		}
		if info.LocalAddress.IsValid() {
			tunnel.LocalAddress = info.LocalAddress.String()
		}
		if info.RemoteAddress.IsValid() {
			tunnel.RemoteAddress = info.RemoteAddress.String()
		}
		if !info.ConnectedSince.IsZero() {
			tunnel.ConnectedSince = info.ConnectedSince.Unix()
		}
		result.TunnelInfo = tunnel
	}
	if pending := current.AuthChallenge; pending != nil {
		challenge := &VPNAuthChallenge{
			Id: pending.ID, Banner: pending.Banner, Message: pending.Message, Error: pending.Error, Username: pending.Username,
			SupportsDeviceCode: pending.SupportsDeviceCode,
		}
		if !pending.Deadline.IsZero() {
			challenge.Deadline = pending.Deadline.Unix()
		}
		switch {
		case pending.Form != nil:
			challenge.Challenge = &VPNAuthChallenge_Form{Form: vpnAuthFormToProto(pending.Form, selectedLocale)}
		case pending.OpenURL != "":
			challenge.Challenge = &VPNAuthChallenge_OpenURL{OpenURL: pending.OpenURL}
		case pending.Browser != nil:
			browser := pending.Browser
			request := &VPNBrowserRequest{Url: browser.URL, StorageID: VPNBrowserStorageID(browser.CacheID, endpointTag)}
			switch {
			case browser.Callback != nil:
				request.Mode = &VPNBrowserRequest_Callback{Callback: &VPNBrowserCallback{Prefixes: browser.Callback.Prefixes}}
			case browser.Cookies != nil:
				request.Mode = &VPNBrowserRequest_Cookies{Cookies: &VPNBrowserCookies{
					FinalURL: browser.Cookies.FinalURL, Names: browser.Cookies.Names, EarlyNames: browser.Cookies.EarlyNames,
				}}
			case browser.Headers != nil:
				request.Mode = &VPNBrowserRequest_Headers{Headers: &VPNBrowserHeaders{
					Required: browser.Headers.Required, Alternatives: browser.Headers.Alternatives,
				}}
			}
			challenge.Challenge = &VPNAuthChallenge_Browser{Browser: request}
		case pending.LocalURL != "" || pending.SupportsDeviceCode:
			applyVPNLoginPage(challenge, pending, selectedLocale, remote)
		}
		result.AuthChallenge = challenge
	}
	return result
}

func applyVPNLoginPage(challenge *VPNAuthChallenge, pending *adapter.VPNAuthChallenge, selectedLocale *locale.Locale, remote bool) {
	if !remote {
		challenge.LocalURL = pending.LocalURL
	}
	switch code := pending.DeviceCode; {
	case code != nil:
		challenge.DeviceCode = &VPNDeviceCode{Url: code.URL, UserCode: code.UserCode, Deadline: code.Deadline.Unix()}
		challenge.Deadline = challenge.DeviceCode.Deadline
		challenge.Challenge = &VPNAuthChallenge_OpenURL{OpenURL: code.URL}
		if !strings.Contains(code.URL, code.UserCode) {
			challenge.Message = fmt.Sprintf(selectedLocale.VPNDeviceCodeMessage, code.UserCode)
		}
	case pending.LocalURL != "":
		challenge.Challenge = &VPNAuthChallenge_OpenURL{OpenURL: pending.LocalURL}
		if remote {
			challenge.Message = selectedLocale.VPNLocalLoginMessage
		}
	}
}

func VPNBrowserStorageID(cacheID, endpointTag string) string {
	if cacheID == "" {
		return endpointTag
	}
	return cacheID + ":" + endpointTag
}

func vpnAuthFormToProto(form *adapter.VPNAuthForm, selectedLocale *locale.Locale) *VPNAuthForm {
	return &VPNAuthForm{
		Fields: common.Map(form.Fields, func(field adapter.VPNAuthFormField) *VPNAuthFormField {
			if field.Label == "" {
				field.Label = selectedLocale.VPNFieldLabel(field.Name)
			}
			return &VPNAuthFormField{
				SubmissionKey: field.SubmissionKey,
				Name:          field.Name,
				Label:         field.Label,
				Kind:          field.Kind,
				Value:         field.Value,
				Options: common.Map(field.Options, func(choice adapter.VPNAuthFormChoice) *VPNAuthFormChoice {
					return &VPNAuthFormChoice{Value: choice.Value, Label: choice.Label}
				}),
			}
		}),
	}
}

func (s *StartedService) vpnAuthEndpoint(ctx context.Context, tag string) (adapter.VPNAuthEndpoint, error) {
	instance, err := s.WaitStartedInstance(ctx)
	if err != nil {
		return nil, err
	}
	endpoint, loaded := instance.endpointManager.Get(tag)
	if !loaded {
		return nil, status.Error(codes.NotFound, "endpoint not found: "+tag)
	}
	auth, loaded := endpoint.(adapter.VPNAuthEndpoint)
	if !loaded {
		return nil, status.Error(codes.InvalidArgument, "endpoint does not support the requested VPN authentication: "+tag)
	}
	return auth, nil
}

func (s *StartedService) SubmitVPNAuthResponse(ctx context.Context, request *VPNAuthResponseSubmission) (*emptypb.Empty, error) {
	endpoint, err := s.vpnAuthEndpoint(ctx, request.EndpointTag)
	if err != nil {
		return nil, err
	}
	var response adapter.VPNAuthResponse
	switch value := request.Response.(type) {
	case *VPNAuthResponseSubmission_Form:
		response.Form = &adapter.VPNAuthFormResponse{Values: value.Form.Values}
	case *VPNAuthResponseSubmission_DeviceCode:
		deviceEndpoint, loaded := endpoint.(adapter.VPNDeviceAuthEndpoint)
		if !loaded {
			return nil, status.Error(codes.InvalidArgument, "endpoint does not support device codes: "+request.EndpointTag)
		}
		return vpnAuthResult(deviceEndpoint.RequestDeviceCode(ctx, request.ChallengeID))
	case *VPNAuthResponseSubmission_Browser:
		response.Browser = &adapter.VPNBrowserResult{
			FinalURL: value.Browser.FinalURL,
			Cookies: common.Map(value.Browser.Cookies, func(cookie *VPNBrowserCookie) adapter.VPNBrowserCookie {
				return adapter.VPNBrowserCookie{Name: cookie.Name, Value: cookie.Value}
			}),
			Headers: common.Map(value.Browser.Headers, func(header *VPNBrowserHeader) adapter.VPNBrowserHeader {
				return adapter.VPNBrowserHeader{Name: header.Name, Values: header.Values}
			}),
		}
	}
	err = endpoint.CompleteAuthChallenge(request.ChallengeID, response)
	return vpnAuthResult(err)
}

func (s *StartedService) CancelVPNAuthChallenge(ctx context.Context, request *VPNAuthChallengeCancel) (*emptypb.Empty, error) {
	endpoint, err := s.vpnAuthEndpoint(ctx, request.EndpointTag)
	if err != nil {
		return nil, err
	}
	err = endpoint.CancelAuthChallenge(request.ChallengeID)
	return vpnAuthResult(err)
}

func vpnAuthResult(err error) (*emptypb.Empty, error) {
	if err == nil {
		return &emptypb.Empty{}, nil
	}
	if errors.Is(err, adapter.ErrNoPendingVPNAuthChallenge) {
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}
	return nil, err
}
