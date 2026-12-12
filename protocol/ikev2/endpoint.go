package ikev2

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing-ikev2"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/filemanager"
)

func RegisterEndpoint(registry *endpoint.Registry) {
	endpoint.Register[option.IKEv2ClientEndpointOptions](registry, C.TypeIKEv2Client, NewClientEndpoint)
	endpoint.Register[option.IKEv2ServerEndpointOptions](registry, C.TypeIKEv2Server, NewServerEndpoint)
}

type endpointBase struct {
	endpoint.Adapter
	router  adapter.Router
	logger  log.ContextLogger
	system  bool
	network adapter.NetworkManager
}

func (e *endpointBase) newConnection(ctx context.Context, endpoint adapter.Endpoint, localAddresses []netip.Prefix, conn net.Conn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	var metadata adapter.InboundContext
	metadata.Inbound = endpoint.Tag()
	metadata.InboundType = endpoint.Type()
	metadata.Source = source
	if isEndpointLocalAddress(localAddresses, destination.Addr) {
		metadata.OriginDestination = destination
		destination.Addr = loopbackAddressFor(destination.Addr)
	}
	metadata.Destination = destination
	e.logger.InfoContext(ctx, "inbound connection from ", source)
	e.logger.InfoContext(ctx, "inbound connection to ", metadata.Destination)
	e.router.RouteConnectionEx(ctx, conn, metadata, onClose)
}

func (e *endpointBase) newPacketConnection(ctx context.Context, endpoint adapter.Endpoint, localAddresses []netip.Prefix, conn N.PacketConn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	var metadata adapter.InboundContext
	metadata.Inbound = endpoint.Tag()
	metadata.InboundType = endpoint.Type()
	metadata.Source = source
	if isEndpointLocalAddress(localAddresses, destination.Addr) {
		metadata.OriginDestination = destination
		destination.Addr = loopbackAddressFor(destination.Addr)
		conn = bufio.NewNATPacketConn(bufio.NewNetPacketConn(conn), metadata.OriginDestination, destination)
	}
	metadata.Destination = destination
	e.logger.InfoContext(ctx, "inbound packet connection from ", source)
	e.logger.InfoContext(ctx, "inbound packet connection to ", metadata.Destination)
	e.router.RoutePacketConnectionEx(ctx, conn, metadata, onClose)
}

func (e *endpointBase) newDNSPacket(ctx context.Context, endpoint adapter.Endpoint, payload []byte, source M.Socksaddr, destination M.Socksaddr, writer N.PacketWriter) {
	var metadata adapter.InboundContext
	metadata.Inbound = endpoint.Tag()
	metadata.InboundType = endpoint.Type()
	metadata.Network = N.NetworkUDP
	metadata.Source = source
	metadata.Destination = destination
	metadata.Protocol = C.ProtocolDNS
	e.logger.InfoContext(ctx, "inbound DNS packet from ", source)
	e.router.HijackDNSPacket(ctx, payload, writer, metadata)
}

func (e *endpointBase) judgeFlow(ctx context.Context, endpoint adapter.Endpoint, localAddresses []netip.Prefix, network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	if isEndpointLocalAddress(localAddresses, destination.Addr()) {
		if e.system {
			return tun.FlowVerdict{Action: tun.ActionAccept}
		}
		return adapter.JudgeHostFlow(ctx, e.network, e.logger, network, source, destination)
	}
	return adapter.JudgeFlow(e.router, adapter.InboundContext{Inbound: endpoint.Tag(), InboundType: endpoint.Type()}, network, source, destination, firstPacket)
}

func isEndpointLocalAddress(localAddresses []netip.Prefix, address netip.Addr) bool {
	return slices.ContainsFunc(localAddresses, func(localPrefix netip.Prefix) bool {
		return address == localPrefix.Addr()
	})
}

func loopbackAddressFor(address netip.Addr) netip.Addr {
	if address.Is4() {
		return netip.AddrFrom4([4]uint8{127, 0, 0, 1})
	}
	return netip.IPv6Loopback()
}

func newDeviceOptions(ctx context.Context, logger log.ContextLogger, handler tun.Handler, options option.IKEv2EndpointOptions, udpTimeout time.Duration, mtu uint32, address []netip.Prefix) *device.Options {
	if udpTimeout == 0 {
		udpTimeout = C.UDPTimeout
	}
	return &device.Options{
		Context:         ctx,
		Logger:          logger,
		System:          options.System,
		Handler:         handler,
		UDPTimeout:      udpTimeout,
		ICMPTimeout:     C.ICMPTimeout,
		UDPMapping:      tun.NATMapping(options.UDPMapping),
		UDPFiltering:    tun.NATFiltering(options.UDPFiltering),
		UDPNATMax:       options.UDPNATMax,
		InterfaceFinder: service.FromContext[adapter.NetworkManager](ctx).InterfaceFinder(),
		Name:            options.Name,
		NamePrefix:      "ikev2",
		MTU:             mtu,
		Configuration: device.Configuration{
			MTU:     mtu,
			Address: address,
		},
	}
}

func materialSource(ctx context.Context, name string, inlineValues []string, path string) ([]byte, error) {
	if len(inlineValues) > 0 && path != "" {
		return nil, E.New(name, " and ", name, "_path are mutually exclusive")
	}
	if len(inlineValues) > 0 {
		return []byte(strings.Join(inlineValues, "\n")), nil
	}
	if path == "" {
		return nil, nil
	}
	content, err := filemanager.ReadFile(ctx, path)
	if err != nil {
		return nil, E.Cause(err, "read ", name)
	}
	if len(content) == 0 {
		return nil, E.New("empty ", name, ": ", path)
	}
	return content, nil
}

func buildTimingOptions(options option.IKEv2ProtocolOptions) ikev2.TimingOptions {
	return ikev2.TimingOptions{
		DPDInterval:     time.Duration(options.DPDInterval),
		IKESALifetime:   ikev2.LifetimeOptions{Hard: time.Duration(options.IKELifetime)},
		ChildSALifetime: ikev2.LifetimeOptions{Hard: time.Duration(options.ChildLifetime)},
	}
}

func writeRejectedPackets(tunnelDevice device.Device, logger log.ContextLogger, rejectedPackets []ikev2.RejectedPacket) {
	headroom := tunnelDevice.FrontHeadroom()
	inet4Address, inet6Address := tunnelDevice.PortAddresses()
	replies := make([]*buf.Buffer, 0, len(rejectedPackets))
	for _, rejectedPacket := range rejectedPackets {
		var (
			errorType tun.ICMPError
			mtu       uint32
		)
		switch rejectedPacket.Reason {
		case ikev2.PacketRejectNoRoute:
			errorType = tun.ICMPErrorNoRoute
		case ikev2.PacketRejectTooBig:
			errorType = tun.ICMPErrorPacketTooBig
			mtu = rejectedPacket.MTU
		default:
			continue
		}
		sourceAddress := inet4Address
		if header.IPVersion(rejectedPacket.Packet) == header.IPv6Version {
			sourceAddress = inet6Address
		}
		reply, built := tun.BuildICMPError(rejectedPacket.Packet, errorType, sourceAddress, mtu, headroom)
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
	err := tunnelDevice.WriteInboundBuffers(replies)
	if err != nil {
		logger.Debug(E.Cause(err, "write ICMP error"))
	}
}
