package main

import (
	"slices"
	"strings"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing/common"

	"github.com/spf13/cobra"
)

var commandAPINetBirdNetwork = &cobra.Command{
	Use:   "network",
	Short: "Manage NetBird networks",
}

var commandAPINetBirdNetworkList = &cobra.Command{
	Use:   "list",
	Short: "List NetBird networks",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAPINetBirdNetworkList()
	},
}

var commandAPINetBirdNetworkEnable = &cobra.Command{
	Use:   "enable <network>...",
	Short: "Enable NetBird networks",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAPINetBirdSetNetworks(args, true)
	},
}

var commandAPINetBirdNetworkDisable = &cobra.Command{
	Use:   "disable <network>...",
	Short: "Disable NetBird networks",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAPINetBirdSetNetworks(args, false)
	},
}

func init() {
	commandAPINetBirdNetwork.PersistentFlags().StringVar(&commandAPINetBirdFlagEndpoint, "endpoint", "", commandAPINetBirdEndpointUsage)
	commandAPINetBirdNetwork.AddCommand(commandAPINetBirdNetworkList, commandAPINetBirdNetworkEnable, commandAPINetBirdNetworkDisable)
	commandAPINetBird.AddCommand(commandAPINetBirdNetwork)
}

func runAPINetBirdNetworkList() error {
	clientConn, client, err := createAPIClient()
	if err != nil {
		return err
	}
	defer clientConn.Close()
	endpoint, err := fetchNetBirdStatus(client)
	if err != nil {
		return err
	}
	table := tableWriter{
		header:       []string{"NETWORK", "ENABLED", "ROUTE", "ADDRESSES", "ACTIVE PEER"},
		emptyMessage: "no networks",
	}
	for _, network := range endpoint.GetNetworks() {
		for _, route := range network.GetRoutes() {
			destinations := slices.Clone(route.GetDomains())
			if route.GetPrefix() != "" {
				destinations = append(destinations, route.GetPrefix())
			}
			var activePeer string
			if route.GetActivePeer() != "" {
				activePeer = netbirdPeerNameByKey(endpoint, route.GetActivePeer())
			}
			table.addRow(
				network.GetId(),
				formatYesNo(network.GetEnabled()),
				strings.Join(destinations, ", "),
				strings.Join(route.GetAddresses(), ", "),
				activePeer,
			)
		}
	}
	table.flush()
	return nil
}

func runAPINetBirdSetNetworks(networkIDs []string, enabled bool) error {
	clientConn, client, err := createAPIClient()
	if err != nil {
		return err
	}
	defer clientConn.Close()
	_, err = client.SetNetBirdNetworks(globalCtx, &daemon.SetNetBirdNetworksRequest{
		EndpointTag: commandAPINetBirdFlagEndpoint,
		NetworkIDs:  common.Uniq(networkIDs),
		Enabled:     enabled,
	})
	return err
}
