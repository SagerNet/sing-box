package openvpn

import (
	"context"
	"errors"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	ovpn "github.com/sagernet/sing-openvpn"
)

var _ adapter.VPNAuthResponder = (*ClientEndpoint)(nil)

func (c *ClientEndpoint) VPNStatus() adapter.VPNStatus {
	clientStatus := c.client.Status()
	status := adapter.VPNStatus{
		ProtocolName: C.VPNOpenVPN,
		Suspended:    clientStatus.Suspended,
	}
	if clientStatus.TerminalError != nil && !errors.Is(clientStatus.TerminalError, ovpn.ErrClientClosed) {
		status.Error = clientStatus.TerminalError.Error()
	}
	if clientStatus.LastError != nil {
		status.LastError = clientStatus.LastError.Error()
	}
	challenge := c.client.PendingChallenge()
	if challenge != nil {
		status.AuthChallenge = &adapter.VPNAuthChallenge{
			ID:       challenge.ID,
			Message:  challenge.Message,
			Error:    challenge.PreviousError,
			Deadline: challenge.Deadline,
		}
		switch challenge.Kind {
		case ovpn.ChallengeCredentials, ovpn.ChallengeSecret:
			status.AuthChallenge.Form = authForm(challenge)
			if challenge.Kind == ovpn.ChallengeSecret {
				status.AuthChallenge.Username = challenge.Username
			}
		case ovpn.ChallengeOpenURL:
			status.AuthChallenge.Links = &adapter.VPNAuthLinks{URLs: []adapter.VPNAuthURL{{URL: challenge.URL}}}
		}
	}
	state := c.state.Load()
	if state.started && state.tunnelConfigured && clientStatus.Ready {
		status.TunnelInfo = &state.tunnelInfo
	}
	return status
}

func authForm(challenge *ovpn.Challenge) *adapter.VPNAuthForm {
	var fields []adapter.VPNAuthFormField
	if challenge.Kind == ovpn.ChallengeCredentials {
		fields = []adapter.VPNAuthFormField{
			{SubmissionKey: C.VPNFieldUsername, Name: C.VPNFieldUsername, Kind: C.VPNFieldKindText, Value: challenge.Username},
			{SubmissionKey: C.VPNFieldPassword, Name: C.VPNFieldPassword, Kind: C.VPNFieldKindPassword},
		}
	}
	if challenge.Kind == ovpn.ChallengeSecret || challenge.SecretMessage != "" {
		kind := C.VPNFieldKindPassword
		if challenge.Echo {
			kind = C.VPNFieldKindText
		}
		fields = append(fields, adapter.VPNAuthFormField{
			SubmissionKey: C.VPNFieldSecret, Name: C.VPNFieldSecret, Kind: kind, Label: challenge.SecretMessage,
		})
	}
	return &adapter.VPNAuthForm{Fields: fields}
}

func (c *ClientEndpoint) StatusUpdated() <-chan struct{} {
	c.statusAccess.Lock()
	defer c.statusAccess.Unlock()
	return c.statusUpdated
}

func (c *ClientEndpoint) CompleteAuthChallenge(challengeID string, response adapter.VPNAuthResponse) error {
	if response.Form == nil {
		return ovpn.ErrChallengeNotAnswerable
	}
	values := response.Form.Values
	return authChallengeError(c.client.CompleteChallenge(challengeID, ovpn.ChallengeResponse{
		Username: values[C.VPNFieldUsername],
		Password: values[C.VPNFieldPassword],
		Secret:   values[C.VPNFieldSecret],
	}))
}

func (c *ClientEndpoint) CancelAuthChallenge(challengeID string) error {
	return authChallengeError(c.client.CancelChallenge(challengeID))
}

func authChallengeError(err error) error {
	if errors.Is(err, ovpn.ErrNoPendingChallenge) {
		return adapter.ErrNoPendingVPNAuthChallenge
	}
	return err
}

func (c *ClientEndpoint) notifyStatusUpdated() {
	c.statusAccess.Lock()
	defer c.statusAccess.Unlock()
	close(c.statusUpdated)
	c.statusUpdated = make(chan struct{})
}

func (c *ClientEndpoint) watchClient(ctx context.Context) {
	var loggedChallengeID string
	for {
		clientUpdated := c.client.StatusUpdated()
		challengeUpdated := c.client.ChallengeUpdated()
		challenge := c.client.PendingChallenge()
		if challenge != nil && challenge.ID != loggedChallengeID {
			loggedChallengeID = challenge.ID
			c.logChallenge(challenge)
		}
		c.notifyStatusUpdated()
		select {
		case <-ctx.Done():
			return
		case <-clientUpdated:
		case <-challengeUpdated:
		}
	}
}

func (c *ClientEndpoint) logChallenge(challenge *ovpn.Challenge) {
	switch challenge.Kind {
	case ovpn.ChallengeCredentials:
		c.logger.Info("waiting for credentials")
	case ovpn.ChallengeSecret:
		c.logger.Info("waiting for challenge response: ", challenge.Message)
	case ovpn.ChallengeMessage:
		c.logger.Info("authentication message: ", challenge.Message)
	case ovpn.ChallengeOpenURL:
		c.logger.Info("waiting for authentication: ", challenge.URL)
	}
}
