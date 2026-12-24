package main

import (
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/daemon"

	"github.com/spf13/cobra"
)

var commandAPINetBirdExitNodeClear = &cobra.Command{
	Use:   "clear",
	Short: "Stop using a NetBird exit node",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAPINetBirdExitNodeClear()
	},
}

func init() {
	commandAPINetBirdExitNode.AddCommand(commandAPINetBirdExitNodeClear)
}

func runAPINetBirdExitNodeClear() error {
	clientConn, client, err := createAPIClient()
	if err != nil {
		return err
	}
	defer clientConn.Close()
	_, err = client.SetNetBirdExitNode(globalCtx, &daemon.SetNetBirdExitNodeRequest{
		EndpointTag: commandAPINetBirdFlagEndpoint,
		Selection:   &daemon.NetBirdExitNodeSelection{Mode: adapter.NetBirdExitDisabled},
	})
	return err
}
