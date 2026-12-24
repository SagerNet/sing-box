package main

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/daemon/vpnclient"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"

	"golang.org/x/term"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

var (
	errAuthChallengeWithdrawn = E.New("challenge no longer pending, waiting for the next one")
	errAuthChallengeUpdated   = E.New("challenge updated")
	errAuthDeadlineExpired    = E.New("challenge deadline expired")
	errAuthNotInteractive     = E.New("authentication requires an interactive terminal")
)

type vpnStatusWatcher struct {
	access   sync.Mutex
	endpoint *daemon.VPNEndpointStatus
	updated  chan struct{}
	err      error
}

func (w *vpnStatusWatcher) run(stream vpnclient.Stream, endpoint *daemon.VPNEndpointStatus) {
	for {
		endpoints, err := recvVPNStatus(stream)
		var current *daemon.VPNEndpointStatus
		if err == nil {
			current = common.Find(endpoints, func(candidate *daemon.VPNEndpointStatus) bool {
				return candidate.EndpointTag == endpoint.EndpointTag && candidate.EndpointType == endpoint.EndpointType
			})
			if current == nil {
				err = E.New("endpoint not found: ", endpoint.EndpointTag)
			}
		}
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

func (w *vpnStatusWatcher) current() (*daemon.VPNEndpointStatus, <-chan struct{}, error) {
	w.access.Lock()
	defer w.access.Unlock()
	return w.endpoint, w.updated, w.err
}

func (v *vpnCommand) displayedChallenge(challenge *daemon.VPNAuthChallenge) *daemon.VPNAuthChallenge {
	if challenge == nil || !challenge.SupportsDeviceCode || v.useDeviceCode(challenge) {
		return challenge
	}
	displayed := proto.Clone(challenge).(*daemon.VPNAuthChallenge)
	displayed.SupportsDeviceCode = false
	return displayed
}

func (v *vpnCommand) useDeviceCode(challenge *daemon.VPNAuthChallenge) bool {
	return v.device || challenge.LocalURL == ""
}

func (v *vpnCommand) watchChallenge(ctx context.Context, w *vpnStatusWatcher, rendered *daemon.VPNAuthChallenge, cancel context.CancelCauseFunc) {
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
		if !proto.Equal(v.displayedChallenge(challenge), rendered) {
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

func (v *vpnCommand) authenticate(ctx context.Context, vpn vpnclient.Client, stream vpnclient.Stream, endpoint *daemon.VPNEndpointStatus) error {
	switch endpoint.State {
	case adapter.VPNStateConnected:
		return E.New("endpoint ", endpoint.EndpointTag, " is already connected")
	case adapter.VPNStateError:
		return E.New("endpoint ", endpoint.EndpointTag, " failed: ", endpoint.Error)
	}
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
	go watcher.run(stream, endpoint)
	var rendered *daemon.VPNAuthChallenge
	var waitingPrinted bool
	for {
		current, updated, err := watcher.current()
		if err != nil {
			return err
		}
		challenge := v.displayedChallenge(current.AuthChallenge)
		switch {
		case current.State == adapter.VPNStateConnected:
			os.Stdout.WriteString(endpoint.EndpointTag + ": connected\n")
			return nil
		case current.State == adapter.VPNStateError:
			return E.New("endpoint ", endpoint.EndpointTag, " failed: ", current.Error)
		case challenge != nil && !proto.Equal(challenge, rendered):
			rendered = challenge
			waitingPrinted = false
			promptCtx, cancel := context.WithCancelCause(ctx)
			go v.watchChallenge(promptCtx, watcher, challenge, cancel)
			err = v.handleChallenge(ctx, vpn, &authPrompter{ctx: promptCtx, input: input}, current)
			cancel(nil)
			switch {
			case errors.Is(err, errAuthChallengeUpdated):
			case errors.Is(err, errAuthChallengeWithdrawn):
				writeAuthLine(err.Error())
			case errors.Is(err, errAuthDeadlineExpired):
				writeAuthError(v.domain, err.Error())
			case err != nil:
				return err
			}
			continue
		case challenge == nil && !waitingPrinted:
			waitingPrinted = true
			writeAuthLine("waiting for an authentication challenge on " + endpoint.EndpointTag + "...")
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
		if !challenge.SupportsDeviceCode {
			title = "notice"
		}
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
	if challenge.Message != "" && challenge.DeviceCode == nil && !(challenge.SupportsDeviceCode && v.useDeviceCode(challenge)) {
		writeAuthLine(challenge.Message + remainingSuffix(challenge))
	}
	if challenge.DeviceCode != nil {
		v.codeIssued = true
	} else if challenge.SupportsDeviceCode && v.useDeviceCode(challenge) {
		if v.codeIssued {
			if !authInputIsTerminal {
				return E.New("the device code is no longer valid, run this command again to request a new one")
			}
			confirmed, err := prompter.promptConfirm("The device code is no longer valid. Request a new one? [Y/n] ")
			if err != nil {
				return err
			}
			if !confirmed {
				return E.New("the device code is no longer valid")
			}
		}
		writeAuthLine("requesting a device code...")
		err := vpn.Submit(ctx, endpoint.EndpointType, &daemon.VPNAuthResponseSubmission{
			EndpointTag: endpoint.EndpointTag,
			ChallengeID: challenge.Id,
			Response:    &daemon.VPNAuthResponseSubmission_DeviceCode{DeviceCode: &emptypb.Empty{}},
		})
		if status.Code(err) == codes.FailedPrecondition {
			return errAuthChallengeWithdrawn
		}
		return err
	}
	switch challenge.Challenge.(type) {
	case nil:
		return nil
	case *daemon.VPNAuthChallenge_OpenURL:
		return v.promptOpenURL(prompter, challenge)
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
		writeAuthError(v.domain, "submit rejected: "+grpcStatus.Message())
	}
}

func remainingSuffix(challenge *daemon.VPNAuthChallenge) string {
	if challenge.Deadline == 0 {
		return ""
	}
	return " (" + formatAuthDeadline(challenge.Deadline) + " remaining)"
}

func wrapAuthError(domain string, err error) error {
	if err == nil {
		return nil
	}
	if _, isStatus := status.FromError(err); isStatus {
		return err
	}
	return E.Cause(err, domain+" auth")
}
