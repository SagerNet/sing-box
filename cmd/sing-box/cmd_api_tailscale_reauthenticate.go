package main

import (
	"context"
	"os"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"

	"github.com/spf13/cobra"
	"google.golang.org/protobuf/types/known/emptypb"
)

var commandAPITailscaleReauthenticate = &cobra.Command{
	Use:   "reauthenticate",
	Short: "Reauthenticate with the Tailscale network without logging out",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAPITailscaleReauthenticate()
	},
}

func init() {
	commandAPITailscaleReauthenticate.Flags().StringVar(&commandAPITailscaleFlagEndpoint, "endpoint", "", commandAPITailscaleEndpointUsage)
	commandAPITailscale.AddCommand(commandAPITailscaleReauthenticate)
}

func runAPITailscaleReauthenticate() error {
	clientConn, client, err := createAPIClient()
	if err != nil {
		return err
	}
	defer clientConn.Close()
	endpoint, err := fetchTailscaleEndpoint(client)
	if err != nil {
		return err
	}
	endpointTag := endpoint.GetEndpointTag()
	if endpoint.GetKeyAuth() {
		return E.New("endpoint ", endpointTag, " is authenticated with an auth key")
	}
	ctx, cancel := context.WithCancel(globalCtx)
	defer cancel()
	stream, err := client.SubscribeTailscaleStatus(ctx, &emptypb.Empty{})
	if err != nil {
		return err
	}
	_, err = client.TailscaleReauthenticate(ctx, &daemon.TailscaleReauthenticateRequest{
		EndpointTag: endpointTag,
	})
	if err != nil {
		return err
	}
	var authURL string
	for {
		update, err := stream.Recv()
		if err != nil {
			return err
		}
		endpoint = common.Find(update.GetEndpoints(), func(it *daemon.TailscaleEndpointStatus) bool {
			return it.GetEndpointTag() == endpointTag
		})
		if endpoint == nil {
			return E.New("endpoint not found: ", endpointTag)
		}
		switch {
		case endpoint.GetBackendState() == "Stopped":
			return E.New("endpoint ", endpointTag, " is suspended")
		case endpoint.GetAuthURL() != "" && endpoint.GetAuthURL() != authURL:
			authURL = endpoint.GetAuthURL()
			os.Stdout.WriteString("To authenticate, visit: " + authURL + "\n")
		case authURL != "" && endpoint.GetAuthURL() == "" && endpoint.GetBackendState() == "Running":
			os.Stdout.WriteString(endpointTag + ": authenticated\n")
			return nil
		}
	}
}
