package device

import (
	"net/netip"

	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/buf"
)

type PeerStack struct {
	*stackDevice
}

func NewPeerStack(parent Device, options Options, write func(packetBuffers []*buf.Buffer)) (*PeerStack, error) {
	if parent != nil {
		if ports, ok := parent.UpstreamPort().(tun.PortWithSelectorReservation); ok {
			options.portReservation = ports
		} else {
			options.Logger.Warn("port reservations unavailable")
		}
	}
	options.RouteByDestination = nil
	stack, err := newStackDevice(options)
	if err != nil {
		return nil, err
	}
	stack.SetPacketWriter(func(packetBuffers []*buf.Buffer) error {
		write(packetBuffers)
		return nil
	})
	err = stack.Start()
	if err != nil {
		stack.Close()
		return nil, err
	}
	return &PeerStack{stack}, nil
}

func (s *PeerStack) HasEndpoint(protocol uint8, local netip.AddrPort, remote netip.AddrPort) bool {
	return s.stack.HasEndpoint(protocol, local, remote)
}

func (s *PeerStack) UpdateAddresses(addresses []netip.Prefix) error {
	return s.UpdateConfiguration(Configuration{MTU: s.PortMTU(), Address: addresses})
}
