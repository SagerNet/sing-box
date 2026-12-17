package vpnclient_test

import (
	"context"
	"net"
	"testing"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/daemon/vpnclient"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/emptypb"
)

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
