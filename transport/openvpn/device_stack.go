//go:build with_gvisor

package openvpn

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/sagernet/gvisor/pkg/buffer"
	"github.com/sagernet/gvisor/pkg/tcpip"
	"github.com/sagernet/gvisor/pkg/tcpip/adapters/gonet"
	"github.com/sagernet/gvisor/pkg/tcpip/header"
	"github.com/sagernet/gvisor/pkg/tcpip/network/ipv4"
	"github.com/sagernet/gvisor/pkg/tcpip/network/ipv6"
	"github.com/sagernet/gvisor/pkg/tcpip/stack"
	"github.com/sagernet/gvisor/pkg/tcpip/transport/icmp"
	"github.com/sagernet/gvisor/pkg/tcpip/transport/tcp"
	"github.com/sagernet/gvisor/pkg/tcpip/transport/udp"
	"github.com/sagernet/sing-box/common/interrupt"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/auth"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

var _ Device = (*stackDevice)(nil)

type stackDevice struct {
	baseDevice
	stateAccess     sync.RWMutex
	options         DeviceOptions
	stack           *stack.Stack
	endpoint        *stackEndpoint
	inet4Address    netip.Addr
	inet6Address    netip.Addr
	inet4UDP        interrupt.Group
	inet6UDP        interrupt.Group
	userMarks       map[string]uint32
	udpForwarder    *tun.UDPForwarder
	icmpForwarder   *tun.ICMPForwarder
	logRouteOptions bool
	closeOnce       sync.Once
}

func newStackDevice(options DeviceOptions) (*stackDevice, error) {
	if options.MTU == 0 {
		options.MTU = DefaultMTU
	}
	device := &stackDevice{
		options:         options,
		logRouteOptions: true,
	}
	endpoint := &stackEndpoint{
		device: device,
		done:   make(chan struct{}),
	}
	endpoint.mtu.Store(options.MTU)
	ipStack, err := tun.NewGVisorStackWithOptions(endpoint, stack.NICOptions{}, true)
	if err != nil {
		return nil, err
	}
	device.stack = ipStack
	device.endpoint = endpoint
	err = device.updateAddresses(nil, options.Configuration.Address)
	if err != nil {
		ipStack.Close()
		return nil, err
	}
	if options.Handler != nil {
		var users []tun.GVisorUser
		if len(options.Users) == 0 {
			ipStack.SetTransportProtocolHandler(tcp.ProtocolNumber, tun.NewTCPForwarder(options.Context, ipStack, options.Handler).HandlePacket)
		} else {
			userHandler := options.Handler.(tun.UserHandler)
			users = make([]tun.GVisorUser, len(options.Users)+1)
			device.userMarks = make(map[string]uint32, len(options.Users))
			tcpForwarders := make([]*tun.TCPForwarder, len(users))
			for i := range users {
				var name string
				if i > 0 {
					name = options.Users[i-1]
					device.userMarks[name] = uint32(i)
				}
				ctx := auth.ContextWithUser(options.Context, name)
				users[i] = tun.GVisorUser{UserHandler: userHandler, Name: name, Context: ctx}
				tcpForwarders[i] = tun.NewTCPForwarder(ctx, ipStack, &users[i])
			}
			ipStack.SetTransportProtocolHandler(tcp.ProtocolNumber, func(id stack.TransportEndpointID, pkt *stack.PacketBuffer) bool {
				return tcpForwarders[pkt.Mark].HandlePacket(id, pkt)
			})
		}
		udpForwarder := tun.NewUDPForwarder(options.Context, ipStack, options.Handler, tun.UDPNatOptions{
			Timeout:          options.UDPTimeout,
			Shared:           true,
			Mapping:          options.UDPMapping,
			Filtering:        options.UDPFiltering,
			MaxSize:          options.UDPNATMax,
			InterfaceFinder:  options.InterfaceFinder,
			ExcludeInterface: options.ExcludeInterface,
		})
		udpForwarder.Users = users
		ipStack.SetTransportProtocolHandler(udp.ProtocolNumber, udpForwarder.HandlePacket)
		device.udpForwarder = udpForwarder
		icmpForwarder := tun.NewICMPForwarder(ipStack, options.Handler, options.Logger)
		icmpForwarder.Users = users
		ipStack.SetTransportProtocolHandler(icmp.ProtocolNumber4, icmpForwarder.HandlePacket)
		ipStack.SetTransportProtocolHandler(icmp.ProtocolNumber6, icmpForwarder.HandlePacket)
		device.icmpForwarder = icmpForwarder
	}
	return device, nil
}

func (d *stackDevice) Start() error {
	if d.udpForwarder != nil {
		err := d.udpForwarder.Start()
		if err != nil {
			return err
		}
	}
	return nil
}

func (d *stackDevice) UpdateConfiguration(configuration Configuration) error {
	d.stateAccess.Lock()
	defer d.stateAccess.Unlock()
	if d.logRouteOptions && hasRouteOptions(configuration.Routes) {
		d.options.Logger.Debug("route gateway and metric options are not representable by the gVisor stack device; routes are installed by prefix")
		d.logRouteOptions = false
	}
	if configuration.MTU != 0 {
		d.options.MTU = configuration.MTU
		d.endpoint.mtu.Store(configuration.MTU)
	}
	previousAddresses := d.options.Configuration.Address
	d.options.Configuration = configuration
	return d.updateAddresses(previousAddresses, configuration.Address)
}

