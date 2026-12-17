package vpnclient

import (
	"context"
	"slices"
	"strings"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/experimental/locale"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type legacyClient struct {
	client daemon.StartedServiceClient
}

type legacyStream struct {
	ctx       context.Context
	updates   chan legacyUpdate
	endpoints map[string][]*daemon.VPNEndpointStatus
}

type legacyUpdate struct {
	endpointType string
	endpoints    []*daemon.VPNEndpointStatus
	err          error
}

func (c *legacyClient) Subscribe(ctx context.Context) (Stream, error) {
	openConnect, err := c.client.SubscribeOpenConnectStatus(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, err
	}
	openVPN, err := c.client.SubscribeOpenVPNStatus(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, err
	}
	s := &legacyStream{
		ctx:       ctx,
		updates:   make(chan legacyUpdate),
		endpoints: make(map[string][]*daemon.VPNEndpointStatus),
	}
	selectedLocale := locale.FromContext(ctx)
	go s.receive(C.TypeOpenConnect, func() ([]*daemon.VPNEndpointStatus, error) {
		update, err := openConnect.Recv()
		return common.Map(update.GetEndpoints(), func(endpoint *daemon.OpenConnectEndpointStatus) *daemon.VPNEndpointStatus {
			return fromOpenConnect(endpoint, selectedLocale)
		}), err
	})
	go s.receive(C.TypeOpenVPNClient, func() ([]*daemon.VPNEndpointStatus, error) {
		update, err := openVPN.Recv()
		return common.Map(update.GetEndpoints(), func(endpoint *daemon.OpenVPNEndpointStatus) *daemon.VPNEndpointStatus {
			return fromOpenVPN(endpoint, selectedLocale)
		}), err
	})
	return s, nil
}

func (s *legacyStream) receive(endpointType string, recv func() ([]*daemon.VPNEndpointStatus, error)) {
	for {
		endpoints, err := recv()
		select {
		case <-s.ctx.Done():
			return
		case s.updates <- legacyUpdate{endpointType, endpoints, err}:
		}
		if err != nil {
			return
		}
	}
}

func (s *legacyStream) Recv() (*daemon.VPNStatusUpdate, error) {
	for {
		select {
		case <-s.ctx.Done():
			return nil, s.ctx.Err()
		case update := <-s.updates:
			if update.err != nil {
				return nil, update.err
			}
			s.endpoints[update.endpointType] = update.endpoints
			openConnect, haveOpenConnect := s.endpoints[C.TypeOpenConnect]
			openVPN, haveOpenVPN := s.endpoints[C.TypeOpenVPNClient]
			if haveOpenConnect && haveOpenVPN {
				return &daemon.VPNStatusUpdate{Endpoints: slices.Concat(openConnect, openVPN)}, nil
			}
		}
	}
}

func (c *legacyClient) Submit(ctx context.Context, endpointType string, request *daemon.VPNAuthResponseSubmission) error {
	var err error
	switch endpointType {
	case C.TypeOpenConnect:
		_, err = c.client.SubmitOpenConnectAuthResponse(ctx, request)
	case C.TypeOpenVPNClient:
		values := request.GetForm().GetValues()
		_, err = c.client.SubmitOpenVPNChallengeResponse(ctx, &daemon.OpenVPNChallengeSubmission{
			EndpointTag: request.EndpointTag, ChallengeID: request.ChallengeID,
			Username: values[C.VPNFieldUsername], Password: values[C.VPNFieldPassword], Secret: values[C.VPNFieldSecret],
		})
	default:
		return E.New("unsupported VPN endpoint type: ", endpointType)
	}
	return legacyAuthError(err)
}

func (c *legacyClient) Cancel(ctx context.Context, endpointType string, request *daemon.VPNAuthChallengeCancel) error {
	var err error
	switch endpointType {
	case C.TypeOpenConnect:
		_, err = c.client.CancelOpenConnectAuthChallenge(ctx, request)
	case C.TypeOpenVPNClient:
		_, err = c.client.CancelOpenVPNChallenge(ctx, request)
	default:
		return E.New("unsupported VPN endpoint type: ", endpointType)
	}
	return legacyAuthError(err)
}

func legacyAuthError(err error) error {
	if status.Code(err) == codes.Unknown {
		// API 4 returned the library's error text without a gRPC status code.
		message := status.Convert(err).Message()
		switch message {
		case "no pending openconnect authentication challenge", "no pending openvpn challenge":
			return status.Error(codes.FailedPrecondition, message)
		}
	}
	return err
}

