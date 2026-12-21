package main

import (
	"context"
	"time"

	"github.com/sagernet/sing-box/daemon"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"

	"github.com/spf13/cobra"
)

var commandAPITailscalePing = &cobra.Command{
	Use:   "ping <peer>",
	Short: "Ping a Tailscale peer",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAPITailscalePing(args[0])
	},
}

func init() {
	commandAPITailscalePing.Flags().StringVar(&commandAPITailscaleFlagEndpoint, "endpoint", "", commandAPITailscaleEndpointUsage)
	commandAPITailscale.AddCommand(commandAPITailscalePing)
}

func runAPITailscalePing(selector string) error {
	clientConn, client, err := createAPIClient()
	if err != nil {
		return err
	}
	defer clientConn.Close()
	endpoint, err := fetchTailscaleEndpoint(client)
	if err != nil {
		return err
	}
	entry, err := resolvePeer(tailscalePeerEntries(endpoint), selector)
	if err != nil {
		return err
	}
	peer := entry.identity()
	if peer.address() == "" {
		return E.New("peer has no tailscale address: ", peer.name())
	}
	return runPeerPing(peer, 5*time.Second, func(ctx context.Context) (pingStream[*daemon.TailscalePingResponse], error) {
		return client.StartTailscalePing(ctx, &daemon.TailscalePingRequest{
			EndpointTag: endpoint.GetEndpointTag(),
			PeerIP:      peer.address(),
		})
	}, func(response *daemon.TailscalePingResponse) (string, string) {
		if response.GetPeerRelay() != "" {
			server := "peer relay " + response.GetPeerRelay()
			return server, server
		}
		if response.GetDerpRegionCode() != "" {
			return F.ToString("DERP(", response.GetDerpRegionCode(), ")"), ""
		}
		return F.ToString("DERP(", response.GetDerpRegionID(), ")"), ""
	})
}
