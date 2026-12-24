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
	RequestDeviceCode(ctx context.Context, target *daemon.VPNAuthTarget) error
}

func New(client daemon.StartedServiceClient, apiVersion int32) Client {
	unified := unifiedClient{client}
	if apiVersion < unifiedAPIVersion {
		return &legacyClient{unified}
	}
	return &unified
}

type unifiedClient struct {
	client daemon.StartedServiceClient
}

func (c *unifiedClient) Subscribe(ctx context.Context) (Stream, error) {
	stream, err := c.client.SubscribeVPNStatus(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, err
	}
	return &unifiedStream{stream}, nil
}

type unifiedStream struct {
	Stream
}

func (s *unifiedStream) Recv() (*daemon.VPNStatusUpdate, error) {
	update, err := s.Stream.Recv()
	if err != nil {
		return nil, err
	}
	for _, endpoint := range update.Endpoints {
		challenge := endpoint.AuthChallenge
		if url := challenge.GetOpenURL(); url != "" { //nolint:staticcheck
			if challenge.Challenge == nil {
				challenge.Challenge = legacyOpenURL(url)
			}
			challenge.OpenURL = "" //nolint:staticcheck
		}
	}
	return update, nil
}

func (c *unifiedClient) Submit(ctx context.Context, _ string, request *daemon.VPNAuthResponseSubmission) error {
	_, err := c.client.SubmitVPNAuthResponse(ctx, request)
	return err
}

func (c *unifiedClient) RequestDeviceCode(ctx context.Context, target *daemon.VPNAuthTarget) error {
	_, err := c.client.RequestVPNDeviceCode(ctx, target)
	return err
}
