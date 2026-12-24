package libbox

import (
	"context"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/daemon/vpnclient"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"

	"google.golang.org/protobuf/types/known/emptypb"
)

type VPNStatusUpdate struct {
	Endpoints []VPNEndpointStatus
}

type VPNEndpointStatus struct {
	EndpointTag      string
	EndpointType     string
	ProtocolName     string
	State            string
	StateText        string
	Error            string
	LastError        string
	HasTunnelInfo    bool
	TunnelInfo       VPNTunnelInfo
	HasAuthChallenge bool
	AuthChallenge    VPNAuthChallenge
}

type VPNTunnelInfo struct {
	Server         string
	Flavor         string
	Transport      string
	Network        string
	Cipher         string
	AuthMethod     string
	LocalAddress   string
	RemoteAddress  string
	IPv4           []string
	IPv6           []string
	DNS            []string
	MTU            int32
	ConnectedSince int64
}

type VPNAuthTarget struct {
	EndpointType string
	EndpointTag  string
	ChallengeID  string
}

type VPNAuthChallenge struct {
	Target             VPNAuthTarget
	Username           string
	Banner             string
	Message            string
	Error              string
	Deadline           int64
	HasForm            bool
	Form               VPNAuthForm
	OpenURL            string
	HasBrowser         bool
	Browser            VPNBrowserRequest
	LocalURL           string
	SupportsDeviceCode bool
	HasDeviceCode      bool
	DeviceCode         VPNDeviceCode
}

type VPNDeviceCode struct {
	URL      string
	UserCode string
	Deadline int64
}

type VPNAuthForm struct {
	Fields []VPNAuthFormField
}

type VPNAuthFormField struct {
	SubmissionKey string
	Name          string
	Label         string
	Kind          string
	Value         string
	Options       []VPNAuthFormChoice
}

type VPNAuthFormChoice struct {
	Value string
	Label string
}

type VPNFormValue struct {
	Key   string
	Value string
}

type VPNBrowserRequest struct {
	URL         string
	StorageID   string
	HasCallback bool
	Callback    VPNBrowserCallback
	HasCookies  bool
	Cookies     VPNBrowserCookies
	HasHeaders  bool
	Headers     VPNBrowserHeaders
}

type VPNBrowserCallback struct {
	Prefixes []string
}

type VPNBrowserCookies struct {
	FinalURL   string
	Names      []string
	EarlyNames []string
}

type VPNBrowserHeaders struct {
	Required     []string
	Alternatives []string
}

type VPNBrowserCookie struct {
	Name  string
	Value string
}

type VPNBrowserHeader struct {
	Name   string
	Values []string
}

type VPNBrowserResult struct {
	FinalURL string
	Cookies  []VPNBrowserCookie
	Headers  []VPNBrowserHeader
}

type VPNStatusHandler interface {
	OnStatusUpdate(status VPNStatusUpdate)
	OnError(message string)
}

type VPNStatusSubscription struct {
	streamSession
}

func (c *CommandClient) callVPN(call func(context.Context, vpnclient.Client) error) error {
	client, ctx, err := c.getClientForCall()
	if err != nil {
		return err
	}
	if c.standalone {
		defer c.closeConnection()
	}
	api, err := client.api(ctx)
	if err != nil {
		return err
	}
	return call(ctx, api.vpn)
}

func (c *CommandClient) SubmitVPNFormResponse(target VPNAuthTarget, values []VPNFormValue) error {
	formValues := make(map[string]string, len(values))
	for _, entry := range values {
		formValues[entry.Key] = entry.Value
	}
	err := c.callVPN(func(ctx context.Context, client vpnclient.Client) error {
		return client.Submit(ctx, target.EndpointType, &daemon.VPNAuthResponseSubmission{
			EndpointTag: target.EndpointTag,
			ChallengeID: target.ChallengeID,
			Response:    &daemon.VPNAuthResponseSubmission_Form{Form: &daemon.VPNAuthFormResponse{Values: formValues}},
		})
	})
	if err != nil {
		return E.Cause(err, "submit vpn authentication form")
	}
	return nil
}

func (c *CommandClient) SubmitVPNBrowserResponse(target VPNAuthTarget, result VPNBrowserResult) error {
	browser := &daemon.VPNBrowserResult{
		FinalURL: result.FinalURL,
		Cookies: common.Map(result.Cookies, func(cookie VPNBrowserCookie) *daemon.VPNBrowserCookie {
			return &daemon.VPNBrowserCookie{Name: cookie.Name, Value: cookie.Value}
		}),
		Headers: common.Map(result.Headers, func(header VPNBrowserHeader) *daemon.VPNBrowserHeader {
			return &daemon.VPNBrowserHeader{Name: header.Name, Values: header.Values}
		}),
	}
	err := c.callVPN(func(ctx context.Context, client vpnclient.Client) error {
		return client.Submit(ctx, target.EndpointType, &daemon.VPNAuthResponseSubmission{
			EndpointTag: target.EndpointTag,
			ChallengeID: target.ChallengeID,
			Response:    &daemon.VPNAuthResponseSubmission_Browser{Browser: browser},
		})
	})
	if err != nil {
		return E.Cause(err, "submit vpn browser authentication response")
	}
	return nil
}

