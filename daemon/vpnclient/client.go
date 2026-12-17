package vpnclient

import (
	"context"

	"github.com/sagernet/sing-box/daemon"

	"google.golang.org/protobuf/types/known/emptypb"
)

const unifiedAPIVersion = 6

type Stream interface {
	Recv() (*daemon.VPNStatusUpdate, error)
}

type Client interface {
	Subscribe(ctx context.Context) (Stream, error)
	Submit(ctx context.Context, endpointType string, request *daemon.VPNAuthResponseSubmission) error
	Cancel(ctx context.Context, endpointType string, request *daemon.VPNAuthChallengeCancel) error
}

func New(client daemon.StartedServiceClient, apiVersion int32) Client {
	if apiVersion < unifiedAPIVersion {
		return &legacyClient{client}
	}
	return &unifiedClient{client}
}

type unifiedClient struct {
	client daemon.StartedServiceClient
}

func (c *unifiedClient) Subscribe(ctx context.Context) (Stream, error) {
	return c.client.SubscribeVPNStatus(ctx, &emptypb.Empty{})
}

func (c *unifiedClient) Submit(ctx context.Context, _ string, request *daemon.VPNAuthResponseSubmission) error {
	_, err := c.client.SubmitVPNAuthResponse(ctx, request)
	return err
}

func (c *unifiedClient) Cancel(ctx context.Context, _ string, request *daemon.VPNAuthChallengeCancel) error {
	_, err := c.client.CancelVPNAuthChallenge(ctx, request)
	return err
}
