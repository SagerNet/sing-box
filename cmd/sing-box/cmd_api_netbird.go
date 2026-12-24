package main

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/daemon"
	E "github.com/sagernet/sing/common/exceptions"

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
	v := &vpnCommand{
		domain:       commandAPINetBird.Name(),
		endpointType: C.TypeNetBird,
		authCommand:  "netbird login",
	}
	status := v.statusCommand(C.VPNNetBird)
	status.Flags().StringVarP(&v.endpointTag, "endpoint", "e", "", "NetBird endpoint tag")
	login := &cobra.Command{
		Use:   "login",
		Short: "Start or resume NetBird login and wait for authentication",
		Args:  cobra.NoArgs,
		RunE:  v.runAuth,
	}
	login.Flags().StringVarP(&v.endpointTag, "endpoint", "e", "", commandAPINetBirdEndpointUsage)
	login.Flags().BoolVar(&v.device, "device", false, "Log in with a device code on another device when supported")
	commandAPINetBird.AddCommand(status, login)
}

func readNetBirdStatus() (*daemon.NetBirdEndpointStatus, error) {
	clientConn, client, err := createAPIClient()
	if err != nil {
		return nil, err
	}
	defer clientConn.Close()
	return fetchNetBirdStatus(client)
}

func fetchNetBirdStatus(client daemon.StartedServiceClient) (*daemon.NetBirdEndpointStatus, error) {
	ctx, cancel := context.WithCancel(globalCtx)
	defer cancel()
	stream, err := client.SubscribeNetBirdStatus(ctx, &daemon.NetBirdStatusRequest{EndpointTag: commandAPINetBirdFlagEndpoint})
	if err != nil {
		return nil, err
	}
	status, err := stream.Recv()
	if err != nil {
		return nil, err
	}
	if status.Status.State == adapter.VPNStateSuspended {
		return nil, E.New("endpoint ", status.Status.EndpointTag, " is suspended")
	}
	return status, nil
}
