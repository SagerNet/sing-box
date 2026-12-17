package sstp

import (
	"context"
	"net/netip"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/listener"
	"github.com/sagernet/sing-box/common/tls"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-sstp"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	N "github.com/sagernet/sing/common/network"
)

var (
	_ adapter.OutboundWithPreferredRoutes = (*ServerEndpoint)(nil)
	_ adapter.FlowOutbound                = (*ServerEndpoint)(nil)
	_ dialer.PacketDialerWithDestination  = (*ServerEndpoint)(nil)
)

type ServerEndpoint struct {
	*endpointBase
	server    *sstp.Server
	listener  *listener.Listener
	tlsConfig tls.ServerConfig
}

func NewServerEndpoint(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.SSTPServerEndpointOptions) (adapter.Endpoint, error) {
	if options.TLS == nil || !options.TLS.Enabled {
		return nil, C.ErrTLSRequired
	}
	userAddressPools, err := option.BuildVPNAddressPools(options.Users, options.Address)
	if err != nil {
		return nil, err
	}
	tlsOptions := *options.TLS
	if len(tlsOptions.ALPN) == 0 {
		tlsOptions.ALPN = []string{"http/1.1"}
	}
	tlsConfig, err := tls.NewServer(ctx, logger, tlsOptions)
	if err != nil {
		return nil, err
	}
	if options.ListenPort == 0 {
		options.ListenPort = sstp.DefaultPort
	}
	identity := endpoint.NewAdapter(C.TypeSSTPServer, tag, []string{N.NetworkTCP, N.NetworkUDP, N.NetworkICMP}, nil)
	s := &ServerEndpoint{
		tlsConfig: tlsConfig,
		listener: listener.New(listener.Options{
			Context: ctx,
			Logger:  logger,
			Network: []string{N.NetworkTCP},
			Listen:  options.ListenOptions,
		}),
	}
	s.endpointBase = newEndpointBase(ctx, router, logger, identity, s, options.SSTPEndpointOptions, time.Duration(options.UDPTimeout))
	serverOptions := sstp.ServerOptions{
		Context: ctx,
		Logger:  logger,
		TLS:     tlsConfig,
		Users: common.Map(options.Users, func(user option.VPNServerUser) sstp.User {
			return sstp.User{Username: user.Username, Password: user.Password}
		}),
		AuthMethods:      options.AuthMethods,
		MPPE:             options.MPPE,
		MTU:              options.MTU,
		LocalAddress:     options.Address,
		UserAddressPools: userAddressPools,
		Routes:           options.AdvertiseRoutes,
		DNS:              options.DNS,
		SearchDomains:    options.SearchDomains,
		WINS:             options.WINS,
		NewOutboundQueue: func(write func(buffers []*buf.Buffer)) sstp.OutboundQueue {
			return s.device.NewOutboundQueue(write)
		},
		IncomingPacketHeadroom: func() int { return s.device.FrontHeadroom() },
		OnRejectedPackets:      s.writeRejectedPackets,
	}
	if options.EAPTLS != nil {
		serverOptions.ClientCAs, err = serverClientCAs(ctx, *options.EAPTLS)
		if err != nil {
			return nil, E.Cause(err, "eap_tls")
		}
	}
	s.server, err = sstp.NewServer(serverOptions)
	if err != nil {
		return nil, err
	}
	s.deviceOptions.MTU = s.server.MTU()
	s.deviceOptions.Configuration.Address = options.Address
	s.deviceOptions.RouteByDestination = func(destination netip.Addr) *tun.OutboundQueue {
		queue := s.server.RouteOutbound(destination)
		if queue == nil {
			return nil
		}
		return queue.(*tun.OutboundQueue)
	}
	return s, nil
}

func (s *ServerEndpoint) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	switch stage {
	case adapter.StartStateInitialize:
		return s.initializeDevice(scope, s.writePacketBuffers)
	case adapter.StartStatePostStart:
		err := s.tlsConfig.Start()
		if err != nil {
			return E.Cause(err, "start TLS")
		}
		scope.Add(s.tlsConfig.Close)
		err = s.device.Start()
		if err != nil {
			return E.Cause(err, "start device")
		}
		tcpListener, err := s.listener.ListenTCP()
		if err != nil {
			return err
		}
		scope.Add(s.listener.Close)
		err = s.server.Start(tcpListener)
		if err != nil {
			return err
		}
		s.startReading(scope, s.server)
	}
	return nil
}

func (s *ServerEndpoint) inboundContext(source netip.Addr) adapter.InboundContext {
	return adapter.InboundContext{Inbound: s.Tag(), InboundType: s.Type(), User: s.server.AuthenticatedUsername(source)}
}

func (s *ServerEndpoint) outboundDialer(ctx context.Context) (N.Dialer, error) {
	return s.device, nil
}

func (s *ServerEndpoint) PreMatchFlow(network string, destination netip.Addr) adapter.PreMatchAction {
	return adapter.PreMatchFlow
}

func (s *ServerEndpoint) WritePackets(packets [][]byte) error {
	s.server.WriteDataPacketsByDestination(packets)
	return nil
}

func (s *ServerEndpoint) writePacketBuffers(buffers []*buf.Buffer) error {
	s.server.WriteDataPacketBuffersByDestination(buffers)
	return nil
}

func (s *ServerEndpoint) PreferredAddress(metadata *adapter.InboundContext, address netip.Addr) bool {
	return s.server.Contains(address)
}

func (s *ServerEndpoint) PreferredDomain(metadata *adapter.InboundContext, domain string) bool {
	return false
}
