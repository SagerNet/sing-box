package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/daemon/vpnclient"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"

	"github.com/spf13/cobra"
	"google.golang.org/protobuf/types/known/emptypb"
)

func init() {
	commandAPIRoot.AddCommand(
		newVPNCommand("VPN", ""),
		newVPNCommand(C.VPNOpenConnect, C.TypeOpenConnect),
		newVPNCommand(C.VPNOpenVPN, C.TypeOpenVPNClient),
	)
}

type vpnCommand struct {
	domain       string
	endpointType string
	endpointTag  string
	callbackPort uint16
	device       bool
	codeIssued   bool
}

func newVPNCommand(name string, endpointType string) *cobra.Command {
	v := &vpnCommand{domain: strings.ToLower(name), endpointType: endpointType}
	command := &cobra.Command{
		Use:   v.domain,
		Short: "Manage " + name + " endpoints",
	}
	command.PersistentFlags().StringVarP(&v.endpointTag, "endpoint", "e", "", name+" endpoint tag")
	command.AddCommand(&cobra.Command{
		Use:   "status",
		Short: "Print " + name + " endpoint status",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return v.run(globalCtx, "status")
		},
	})
	auth := &cobra.Command{
		Use:   "auth",
		Short: "Answer " + name + " authentication challenges",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := signal.NotifyContext(globalCtx, os.Interrupt, syscall.SIGTERM)
			defer cancel()
			err := v.run(ctx, "auth")
			if err != nil && ctx.Err() != nil {
				writeAuthLine(`interrupted; the challenge is still pending — run "sing-box api ` + v.domain + ` auth" again, or "sing-box api ` + v.domain + ` cancel" to cancel it`)
				os.Exit(130)
			}
			return wrapAuthError(v.domain, err)
		},
	}
	auth.Flags().Uint16Var(&v.callbackPort, "callback-port", 8020, "Local port for the browser single sign-on callback listener")
	if endpointType == "" {
		auth.Flags().BoolVar(&v.device, "device", false, "Log in with a device code on another device when supported")
	}
	command.AddCommand(auth, &cobra.Command{
		Use:   "cancel",
		Short: "Cancel the pending " + name + " authentication challenge",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return v.run(globalCtx, "cancel")
		},
	})
	return command
}

func (v *vpnCommand) run(ctx context.Context, action string) error {
	clientConn, client, err := createAPIClient()
	if err != nil {
		return err
	}
	defer clientConn.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	version, err := client.GetVersion(ctx, &emptypb.Empty{})
	if err != nil {
		return err
	}
	vpn := vpnclient.New(client, version.ApiVersion)
	stream, err := vpn.Subscribe(ctx)
	if err != nil {
		return err
	}
	endpoints, err := recvVPNStatus(stream)
	if err != nil {
		return err
	}
	endpoints = common.Filter(endpoints, func(endpoint *daemon.VPNEndpointStatus) bool {
		return (v.endpointType == "" || endpoint.EndpointType == v.endpointType) &&
			(v.endpointTag == "" || endpoint.EndpointTag == v.endpointTag)
	})
	if len(endpoints) == 0 {
		if v.endpointTag != "" {
			return E.New("endpoint not found: ", v.endpointTag)
		}
		if action != "status" {
			return E.New("no ", v.domain, " endpoint is configured")
		}
		writeStderrLine("no " + v.domain + " endpoint is configured")
		return nil
	}
	if action == "status" {
		for index, endpoint := range endpoints {
			if index > 0 {
				os.Stdout.WriteString("\n")
			}
			v.writeStatus(endpoint)
		}
		return nil
	}
	if len(endpoints) > 1 {
		return E.New("multiple ", v.domain, " endpoints; select one with -e: ", strings.Join(common.Map(endpoints, func(endpoint *daemon.VPNEndpointStatus) string {
			return endpoint.EndpointTag
		}), ", "))
	}
	endpoint := endpoints[0]
	if action == "auth" {
		return v.authenticate(ctx, vpn, stream, endpoint)
	}
	if endpoint.AuthChallenge == nil {
		return E.New("no pending authentication challenge on ", endpoint.EndpointTag)
	}
	err = vpn.Cancel(ctx, endpoint.EndpointType, &daemon.VPNAuthChallengeCancel{
		EndpointTag: endpoint.EndpointTag,
		ChallengeID: endpoint.AuthChallenge.Id,
	})
	if err != nil {
		return err
	}
	os.Stdout.WriteString(endpoint.EndpointTag + ": authentication challenge canceled\n")
	return nil
}

func recvVPNStatus(stream vpnclient.Stream) ([]*daemon.VPNEndpointStatus, error) {
	update, err := stream.Recv()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, E.New("api service closed the status stream")
		}
		return nil, err
	}
	return update.Endpoints, nil
}
