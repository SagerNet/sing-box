package main

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/daemon/vpnclient"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"

	"golang.org/x/term"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

var (
	errAuthChallengeWithdrawn = E.New("challenge no longer pending, waiting for the next one")
	errAuthChallengeUpdated   = E.New("challenge updated")
	errAuthDeadlineExpired    = E.New("challenge deadline expired")
	errAuthNotInteractive     = E.New("authentication requires an interactive terminal")
)

type vpnAuthStatus struct {
	*daemon.VPNEndpointStatus
	netBirdRegistered bool
}

func newVPNAuthStatus(endpoint *daemon.VPNEndpointStatus, netBirdRegistered bool) (vpnAuthStatus, error) {
	if endpoint.State == adapter.VPNStateSuspended {
		return vpnAuthStatus{}, E.New("endpoint ", endpoint.EndpointTag, " is suspended")
	}
	return vpnAuthStatus{VPNEndpointStatus: endpoint, netBirdRegistered: netBirdRegistered}, nil
}

type vpnStatusWatcher struct {
	access   sync.Mutex
	endpoint vpnAuthStatus
	updated  chan struct{}
	err      error
}

func (w *vpnStatusWatcher) run(receive func() (vpnAuthStatus, error)) {
	for {
		current, err := receive()
		w.access.Lock()
		w.endpoint = current
		w.err = err
		close(w.updated)
		w.updated = make(chan struct{})
		w.access.Unlock()
		if err != nil {
			return
		}
	}
}

func (w *vpnStatusWatcher) current() (vpnAuthStatus, <-chan struct{}, error) {
	w.access.Lock()
	defer w.access.Unlock()
	return w.endpoint, w.updated, w.err
}

func (w *vpnStatusWatcher) watchChallenge(ctx context.Context, rendered *daemon.VPNAuthChallenge, cancel context.CancelCauseFunc) {
	for {
		endpoint, updated, err := w.current()
		if err != nil {
			cancel(err)
			return
		}
		challenge := endpoint.AuthChallenge
		if challenge == nil || challenge.Id != rendered.Id {
			cancel(errAuthChallengeWithdrawn)
			return
		}
		if !proto.Equal(challenge, rendered) {
			cancel(errAuthChallengeUpdated)
			return
		}
		var expired <-chan time.Time
		if challenge.Deadline != 0 {
			expired = time.After(time.Until(time.Unix(challenge.Deadline, 0)))
		}
		select {
		case <-updated:
		case <-expired:
			cancel(errAuthDeadlineExpired)
			return
		case <-ctx.Done():
			return
		}
	}
}

