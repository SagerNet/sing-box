package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/sagernet/sing-box/adapter"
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
		newVPNCommand(C.VPNOpenConnect, C.TypeOpenConnect),
		newVPNCommand(C.VPNOpenVPN, C.TypeOpenVPNClient),
		newVPNCommand(C.VPNIKEv2, C.TypeIKEv2Client),
		newVPNCommand(C.VPNSSTP, C.TypeSSTPClient),
	)
}

type vpnCommand struct {
	authCommand      string
	domain           string
	endpointType     string
	endpointTag      string
	callbackPort     uint16
	device           bool
	challengePending bool
}

func newVPNCommand(name string, endpointType string) *cobra.Command {
	v := &vpnCommand{domain: strings.ToLower(name), endpointType: endpointType}
	command := &cobra.Command{
		Use:   v.domain,
		Short: "Manage " + name + " endpoints",
	}
	command.PersistentFlags().StringVarP(&v.endpointTag, "endpoint", "e", "", name+" endpoint tag")
	command.AddCommand(v.statusCommand(name))
	if endpointType != C.TypeOpenConnect && endpointType != C.TypeOpenVPNClient {
		return command
	}
	v.authCommand = v.domain + " auth"
	auth := &cobra.Command{
		Use:   "auth",
		Short: "Answer " + name + " authentication challenges",
		Args:  cobra.NoArgs,
		RunE:  v.runAuth,
	}
	if endpointType == C.TypeOpenConnect {
		auth.Flags().Uint16Var(&v.callbackPort, "callback-port", 8020, "Local port for the browser single sign-on callback listener")
	}
	command.AddCommand(auth)
	return command
}

func (v *vpnCommand) statusCommand(name string) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Print " + name + " endpoint status",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return v.run(globalCtx, false)
		},
	}
}

func (v *vpnCommand) runAuth(cmd *cobra.Command, args []string) error {
	ctx, cancel := signal.NotifyContext(globalCtx, os.Interrupt, syscall.SIGTERM)
	defer cancel()
	err := v.run(ctx, true)
	if err != nil && ctx.Err() != nil {
		if v.challengePending {
			writeAuthLine("authentication is still pending — run this command again to continue")
		}
		os.Exit(130)
	}
	return wrapAuthError(v.authCommand, err)
}

func (v *vpnCommand) run(ctx context.Context, authenticate bool) error {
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
	if authenticate && v.endpointType == C.TypeNetBird {
		return v.loginNetBird(ctx, client, vpn)
	}
	stream, err := vpn.Subscribe(ctx)
	if err != nil {
		return err
	}
	endpoints, err := recvVPNStatus(stream)
	if err != nil {
		return err
	}
	endpoints = common.Filter(endpoints, func(endpoint *daemon.VPNEndpointStatus) bool {
		return endpoint.EndpointType == v.endpointType && (v.endpointTag == "" || endpoint.EndpointTag == v.endpointTag)
	})
	if len(endpoints) == 0 {
		if v.endpointTag != "" {
			return E.New("endpoint not found: ", v.endpointTag)
		}
		if authenticate {
			return E.New("no ", v.domain, " endpoint is configured")
		}
		writeStderrLine("no " + v.domain + " endpoint is configured")
		return nil
	}
	if !authenticate {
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
	endpoint, err := newVPNAuthStatus(endpoints[0], false)
	if err != nil {
		return err
	}
	switch endpoint.State {
	case adapter.VPNStateConnected:
		return E.New("endpoint ", endpoint.EndpointTag, " is already connected")
	case adapter.VPNStateError:
		return E.New("endpoint ", endpoint.EndpointTag, " failed: ", endpoint.Error)
	}
	return v.authenticate(ctx, vpn, endpoint, func() (vpnAuthStatus, error) {
		endpoints, err := recvVPNStatus(stream)
		if err != nil {
			return vpnAuthStatus{}, err
		}
		current := common.Find(endpoints, func(candidate *daemon.VPNEndpointStatus) bool {
			return candidate.EndpointTag == endpoint.EndpointTag && candidate.EndpointType == endpoint.EndpointType
		})
		if current == nil {
			return vpnAuthStatus{}, E.New("endpoint not found: ", endpoint.EndpointTag)
		}
		return newVPNAuthStatus(current, false)
	})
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
