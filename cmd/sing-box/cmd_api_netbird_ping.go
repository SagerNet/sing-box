package main

import (
	"context"
	"time"

	"github.com/sagernet/sing-box/daemon"

	"github.com/spf13/cobra"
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
	entry, err := resolvePeer(netbirdPeerEntries(endpoint), selector)
	if err != nil {
		return err
	}
	return runPeerPing(entry.identity(), 25*time.Second, func(ctx context.Context) (pingStream[*daemon.NetBirdPingResponse], error) {
		return client.StartNetBirdPing(ctx, &daemon.NetBirdPingRequest{
			EndpointTag: endpoint.GetStatus().GetEndpointTag(),
			PublicKey:   entry.peer.GetPublicKey(),
		})
	}, func(response *daemon.NetBirdPingResponse) (string, string) {
		server := response.GetRelayServer()
		if server == "" {
			return "relay", ""
		}
		return "relay " + server, server
	})
}
