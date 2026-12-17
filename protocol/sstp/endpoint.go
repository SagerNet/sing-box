package sstp

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/common/iponly"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing-sstp"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

func RegisterEndpoint(registry *endpoint.Registry) {
	endpoint.Register[option.SSTPClientEndpointOptions](registry, C.TypeSSTPClient, NewClientEndpoint)
	endpoint.Register[option.SSTPServerEndpointOptions](registry, C.TypeSSTPServer, NewServerEndpoint)
}

type endpointHandler interface {
	inboundContext(source netip.Addr) adapter.InboundContext
	outboundDialer(ctx context.Context) (N.Dialer, error)
}

type packetTunnel interface {
	ReadDataPackets(context.Context) ([]*buf.Buffer, error)
	Close() error
}

type endpointBase struct {
	endpoint.Adapter
	ctx           context.Context
	router        adapter.Router
	dnsRouter     adapter.DNSRouter
	logger        log.ContextLogger
	network       adapter.NetworkManager
	system        bool
	deviceOptions *device.Options
	device        device.Device
	handler       endpointHandler
}

func newEndpointBase(ctx context.Context, router adapter.Router, logger log.ContextLogger, identity endpoint.Adapter, handler endpointHandler, options option.SSTPEndpointOptions, udpTimeout time.Duration) *endpointBase {
	if udpTimeout == 0 {
		udpTimeout = C.UDPTimeout
	}
	e := &endpointBase{
		Adapter:   identity,
		handler:   handler,
		ctx:       ctx,
		router:    router,
		dnsRouter: service.FromContext[adapter.DNSRouter](ctx),
		logger:    logger,
		network:   service.FromContext[adapter.NetworkManager](ctx),
		system:    options.System,
	}
	e.deviceOptions = &device.Options{
		Context:             ctx,
		Logger:              logger,
		System:              options.System,
		Handler:             e,
		UDPTimeout:          udpTimeout,
		ICMPTimeout:         C.ICMPTimeout,
		UDPMapping:          tun.NATMapping(options.UDPMapping),
		UDPFiltering:        tun.NATFiltering(options.UDPFiltering),
		UDPNATMax:           options.UDPNATMax,
		InterfaceFinder:     e.network.InterfaceFinder(),
		Name:                options.Name,
		NamePrefix:          "sstp",
		PacketFrontHeadroom: sstp.PacketHeadroom,
	}
	return e
}

func (e *endpointBase) initializeDevice(scope *adapter.Scope, writer device.PacketWriter) error {
	e.deviceOptions.MemoryPressure = oomkiller.MemoryPressure(e.ctx)
	e.deviceOptions.Configuration.MTU = e.deviceOptions.MTU
	tunnelDevice, err := device.New(*e.deviceOptions)
	if err != nil {
		return err
	}
	scope.Add(tunnelDevice.Close)
	tunnelDevice.SetPacketWriter(writer)
	e.device = tunnelDevice
	e.deviceOptions = nil
	return nil
}

func (e *endpointBase) startReading(scope *adapter.Scope, tunnel packetTunnel) {
	var loopGroup sync.WaitGroup
	scope.Add(func() error {
		loopGroup.Wait()
		return nil
	})
	scope.Add(tunnel.Close)
	loopGroup.Go(func() {
		ctx := scope.Context()
		for {
			buffers, err := tunnel.ReadDataPackets(ctx)
			if err != nil {
				if !E.IsClosedOrCanceled(err) && ctx.Err() == nil {
					e.logger.Error(E.Cause(err, "read tunnel packets"))
				}
				return
			}
			err = e.device.WriteInboundBuffers(buffers)
			buf.ReleaseMulti(buffers)
			if err != nil {
				if E.IsClosedOrCanceled(err) || ctx.Err() != nil {
					return
				}
				e.logger.Debug(E.Cause(err, "write packet to device"))
			}
		}
	})
}

func (e *endpointBase) PortAddresses() (netip.Addr, netip.Addr) {
	return e.device.PortAddresses()
}

func (e *endpointBase) PortMTU() uint32 {
	return e.device.PortMTU()
}

func (e *endpointBase) UpstreamPort() any {
	return e.device
}

func (e *endpointBase) AttachReturn(returnPath tun.Return) error {
	return e.device.AttachReturn(returnPath)
}

func (e *endpointBase) DetachReturn(returnPath tun.Return) error {
	return e.device.DetachReturn(returnPath)
}

func (e *endpointBase) JudgeFlow(network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	if e.device.IsLocalAddress(destination.Addr()) {
		if e.system {
			return tun.FlowVerdict{Action: tun.ActionAccept}
		}
		return adapter.JudgeHostFlow(e.ctx, e.network, e.logger, network, source, destination)
	}
	return adapter.JudgeFlow(e.router, e.handler.inboundContext(source.Addr()), network, source, destination, firstPacket)
}

func (e *endpointBase) NewDNSPacket(payload []byte, source M.Socksaddr, destination M.Socksaddr, writer N.PacketWriter) {
	ctx := log.ContextWithNewID(e.ctx)
	metadata := e.handler.inboundContext(source.Addr)
	metadata.Network = N.NetworkUDP
	metadata.Protocol = C.ProtocolDNS
	metadata.Source = source
	metadata.Destination = destination
	e.logger.InfoContext(ctx, "inbound DNS packet from ", source)
	e.router.HijackDNSPacket(ctx, payload, writer, metadata)
}

