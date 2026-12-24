package main

import (
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing/common"

	"github.com/spf13/cobra"
)

var commandAPINetBirdExitNodeSet = &cobra.Command{
	Use:   "set <network|peer>",
	Short: "Use a NetBird network or peer as exit node",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAPINetBirdExitNodeSet(args[0])
	},
}

func init() {
	commandAPINetBirdExitNode.AddCommand(commandAPINetBirdExitNodeSet)
}

func runAPINetBirdExitNodeSet(selector string) error {
	clientConn, client, err := createAPIClient()
	if err != nil {
		return err
	}
	defer clientConn.Close()
	endpoint, err := fetchNetBirdStatus(client)
	if err != nil {
		return err
	}
	selection := &daemon.NetBirdExitNodeSelection{Mode: adapter.NetBirdExitNetwork, NetworkID: selector}
	if !common.Any(endpoint.GetExitNodes(), func(it *daemon.NetBirdNetwork) bool { return it.GetId() == selector }) {
		entry, err := resolveNetBirdPeer(netbirdPeerEntries(endpoint), selector)
		if err != nil {
			return err
		}
		selection = &daemon.NetBirdExitNodeSelection{Mode: adapter.NetBirdExitPeer, PublicKey: entry.peer.GetPublicKey()}
	}
	_, err = client.SetNetBirdExitNode(globalCtx, &daemon.SetNetBirdExitNodeRequest{
		EndpointTag: endpoint.GetStatus().GetEndpointTag(),
		Selection:   selection,
	})
	return err
}
