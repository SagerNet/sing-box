package openconnect

import (
	"context"
	"errors"
	"net/http"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-openconnect"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/service"
)

var _ adapter.VPNAuthResponder = (*Endpoint)(nil)

func (e *Endpoint) VPNStatus() adapter.VPNStatus {
	clientStatus := e.client.Status()
	status := adapter.VPNStatus{
		ProtocolName: C.VPNOpenConnect,
		Suspended:    clientStatus.Suspended,
	}
	if clientStatus.TerminalError != nil && !errors.Is(clientStatus.TerminalError, openconnect.ErrClientClosed) {
		status.Error = clientStatus.TerminalError.Error()
	}
	if clientStatus.LastError != nil {
		status.LastError = clientStatus.LastError.Error()
	}
	authChallenge := e.client.PendingAuthChallenge()
	if authChallenge != nil {
		challenge := &adapter.VPNAuthChallenge{
			ID:      authChallenge.ID,
			Banner:  authChallenge.Banner,
			Message: authChallenge.Message,
			Error:   authChallenge.Error,
		}
		if authChallenge.Form != nil {
			challenge.Form = &adapter.VPNAuthForm{
				Fields: common.Map(authChallenge.Form.Fields, func(field openconnect.AuthFormField) adapter.VPNAuthFormField {
					return adapter.VPNAuthFormField{
						SubmissionKey: field.SubmissionKey,
						Name:          field.Name,
						Label:         field.Label,
						Kind:          field.Kind,
						Value:         field.Value,
						Options: common.Map(field.Options, func(choice openconnect.AuthFormChoice) adapter.VPNAuthFormChoice {
							return adapter.VPNAuthFormChoice(choice)
						}),
					}
				}),
			}
		}
		if browser := authChallenge.Browser; browser != nil {
			var cacheID string
			cacheFile := service.FromContext[adapter.CacheFile](e.loopContext)
			if cacheFile != nil {
				cacheID = cacheFile.CacheID()
			}
			challenge.Browser = &adapter.VPNBrowserRequest{
				URL:      browser.URL,
				CacheID:  cacheID,
				Callback: (*adapter.VPNBrowserCallback)(browser.Callback),
				Cookies:  (*adapter.VPNBrowserCookies)(browser.Cookies),
				Headers:  (*adapter.VPNBrowserHeaders)(browser.Headers),
			}
		}
		status.AuthChallenge = challenge
	}
	state := e.state.Load()
	if state.started && state.tunnelConfigured && clientStatus.Ready {
		status.TunnelInfo = &state.tunnelInfo
	}
	return status
}

func (e *Endpoint) StatusUpdated() <-chan struct{} {
	e.statusAccess.Lock()
	defer e.statusAccess.Unlock()
	return e.statusUpdated
}

func (e *Endpoint) CompleteAuthChallenge(challengeID string, response adapter.VPNAuthResponse) error {
	var authResponse openconnect.AuthResponse
	if response.Form != nil {
		authResponse.Form = &openconnect.AuthFormResponse{Values: response.Form.Values}
	}
	if response.Browser != nil {
		browserResult := &openconnect.BrowserResult{
			FinalURL: response.Browser.FinalURL,
			Cookies: common.Map(response.Browser.Cookies, func(cookie adapter.VPNBrowserCookie) openconnect.BrowserCookie {
				return openconnect.BrowserCookie(cookie)
			}),
			Header: make(http.Header),
		}
		for _, header := range response.Browser.Headers {
			for _, value := range header.Values {
				browserResult.Header.Add(header.Name, value)
			}
		}
		authResponse.Browser = browserResult
	}
	return authChallengeError(e.client.CompleteAuthChallenge(challengeID, authResponse))
}

func (e *Endpoint) CancelAuthChallenge(challengeID string) error {
	return authChallengeError(e.client.CancelAuthChallenge(challengeID))
}

func authChallengeError(err error) error {
	if errors.Is(err, openconnect.ErrNoPendingAuthChallenge) {
		return adapter.ErrNoPendingVPNAuthChallenge
	}
	return err
}

func (e *Endpoint) notifyStatusUpdated() {
	e.statusAccess.Lock()
	defer e.statusAccess.Unlock()
	close(e.statusUpdated)
	e.statusUpdated = make(chan struct{})
}

func (e *Endpoint) watchClient(ctx context.Context) {
	var loggedAuthChallengeID string
	for {
		clientUpdated := e.client.StatusUpdated()
		authChallengeUpdated := e.client.AuthChallengeUpdated()
		authChallenge := e.client.PendingAuthChallenge()
		if authChallenge != nil && authChallenge.ID != loggedAuthChallengeID {
			loggedAuthChallengeID = authChallenge.ID
			if authChallenge.Browser != nil {
				e.logger.Info("waiting for browser authentication")
			} else {
				e.logger.Info("waiting for authentication")
			}
		}
		e.notifyStatusUpdated()
		select {
		case <-ctx.Done():
			return
		case <-clientUpdated:
		case <-authChallengeUpdated:
		}
	}
}

func (e *Endpoint) watchActiveTransport(ctx context.Context) {
	for {
		transportUpdated := e.client.ActiveTransportUpdated()
		transport := e.client.ActiveTransport()
		e.stateAccess.Lock()
		e.updateState(func(state *clientState) {
			state.tunnelInfo.Transport = transport
		})
		e.stateAccess.Unlock()
		e.notifyStatusUpdated()
		select {
		case <-ctx.Done():
			return
		case <-transportUpdated:
		}
	}
}
