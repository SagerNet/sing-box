package main

import (
	"github.com/sagernet/sing-box/daemon"

	"github.com/spf13/cobra"
)

var commandAPINetBirdLogin = &cobra.Command{
	Use:   "login",
	Short: "Retry a failed or canceled NetBird login",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAPINetBirdLogin()
	},
}

func init() {
	commandAPINetBirdLogin.Flags().StringVar(&commandAPINetBirdFlagEndpoint, "endpoint", "", commandAPINetBirdEndpointUsage)
	commandAPINetBird.AddCommand(commandAPINetBirdLogin)
}

func runAPINetBirdLogin() error {
	clientConn, client, err := createAPIClient()
	if err != nil {
		return err
	}
	defer clientConn.Close()
	_, err = client.NetBirdLogin(globalCtx, &daemon.NetBirdLoginRequest{
		EndpointTag: commandAPINetBirdFlagEndpoint,
	})
	return err
}