func (d *stackDevice) updateAddresses(previousAddresses []netip.Prefix, addresses []netip.Prefix) error {
	for _, prefix := range previousAddresses {
		if slices.Contains(addresses, prefix) {
			continue
		}
		gErr := d.stack.RemoveAddress(tun.DefaultNIC, tun.AddressFromAddr(prefix.Addr()))
		if gErr != nil {
			return E.New("remove local address ", prefix, ": ", gErr.String())
		}
	}
	for _, prefix := range addresses {
		if slices.Contains(previousAddresses, prefix) {
			continue
		}
		protocolAddress := tcpip.ProtocolAddress{
			AddressWithPrefix: tcpip.AddressWithPrefix{
				Address:   tun.AddressFromAddr(prefix.Addr()),
				PrefixLen: prefix.Bits(),
			},
		}
		if prefix.Addr().Is4() {
			protocolAddress.Protocol = ipv4.ProtocolNumber
		} else {
			protocolAddress.Protocol = ipv6.ProtocolNumber
		}
		gErr := d.stack.AddProtocolAddress(tun.DefaultNIC, protocolAddress, stack.AddressProperties{})
		if gErr != nil {
			return E.New("add local address ", prefix, ": ", gErr.String())
		}
	}
	inet4Address, inet6Address := firstAddresses(addresses)
	if d.inet4Address != inet4Address {
		d.inet4UDP.Interrupt(true)
	}
	if d.inet6Address != inet6Address {
		d.inet6UDP.Interrupt(true)
	}
	d.inet4Address, d.inet6Address = inet4Address, inet6Address
	return nil
}

func (d *stackDevice) WriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	return d.WriteInboundBuffersWithUser(packetBuffers, "")
}

func (d *stackDevice) WriteInboundBuffersWithUser(packetBuffers []*buf.Buffer, user string) error {
	return d.processInboundBuffers(packetBuffers, user, d.writeBuffers)
}

func (d *stackDevice) writeBuffers(packetBuffers []*buf.Buffer, user string) error {
	mark := d.userMarks[user]
	networkProtocols := make([]tcpip.NetworkProtocolNumber, 0, len(packetBuffers))
	stackPacketBuffers := make([]*stack.PacketBuffer, 0, len(packetBuffers))
	var packetErr error
	for _, packetBuffer := range packetBuffers {
		packet := packetBuffer.Bytes()
		var networkProtocol tcpip.NetworkProtocolNumber
		switch header.IPVersion(packet) {
		case header.IPv4Version:
			networkProtocol = header.IPv4ProtocolNumber
		case header.IPv6Version:
			networkProtocol = header.IPv6ProtocolNumber
		default:
			if packetErr == nil {
				packetErr = E.New("invalid IP packet")
			}
			continue
		}
		networkProtocols = append(networkProtocols, networkProtocol)
		stackPacketBuffers = append(stackPacketBuffers, stack.NewPacketBuffer(stack.PacketBufferOptions{
			Payload: buffer.MakeWithData(packet),
			Mark:    mark,
		}))
	}
	d.endpoint.deliverNetworkPackets(networkProtocols, stackPacketBuffers)
	for _, packetBuffer := range stackPacketBuffers {
		packetBuffer.DecRef()
	}
	return packetErr
}

func (d *stackDevice) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	address := tcpip.FullAddress{
		NIC:  tun.DefaultNIC,
		Port: destination.Port,
		Addr: tun.AddressFromAddr(destination.Addr),
	}
	switch N.NetworkName(network) {
	case N.NetworkTCP:
		d.stateAccess.RLock()
		bind, networkProtocol, _, err := d.bindAddressLocked(destination)
		d.stateAccess.RUnlock()
		if err != nil {
			return nil, err
		}
		return gonet.DialTCPWithBind(ctx, d.stack, bind, address, networkProtocol)
	case N.NetworkUDP:
		d.stateAccess.RLock()
		defer d.stateAccess.RUnlock()
		bind, networkProtocol, udpGroup, err := d.bindAddressLocked(destination)
		if err != nil {
			return nil, err
		}
		udpConn, err := gonet.DialUDP(d.stack, &bind, &address, networkProtocol)
		if err != nil {
			return nil, err
		}
		return udpGroup.NewConn(udpConn, false), nil
	default:
		return nil, E.Extend(N.ErrUnknownNetwork, network)
	}
}

func (d *stackDevice) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	d.stateAccess.RLock()
	defer d.stateAccess.RUnlock()
	bind, networkProtocol, udpGroup, err := d.bindAddressLocked(destination)
	if err != nil {
		return nil, err
	}
	udpConn, err := gonet.DialUDP(d.stack, &bind, nil, networkProtocol)
	if err != nil {
		return nil, err
	}
	return udpGroup.NewPacketConn(udpConn, false), nil
}

