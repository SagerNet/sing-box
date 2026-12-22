package device

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"sync"
	"syscall"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/kernelports"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

const systemDeviceReadBufferSize = 65535 + tun.PacketOffset

type systemDevice struct {
	baseDevice
	stateAccess   sync.RWMutex
	options       Options
	dialer        N.Dialer
	device        tun.Tun
	ports         *kernelports.Pool
	readLoopDone  chan struct{}
	interfaceName string
	reconfiguring bool
	inet4Address  netip.Addr
	inet6Address  netip.Addr
	closed        bool
}

func newSystemDevice(options Options) *systemDevice {
	inet4Address, inet6Address := firstAddresses(options.Configuration.Address)
	return &systemDevice{
		options:      options,
		inet4Address: inet4Address,
		inet6Address: inet6Address,
	}
}

func (d *systemDevice) Start() error {
	d.stateAccess.Lock()
	defer d.stateAccess.Unlock()
	err := d.startLocked()
	if err != nil {
		return err
	}
	ports, err := kernelports.New()
	if err != nil {
		d.options.Logger.Warn(E.Cause(err, "reserve selector ports"))
	}
	d.ports = ports
	return nil
}

func (d *systemDevice) startLocked() error {
	if d.closed {
		return net.ErrClosed
	}
	if d.device != nil {
		return nil
	}
	tunOptions := d.buildTunOptions()
	tunInterface, err := OpenTun(&tunOptions, d.options.NamePrefix, d.interfaceName)
	if err != nil {
		return err
	}
	err = tunOptions.InterfaceFinder.Update()
	if err != nil {
		tunInterface.Close()
		return E.Cause(err, "update network interfaces")
	}
	interfaceDialer, err := dialer.NewDefault(d.options.Context, option.DialerOptions{
		AbstractDialerOptions: option.AbstractDialerOptions{
			BindInterface:      tunOptions.Name,
			UDPFragmentDefault: true,
		},
	})
	if err != nil {
		tunInterface.Close()
		return err
	}
	err = tunInterface.Start()
	if err != nil {
		tunInterface.Close()
		return err
	}
	d.device = tunInterface
	d.dialer = interfaceDialer
	d.interfaceName = tunOptions.Name
	d.options.Logger.Info("started at ", tunOptions.Name)
	readLoopDone := make(chan struct{})
	d.readLoopDone = readLoopDone
	mtu := int(d.options.MTU)
	go func() {
		d.readLoop(tunInterface, mtu)
		close(readLoopDone)
	}()
	return nil
}

func (d *systemDevice) buildTunOptions() tun.Options {
	networkManager := service.FromContext[adapter.NetworkManager](d.options.Context)
	inet4Addresses, inet6Addresses := splitPrefixes(d.options.Configuration.Address)
	inet4Routes, inet6Routes := splitPrefixes(d.options.Configuration.Routes)
	return tun.Options{
		Name:              d.options.Name,
		Inet4Address:      inet4Addresses,
		Inet6Address:      inet6Addresses,
		Inet4RouteAddress: inet4Routes,
		Inet6RouteAddress: inet6Routes,
		InterfaceRoute:    d.options.InterfaceRoute,
		// On darwin, sing-tun only splits the default route of an address family without route
		// addresses when AutoRoute is set; with InterfaceScope every route stays interface scoped.
		AutoRoute:            C.IsDarwin && !d.options.InterfaceRoute && len(d.options.Configuration.Routes) > 0,
		MTU:                  d.options.MTU,
		GSO:                  true,
		InterfaceScope:       true,
		DNSMode:              tun.DNSModeDisabled,
		InterfaceMonitor:     networkManager.InterfaceMonitor(),
		InterfaceFinder:      networkManager.InterfaceFinder(),
		Logger:               d.options.Logger,
		EXP_DisableDNSHijack: true,
	}
}

type tunBatchReader interface {
	BatchRead(frontHeadroom int, rearHeadroom int) ([]*buf.Buffer, error)
}

func (d *systemDevice) readLoop(tunInterface tun.Tun, mtu int) {
	linuxTUN, isLinuxTUN := tunInterface.(tun.LinuxTUN)
	if isLinuxTUN && linuxTUN.BatchSize() > 1 {
		d.readLoopLinux(linuxTUN, linuxTUN.BatchSize(), mtu)
		return
	}
	if reader, ok := tunInterface.(tunBatchReader); ok {
		d.readLoopBatch(reader)
		return
	}
	frontHeadroom := d.options.PacketFrontHeadroom
	rearHeadroom := d.options.PacketRearHeadroom
	readBuffer := make([]byte, systemDeviceReadBufferSize)
	for {
		readN, err := tunInterface.Read(readBuffer)
		if err != nil {
			if E.IsClosed(err) {
				return
			}
			d.options.Logger.Error(E.Cause(err, "read packet"))
			return
		}
		if readN <= tun.PacketOffset {
			continue
		}
		packet := readBuffer[tun.PacketOffset:readN]
		if d.blockIPv6Enabled() && header.IPVersion(packet) == header.IPv6Version {
			continue
		}
		packetBuffer := buf.NewSize(frontHeadroom + len(packet) + rearHeadroom)
		packetBuffer.Resize(frontHeadroom, 0)
		common.Must1(packetBuffer.Write(packet))
		err = d.writeOutbound([]*buf.Buffer{packetBuffer})
		if err != nil {
			d.options.Logger.Debug(E.Cause(err, "write packet"))
		}
	}
}

