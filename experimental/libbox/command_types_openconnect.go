package libbox

import (
	"strings"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing/common"
)

type OpenConnectStatusUpdate struct {
	Endpoints []OpenConnectEndpointStatus
}

type OpenConnectEndpointStatus struct {
	EndpointTag      string
	State            string
	StateText        string
	HasAuthChallenge bool
	AuthChallenge    OpenConnectAuthChallenge
	Error            string
	HasTunnelInfo    bool
	TunnelInfo       OpenConnectTunnelInfo
}

type OpenConnectTunnelInfo struct {
	Server         string
	Flavor         string
	Transport      string
	IPv4           []string
	IPv6           []string
	DNS            []string
	MTU            int32
	ConnectedSince int64
}

type OpenConnectAuthChallenge struct {
	ID         string
	Banner     string
	Message    string
	Error      string
	HasForm    bool
	Form       OpenConnectAuthForm
	HasBrowser bool
	Browser    OpenConnectBrowserRequest
}

type OpenConnectAuthForm struct {
	Fields []OpenConnectAuthFormField
}

type OpenConnectBrowserRequest struct {
	URL                 string
	FinalURL            string
	CacheID             string
	CookieNames         []string
	EarlyCookieNames    []string
	HeaderNames         []string
	CallbackURLPrefixes []string
}

type OpenConnectAuthFormField struct {
	SubmissionKey string
	Name          string
	Label         string
	Kind          string
	Value         string
	Options       []OpenConnectAuthFormChoice
}

type OpenConnectAuthFormChoice struct {
	Value string
	Label string
}

type OpenConnectFormValue struct {
	Key   string
	Value string
}

type OpenConnectBrowserCookie struct {
	Name  string
	Value string
}

type OpenConnectBrowserHeader struct {
	Name   string
	Values []string
}

type OpenConnectBrowserResult struct {
	FinalURL string
	Cookies  []OpenConnectBrowserCookie
	Headers  []OpenConnectBrowserHeader
}

func openConnectFormResponseToProto(values []OpenConnectFormValue) *daemon.OpenConnectAuthFormResponse {
	formValues := make(map[string]string, len(values))
	for _, entry := range values {
		formValues[entry.Key] = entry.Value
	}
	return &daemon.OpenConnectAuthFormResponse{
		Values: formValues,
	}
}

func (r OpenConnectBrowserResult) toProto() *daemon.OpenConnectBrowserResult {
	var mergedHeaders []*daemon.OpenConnectBrowserHeader
	for _, header := range r.Headers {
		merged := false
		for _, existing := range mergedHeaders {
			if strings.EqualFold(existing.Name, header.Name) {
				existing.Values = append(existing.Values, header.Values...)
				merged = true
				break
			}
		}
		if !merged {
			mergedHeaders = append(mergedHeaders, &daemon.OpenConnectBrowserHeader{
				Name:   header.Name,
				Values: append([]string(nil), header.Values...),
			})
		}
	}
	return &daemon.OpenConnectBrowserResult{
		FinalURL: r.FinalURL,
		Cookies: common.Map(r.Cookies, func(cookie OpenConnectBrowserCookie) *daemon.OpenConnectBrowserCookie {
			return &daemon.OpenConnectBrowserCookie{Name: cookie.Name, Value: cookie.Value}
		}),
		Headers: mergedHeaders,
	}
}

type OpenConnectStatusHandler interface {
	OnStatusUpdate(status OpenConnectStatusUpdate)
	OnError(message string)
}

type OpenConnectStatusSubscription struct {
	streamSession
}

func openConnectStatusUpdateFromGRPC(update *daemon.OpenConnectStatusUpdate) OpenConnectStatusUpdate {
	return OpenConnectStatusUpdate{
		Endpoints: common.Map(update.Endpoints, openConnectEndpointStatusFromGRPC),
	}
}

func openConnectEndpointStatusFromGRPC(status *daemon.OpenConnectEndpointStatus) OpenConnectEndpointStatus {
	result := OpenConnectEndpointStatus{
		EndpointTag: status.EndpointTag,
		State:       status.State,
		StateText:   status.StateText,
		Error:       status.Error,
	}
	if status.AuthChallenge != nil {
		challenge := OpenConnectAuthChallenge{
			ID:      status.AuthChallenge.Id,
			Banner:  status.AuthChallenge.Banner,
			Message: status.AuthChallenge.Message,
			Error:   status.AuthChallenge.Error,
		}
		form := status.AuthChallenge.GetForm()
		if form != nil {
			challenge.HasForm = true
			challenge.Form = OpenConnectAuthForm{
				Fields: common.Map(form.Fields, func(field *daemon.OpenConnectAuthFormField) OpenConnectAuthFormField {
					return OpenConnectAuthFormField{
						SubmissionKey: field.SubmissionKey,
						Name:          field.Name,
						Label:         field.Label,
						Kind:          field.Kind,
						Value:         field.Value,
						Options: common.Map(field.Options, func(option *daemon.OpenConnectAuthFormChoice) OpenConnectAuthFormChoice {
							return OpenConnectAuthFormChoice{
								Value: option.Value,
								Label: option.Label,
							}
						}),
					}
				}),
			}
		}
		browser := status.AuthChallenge.GetBrowser()
		if browser != nil {
			challenge.HasBrowser = true
			challenge.Browser = OpenConnectBrowserRequest{
				URL:                 browser.Url,
				FinalURL:            browser.FinalURL,
				CacheID:             browser.CacheID,
				CookieNames:         browser.CookieNames,
				EarlyCookieNames:    browser.EarlyCookieNames,
				HeaderNames:         browser.HeaderNames,
				CallbackURLPrefixes: browser.CallbackURLPrefixes,
			}
		}
		result.HasAuthChallenge = true
		result.AuthChallenge = challenge
	}
	if status.TunnelInfo != nil {
		result.HasTunnelInfo = true
		result.TunnelInfo = OpenConnectTunnelInfo{
			Server:         status.TunnelInfo.Server,
			Flavor:         status.TunnelInfo.Flavor,
			Transport:      status.TunnelInfo.Transport,
			IPv4:           status.TunnelInfo.Ipv4,
			IPv6:           status.TunnelInfo.Ipv6,
			DNS:            status.TunnelInfo.Dns,
			MTU:            int32(status.TunnelInfo.Mtu),
			ConnectedSince: status.TunnelInfo.ConnectedSince,
		}
	}
	return result
}
