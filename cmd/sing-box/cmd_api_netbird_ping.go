package main

import (
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/sagernet/sing-box/daemon"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"

	"github.com/spf13/cobra"
)

const (
	commandAPINetBirdPingCount   = 10
	commandAPINetBirdPingTimeout = 25 * time.Second
)

var commandAPINetBirdPing = &cobra.Command{
	Use:   "ping <peer>",
	Short: "Ping a NetBird peer",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAPINetBirdPing(args[0])
	},
}

func init() {
	commandAPINetBirdPing.Flags().StringVar(&commandAPINetBirdFlagEndpoint, "endpoint", "", commandAPINetBirdEndpointUsage)
	commandAPINetBird.AddCommand(commandAPINetBirdPing)
}

func runAPINetBirdPing(selector string) error {
	clientConn, client, err := createAPIClient()
	if err != nil {
		return err
	}
	defer clientConn.Close()
	endpoint, err := fetchNetBirdStatus(client)
	if err != nil {
		return err
	}
	entry, err := resolveNetBirdPeer(netbirdPeerEntries(endpoint), selector)
	if err != nil {
		return err
	}
	peerAddress := netbirdPeerAddress(entry.peer)
	peerName, _, _ := strings.Cut(netbirdPeerName(entry.peer), ".")
	ctx, cancel := signal.NotifyContext(globalCtx, os.Interrupt, syscall.SIGTERM)
	defer cancel()
	stream, err := client.StartNetBirdPing(ctx, &daemon.NetBirdPingRequest{
		EndpointTag: endpoint.GetStatus().GetEndpointTag(),
		PublicKey:   entry.peer.GetPublicKey(),
	})
	if err != nil {
		return err
	}
	responses := make(chan *daemon.NetBirdPingResponse)
	streamErrors := make(chan error, 1)
	go func() {
		for {
			pingResponse, pingErr := stream.Recv()
			if pingErr != nil {
				streamErrors <- pingErr
				return
			}
			select {
			case responses <- pingResponse:
			case <-ctx.Done():
				return
			}
		}
	}()
	timer := time.NewTimer(commandAPINetBirdPingTimeout)
	defer timer.Stop()
	var (
		pongCount       int
		lastRelayServer string
	)
	for pongCount < commandAPINetBirdPingCount {
		var (
			response *daemon.NetBirdPingResponse
			recvErr  error
		)
		select {
		case response = <-responses:
		case recvErr = <-streamErrors:
		case <-timer.C:
			return E.New("no reply from ", peerName, " (", peerAddress, ") after ", commandAPINetBirdPingTimeout.String())
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			if pongCount > 0 {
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
		os.Stdout.WriteString(formatNetBirdPong(peerName, peerAddress, response) + "\n")
		pongCount++
		if response.GetEndpoint() != "" {
			return nil
		}
		lastRelayServer = response.GetRelayServer()
		timer.Reset(commandAPINetBirdPingTimeout)
	}
	if lastRelayServer != "" {
		os.Stdout.WriteString(F.ToString("direct connection not established, relayed by ", lastRelayServer, "\n"))
	} else {
		os.Stdout.WriteString("direct connection not established\n")
	}
	return nil
}

func formatNetBirdPong(peerName string, peerAddress string, response *daemon.NetBirdPingResponse) string {
	via := response.GetEndpoint()
	if via == "" {
		via = F.ToString("relay ", response.GetRelayServer())
	}
	latency := time.Duration(response.GetLatencyMs() * float64(time.Millisecond))
	rounded := latency.Round(time.Millisecond)
	if rounded == 0 {
		rounded = latency.Round(time.Microsecond)
	}
	return F.ToString("pong from ", peerName, " (", peerAddress, ") via ", via, " in ", rounded.String())
}