func (d *systemDevice) readLoopLinux(tunInterface tun.LinuxTUN, batchSize int, mtu int) {
	frontHeadroom := d.options.PacketFrontHeadroom
	packetSize := frontHeadroom + mtu + d.options.PacketRearHeadroom
	packetBuffers := make([]*buf.Buffer, batchSize)
	readBuffers := make([][]byte, batchSize)
	packetSizes := make([]int, batchSize)
	outboundBuffers := make([]*buf.Buffer, 0, batchSize)
	for i := range packetBuffers {
		packetBuffers[i] = buf.NewSize(packetSize)
	}
	defer buf.ReleaseMulti(packetBuffers)
	for {
		for i, packetBuffer := range packetBuffers {
			packetBuffer.Reset()
			packetBuffer.Resize(frontHeadroom, 0)
			readBuffers[i] = packetBuffer.FreeBytes()[:mtu]
		}
		packetCount, readErr := tunInterface.BatchRead(readBuffers, 0, packetSizes)
		blockIPv6 := d.blockIPv6Enabled()
		for i := range packetCount {
			packetBuffers[i].Truncate(packetSizes[i])
			if blockIPv6 && header.IPVersion(packetBuffers[i].Bytes()) == header.IPv6Version {
				continue
			}
			outboundBuffers = append(outboundBuffers, packetBuffers[i])
			packetBuffers[i] = buf.NewSize(packetSize)
		}
		if len(outboundBuffers) > 0 {
			writeErr := d.writeOutbound(outboundBuffers)
			if writeErr != nil {
				d.options.Logger.Debug(E.Cause(writeErr, "write packet batch"))
			}
			clear(outboundBuffers)
			outboundBuffers = outboundBuffers[:0]
		}
		if readErr != nil {
			if E.IsClosed(readErr) {
				return
			}
			d.options.Logger.Error(E.Cause(readErr, "batch read packet"))
			return
		}
	}
}

func (d *systemDevice) readLoopBatch(tunInterface tunBatchReader) {
	frontHeadroom := d.options.PacketFrontHeadroom
	rearHeadroom := d.options.PacketRearHeadroom
	for {
		packetBuffers, readErr := tunInterface.BatchRead(frontHeadroom, rearHeadroom)
		outboundBuffers := packetBuffers[:0]
		blockIPv6 := d.blockIPv6Enabled()
		for _, packetBuffer := range packetBuffers {
			if packetBuffer.IsEmpty() {
				packetBuffer.Release()
				continue
			}
			if blockIPv6 && header.IPVersion(packetBuffer.Bytes()) == header.IPv6Version {
				packetBuffer.Release()
				continue
			}
			outboundBuffers = append(outboundBuffers, packetBuffer)
		}
		if len(outboundBuffers) > 0 {
			writeErr := d.writeOutbound(outboundBuffers)
			if writeErr != nil {
				d.options.Logger.Debug(E.Cause(writeErr, "write packet batch"))
			}
		}
		if readErr != nil {
			if E.IsClosed(readErr) || E.IsMulti(readErr, syscall.EBADF) {
				return
			}
			d.options.Logger.Error(E.Cause(readErr, "batch read packet"))
			return
		}
	}
}

func (d *systemDevice) UpdateConfiguration(configuration Configuration) error {
	d.stateAccess.Lock()
	defer d.stateAccess.Unlock()
	previousConfiguration := d.options.Configuration
	previousMTU := d.options.MTU
	if configuration.MTU != 0 {
		d.options.MTU = configuration.MTU
	}
	d.options.Configuration = configuration
	d.inet4Address, d.inet6Address = firstAddresses(configuration.Address)
	if d.device == nil {
		if d.interfaceName != "" {
			return d.startLocked()
		}
		return nil
	}
	if previousMTU != d.options.MTU {
		d.stopLocked()
		return d.startLocked()
	}
	if slices.Equal(previousConfiguration.Address, configuration.Address) && slices.Equal(previousConfiguration.Routes, configuration.Routes) {
		return nil
	}
	tunOptions := d.buildTunOptions()
	tunOptions.Name = d.interfaceName
	err := d.device.UpdateOptions(tunOptions)
	if err != nil {
		return E.Cause(E.Errors(err, d.stopLocked()), "update tunnel configuration")
	}
	return nil
}

func (d *systemDevice) stopLocked() error {
	oldDevice := d.device
	readLoopDone := d.readLoopDone
	d.device = nil
	d.reconfiguring = true
	d.stateAccess.Unlock()
	err := oldDevice.Close()
	<-readLoopDone
	d.stateAccess.Lock()
	d.reconfiguring = false
	return err
}

