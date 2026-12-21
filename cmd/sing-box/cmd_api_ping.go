package main

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
)

type pingResponse interface {
	GetEndpoint() string
	GetLatencyMs() float64
	GetError() string
}

type pingStream[T pingResponse] interface {
	Recv() (T, error)
}

func runPeerPing[T pingResponse](peer peerIdentity, timeout time.Duration, start func(context.Context) (pingStream[T], error), relay func(T) (via string, server string)) error {
	ctx, stop := signal.NotifyContext(globalCtx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	stream, err := start(ctx)
	if err != nil {
		return err
	}
	name, _, _ := strings.Cut(peer.name(), ".")
	target := F.ToString(name, " (", peer.address(), ")")
	timer := time.AfterFunc(timeout, func() {
		cancel(context.DeadlineExceeded)
	})
	defer timer.Stop()
	var lastRelay string
	for replies := range 10 {
		response, recvErr := stream.Recv()
		if ctx.Err() != nil {
			if context.Cause(ctx) == context.DeadlineExceeded {
				return E.New("no reply from ", target, " after ", timeout)
			}
			if replies > 0 {
				return nil
			}
			return E.New("interrupted")
		}
		if recvErr != nil {
			return recvErr
		}
		if response.GetError() != "" {
			return E.New("ping error: ", response.GetError())
		}
		timer.Reset(timeout)
		via := response.GetEndpoint()
		if via == "" {
			via, lastRelay = relay(response)
		}
		latency := time.Duration(response.GetLatencyMs() * float64(time.Millisecond))
		rounded := latency.Round(time.Millisecond)
		if rounded == 0 {
			rounded = latency.Round(time.Microsecond)
		}
		os.Stdout.WriteString(F.ToString("pong from ", target, " via ", via, " in ", rounded, "\n"))
		if response.GetEndpoint() != "" {
			return nil
		}
	}
	if lastRelay != "" {
		os.Stdout.WriteString("direct connection not established, relayed by " + lastRelay + "\n")
	} else {
		os.Stdout.WriteString("direct connection not established\n")
	}
	return nil
}
