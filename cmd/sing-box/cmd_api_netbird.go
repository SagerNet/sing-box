package main

import (
	"context"

	"github.com/sagernet/sing-box/daemon"

	"github.com/spf13/cobra"
)

const commandAPINetBirdEndpointUsage = "NetBird endpoint tag (default: the only NetBird endpoint)"

var commandAPINetBirdFlagEndpoint string

var commandAPINetBird = &cobra.Command{
	Use:   "netbird",
	Short: "Manage NetBird endpoints",
}

func init() {
	commandAPIRoot.AddCommand(commandAPINetBird)
}

func fetchNetBirdStatus(client daemon.StartedServiceClient) (*daemon.NetBirdEndpointStatus, error) {
	ctx, cancel := context.WithCancel(globalCtx)
	defer cancel()
	stream, err := client.SubscribeNetBirdStatus(ctx, &daemon.NetBirdStatusRequest{EndpointTag: commandAPINetBirdFlagEndpoint})
	if err != nil {
		return nil, err
	}
	return stream.Recv()
}