func (d *stackDevice) bindAddressLocked(destination M.Socksaddr) (tcpip.FullAddress, tcpip.NetworkProtocolNumber, *interrupt.Group, error) {
	if destination.IsIPv4() {
		if !d.inet4Address.IsValid() {
			return tcpip.FullAddress{}, 0, nil, E.New("missing IPv4 local address")
		}
		return tcpip.FullAddress{NIC: tun.DefaultNIC, Addr: tun.AddressFromAddr(d.inet4Address)}, header.IPv4ProtocolNumber, &d.inet4UDP, nil
	}
	if d.options.Configuration.BlockIPv6 {
		return tcpip.FullAddress{}, 0, nil, E.New("IPv6 blocked by pushed block-ipv6")
	}
	if !d.inet6Address.IsValid() {
		return tcpip.FullAddress{}, 0, nil, E.New("missing IPv6 local address")
	}
	return tcpip.FullAddress{NIC: tun.DefaultNIC, Addr: tun.AddressFromAddr(d.inet6Address)}, header.IPv6ProtocolNumber, &d.inet6UDP, nil
}

func (d *stackDevice) PortAddresses() (netip.Addr, netip.Addr) {
	d.stateAccess.RLock()
	defer d.stateAccess.RUnlock()
	return d.inet4Address, d.inet6Address
}

func (d *stackDevice) PortMTU() uint32 {
	d.stateAccess.RLock()
	defer d.stateAccess.RUnlock()
	return d.options.MTU
}

func (d *stackDevice) Close() error {
	d.closeOnce.Do(func() {
		close(d.endpoint.done)
		if d.udpForwarder != nil {
			d.udpForwarder.Close()
		}
		if d.icmpForwarder != nil {
			d.icmpForwarder.Close()
		}
		d.stack.Close()
		for _, endpoint := range d.stack.CleanupEndpoints() {
			endpoint.Abort()
		}
		d.stack.Wait()
	})
	return nil
}

type stackEndpoint struct {
	device           *stackDevice
	mtu              atomic.Uint32
	done             chan struct{}
	dispatcherAccess sync.RWMutex
	dispatcher       stack.NetworkDispatcher
}

func (e *stackEndpoint) MTU() uint32 {
	return e.mtu.Load()
}

func (e *stackEndpoint) SetMTU(mtu uint32) {
	e.mtu.Store(mtu)
}

func (e *stackEndpoint) MaxHeaderLength() uint16 {
	return 0
}

func (e *stackEndpoint) LinkAddress() tcpip.LinkAddress {
	return ""
}

func (e *stackEndpoint) SetLinkAddress(addr tcpip.LinkAddress) {
}

func (e *stackEndpoint) Capabilities() stack.LinkEndpointCapabilities {
	return stack.CapabilityRXChecksumOffload
}

func (e *stackEndpoint) Attach(dispatcher stack.NetworkDispatcher) {
	e.dispatcherAccess.Lock()
	defer e.dispatcherAccess.Unlock()
	e.dispatcher = dispatcher
}

func (e *stackEndpoint) IsAttached() bool {
	e.dispatcherAccess.RLock()
	defer e.dispatcherAccess.RUnlock()
	return e.dispatcher != nil
}

func (e *stackEndpoint) deliverNetworkPackets(networkProtocols []tcpip.NetworkProtocolNumber, packetBuffers []*stack.PacketBuffer) {
	e.dispatcherAccess.RLock()
	defer e.dispatcherAccess.RUnlock()
	if e.dispatcher == nil {
		return
	}
	for i, packetBuffer := range packetBuffers {
		e.dispatcher.DeliverNetworkPacket(networkProtocols[i], packetBuffer)
	}
}

func (e *stackEndpoint) Wait() {
}

func (e *stackEndpoint) ARPHardwareType() header.ARPHardwareType {
	return header.ARPHardwareNone
}

func (e *stackEndpoint) AddHeader(packetBuffer *stack.PacketBuffer) {
}

func (e *stackEndpoint) ParseHeader(packetBuffer *stack.PacketBuffer) bool {
	return true
}

func (e *stackEndpoint) WritePackets(list stack.PacketBufferList) (int, tcpip.Error) {
	packetBuffers := make([]*buf.Buffer, 0, list.Len())
	for _, packetBuffer := range list.AsSlice() {
		packetSlices := packetBuffer.AsSlices()
		packetLength := 0
		for _, packetSlice := range packetSlices {
			packetLength += len(packetSlice)
		}
		outboundBuffer := buf.NewSize(PacketHeadroom + packetLength + systemDevicePacketRearSpace)
		outboundBuffer.Resize(PacketHeadroom, 0)
		for _, packetSlice := range packetSlices {
			_, _ = outboundBuffer.Write(packetSlice)
		}
		packetBuffers = append(packetBuffers, outboundBuffer)
	}
	err := e.device.writeOutbound(packetBuffers)
	if err != nil {
		return 0, &tcpip.ErrClosedForSend{}
	}
	return list.Len(), nil
}

func (e *stackEndpoint) Close() {
}

func (e *stackEndpoint) SetOnCloseAction(action func()) {
}
