package daemon

import (
	"context"
	"strings"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/locale"
	"github.com/sagernet/sing/common"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

func (s *StartedService) resolveNetBirdEndpoint(ctx context.Context, tag string) (adapter.NetBirdEndpoint, error) {
	instance, err := s.WaitStartedInstance(ctx)
	if err != nil {
		return nil, err
	}
	_, provider, err := findNetBirdEndpoint(instance, tag)
	return provider, err
}

func findNetBirdEndpoint(instance *Instance, tag string) (string, adapter.NetBirdEndpoint, error) {
	if tag != "" {
		outbound, loaded := instance.outboundManager.Outbound(tag)
		if !loaded {
			return "", nil, status.Error(codes.NotFound, "endpoint not found: "+tag)
		}
		endpoint, isEndpoint := outbound.(adapter.Endpoint)
		if !isEndpoint {
			return "", nil, status.Error(codes.NotFound, "endpoint not found: "+tag)
		}
		provider, loaded := endpoint.(adapter.NetBirdEndpoint)
		if !loaded {
			return "", nil, status.Error(codes.InvalidArgument, "endpoint is not NetBird: "+tag)
		}
		return tag, provider, nil
	}
	endpoints := common.Filter(instance.outboundManager.Outbounds(), func(outbound adapter.Outbound) bool {
		_, loaded := outbound.(adapter.NetBirdEndpoint)
		return loaded
	})
	switch len(endpoints) {
	case 0:
		return "", nil, status.Error(codes.NotFound, "no NetBird endpoint found")
	case 1:
		return endpoints[0].Tag(), endpoints[0].(adapter.NetBirdEndpoint), nil
	default:
		return "", nil, status.Error(codes.InvalidArgument, "multiple NetBird endpoints, specify one of: "+strings.Join(common.Map(endpoints, adapter.Outbound.Tag), ", "))
	}
}

func (s *StartedService) SubscribeNetBirdStatus(request *NetBirdStatusRequest, server grpc.ServerStreamingServer[NetBirdEndpointStatus]) error {
	err := s.waitForStarted(server.Context())
	if err != nil {
		return err
	}
	selectedLocale := locale.FromContext(server.Context())
	return s.followInstance(server.Context(), func(ctx context.Context, instance *Instance) error {
		if instance == nil {
			<-ctx.Done()
			return ctx.Err()
		}
		tag, provider, err := findNetBirdEndpoint(instance, request.EndpointTag)
		if err != nil {
			return err
		}
		return provider.SubscribeNetBirdStatus(ctx, func(current *adapter.NetBirdStatus) error {
			return server.Send(netbirdStatusToProto(tag, current, selectedLocale))
		})
	})
}

func netbirdStatusToProto(tag string, current *adapter.NetBirdStatus, selectedLocale *locale.Locale) *NetBirdEndpointStatus {
	if current.VPN.Suspended {
		vpn := adapter.VPNStatus{ProtocolName: current.VPN.ProtocolName, Suspended: true}
		return &NetBirdEndpointStatus{Status: vpnEndpointStatusToProto(tag, C.TypeNetBird, vpn, selectedLocale)}
	}
	result := &NetBirdEndpointStatus{
		Status:     vpnEndpointStatusToProto(tag, C.TypeNetBird, current.VPN, selectedLocale),
		Registered: current.Registered,
		Peers:      common.Map(current.Peers, netbirdPeerToProto),
		ExitNode: &NetBirdExitNodeStatus{
			Selection: &NetBirdExitNodeSelection{
				Mode:      current.ExitNode.Selection.Mode,
				NetworkID: current.ExitNode.Selection.NetworkID,
				PublicKey: current.ExitNode.Selection.PublicKey,
			},
			DefaultExitNode: current.ExitNode.DefaultExitNode,
			Error:           current.ExitNode.Error,
		},
		ExitNodes: common.Map(current.ExitNodes, netbirdNetworkToProto),
		Networks:  common.Map(current.Networks, netbirdNetworkToProto),
	}
	if current.Self != nil {
		result.Self = netbirdPeerToProto(current.Self)
	}
	if active := current.ExitNode.IPv4; active != nil {
		result.ExitNode.Ipv4 = &NetBirdActiveExitNode{NetworkID: active.NetworkID, PublicKey: active.PublicKey}
	}
	if active := current.ExitNode.IPv6; active != nil {
		result.ExitNode.Ipv6 = &NetBirdActiveExitNode{NetworkID: active.NetworkID, PublicKey: active.PublicKey}
	}
	return result
}

func netbirdNetworkToProto(network *adapter.NetBirdNetwork) *NetBirdNetwork {
	return &NetBirdNetwork{
		Id:      network.ID,
		Enabled: network.Enabled,
		Routes: common.Map(network.Routes, func(route *adapter.NetBirdNetworkRoute) *NetBirdNetworkRoute {
			return &NetBirdNetworkRoute{
				Prefix:     route.Prefix,
				Domains:    route.Domains,
				Addresses:  route.Addresses,
				Peers:      route.Peers,
				ActivePeer: route.ActivePeer,
			}
		}),
	}
}

func netbirdPeerToProto(peer *adapter.NetBirdPeer) *NetBirdPeer {
	return &NetBirdPeer{
		PublicKey:      peer.PublicKey,
		HostName:       peer.HostName,
		Fqdn:           peer.FQDN,
		AgentVersion:   peer.AgentVersion,
		NetBirdIPs:     peer.NetBirdIPs,
		Connection:     peer.Connection,
		Relayed:        peer.Relayed,
		Endpoint:       peer.Endpoint,
		RelayServer:    peer.RelayServer,
		Expired:        peer.Expired,
		ExitNode:       peer.ExitNode,
		ExitNodeOption: peer.ExitNodeOption,
		RxBytes:        peer.RxBytes,
		TxBytes:        peer.TxBytes,
	}
}

func (s *StartedService) StartNetBirdPing(
	request *NetBirdPingRequest,
	server grpc.ServerStreamingServer[NetBirdPingResponse],
) error {
	provider, err := s.resolveNetBirdEndpoint(server.Context(), request.EndpointTag)
	if err != nil {
		return err
	}
	return provider.StartNetBirdPing(server.Context(), request.PublicKey, func(result *adapter.NetBirdPingResult) error {
		return server.Send(&NetBirdPingResponse{
			LatencyMs:   result.LatencyMs,
			IsDirect:    result.IsDirect,
			Endpoint:    result.Endpoint,
			RelayServer: result.RelayServer,
			Error:       result.Error,
		})
	})
}

func (s *StartedService) SetNetBirdExitNode(ctx context.Context, request *SetNetBirdExitNodeRequest) (*emptypb.Empty, error) {
	provider, err := s.resolveNetBirdEndpoint(ctx, request.EndpointTag)
	if err != nil {
		return nil, err
	}
	selection := request.GetSelection()
	err = provider.SetNetBirdExitNode(ctx, adapter.NetBirdExitSelection{
		Mode:      selection.GetMode(),
		NetworkID: selection.GetNetworkID(),
		PublicKey: selection.GetPublicKey(),
	})
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *StartedService) SetNetBirdNetworks(ctx context.Context, request *SetNetBirdNetworksRequest) (*emptypb.Empty, error) {
	provider, err := s.resolveNetBirdEndpoint(ctx, request.EndpointTag)
	if err != nil {
		return nil, err
	}
	err = provider.SetNetBirdNetworks(ctx, request.NetworkIDs, request.Enabled)
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *StartedService) NetBirdLogin(ctx context.Context, request *NetBirdLoginRequest) (*emptypb.Empty, error) {
	provider, err := s.resolveNetBirdEndpoint(ctx, request.EndpointTag)
	if err != nil {
		return nil, err
	}
	err = provider.Login(ctx)
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *StartedService) NetBirdLogout(ctx context.Context, request *NetBirdLogoutRequest) (*emptypb.Empty, error) {
	provider, err := s.resolveNetBirdEndpoint(ctx, request.EndpointTag)
	if err != nil {
		return nil, err
	}
	err = provider.Logout(ctx)
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}