func (e *endpointBase) connectionContext(source, destination M.Socksaddr) adapter.InboundContext {
	metadata := e.handler.inboundContext(source.Addr)
	metadata.Source = source
	if e.device.IsLocalAddress(destination.Addr) {
		metadata.OriginDestination = destination
		if destination.IsIPv4() {
			destination.Addr = netip.AddrFrom4([4]byte{127, 0, 0, 1})
		} else {
			destination.Addr = netip.IPv6Loopback()
		}
	}
	metadata.Destination = destination
	return metadata
}

func (e *endpointBase) NewConnectionEx(ctx context.Context, conn net.Conn, source, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	metadata := e.connectionContext(source, destination)
	e.logger.InfoContext(ctx, "inbound connection from ", source)
	e.logger.InfoContext(ctx, "inbound connection to ", metadata.Destination)
	e.router.RouteConnectionEx(ctx, conn, metadata, onClose)
}

func (e *endpointBase) NewPacketConnectionEx(ctx context.Context, conn N.PacketConn, source, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	metadata := e.connectionContext(source, destination)
	if metadata.OriginDestination.IsValid() {
		conn = bufio.NewNATPacketConn(bufio.NewNetPacketConn(conn), destination, metadata.Destination)
	}
	e.logger.InfoContext(ctx, "inbound packet connection from ", source)
	e.logger.InfoContext(ctx, "inbound packet connection to ", metadata.Destination)
	e.router.RoutePacketConnectionEx(ctx, conn, metadata, onClose)
}

func (e *endpointBase) prepareDestination(ctx context.Context, destination M.Socksaddr) (N.Dialer, []netip.Addr, error) {
	dialer, err := e.handler.outboundDialer(ctx)
	if err != nil {
		return nil, nil, err
	}
	if destination.IsDomain() {
		addresses, err := e.dnsRouter.Lookup(ctx, destination.Fqdn, adapter.DNSQueryOptions{})
		return dialer, addresses, err
	}
	return dialer, nil, nil
}

func (e *endpointBase) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	switch network {
	case N.NetworkTCP:
		e.logger.InfoContext(ctx, "outbound connection to ", destination)
	case N.NetworkUDP:
		e.logger.InfoContext(ctx, "outbound packet connection to ", destination)
	}
	dialer, addresses, err := e.prepareDestination(ctx, destination)
	if err != nil {
		return nil, err
	}
	if destination.IsDomain() {
		return N.DialSerial(ctx, dialer, network, destination, addresses)
	}
	return dialer.DialContext(ctx, network, destination)
}

func (e *endpointBase) ListenPacketWithDestination(ctx context.Context, destination M.Socksaddr) (net.PacketConn, netip.Addr, error) {
	e.logger.InfoContext(ctx, "outbound packet connection to ", destination)
	dialer, addresses, err := e.prepareDestination(ctx, destination)
	if err != nil {
		return nil, netip.Addr{}, err
	}
	var packetConn net.PacketConn
	address := destination.Addr
	if destination.IsDomain() {
		packetConn, address, err = N.ListenSerial(ctx, dialer, destination, addresses)
	} else {
		packetConn, err = dialer.ListenPacket(ctx, destination)
	}
	if err != nil {
		return nil, netip.Addr{}, err
	}
	return iponly.NewPacketConn(e.logger, packetConn), address, nil
}

func (e *endpointBase) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	packetConn, address, err := e.ListenPacketWithDestination(ctx, destination)
	if err != nil {
		return nil, err
	}
	if address.IsValid() && destination != M.SocksaddrFrom(address, destination.Port) {
		return bufio.NewNATPacketConn(bufio.NewPacketConn(packetConn), M.SocksaddrFrom(address, destination.Port), destination), nil
	}
	return packetConn, nil
}

func (e *endpointBase) writeRejectedPackets(rejected []sstp.RejectedPacket) {
	if len(rejected) == 0 {
		return
	}
	headroom := e.device.FrontHeadroom()
	inet4Address, inet6Address := e.device.PortAddresses()
	replies := make([]*buf.Buffer, 0, len(rejected))
	for _, packet := range rejected {
		errorType := tun.ICMPErrorNoRoute
		if packet.Reason == sstp.PacketRejectTooBig {
			errorType = tun.ICMPErrorPacketTooBig
		}
		sourceAddress := inet4Address
		if header.IPVersion(packet.Packet) == header.IPv6Version {
			sourceAddress = inet6Address
		}
		reply, built := tun.BuildICMPError(packet.Packet, errorType, sourceAddress, packet.MTU, headroom)
		if !built {
			continue
		}
		replyBuffer := buf.As(reply)
		replyBuffer.Advance(headroom)
		replies = append(replies, replyBuffer)
	}
	if len(replies) == 0 {
		return
	}
	err := e.device.WriteInboundBuffers(replies)
	if err != nil {
		e.logger.Debug(E.Cause(err, "write ICMP error"))
	}
}
