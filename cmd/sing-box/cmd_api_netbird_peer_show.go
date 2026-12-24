package main

import (
	"strings"

	"github.com/sagernet/sing-box/dns"
	F "github.com/sagernet/sing/common/format"

	"github.com/spf13/cobra"
)

var commandAPINetBirdPeerShow = &cobra.Command{
	Use:   "show <peer>",
	Short: "Print NetBird peer details",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAPINetBirdPeerShow(args[0])
	},
}

func init() {
	commandAPINetBirdPeer.AddCommand(commandAPINetBirdPeerShow)
}

func runAPINetBirdPeerShow(selector string) error {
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
	peer := entry.peer
	exitNode := "no"
	if peer.GetExitNode() {
		exitNode = "in use"
	} else if peer.GetExitNodeOption() {
		exitNode = "offered"
	}
	var block blockWriter
	block.addLine("DNS name", dns.FqdnToDomain(peer.GetFqdn()))
	block.addLine("Host name", peer.GetHostName())
	block.addLine("Public key", peer.GetPublicKey())
	block.addLine("Agent version", peer.GetAgentVersion())
	block.addLine("IPs", strings.Join(peer.GetNetBirdIPs(), ", "))
	block.addLine("Connection", formatNetBirdConnection(entry))
	block.addLine("Endpoint", peer.GetEndpoint())
	block.addLine("Relay server", peer.GetRelayServer())
	block.addLine("Expired", formatYesNo(peer.GetExpired()))
	block.addLine("Exit node", exitNode)
	block.addLine("Rx bytes", F.ToString(peer.GetRxBytes()))
	block.addLine("Tx bytes", F.ToString(peer.GetTxBytes()))
	block.flush()
	return nil
}