func (d *systemDevice) blockIPv6Enabled() bool {
	d.stateAccess.RLock()
	defer d.stateAccess.RUnlock()
	return d.options.Configuration.BlockIPv6
}

func (d *systemDevice) FrontHeadroom() int {
	d.stateAccess.RLock()
	tunInterface := d.device
	d.stateAccess.RUnlock()
	linuxTUN, isLinuxTUN := tunInterface.(tun.LinuxTUN)
	if !isLinuxTUN {
		return d.baseDevice.FrontHeadroom()
	}
	return max(d.baseDevice.FrontHeadroom(), linuxTUN.FrontHeadroom())
}

func (d *systemDevice) WriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	return d.processInboundBuffers(packetBuffers, d.writeBuffers)
}

func (d *systemDevice) writeBuffers(packetBuffers []*buf.Buffer) error {
	defer buf.ReleaseMulti(packetBuffers)
	d.stateAccess.RLock()
	tunInterface := d.device
	reconfiguring := d.reconfiguring
	d.stateAccess.RUnlock()
	if tunInterface == nil {
		if reconfiguring {
			return nil
		}
		return E.New("system device is not ready")
	}
	linuxTUN, isLinuxTUN := tunInterface.(tun.LinuxTUN)
	if isLinuxTUN {
		headroom := linuxTUN.FrontHeadroom()
		packets := make([][]byte, len(packetBuffers))
		var temporaryBuffers []*buf.Buffer
		for i, packetBuffer := range packetBuffers {
			if packetBuffer.Start() >= headroom {
				packetBuffer.ExtendHeader(headroom)
				packets[i] = packetBuffer.Bytes()
				packetBuffer.Advance(headroom)
				continue
			}
			temporaryBuffer := buf.NewSize(headroom + packetBuffer.Len())
			temporaryBuffer.Resize(headroom, 0)
			_, _ = temporaryBuffer.Write(packetBuffer.Bytes())
			temporaryBuffer.ExtendHeader(headroom)
			packets[i] = temporaryBuffer.Bytes()
			temporaryBuffers = append(temporaryBuffers, temporaryBuffer)
		}
		_, err := linuxTUN.BatchWrite(packets, headroom)
		buf.ReleaseMulti(temporaryBuffers)
		return err
	}
	darwinTUN, isDarwinTUN := tunInterface.(tun.DarwinTUN)
	if isDarwinTUN {
		return darwinTUN.BatchWrite(packetBuffers)
	}
	for _, packetBuffer := range packetBuffers {
		err := d.writePacket(packetBuffer.Bytes())
		if err != nil {
			return err
		}
	}
	return nil
}

func (d *systemDevice) writePacket(packet []byte) error {
	d.stateAccess.RLock()
	tunInterface := d.device
	reconfiguring := d.reconfiguring
	d.stateAccess.RUnlock()
	if tunInterface == nil {
		if reconfiguring {
			return nil
		}
		return E.New("system device is not ready")
	}
	if tun.PacketOffset == 0 {
		_, err := tunInterface.Write(packet)
		return err
	}
	writeBuffer := make([]byte, tun.PacketOffset+len(packet))
	tun.PacketFillHeader(writeBuffer[:tun.PacketOffset], header.IPVersion(packet))
	copy(writeBuffer[tun.PacketOffset:], packet)
	_, err := tunInterface.Write(writeBuffer)
	return err
}

func (d *systemDevice) interfaceDialer(destination M.Socksaddr) (N.Dialer, error) {
	if !destination.Addr.IsValid() {
		return nil, E.New("invalid non-IP destination")
	}
	d.stateAccess.RLock()
	defer d.stateAccess.RUnlock()
	if d.device == nil {
		return nil, E.New("system device is not ready")
	}
	return d.dialer, nil
}

func (d *systemDevice) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	interfaceDialer, err := d.interfaceDialer(destination)
	if err != nil {
		return nil, err
	}
	return interfaceDialer.DialContext(ctx, network, destination)
}

func (d *systemDevice) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	interfaceDialer, err := d.interfaceDialer(destination)
	if err != nil {
		return nil, err
	}
	return interfaceDialer.ListenPacket(ctx, destination)
}

func (d *systemDevice) PortAddresses() (netip.Addr, netip.Addr) {
	d.stateAccess.RLock()
	defer d.stateAccess.RUnlock()
	return d.inet4Address, d.inet6Address
}

func (d *systemDevice) PortMTU() uint32 {
	d.stateAccess.RLock()
	defer d.stateAccess.RUnlock()
	return d.options.MTU
}

func (d *systemDevice) UpstreamPort() any {
	d.stateAccess.RLock()
	defer d.stateAccess.RUnlock()
	if d.ports == nil {
		return nil
	}
	return d.ports
}

func (d *systemDevice) Close() error {
	d.stateAccess.Lock()
	defer d.stateAccess.Unlock()
	d.closed = true
	var err error
	if d.device != nil {
		err = d.stopLocked()
	}
	if d.ports != nil {
		err = E.Errors(err, d.ports.Close())
		d.ports = nil
	}
	return err
}
