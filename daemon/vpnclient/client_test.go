package vpnclient_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/daemon/vpnclient"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/emptypb"
)

type vpnEndpoint struct {
	adapter.Endpoint
	kind      string
	challenge adapter.VPNAuthChallenge
}

func (e vpnEndpoint) Tag() string                    { return e.challenge.ID }
func (e vpnEndpoint) Type() string                   { return e.kind }
func (e vpnEndpoint) StatusUpdated() <-chan struct{} { return nil }
func (e vpnEndpoint) VPNStatus() adapter.VPNStatus {
	return adapter.VPNStatus{AuthChallenge: &e.challenge}
}

type vpnEndpoints struct {
	adapter.EndpointManager
	endpoints []adapter.Endpoint
}

func (m vpnEndpoints) Endpoints() []adapter.Endpoint { return m.endpoints }

func statusClient(t *testing.T, server daemon.StartedServiceServer) daemon.StartedServiceClient {
	t.Helper()
	listener := bufconn.Listen(1 << 16)
	s := grpc.NewServer()
	daemon.RegisterStartedServiceServer(s, server)
	go s.Serve(listener)
	t.Cleanup(s.Stop)
	conn, err := grpc.NewClient("passthrough:///vpn", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}))
	require.NoError(t, err)
	t.Cleanup(func() { conn.Close() })
	return daemon.NewStartedServiceClient(conn)
}

func TestVPNAuthLinks(t *testing.T) {
	deadline := time.Now().Add(time.Minute)
	ctx := service.ContextWith[adapter.EndpointManager](t.Context(), vpnEndpoints{endpoints: []adapter.Endpoint{
		vpnEndpoint{kind: C.TypeOpenVPNClient, challenge: adapter.VPNAuthChallenge{
			ID:       "openvpn",
			Deadline: deadline,
			Links:    &adapter.VPNAuthLinks{URLs: []adapter.VPNAuthURL{{URL: "https://vpn.example"}}},
		}},
		vpnEndpoint{kind: C.TypeNetBird, challenge: adapter.VPNAuthChallenge{
			ID: "netbird",
			Links: &adapter.VPNAuthLinks{URLs: []adapter.VPNAuthURL{
				{URL: "https://local.example", Local: true},
				{URL: "https://device.example", Code: "1234", Deadline: deadline},
			}},
		}},
		vpnEndpoint{kind: C.TypeNetBird, challenge: adapter.VPNAuthChallenge{
			ID: "local",
			Links: &adapter.VPNAuthLinks{
				URLs:                 []adapter.VPNAuthURL{{URL: "https://local.example", Local: true}},
				CanRequestDeviceCode: true,
			},
		}},
	}})
	ctx = service.ContextWith[log.Factory](ctx, log.NewNOPFactory())
	ctx = service.ContextWithPtr(ctx, urltest.NewHistoryStorage())
	server := daemon.NewAttachedService(ctx)
	t.Cleanup(server.Close)
	client := statusClient(t, server)
	stream, err := client.SubscribeVPNStatus(ctx, &emptypb.Empty{})
	require.NoError(t, err)
	update, err := stream.Recv()
	require.NoError(t, err)
	require.Len(t, update.Endpoints, 3)
	openVPN := update.Endpoints[0].AuthChallenge
	require.Equal(t, "https://vpn.example", openVPN.GetOpenURL()) //nolint:staticcheck
	require.Equal(t, deadline.Unix(), openVPN.Deadline)
	require.Len(t, openVPN.GetLinks().GetUrls(), 1)
	require.Equal(t, "https://vpn.example", openVPN.GetLinks().Urls[0].Url)
	require.Zero(t, openVPN.GetLinks().Urls[0].Deadline)
	netBird := update.Endpoints[1].AuthChallenge
	require.Empty(t, netBird.GetOpenURL()) //nolint:staticcheck
	require.Zero(t, netBird.Deadline)
	links := netBird.GetLinks()
	require.Len(t, links.GetUrls(), 2)
	require.False(t, links.CanRequestDeviceCode)
	require.True(t, links.Urls[0].Local)
	require.Equal(t, "https://local.example", links.Urls[0].Url)
	require.False(t, links.Urls[1].Local)
	require.Equal(t, "https://device.example", links.Urls[1].Url)
	require.Equal(t, "1234", links.Urls[1].Code)
	require.Equal(t, deadline.Unix(), links.Urls[1].Deadline)
	local := update.Endpoints[2].AuthChallenge
	require.Empty(t, local.GetOpenURL()) //nolint:staticcheck
	require.True(t, local.GetLinks().GetCanRequestDeviceCode())

	legacy, err := vpnclient.New(client, 4).Subscribe(ctx)
	require.NoError(t, err)
	update, err = legacy.Recv()
	require.NoError(t, err)
	require.Len(t, update.Endpoints, 1)
	challenge := update.Endpoints[0].AuthChallenge
	require.Equal(t, deadline.Unix(), challenge.Deadline)
	require.Len(t, challenge.GetLinks().GetUrls(), 1)
	require.Equal(t, "https://vpn.example", challenge.GetLinks().Urls[0].Url)
}

type openURLServer struct {
	daemon.UnimplementedStartedServiceServer
}

func (openURLServer) SubscribeVPNStatus(_ *emptypb.Empty, stream grpc.ServerStreamingServer[daemon.VPNStatusUpdate]) error {
	return stream.Send(&daemon.VPNStatusUpdate{Endpoints: []*daemon.VPNEndpointStatus{
		{AuthChallenge: &daemon.VPNAuthChallenge{OpenURL: "https://old.example", Deadline: 123}}, //nolint:staticcheck
		{AuthChallenge: &daemon.VPNAuthChallenge{
			OpenURL:   "https://old.example", //nolint:staticcheck
			Challenge: &daemon.VPNAuthChallenge_Links{Links: &daemon.VPNAuthLinks{Urls: []*daemon.VPNAuthURL{{Url: "https://new.example"}}}},
		}},
	}})
}

func TestVPNOpenURLCompatibility(t *testing.T) {
	stream, err := vpnclient.New(statusClient(t, openURLServer{}), 6).Subscribe(t.Context())
	require.NoError(t, err)
	update, err := stream.Recv()
	require.NoError(t, err)
	require.Len(t, update.Endpoints, 2)
	require.Equal(t, int64(123), update.Endpoints[0].AuthChallenge.Deadline)
	for i, expected := range []string{"https://old.example", "https://new.example"} {
		links := update.Endpoints[i].AuthChallenge.GetLinks()
		require.Len(t, links.GetUrls(), 1)
		require.Equal(t, expected, links.Urls[0].Url)
	}
}
