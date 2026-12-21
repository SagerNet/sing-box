package device

import (
	"net/netip"

	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
)

var _ Device = (*systemStackDevice)(nil)

type systemStackDevice struct {
	*systemDevice
	stackDevice  *stackDevice
	stackStarted bool
}

func newSystemStackDevice(options Options) (*systemStackDevice, error) {
	stackDevice, err := newStackDevice(options)
	if err != nil {
		return nil, err
	}
	return &systemStackDevice{
		systemDevice: newSystemDevice(options),
		stackDevice:  stackDevice,
	}, nil
}

func (d *systemStackDevice) SetPacketWriter(writer PacketWriter) {
	d.systemDevice.SetPacketWriter(func(packetBuffers []*buf.Buffer) error {
		return splitBuffers(packetBuffers, d.isStackFlow, d.stackDevice.writeBuffers, writer)
	})
	d.stackDevice.SetPacketWriter(func(packetBuffers []*buf.Buffer) error {
		return splitBuffers(packetBuffers, d.isLocalDestination, d.systemDevice.writeBuffers, writer)
	})
}

func (d *systemStackDevice) Start() error {
	if !d.stackStarted {
		err := d.stackDevice.Start()
		if err != nil {
			return err
		}
		d.stackStarted = true
	}
	return d.systemDevice.Start()
}

func (d *systemStackDevice) UpdateConfiguration(configuration Configuration) error {
	err := d.systemDevice.UpdateConfiguration(configuration)
	if err != nil {
		return err
	}
	return d.stackDevice.UpdateConfiguration(configuration)
}

func (d *systemStackDevice) IsLocalAddress(address netip.Addr) bool {
	return d.stackDevice.IsLocalAddress(address)
}

func (d *systemStackDevice) PathMTU(destination netip.Addr) uint32 {
	return d.stackDevice.memoryTun.PathMTU(destination)
}

func (d *systemStackDevice) WriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	return d.systemDevice.processInboundBuffers(packetBuffers, func(unconsumedBuffers []*buf.Buffer) error {
		return splitBuffers(unconsumedBuffers, d.isSystemInbound, d.systemDevice.writeBuffers, d.stackDevice.writeBuffers)
	})
}

func (d *systemStackDevice) WaitWriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	return d.systemDevice.processInboundBuffers(packetBuffers, func(unconsumedBuffers []*buf.Buffer) error {
		return splitBuffers(unconsumedBuffers, d.isSystemInbound, d.systemDevice.writeBuffers, d.stackDevice.waitWriteBuffers)
	})
}

func (d *systemStackDevice) isLocalDestination(packet []byte) bool {
	return d.stackDevice.IsLocalAddress(tun.PacketDestination(packet))
}

func (d *systemStackDevice) isStackFlow(packet []byte) bool {
	if d.options.StackFlow == nil {
		return false
	}
	return d.options.StackFlow(tun.PacketEndpoints(packet))
}

func (d *systemStackDevice) isSystemInbound(packet []byte) bool {
	return d.isLocalDestination(packet) && !d.isStackFlow(packet)
}

func splitBuffers(packetBuffers []*buf.Buffer, match func(packet []byte) bool, writeMatched PacketWriter, writeUnmatched PacketWriter) error {
	runStart := 0
	runMatched := false
	var writeErr error
	for i, packetBuffer := range packetBuffers {
		matched := match(packetBuffer.Bytes())
		if i > runStart && matched != runMatched {
			if runMatched {
				writeErr = E.Errors(writeErr, writeMatched(packetBuffers[runStart:i]))
			} else {
				writeErr = E.Errors(writeErr, writeUnmatched(packetBuffers[runStart:i]))
			}
			runStart = i
		}
		if i == runStart {
			runMatched = matched
		}
	}
	if runStart == len(packetBuffers) {
		return writeErr
	}
	if runMatched {
		return E.Errors(writeErr, writeMatched(packetBuffers[runStart:]))
	}
	return E.Errors(writeErr, writeUnmatched(packetBuffers[runStart:]))
}

func (d *systemStackDevice) NewOutboundQueue(handler func(packetBuffers []*buf.Buffer)) *tun.OutboundQueue {
	return d.stackDevice.NewOutboundQueue(handler)
}

func (d *systemStackDevice) Close() error {
	return E.Errors(d.stackDevice.Close(), d.systemDevice.Close())
}
