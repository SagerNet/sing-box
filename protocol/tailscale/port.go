//go:build with_tailscale

package tailscale

import (
	"context"
	"net"
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-tailscale"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

func flowNetwork(network uint8) string {
	switch network {
	case uint8(header.TCPProtocolNumber):
		return N.NetworkTCP
	case uint8(header.UDPProtocolNumber):
		return N.NetworkUDP
	case uint8(header.ICMPv4ProtocolNumber), uint8(header.ICMPv6ProtocolNumber):
		return N.NetworkICMP
	default:
		return ""
	}
}

func (t *Endpoint) isStackFlow(network uint8, source netip.AddrPort, destination netip.AddrPort) bool {
	return t.client.LocalService(flowNetwork(network), source, destination) != tailscale.LocalServiceNone
}

func (t *Endpoint) PreMatchFlow(network string, destination netip.Addr) adapter.PreMatchAction {
	return adapter.PreMatchFlow
}

func (t *Endpoint) PortAddresses() (netip.Addr, netip.Addr) {
	return t.device.PortAddresses()
}

func (t *Endpoint) PortMTU() uint32 {
	return t.device.PortMTU()
}

func (t *Endpoint) UpstreamPort() any {
	return t.device
}

func (t *Endpoint) AttachReturn(returnPath tun.Return) error {
	return t.device.AttachReturn(returnPath)
}

func (t *Endpoint) DetachReturn(returnPath tun.Return) error {
	return t.device.DetachReturn(returnPath)
}

func (t *Endpoint) WritePackets(packets [][]byte) error {
	if !t.started.Load() {
		return tailscale.ErrNotReady
	}
	if t.suspended.Swap(false) {
		t.client.SetSuspended(false)
	}
	t.client.WritePackets(packets)
	return nil
}

func (t *Endpoint) JudgeFlow(network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	switch t.client.LocalService(flowNetwork(network), source, destination) {
	case tailscale.LocalServiceNone:
	case tailscale.LocalServiceReject:
		return tun.FlowVerdict{Action: tun.ActionReject}
	default:
		return tun.FlowVerdict{Action: tun.ActionAccept}
	}
	if t.client.Snapshot().IsLocalAddress(destination.Addr()) {
		if t.systemInterface {
			return tun.FlowVerdict{Action: tun.ActionAccept}
		}
		return adapter.JudgeHostFlow(t.ctx, t.network, t.logger, network, source, destination)
	}
	metadata := adapter.InboundContext{Inbound: t.Tag(), InboundType: t.Type()}
	target := tailscale.UnmapVia(destination.Addr())
	if target == destination.Addr() {
		return adapter.JudgeFlow(t.router, metadata, network, source, destination, firstPacket)
	}
	verdict := adapter.JudgeFlow(t.router, metadata, network, source, netip.AddrPortFrom(target, destination.Port()), firstPacket)
	switch verdict.Action {
	case tun.ActionFlow:
		if network != uint8(header.ICMPv6ProtocolNumber) {
			return tun.FlowVerdict{Action: tun.ActionAccept}
		}
		port, err := t.viaPingPort(verdict.Port)
		if err != nil {
			t.logger.Error(E.Cause(err, "create 4via6 ping port"))
			return tun.FlowVerdict{Action: tun.ActionReject}
		}
		verdict.Port = port
		verdict.Destination = netip.AddrPort{}
		return verdict
	case tun.ActionBypass:
		return tun.FlowVerdict{Action: tun.ActionAccept}
	default:
		return verdict
	}
}

func (t *Endpoint) viaPingPort(upstream tun.Port) (*tailscale.ViaPingPort, error) {
	t.viaPingAccess.Lock()
	defer t.viaPingAccess.Unlock()
	port, loaded := t.viaPingPorts[upstream]
	if loaded {
		return port, nil
	}
	port, err := tailscale.NewViaPingPort(upstream)
	if err != nil {
		return nil, err
	}
	t.viaPingPorts[upstream] = port
	return port, nil
}

func (t *Endpoint) closeViaPingPorts() error {
	t.viaPingAccess.Lock()
	defer t.viaPingAccess.Unlock()
	var errs []error
	for upstream, port := range t.viaPingPorts {
		errs = append(errs, port.Close())
		delete(t.viaPingPorts, upstream)
	}
	return E.Errors(errs...)
}

func (t *Endpoint) NewDNSPacket(payload []byte, source M.Socksaddr, destination M.Socksaddr, writer N.PacketWriter) {
	ctx := log.ContextWithNewID(t.ctx)
	var metadata adapter.InboundContext
	metadata.Inbound = t.Tag()
	metadata.InboundType = t.Type()
	metadata.Network = N.NetworkUDP
	metadata.Source = source
	metadata.Destination = destination
	metadata.Protocol = C.ProtocolDNS
	t.logger.InfoContext(ctx, "inbound DNS packet from ", source)
	t.router.HijackDNSPacket(ctx, payload, writer, metadata)
}

func (t *Endpoint) NewConnectionEx(_ context.Context, conn net.Conn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	ctx := log.ContextWithNewID(t.ctx)
	metadata := t.inboundMetadata(source, destination)
	service := t.client.LocalService(N.NetworkTCP, source.AddrPort(), destination.AddrPort())
	if service != tailscale.LocalServiceNone {
		err := N.ReportConnHandshakeSuccess(conn, conn)
		if err != nil {
			N.CloseOnHandshakeFailure(conn, onClose, E.Cause(err, "report handshake success"))
			return
		}
	}
	switch service {
	case tailscale.LocalServiceSSH:
		t.logger.InfoContext(ctx, "inbound SSH connection from ", source)
		t.sshServer.HandleConnection(conn, source.AddrPort(), destination.AddrPort())
		if onClose != nil {
			onClose(nil)
		}
		return
	case tailscale.LocalServicePeerAPI:
		t.logger.DebugContext(ctx, "inbound peer API connection from ", source)
		if onClose != nil {
			conn = &closeHandlerConn{Conn: conn, onClose: N.OnceClose(onClose)}
		}
		t.client.ServePeerAPI(conn, source.AddrPort(), destination.AddrPort())
		return
	case tailscale.LocalServiceDNS:
		t.logger.InfoContext(ctx, "inbound MagicDNS connection from ", source)
		t.client.ServeMagicDNS(conn)
		if onClose != nil {
			onClose(nil)
		}
		return
	}
	metadata.Destination.Addr = t.client.InboundDestination(destination.Addr)
	if metadata.Destination != destination {
		metadata.OriginDestination = destination
	}
	t.logger.InfoContext(ctx, "inbound connection from ", source)
	t.logger.InfoContext(ctx, "inbound connection to ", metadata.Destination)
	t.router.RouteConnectionEx(ctx, conn, metadata, onClose)
}

func (t *Endpoint) NewPacketConnectionEx(_ context.Context, conn N.PacketConn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	ctx := log.ContextWithNewID(t.ctx)
	metadata := t.inboundMetadata(source, destination)
	if t.client.LocalService(N.NetworkUDP, source.AddrPort(), destination.AddrPort()) == tailscale.LocalServiceDNS {
		t.logger.InfoContext(ctx, "inbound MagicDNS packet connection from ", source)
		err := N.ReportPacketConnHandshakeSuccess(conn, nil)
		if err == nil {
			t.client.ServeMagicDNSPacket(conn)
		} else {
			conn.Close()
		}
		if onClose != nil {
			onClose(err)
		}
		return
	}
	metadata.Destination.Addr = t.client.InboundDestination(destination.Addr)
	if metadata.Destination != destination {
		metadata.OriginDestination = destination
		conn = bufio.NewNATPacketConn(bufio.NewNetPacketConn(conn), destination, metadata.Destination)
	}
	t.logger.InfoContext(ctx, "inbound packet connection from ", source)
	t.logger.InfoContext(ctx, "inbound packet connection to ", metadata.Destination)
	t.router.RoutePacketConnectionEx(ctx, conn, metadata, onClose)
}

func (t *Endpoint) inboundMetadata(source M.Socksaddr, destination M.Socksaddr) adapter.InboundContext {
	var metadata adapter.InboundContext
	metadata.Inbound = t.Tag()
	metadata.InboundType = t.Type()
	metadata.Source = source
	metadata.Destination = destination
	return metadata
}

type closeHandlerConn struct {
	net.Conn
	onClose N.CloseHandlerFunc
}

func (c *closeHandlerConn) Close() error {
	err := c.Conn.Close()
	c.onClose(nil)
	return err
}

func (c *closeHandlerConn) Upstream() any {
	return c.Conn
}
