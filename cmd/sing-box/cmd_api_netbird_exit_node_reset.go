package main

import (
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/daemon"

	"github.com/spf13/cobra"
)

var commandAPINetBirdExitNodeReset = &cobra.Command{
	Use:   "reset",
	Short: "Use the default NetBird exit node",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAPINetBirdExitNodeReset()
	},
}

func init() {
	commandAPINetBirdExitNode.AddCommand(commandAPINetBirdExitNodeReset)
}

func runAPINetBirdExitNodeReset() error {
	clientConn, client, err := createAPIClient()
	if err != nil {
		return err
	}
	defer clientConn.Close()
	_, err = client.SetNetBirdExitNode(globalCtx, &daemon.SetNetBirdExitNodeRequest{
		EndpointTag: commandAPINetBirdFlagEndpoint,
		Selection:   &daemon.NetBirdExitNodeSelection{Mode: adapter.NetBirdExitDefault},
	})
	return err
}
