package main

import (
	"strings"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing/common"

	"github.com/spf13/cobra"
)

var commandAPINetBirdExitNodeList = &cobra.Command{
	Use:   "list",
	Short: "List available NetBird exit nodes",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAPINetBirdExitNodeList()
	},
}

func init() {
	commandAPINetBirdExitNode.AddCommand(commandAPINetBirdExitNodeList)
}

func runAPINetBirdExitNodeList() error {
	endpoint, err := readNetBirdStatus()
	if err != nil {
		return err
	}
	table := tableWriter{
		header:       []string{"NETWORK", "PEER", "IP", "CONNECTION", "ACTIVE"},
		emptyMessage: "no exit nodes",
	}
	exitNode := endpoint.GetExitNode()
	for _, network := range endpoint.GetExitNodes() {
		publicKeys := common.Uniq(common.FlatMap(network.GetRoutes(), (*daemon.NetBirdNetworkRoute).GetPeers))
		for _, publicKey := range publicKeys {
			peer := findNetBirdPeer(endpoint, publicKey)
			if peer == nil {
				continue
			}
			var families []string
			if active := exitNode.GetIpv4(); active.GetNetworkID() == network.GetId() && active.GetPublicKey() == publicKey {
				families = append(families, "IPv4")
			}
			if active := exitNode.GetIpv6(); active.GetNetworkID() == network.GetId() && active.GetPublicKey() == publicKey {
				families = append(families, "IPv6")
			}
			entry := netbirdPeerEntry{peer: peer}
			identity := entry.identity()
			table.addRow(
				network.GetId(),
				identity.name(),
				identity.address(),
				formatNetBirdConnection(entry),
				strings.Join(families, ", "),
			)
		}
	}
	table.flush()
	return nil
}
