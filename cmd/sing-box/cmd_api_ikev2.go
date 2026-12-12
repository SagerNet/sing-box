package main

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/daemon"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"

	"github.com/spf13/cobra"
	"google.golang.org/protobuf/types/known/emptypb"
)

var commandAPIIKEv2 = &cobra.Command{
	Use:   "ikev2",
	Short: "Inspect IKEv2 endpoints",
}

var commandAPIIKEv2Status = &cobra.Command{
	Use:   "status",
	Short: "Print IKEv2 endpoint status",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAPIIKEv2Status()
	},
}

func init() {
	commandAPIIKEv2.AddCommand(commandAPIIKEv2Status)
	commandAPIRoot.AddCommand(commandAPIIKEv2)
}

func runAPIIKEv2Status() error {
	clientConn, client, err := createAPIClient()
	if err != nil {
		return err
	}
	defer clientConn.Close()
	ctx, cancel := context.WithCancel(globalCtx)
	defer cancel()
	stream, err := client.SubscribeIKEv2Status(ctx, &emptypb.Empty{})
	if err != nil {
		return err
	}
	update, err := stream.Recv()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return E.New("api service closed the status stream")
		}
		return err
	}
	endpoints := update.GetEndpoints()
	if len(endpoints) == 0 {
		writeStderrLine("no ikev2 endpoint is configured")
		return nil
	}
	for index, endpointStatus := range endpoints {
		if index > 0 {
			os.Stdout.WriteString("\n")
		}
		writeIKEv2StatusBlock(endpointStatus)
	}
	return nil
}

func writeIKEv2StatusBlock(endpointStatus *daemon.IKEv2EndpointStatus) {
	var block blockWriter
	block.addLine("Endpoint", endpointStatus.GetEndpointTag())
	block.addLine("State", endpointStatus.GetState())
	tunnelInfo := endpointStatus.GetTunnelInfo()
	switch {
	case tunnelInfo != nil:
		block.addLine("Server", tunnelInfo.GetServer())
		block.addLine("Transport", tunnelInfo.GetTransport())
		if tunnelInfo.GetLocalAddress() != "" {
			block.addLine("Local address", tunnelInfo.GetLocalAddress())
		}
		if tunnelInfo.GetRemoteAddress() != "" {
			block.addLine("Remote address", tunnelInfo.GetRemoteAddress())
		}
		if len(tunnelInfo.GetIpv4()) > 0 {
			block.addLine("IPv4", strings.Join(tunnelInfo.GetIpv4(), ", "))
		}
		if len(tunnelInfo.GetIpv6()) > 0 {
			block.addLine("IPv6", strings.Join(tunnelInfo.GetIpv6(), ", "))
		}
		if len(tunnelInfo.GetDns()) > 0 {
			block.addLine("DNS", strings.Join(tunnelInfo.GetDns(), ", "))
		}
		if tunnelInfo.GetMtu() > 0 {
			block.addLine("MTU", F.ToString(tunnelInfo.GetMtu()))
		}
		block.addLine("Connected since", formatVPNConnectedSince(tunnelInfo.GetConnectedSince()))
	case endpointStatus.GetState() == adapter.IKEv2StateError:
		block.addLine("Error", endpointStatus.GetError())
	case endpointStatus.GetLastError() != "":
		block.addLine("Last error", endpointStatus.GetLastError())
	}
	block.flush()
}