func (v *vpnCommand) authenticate(ctx context.Context, vpn vpnclient.Client, endpoint vpnAuthStatus, receive func() (vpnAuthStatus, error)) error {
	if authInputIsTerminal {
		fd := int(os.Stdin.Fd())
		state, err := term.GetState(fd)
		if err != nil {
			return err
		}
		defer term.Restore(fd, state)
	}
	input := make(chan interactiveReadRequest)
	defer close(input)
	go readInteractiveInput(input)
	watcher := &vpnStatusWatcher{endpoint: endpoint, updated: make(chan struct{})}
	go watcher.run(receive)
	var rendered *daemon.VPNAuthChallenge
	var prompter authPrompter
	var waiting bool
	for {
		current, updated, err := watcher.current()
		if err != nil {
			return err
		}
		challenge := current.AuthChallenge
		v.challengePending = challenge != nil
		switch {
		case current.State == adapter.VPNStateConnected:
			os.Stdout.WriteString(endpoint.EndpointTag + ": connected\n")
			return nil
		case current.State == adapter.VPNStateError:
			return E.New("endpoint ", endpoint.EndpointTag, " failed: ", current.Error)
		case current.netBirdRegistered:
			os.Stdout.WriteString(endpoint.EndpointTag + ": authenticated\n")
			return nil
		case challenge != nil && !proto.Equal(challenge, rendered):
			if rendered.GetLinks() == nil || challenge.GetLinks() == nil || rendered.Id != challenge.Id {
				prompter = authPrompter{input: input}
			}
			rendered = challenge
			waiting = false
			promptCtx, cancel := context.WithCancelCause(ctx)
			go watcher.watchChallenge(promptCtx, challenge, cancel)
			prompter.ctx = promptCtx
			err = v.handleChallenge(ctx, vpn, &prompter, current.VPNEndpointStatus)
			cancel(nil)
			switch {
			case errors.Is(err, errAuthChallengeUpdated):
			case errors.Is(err, errAuthChallengeWithdrawn):
				writeAuthLine(err.Error())
			case errors.Is(err, errAuthDeadlineExpired):
				writeAuthError(v.authCommand, err.Error())
			case err != nil:
				return err
			}
			continue
		case challenge == nil && !waiting:
			rendered = nil
			waiting = true
			writeAuthLine("waiting for " + current.EndpointTag + " to connect...")
		}
		select {
		case <-updated:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (v *vpnCommand) handleChallenge(ctx context.Context, vpn vpnclient.Client, prompter *authPrompter, endpoint *daemon.VPNEndpointStatus) error {
	challenge := endpoint.AuthChallenge
	title := "authentication"
	switch challenge.Challenge.(type) {
	case *daemon.VPNAuthChallenge_Browser:
		title = "browser authentication"
	case nil:
		title = "notice"
	}
	writeAuthHeader(endpoint.EndpointTag, title)
	if challenge.Banner != "" {
		writeAuthBanner(challenge.Banner)
	}
	if challenge.Error != "" {
		writeAuthLine("previous attempt failed: " + challenge.Error)
	}
	if challenge.Username != "" {
		writeAuthLine("user: " + challenge.Username)
	}
	if challenge.Message != "" {
		writeAuthLine(challenge.Message + remainingSuffix(challenge.Deadline))
	}
	switch challenge.Challenge.(type) {
	case nil:
		return nil
	case *daemon.VPNAuthChallenge_Links:
		return v.promptLinks(ctx, vpn, prompter, endpoint)
	}
	if !authInputIsTerminal {
		return errAuthNotInteractive
	}
	for {
		submission := &daemon.VPNAuthResponseSubmission{EndpointTag: endpoint.EndpointTag, ChallengeID: challenge.Id}
		var earlyFailure bool
		switch request := challenge.Challenge.(type) {
		case *daemon.VPNAuthChallenge_Form:
			values := make(map[string]string, len(request.Form.Fields))
			for _, field := range request.Form.Fields {
				value, err := prompter.promptField(field)
				if err != nil {
					return err
				}
				values[field.SubmissionKey] = value
			}
			submission.Response = &daemon.VPNAuthResponseSubmission_Form{Form: &daemon.VPNAuthFormResponse{Values: values}}
		case *daemon.VPNAuthChallenge_Browser:
			result, failed, err := v.collectBrowserResult(prompter, request.Browser)
			if err != nil {
				return err
			}
			earlyFailure = failed
			warnPlaintextAPIConnection()
			submission.Response = &daemon.VPNAuthResponseSubmission_Browser{Browser: result}
		}
		err := vpn.Submit(ctx, endpoint.EndpointType, submission)
		if err == nil {
			if earlyFailure {
				writeAuthLine("single sign-on failed; the client will retry authentication")
			}
			return nil
		}
		grpcStatus, isStatus := status.FromError(err)
		if !isStatus {
			return err
		}
		switch grpcStatus.Code() {
		case codes.Unavailable, codes.Canceled, codes.DeadlineExceeded, codes.Unauthenticated, codes.Unimplemented:
			return err
		case codes.FailedPrecondition:
			return errAuthChallengeWithdrawn
		}
		writeAuthError(v.authCommand, "submit rejected: "+grpcStatus.Message())
	}
}

func activeAuthURLs(links *daemon.VPNAuthLinks) []*daemon.VPNAuthURL {
	now := time.Now().Unix()
	return common.Filter(links.Urls, func(link *daemon.VPNAuthURL) bool {
		return link.Deadline == 0 || link.Deadline > now
	})
}

func (v *vpnCommand) promptLinks(ctx context.Context, vpn vpnclient.Client, prompter *authPrompter, endpoint *daemon.VPNEndpointStatus) error {
	challenge := endpoint.AuthChallenge
	links := challenge.GetLinks()
	urls := activeAuthURLs(links)
	var localURL, anyDeviceURL *daemon.VPNAuthURL
	for _, link := range urls {
		title := "Complete authentication in your browser"
		if link.Local {
			title = "You must open this link on the device running sing-box"
			if localURL == nil {
				localURL = link
			}
		} else {
			if len(urls) > 1 || link.Code != "" || links.CanRequestDeviceCode {
				title = "Sign in on any device"
			}
			if anyDeviceURL == nil {
				anyDeviceURL = link
			}
		}
		writeAuthLine(title + remainingSuffix(link.Deadline) + ":")
		writeAuthLine("")
		writeAuthLine("  " + link.Url)
		if link.Code != "" {
			writeAuthLine("  code: " + link.Code)
		}
		writeAuthLine("")
	}
	if v.endpointType == C.TypeNetBird && links.CanRequestDeviceCode {
		if v.device || len(urls) == 0 {
			return prompter.requestDeviceCode(ctx, vpn, endpoint)
		}
		writeAuthLine("Run this command with --device to sign in on another device.")
	}
	target, prompt := anyDeviceURL, "Open it now? [Y/n] "
	if localURL != nil && (!v.device || anyDeviceURL == nil) {
		target, prompt = localURL, "Open the local login link now? [Y/n] "
	} else if len(urls) > 1 {
		prompt = "Open the link for any device now? [Y/n] "
	}
	if target != nil && (prompter.pending != nil || !proto.Equal(prompter.link, target)) {
		prompter.link = target
		if err := promptOpenURL(prompter, target, prompt); err != nil {
			return err
		}
	}
	writeAuthLine("waiting for the server" + remainingSuffix(challenge.Deadline))
	return nil
}

func (p *authPrompter) requestDeviceCode(ctx context.Context, vpn vpnclient.Client, endpoint *daemon.VPNEndpointStatus) error {
	if p.link != nil && !p.link.Local {
		if !authInputIsTerminal {
			return E.New("the device code is no longer valid, run this command again to request a new one")
		}
		confirmed, err := p.promptConfirm("The device code is no longer valid. Request a new one? [Y/n] ")
		if err != nil {
			return err
		}
		if !confirmed {
			return E.New("the device code is no longer valid")
		}
	}
	p.link = nil
	writeAuthLine("requesting a device code...")
	err := vpn.RequestDeviceCode(ctx, &daemon.VPNAuthTarget{
		EndpointTag: endpoint.EndpointTag,
		ChallengeID: endpoint.AuthChallenge.Id,
	})
	if status.Code(err) == codes.FailedPrecondition {
		return errAuthChallengeWithdrawn
	}
	return err
}

func remainingSuffix(deadline int64) string {
	if deadline == 0 {
		return ""
	}
	return " (" + formatAuthDeadline(deadline) + " remaining)"
}

func wrapAuthError(command string, err error) error {
	if err == nil {
		return nil
	}
	if _, isStatus := status.FromError(err); isStatus {
		return err
	}
	return E.Cause(err, command)
}