func (c *CommandClient) RequestVPNDeviceCode(target VPNAuthTarget) error {
	err := c.callVPN(func(ctx context.Context, client vpnclient.Client) error {
		return client.Submit(ctx, target.EndpointType, &daemon.VPNAuthResponseSubmission{
			EndpointTag: target.EndpointTag,
			ChallengeID: target.ChallengeID,
			Response:    &daemon.VPNAuthResponseSubmission_DeviceCode{DeviceCode: &emptypb.Empty{}},
		})
	})
	if err != nil {
		return E.Cause(err, "request vpn device code")
	}
	return nil
}

func (c *CommandClient) CancelVPNAuthChallenge(target VPNAuthTarget) error {
	err := c.callVPN(func(ctx context.Context, client vpnclient.Client) error {
		return client.Cancel(ctx, target.EndpointType, &daemon.VPNAuthChallengeCancel{
			EndpointTag: target.EndpointTag,
			ChallengeID: target.ChallengeID,
		})
	})
	if err != nil {
		return E.Cause(err, "cancel vpn authentication challenge")
	}
	return nil
}

func vpnEndpointStatusFromGRPC(status *daemon.VPNEndpointStatus) VPNEndpointStatus {
	result := VPNEndpointStatus{
		EndpointTag:  status.EndpointTag,
		EndpointType: status.EndpointType,
		ProtocolName: status.ProtocolName,
		State:        status.State,
		StateText:    status.StateText,
		Error:        status.Error,
		LastError:    status.LastError,
	}
	if info := status.TunnelInfo; info != nil {
		result.HasTunnelInfo = true
		result.TunnelInfo = VPNTunnelInfo{
			Server:         info.Server,
			Flavor:         info.Flavor,
			Transport:      info.Transport,
			Network:        info.Network,
			Cipher:         info.Cipher,
			AuthMethod:     info.AuthMethod,
			LocalAddress:   info.LocalAddress,
			RemoteAddress:  info.RemoteAddress,
			IPv4:           info.Ipv4,
			IPv6:           info.Ipv6,
			DNS:            info.Dns,
			MTU:            int32(info.Mtu),
			ConnectedSince: info.ConnectedSince,
		}
	}
	if status.AuthChallenge != nil {
		result.HasAuthChallenge = true
		result.AuthChallenge = vpnAuthChallengeFromGRPC(status)
	}
	return result
}

func vpnAuthChallengeFromGRPC(status *daemon.VPNEndpointStatus) VPNAuthChallenge {
	challenge := status.AuthChallenge
	result := VPNAuthChallenge{
		Target: VPNAuthTarget{
			EndpointType: status.EndpointType,
			EndpointTag:  status.EndpointTag,
			ChallengeID:  challenge.Id,
		},
		Username:           challenge.Username,
		Banner:             challenge.Banner,
		Message:            challenge.Message,
		Error:              challenge.Error,
		Deadline:           challenge.Deadline,
		OpenURL:            challenge.GetOpenURL(),
		LocalURL:           challenge.LocalURL,
		SupportsDeviceCode: challenge.SupportsDeviceCode,
	}
	if code := challenge.DeviceCode; code != nil {
		result.HasDeviceCode = true
		result.DeviceCode = VPNDeviceCode{URL: code.Url, UserCode: code.UserCode, Deadline: code.Deadline}
	}
	if form := challenge.GetForm(); form != nil {
		result.HasForm = true
		result.Form.Fields = common.Map(form.Fields, func(field *daemon.VPNAuthFormField) VPNAuthFormField {
			return VPNAuthFormField{
				SubmissionKey: field.SubmissionKey,
				Name:          field.Name,
				Label:         field.Label,
				Kind:          field.Kind,
				Value:         field.Value,
				Options: common.Map(field.Options, func(option *daemon.VPNAuthFormChoice) VPNAuthFormChoice {
					return VPNAuthFormChoice{Value: option.Value, Label: option.Label}
				}),
			}
		})
	}
	if browser := challenge.GetBrowser(); browser != nil {
		result.HasBrowser = true
		result.Browser = VPNBrowserRequest{URL: browser.Url, StorageID: browser.StorageID}
		switch mode := browser.Mode.(type) {
		case *daemon.VPNBrowserRequest_Callback:
			result.Browser.HasCallback = true
			result.Browser.Callback = VPNBrowserCallback{Prefixes: mode.Callback.Prefixes}
		case *daemon.VPNBrowserRequest_Cookies:
			result.Browser.HasCookies = true
			result.Browser.Cookies = VPNBrowserCookies{
				FinalURL:   mode.Cookies.FinalURL,
				Names:      mode.Cookies.Names,
				EarlyNames: mode.Cookies.EarlyNames,
			}
		case *daemon.VPNBrowserRequest_Headers:
			result.Browser.HasHeaders = true
			result.Browser.Headers = VPNBrowserHeaders{
				Required:     mode.Headers.Required,
				Alternatives: mode.Headers.Alternatives,
			}
		}
	}
	return result
}