func fromOpenConnect(endpoint *daemon.OpenConnectEndpointStatus, selectedLocale *locale.Locale) *daemon.VPNEndpointStatus {
	result := &daemon.VPNEndpointStatus{
		EndpointTag: endpoint.EndpointTag, EndpointType: C.TypeOpenConnect, ProtocolName: C.VPNOpenConnect,
		State: endpoint.State, StateText: endpoint.StateText, Error: endpoint.Error,
	}
	if pending := endpoint.AuthChallenge; pending != nil {
		challenge := &daemon.VPNAuthChallenge{Id: pending.Id, Banner: pending.Banner, Message: pending.Message, Error: pending.Error}
		switch request := pending.Challenge.(type) {
		case *daemon.OpenConnectAuthChallenge_Form:
			for _, field := range request.Form.Fields {
				if field.Label == "" {
					field.Label = selectedLocale.VPNFieldLabel(field.Name)
				}
				if len(field.Options) > 0 && !slices.ContainsFunc(field.Options, func(option *daemon.VPNAuthFormChoice) bool { return option.Value == field.Value }) {
					field.Value = field.Options[0].Value
				}
			}
			challenge.Challenge = &daemon.VPNAuthChallenge_Form{Form: request.Form}
		case *daemon.OpenConnectAuthChallenge_Browser:
			challenge.Challenge = &daemon.VPNAuthChallenge_Browser{Browser: fromOpenConnectBrowser(request.Browser, endpoint.EndpointTag)}
		}
		result.AuthChallenge = challenge
	}
	if info := endpoint.TunnelInfo; info != nil {
		result.TunnelInfo = &daemon.VPNTunnelInfo{
			Server: info.Server, Flavor: info.Flavor, Transport: info.Transport,
			Ipv4: info.Ipv4, Ipv6: info.Ipv6, Dns: info.Dns, Mtu: info.Mtu, ConnectedSince: info.ConnectedSince,
		}
	}
	return result
}

func fromOpenConnectBrowser(request *daemon.OpenConnectBrowserRequest, endpointTag string) *daemon.VPNBrowserRequest {
	browser := &daemon.VPNBrowserRequest{Url: request.Url, StorageID: daemon.VPNBrowserStorageID(request.CacheID, endpointTag)}
	switch {
	case len(request.CallbackURLPrefixes) > 0:
		browser.Mode = &daemon.VPNBrowserRequest_Callback{Callback: &daemon.VPNBrowserCallback{Prefixes: request.CallbackURLPrefixes}}
	case len(request.CookieNames) > 0:
		browser.Mode = &daemon.VPNBrowserRequest_Cookies{Cookies: &daemon.VPNBrowserCookies{FinalURL: request.FinalURL, Names: request.CookieNames, EarlyNames: request.EarlyCookieNames}}
	default:
		names := request.HeaderNames
		headers := &daemon.VPNBrowserHeaders{Required: names}
		// API 4 flattened GlobalProtect's required and alternative response headers.
		if slices.EqualFunc(names, []string{"saml-username", "prelogin-cookie", "portal-userauthcookie"}, strings.EqualFold) {
			headers.Required, headers.Alternatives = names[:1:1], names[1:]
		}
		browser.Mode = &daemon.VPNBrowserRequest_Headers{Headers: headers}
	}
	return browser
}

func fromOpenVPN(endpoint *daemon.OpenVPNEndpointStatus, selectedLocale *locale.Locale) *daemon.VPNEndpointStatus {
	result := &daemon.VPNEndpointStatus{
		EndpointTag: endpoint.EndpointTag, EndpointType: C.TypeOpenVPNClient, ProtocolName: C.VPNOpenVPN,
		State: endpoint.State, StateText: endpoint.StateText, Error: endpoint.Error,
	}
	if pending := endpoint.Challenge; pending != nil {
		challenge := &daemon.VPNAuthChallenge{
			Id: pending.Id, Message: pending.Message, Error: pending.PreviousError, Deadline: pending.Deadline,
		}
		switch pending.Kind {
		case "credentials", "secret":
			form := &daemon.VPNAuthForm{}
			if pending.Kind == "credentials" {
				form.Fields = []*daemon.VPNAuthFormField{
					{SubmissionKey: C.VPNFieldUsername, Name: C.VPNFieldUsername, Label: selectedLocale.VPNFieldLabel(C.VPNFieldUsername), Kind: C.VPNFieldKindText, Value: pending.Username},
					{SubmissionKey: C.VPNFieldPassword, Name: C.VPNFieldPassword, Label: selectedLocale.VPNFieldLabel(C.VPNFieldPassword), Kind: C.VPNFieldKindPassword},
				}
			} else {
				challenge.Username = pending.Username
			}
			if pending.Kind == "secret" || pending.SecretMessage != "" {
				kind := C.VPNFieldKindPassword
				if pending.Echo {
					kind = C.VPNFieldKindText
				}
				label := pending.SecretMessage
				if label == "" {
					label = selectedLocale.VPNFieldLabel(C.VPNFieldSecret)
				}
				form.Fields = append(form.Fields, &daemon.VPNAuthFormField{SubmissionKey: C.VPNFieldSecret, Name: C.VPNFieldSecret, Label: label, Kind: kind})
			}
			challenge.Challenge = &daemon.VPNAuthChallenge_Form{Form: form}
		case "open-url":
			challenge.Challenge = &daemon.VPNAuthChallenge_OpenURL{OpenURL: pending.Url}
		}
		result.AuthChallenge = challenge
	}
	if info := endpoint.TunnelInfo; info != nil {
		result.TunnelInfo = &daemon.VPNTunnelInfo{
			Server: info.Server, Network: info.Network, Cipher: info.Cipher,
			Ipv4: info.Ipv4, Ipv6: info.Ipv6, Dns: info.Dns, Mtu: info.Mtu, ConnectedSince: info.ConnectedSince,
		}
	}
	return result
}
