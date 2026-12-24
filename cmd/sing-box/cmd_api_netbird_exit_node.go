package main

import (
	"cmp"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/daemon"

	"github.com/spf13/cobra"
)

var commandAPINetBirdExitNode = &cobra.Command{
	Use:   "exit-node",
	Short: "Print the current NetBird exit node",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAPINetBirdExitNode()
	},
}

func init() {
	commandAPINetBirdExitNode.PersistentFlags().StringVar(&commandAPINetBirdFlagEndpoint, "endpoint", "", commandAPINetBirdEndpointUsage)
	commandAPINetBird.AddCommand(commandAPINetBirdExitNode)
}

func runAPINetBirdExitNode() error {
	clientConn, client, err := createAPIClient()
	if err != nil {
		return err
	}
	defer clientConn.Close()
	endpoint, err := fetchNetBirdStatus(client)
	if err != nil {
		return err
	}
	exitNode := endpoint.GetExitNode()
	var selection string
	switch mode := exitNode.GetSelection().GetMode(); mode {
	case adapter.NetBirdExitDefault:
		selection = "default (" + cmp.Or(exitNode.GetDefaultExitNode(), "automatic") + ")"
	case adapter.NetBirdExitNetwork:
		selection = "network " + exitNode.GetSelection().GetNetworkID()
	case adapter.NetBirdExitPeer:
		selection = "peer " + netbirdPeerNameByKey(endpoint, exitNode.GetSelection().GetPublicKey())
	default:
		selection = mode
	}
	var block blockWriter
	block.addLine("Selection", selection)
	block.addLine("IPv4", formatNetBirdActiveExitNode(endpoint, exitNode.GetIpv4()))
	block.addLine("IPv6", formatNetBirdActiveExitNode(endpoint, exitNode.GetIpv6()))
	if exitNode.GetError() != "" {
		block.addLine("Error", exitNode.GetError())
	}
	block.flush()
	return nil
}

func formatNetBirdActiveExitNode(endpoint *daemon.NetBirdEndpointStatus, active *daemon.NetBirdActiveExitNode) string {
	if active == nil {
		return "none"
	}
	return active.GetNetworkID() + " via " + netbirdPeerNameByKey(endpoint, active.GetPublicKey())
}
