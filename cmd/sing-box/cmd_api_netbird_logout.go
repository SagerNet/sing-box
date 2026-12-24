package main

import (
	"github.com/sagernet/sing-box/daemon"

	"github.com/spf13/cobra"
)

var commandAPINetBirdLogout = &cobra.Command{
	Use:   "logout",
	Short: "Log out of the NetBird network",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAPINetBirdLogout()
	},
}

func init() {
	commandAPINetBirdLogout.Flags().StringVar(&commandAPINetBirdFlagEndpoint, "endpoint", "", commandAPINetBirdEndpointUsage)
	commandAPINetBird.AddCommand(commandAPINetBirdLogout)
}

func runAPINetBirdLogout() error {
	clientConn, client, err := createAPIClient()
	if err != nil {
		return err
	}
	defer clientConn.Close()
	_, err = client.NetBirdLogout(globalCtx, &daemon.NetBirdLogoutRequest{
		EndpointTag: commandAPINetBirdFlagEndpoint,
	})
	return err
}
