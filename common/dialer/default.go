package dialer

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/listener"
	"github.com/sagernet/sing-box/common/sourceaddr"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/bufio"
	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"github.com/database64128/tfo-go/v2"
)

var _ ParallelNetworkDialer = (*DefaultDialer)(nil)

type DefaultDialer struct {
	dialer                 tfo.Dialer
	udpListener            net.ListenConfig
	udpBindPort            uint16
	bind4                  option.BindAddress
	bind6                  option.BindAddress
	sourceAddresses        *sourceaddr.Table
	netns                  string
	bindInterface          string
	autoDetectBindFunc     control.Func
	baseControl            control.Func
	connectionManager      adapter.ConnectionManager
	networkManager         adapter.NetworkManager
	powerManager           *powerreport.Manager
	outboundManager        adapter.OutboundManager
	dnsTransportManager    adapter.DNSTransportManager
	networkStrategy        *C.NetworkStrategy
	canUseNetworkStrategy  atomic.Bool
	defaultNetworkStrategy bool
	networkType            []C.InterfaceType
	fallbackNetworkType    []C.InterfaceType
	networkFallbackDelay   time.Duration
	networkLastFallback    common.TypedValue[time.Time]
}

func NewDefault(ctx context.Context, options option.DialerOptions) (*DefaultDialer, error) {
	connectionManager := service.FromContext[adapter.ConnectionManager](ctx)
	networkManager := service.FromContext[adapter.NetworkManager](ctx)
	platformInterface := service.FromContext[adapter.PlatformInterface](ctx)

	var (
		dialer                 net.Dialer
		listenConfig           net.ListenConfig
		interfaceFinder        control.InterfaceFinder
		bindInterface          string
		networkStrategy        *C.NetworkStrategy
		defaultNetworkStrategy bool
		networkType            []C.InterfaceType
		fallbackNetworkType    []C.InterfaceType
		networkFallbackDelay   time.Duration
		autoDetectBindFunc     control.Func
	)
	if networkManager != nil {
		interfaceFinder = networkManager.InterfaceFinder()
	} else {
		interfaceFinder = control.NewDefaultInterfaceFinder()
	}
	socketBufferFunc := control.UDPSocketBuffer(listener.UDPSocketBufferSize())
	dialer.Control = control.Append(dialer.Control, socketBufferFunc)
	listenConfig.Control = control.Append(listenConfig.Control, socketBufferFunc)
	if options.BindInterface != "" {
		if !(C.IsLinux || C.IsDarwin || C.IsWindows) {
			return nil, E.New("`bind_interface` is only supported on Linux, macOS and Windows")
		}
		bindFunc := control.BindToInterface(interfaceFinder, options.BindInterface, -1)
		if options.NetNs != "" {
			bindFunc = func(network, address string, conn syscall.RawConn) error {
				return control.BindToInterface0(nil, conn, network, address, options.BindInterface, -1, true)
			}
		}
		dialer.Control = control.Append(dialer.Control, bindFunc)
		listenConfig.Control = control.Append(listenConfig.Control, bindFunc)
		bindInterface = options.BindInterface
	}
	if options.RoutingMark > 0 {
		if !C.IsLinux {
			return nil, E.New("`routing_mark` is only supported on Linux")
		}
		dialer.Control = control.Append(dialer.Control, setMarkWrapper(networkManager, uint32(options.RoutingMark), false))
		listenConfig.Control = control.Append(listenConfig.Control, setMarkWrapper(networkManager, uint32(options.RoutingMark), false))
	}
	disableDefaultBind := options.BindInterface != "" || options.Inet4BindAddress != nil || options.Inet6BindAddress != nil
	if disableDefaultBind || options.TCPFastOpen {
		if options.NetworkStrategy != nil || len(options.NetworkType) > 0 && options.FallbackNetworkType == nil && options.FallbackDelay == 0 {
			return nil, E.New("`network_strategy` is conflict with `bind_interface`, `inet4_bind_address`, `inet6_bind_address` and `tcp_fast_open`")
		}
	}

	if networkManager != nil {
		defaultOptions := networkManager.DefaultOptions()
		if networkManager.AutoDetectInterface() && !disableDefaultBind && options.NetNs == "" {
			if platformInterface != nil && platformInterface.UsePlatformNetworkInterfaces() {
				networkStrategy = (*C.NetworkStrategy)(options.NetworkStrategy)
				networkType = common.Map(options.NetworkType, option.InterfaceType.Build)
				fallbackNetworkType = common.Map(options.FallbackNetworkType, option.InterfaceType.Build)
				if networkStrategy == nil && len(networkType) == 0 && len(fallbackNetworkType) == 0 {
					networkStrategy = defaultOptions.NetworkStrategy
					networkType = defaultOptions.NetworkType
					fallbackNetworkType = defaultOptions.FallbackNetworkType
				}
				networkFallbackDelay = time.Duration(options.FallbackDelay)
				if networkFallbackDelay == 0 && defaultOptions.FallbackDelay != 0 {
					networkFallbackDelay = defaultOptions.FallbackDelay
				}
				if networkStrategy == nil {
					networkStrategy = new(C.NetworkStrategyDefault)
					defaultNetworkStrategy = true
				}
				bindFunc := networkManager.ProtectFunc()
				dialer.Control = control.Append(dialer.Control, bindFunc)
				listenConfig.Control = control.Append(listenConfig.Control, bindFunc)
			} else {
				autoDetectBindFunc = networkManager.AutoDetectInterfaceFunc(nil)
			}
		} else if defaultOptions.BindInterface != "" && !disableDefaultBind && options.NetNs == "" {
			bindFunc := control.BindToInterface(networkManager.InterfaceFinder(), defaultOptions.BindInterface, -1)
			dialer.Control = control.Append(dialer.Control, bindFunc)
			listenConfig.Control = control.Append(listenConfig.Control, bindFunc)
			bindInterface = defaultOptions.BindInterface
		}
		if options.RoutingMark == 0 && defaultOptions.RoutingMark != 0 {
			dialer.Control = control.Append(dialer.Control, setMarkWrapper(networkManager, defaultOptions.RoutingMark, true))
			listenConfig.Control = control.Append(listenConfig.Control, setMarkWrapper(networkManager, defaultOptions.RoutingMark, true))
		}
	}
	if networkManager != nil {
		markFunc := networkManager.AutoRedirectOutputMarkFunc()
		dialer.Control = control.Append(dialer.Control, markFunc)
		listenConfig.Control = control.Append(listenConfig.Control, markFunc)
	}
	if options.ReuseAddr {
		listenConfig.Control = control.Append(listenConfig.Control, control.ReuseAddr())
	}
	if options.ProtectPath != "" {
		dialer.Control = control.Append(dialer.Control, control.ProtectPath(options.ProtectPath))
		listenConfig.Control = control.Append(listenConfig.Control, control.ProtectPath(options.ProtectPath))
	}
	if options.BindAddressNoPort {
		if !C.IsLinux {
			return nil, E.New("`bind_address_no_port` is only supported on Linux")
		}
		dialer.Control = control.Append(dialer.Control, control.BindAddressNoPort())
	}
	if options.ConnectTimeout != 0 {
		dialer.Timeout = time.Duration(options.ConnectTimeout)
	} else {
		dialer.Timeout = C.TCPConnectTimeout
	}
	if options.TCPMultiPath {
		dialer.SetMultipathTCP(true)
	}
	if options.DisableTCPKeepAlive {
		dialer.KeepAlive = -1
		dialer.KeepAliveConfig.Enable = false
	} else if options.TCPKeepAliveSystemDefaults {
		dialer.KeepAliveConfig = net.KeepAliveConfig{
			Enable:   true,
			Idle:     -1,
			Interval: -1,
			Count:    -1,
		}
	} else {
		keepIdle := time.Duration(options.TCPKeepAlive)
		if keepIdle == 0 {
			keepIdle = C.TCPKeepAliveInitial
		}
		keepInterval := time.Duration(options.TCPKeepAliveInterval)
		if keepInterval == 0 {
			keepInterval = C.TCPKeepAliveInterval
		}
		dialer.KeepAliveConfig = net.KeepAliveConfig{
			Enable:   true,
			Idle:     keepIdle,
			Interval: keepInterval,
		}
	}
	var udpFragment bool
	if options.UDPFragment != nil {
		udpFragment = *options.UDPFragment
	} else {
		udpFragment = options.UDPFragmentDefault
	}
	if udpFragment {
		dialer.Control = control.Append(dialer.Control, control.EnableUDPFragment())
		listenConfig.Control = control.Append(listenConfig.Control, control.EnableUDPFragment())
	} else {
		dialer.Control = control.Append(dialer.Control, control.DisableUDPFragment())
		listenConfig.Control = control.Append(listenConfig.Control, control.DisableUDPFragment())
	}
	bind4 := common.PtrValueOrDefault(options.Inet4BindAddress)
	bind6 := common.PtrValueOrDefault(options.Inet6BindAddress)
	if bind4.Addr.Is6() || bind4.Prefix.Addr().Is6() {
		return nil, E.New("inet4_bind_address requires an IPv4 address or prefix")
	}
	if bind6.Addr.Unmap().Is4() || bind6.Prefix.Addr().Unmap().Is4() {
		return nil, E.New("inet6_bind_address requires an IPv6 address or prefix")
	}
	var sourceAddresses *sourceaddr.Table
	if bind4.Prefix.IsValid() || bind6.Prefix.IsValid() {
		if networkManager != nil && options.NetNs == "" {
			sourceAddresses = networkManager.SourceAddresses()
		} else {
			sourceAddresses = new(sourceaddr.Table)
		}
	}
	baseControl := dialer.Control
	dialer.Control = control.Append(baseControl, autoDetectBindFunc)
	defaultDialer := &DefaultDialer{
		baseControl:            baseControl,
		dialer:                 tfo.Dialer{Dialer: dialer, DisableTFO: !options.TCPFastOpen},
		udpListener:            listenConfig,
		udpBindPort:            options.UDPBindPort,
		bind4:                  bind4,
		bind6:                  bind6,
		sourceAddresses:        sourceAddresses,
		netns:                  options.NetNs,
		bindInterface:          bindInterface,
		autoDetectBindFunc:     autoDetectBindFunc,
		connectionManager:      connectionManager,
		networkManager:         networkManager,
		powerManager:           service.FromContext[*powerreport.Manager](ctx),
		outboundManager:        service.FromContext[adapter.OutboundManager](ctx),
		dnsTransportManager:    service.FromContext[adapter.DNSTransportManager](ctx),
		networkStrategy:        networkStrategy,
		defaultNetworkStrategy: defaultNetworkStrategy,
		networkType:            networkType,
		fallbackNetworkType:    fallbackNetworkType,
		networkFallbackDelay:   networkFallbackDelay,
	}
	defaultDialer.canUseNetworkStrategy.Store(true)
	return defaultDialer, nil
}

func setMarkWrapper(networkManager adapter.NetworkManager, mark uint32, isDefault bool) control.Func {
	if networkManager == nil {
		return control.RoutingMark(mark)
	}
	return func(network, address string, conn syscall.RawConn) error {
		if networkManager.AutoRedirectOutputMark() != 0 {
			if isDefault {
				return E.New("`route.default_mark` is conflict with `tun.auto_redirect`")
			} else {
				return E.New("`routing_mark` is conflict with `tun.auto_redirect`")
			}
		}
		return control.RoutingMark(mark)(network, address, conn)
	}
}

func (d *DefaultDialer) DialContext(ctx context.Context, network string, address M.Socksaddr) (net.Conn, error) {
	if !address.IsValid() {
		return nil, E.New("invalid address")
	} else if address.IsDomain() {
		return nil, E.New("domain not resolved")
	}
	if d.networkStrategy == nil || !d.canUseNetworkStrategy.Load() {
		if d.netns == "" && address.Addr.Zone() == "" && isLinkScoped(address.Addr) {
			if d.bindInterface != "" {
				address.Addr = address.Addr.WithZone(d.bindInterface)
			} else if d.autoDetectBindFunc != nil || d.defaultNetworkStrategy {
				iif, err := d.networkManager.InterfaceFinder().ByAddr(address.Addr)
				if err != nil {
					if monitor := d.networkManager.InterfaceMonitor(); monitor != nil {
						iif = monitor.DefaultInterface()
					}
				}
				if iif != nil {
					address.Addr = address.Addr.WithZone(strconv.Itoa(iif.Index))
				}
			}
		}
		conn, err := listener.ListenNetworkNamespace[net.Conn](ctx, d.netns, func() (net.Conn, error) {
			networkName := N.NetworkName(network)
			dialer, err := d.dialerFor(networkName, address.IsIPv6())
			if err != nil {
				return nil, err
			}
			if networkName == N.NetworkTCP && !dialer.DisableTFO {
				return d.newSlowOpenConn(ctx, network, address), nil
			}
			if networkName == N.NetworkTCP || networkName == N.NetworkUDP {
				return dialer.Dialer.DialContext(ctx, network, address.String())
			}
			return dialer.Dialer.DialContext(ctx, network, address.AddrString())
		})
		return d.trackConn(ctx, address, conn, err)
	} else {
		return d.DialParallelNetwork(ctx, network, address, nil, nil, 0)
	}
}

func (d *DefaultDialer) localAddress(ipv6 bool, port uint16) (M.Socksaddr, error) {
	bind := d.bind4
	if ipv6 {
		bind = d.bind6
	}
	addr := bind.Addr
	if bind.Prefix.IsValid() {
		var err error
		addr, err = d.sourceAddresses.Lookup(bind.Prefix, d.bindInterface)
		if err != nil {
			return M.Socksaddr{}, err
		}
	} else if !addr.IsValid() && port != 0 {
		if ipv6 {
			addr = netip.IPv6Unspecified()
		} else {
			addr = netip.IPv4Unspecified()
		}
	}
	return M.SocksaddrFrom(addr, port), nil
}

func (d *DefaultDialer) dialerFor(network string, ipv6 bool) (*tfo.Dialer, error) {
	var port uint16
	if network == N.NetworkUDP {
		port = d.udpBindPort
	}
	local, err := d.localAddress(ipv6, port)
	if err != nil {
		return nil, err
	}
	if !local.IsValid() {
		return &d.dialer, nil
	}
	dialer := d.dialer
	switch network {
	case N.NetworkTCP:
		dialer.LocalAddr = local.TCPAddr()
	case N.NetworkUDP:
		dialer.LocalAddr = local.UDPAddr()
	default:
		dialer.LocalAddr = local.IPAddr()
	}
	return &dialer, nil
}

func isLinkScoped(addr netip.Addr) bool {
	return addr.Is6() && (addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsInterfaceLocalMulticast())
}

func (d *DefaultDialer) DialParallelNetwork(ctx context.Context, network string, destination M.Socksaddr, destinationAddresses []netip.Addr, strategy *C.NetworkStrategy, fallbackDelay time.Duration) (net.Conn, error) {
	if len(destinationAddresses) == 0 {
		destinationAddresses = []netip.Addr{destination.Addr}
	}
	if d.networkStrategy == nil || !d.canUseNetworkStrategy.Load() {
		strategy = nil
	} else if strategy == nil {
		strategy = d.networkStrategy
	}
	if fallbackDelay == 0 {
		fallbackDelay = d.networkFallbackDelay
	}
	if strategy == nil {
		if !d.dialer.DisableTFO {
			return N.DialSerial(ctx, d, network, destination, destinationAddresses)
		}
		return N.DialParallel(ctx, d, network, destination, destinationAddresses, destinationAddresses[0].Is6(), fallbackDelay)
	}
	dialer := d.dialer.Dialer
	if N.NetworkName(network) == N.NetworkUDP && d.udpBindPort != 0 {
		dialer.LocalAddr = &net.UDPAddr{Port: int(d.udpBindPort)}
	}
	fastFallback := time.Since(d.networkLastFallback.Load()) < C.TCPTimeout
	var (
		conn      net.Conn
		isPrimary bool
		err       error
	)
	if !fastFallback {
		conn, isPrimary, err = d.dialParallelInterface(ctx, dialer, network, destination, destinationAddresses, *strategy, fallbackDelay)
	} else {
		conn, isPrimary, err = d.dialParallelInterfaceFastFallback(ctx, dialer, network, destination, destinationAddresses, *strategy, fallbackDelay, d.networkLastFallback.Store)
	}
	if err != nil {
		// bind interface failed on legacy xiaomi systems
		if d.defaultNetworkStrategy && errors.Is(err, syscall.EPERM) {
			d.canUseNetworkStrategy.Store(false)
			return d.DialParallelNetwork(ctx, network, destination, destinationAddresses, nil, fallbackDelay)
		} else {
			return nil, err
		}
	}
	if !fastFallback && !isPrimary {
		d.networkLastFallback.Store(time.Now())
	}
	return conn, nil
}

func (d *DefaultDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	if d.networkStrategy == nil || !d.canUseNetworkStrategy.Load() {
		packetConn, err := listener.ListenNetworkNamespace[net.PacketConn](ctx, d.netns, func() (net.PacketConn, error) {
			listenConfig := d.udpListener
			if d.autoDetectBindFunc != nil {
				listenConfig.Control = control.Append(listenConfig.Control, func(network, address string, conn syscall.RawConn) error {
					if destination.Addr.IsValid() {
						return d.autoDetectBindFunc(network, destination.String(), conn)
					}
					return d.autoDetectBindFunc(network, address, conn)
				})
			}
			local, err := d.localAddress(destination.IsIPv6(), d.udpBindPort)
			if err != nil {
				return nil, err
			}
			var address string
			if local.IsValid() {
				address = local.String()
			}
			network := N.NetworkUDP
			if destination.IsIPv4() && !destination.Addr.IsUnspecified() {
				network += "4"
			}
			return listenConfig.ListenPacket(ctx, network, address)
		})
		return d.trackPacketConn(ctx, destination, packetConn, err)
	} else {
		return d.listenSerialInterfacePacket(ctx, destination, nil)
	}
}

func (d *DefaultDialer) ICMPControl() control.Func {
	return control.Append(d.dialer.Control, d.interfaceControl(new(*control.Interface)))
}

func (d *DefaultDialer) interfaceControl(selected **control.Interface) control.Func {
	if d.networkStrategy == nil || d.defaultNetworkStrategy && len(d.networkType) == 0 {
		return nil
	}
	interfaceControl := d.serialInterfaceControl(*d.networkStrategy, selected)
	return func(network, address string, conn syscall.RawConn) error {
		err := interfaceControl(network, address, conn)
		// bind interface failed on legacy xiaomi systems
		if d.defaultNetworkStrategy && errors.Is(err, syscall.EPERM) {
			return nil
		}
		return err
	}
}

func (d *DefaultDialer) ListenSerialNetworkPacket(ctx context.Context, destination M.Socksaddr, destinationAddresses []netip.Addr, strategy *C.NetworkStrategy) (net.PacketConn, netip.Addr, error) {
	if len(destinationAddresses) == 0 {
		destinationAddresses = []netip.Addr{destination.Addr}
	}
	var errors []error
	for _, address := range destinationAddresses {
		packetConn, err := d.listenSerialInterfacePacket(ctx, M.SocksaddrFrom(address, destination.Port), strategy)
		if err == nil {
			return packetConn, address, nil
		}
		errors = append(errors, err)
	}
	return nil, netip.Addr{}, E.Errors(errors...)
}

func (d *DefaultDialer) listenSerialInterfacePacket(ctx context.Context, destination M.Socksaddr, strategy *C.NetworkStrategy) (net.PacketConn, error) {
	if d.networkStrategy == nil || !d.canUseNetworkStrategy.Load() {
		strategy = nil
	} else if strategy == nil {
		strategy = d.networkStrategy
	}
	if strategy == nil {
		return d.ListenPacket(ctx, destination)
	}
	network := N.NetworkUDP
	if destination.IsIPv4() && !destination.Addr.IsUnspecified() {
		network += "4"
	}
	listenConfig := d.udpListener
	listenConfig.Control = control.Append(listenConfig.Control, d.serialInterfaceControl(*strategy, new(*control.Interface)))
	packetConn, err := listenConfig.ListenPacket(ctx, network, "")
	if err != nil {
		// bind interface failed on legacy xiaomi systems
		if d.defaultNetworkStrategy && errors.Is(err, syscall.EPERM) {
			d.canUseNetworkStrategy.Store(false)
			return d.ListenPacket(ctx, destination)
		} else {
			return nil, err
		}
	}
	return d.trackPacketConn(ctx, destination, packetConn, nil)
}

func (d *DefaultDialer) UDPListenerControl() control.Func {
	listenerControl := d.udpListener.Control
	if d.autoDetectBindFunc != nil && d.netns == "" && d.networkManager.AutoRedirectOutputMark() == 0 {
		listenerControl = control.Append(listenerControl, d.autoDetectBindFunc)
	}
	return listenerControl
}

func (d *DefaultDialer) OpenUDP(ctx context.Context, network string, open func(bindAddress netip.Addr, control control.Func) error) (*control.Interface, error) {
	return listener.ListenNetworkNamespace(ctx, d.netns, func() (*control.Interface, error) {
		local, err := d.localAddress(network == N.NetworkUDP+"6", 0)
		if err != nil {
			return nil, err
		}
		var selected *control.Interface
		interfaceControl := d.interfaceControl(&selected)
		listenerControl := d.udpListener.Control
		if d.autoDetectBindFunc != nil && d.networkManager.AutoRedirectOutputMark() == 0 {
			listenerControl = control.Append(listenerControl, d.networkManager.AutoDetectInterfaceFunc(&selected))
		}
		listenerControl = control.Append(listenerControl, interfaceControl)
		err = open(local.Addr, listenerControl)
		if interfaceControl != nil && E.IsMulti(err, syscall.ENODEV, syscall.ENXIO, syscall.ENETDOWN, syscall.ENETUNREACH, syscall.EHOSTUNREACH, syscall.EADDRNOTAVAIL) {
			updateErr := d.networkManager.UpdateInterfaces()
			if updateErr != nil {
				return nil, E.Errors(err, updateErr)
			}
			selected = nil
			err = open(local.Addr, listenerControl)
		}
		return selected, err
	})
}

func (d *DefaultDialer) NewUDPListenerConn(logger logger.Logger, network string, conn *net.UDPConn) net.PacketConn {
	if d.autoDetectBindFunc == nil || d.networkManager.InterfaceMonitor() == nil || d.netns != "" {
		return conn
	}
	return tun.NewUDPEgressConn(conn, d.udpEgressOptions(network, logger))
}

func (d *DefaultDialer) WatchUDPEgress(network string, logger logger.Logger, add func(interfaceIndex int, prefix netip.Prefix, control control.Func) (remove func(), err error)) (stop func()) {
	if d.autoDetectBindFunc == nil || d.networkManager.InterfaceMonitor() == nil || d.netns != "" {
		return nil
	}
	return tun.WatchUDPEgress(d.udpEgressOptions(network, logger), add)
}

func (d *DefaultDialer) udpEgressOptions(network string, logger logger.Logger) tun.UDPEgressOptions {
	return tun.UDPEgressOptions{
		Logger:           logger,
		Network:          network,
		Control:          d.udpListener.Control,
		InterfaceFinder:  d.networkManager.InterfaceFinder(),
		InterfaceMonitor: d.networkManager.InterfaceMonitor(),
		IsExempt: func() bool {
			return d.networkManager.AutoRedirectOutputMark() != 0
		},
	}
}

func (d *DefaultDialer) trackConn(ctx context.Context, destination M.Socksaddr, conn net.Conn, err error) (net.Conn, error) {
	if err != nil {
		return conn, err
	}
	if nativeConn, isUDPConn := conn.(*net.UDPConn); isUDPConn {
		var rawConn syscall.RawConn
		rawConn, err = nativeConn.SyscallConn()
		if err != nil {
			conn.Close()
			return nil, err
		}
		conn = &udpConn{Conn: conn, rawConn: rawConn}
	}
	if d.connectionManager != nil {
		conn = d.connectionManager.TrackConn(conn)
	}
	if d.powerManager != nil {
		recorder := d.powerManager.Recorder()
		if recorder != nil {
			recorder.CountConnectionOpened()
			attribution := d.dialAttribution(ctx, destination)
			outboundCounter := recorder.TrafficCounter(powerreport.TrafficOutbound, attribution.Outbound)
			dnsCounter := recorder.TrafficCounter(powerreport.TrafficDNSTransport, attribution.DNS)
			outboundCounter.CountDial()
			dnsCounter.CountDial()
			conn = bufio.NewCounterConn(conn, []N.CountFunc{func(n int64) {
				outboundCounter.CountIn(n)
				dnsCounter.CountIn(n)
				recorder.Touch(powerreport.DirectionInbound, int(n), attribution)
			}}, []N.CountFunc{func(n int64) {
				outboundCounter.CountOut(n)
				dnsCounter.CountOut(n)
				recorder.Touch(powerreport.DirectionOutbound, int(n), attribution)
			}})
		}
	}
	return conn, nil
}

func (d *DefaultDialer) trackPacketConn(ctx context.Context, destination M.Socksaddr, conn net.PacketConn, err error) (net.PacketConn, error) {
	if err != nil {
		return conn, err
	}
	if d.connectionManager != nil {
		conn = d.connectionManager.TrackPacketConn(conn)
	}
	if d.powerManager != nil {
		recorder := d.powerManager.Recorder()
		if recorder != nil {
			recorder.CountConnectionOpened()
			attribution := d.dialAttribution(ctx, destination)
			outboundCounter := recorder.TrafficCounter(powerreport.TrafficOutbound, attribution.Outbound)
			dnsCounter := recorder.TrafficCounter(powerreport.TrafficDNSTransport, attribution.DNS)
			outboundCounter.CountDial()
			dnsCounter.CountDial()
			conn = bufio.NewNetPacketConn(bufio.NewCounterPacketConn(bufio.NewPacketConn(conn), []N.CountFunc{func(n int64) {
				outboundCounter.CountIn(n)
				dnsCounter.CountIn(n)
				recorder.Touch(powerreport.DirectionInbound, int(n), attribution)
			}}, []N.CountFunc{func(n int64) {
				outboundCounter.CountOut(n)
				dnsCounter.CountOut(n)
				recorder.Touch(powerreport.DirectionOutbound, int(n), attribution)
			}}))
		}
	}
	return conn, nil
}

func (d *DefaultDialer) dialAttribution(ctx context.Context, destination M.Socksaddr) *powerreport.Attribution {
	attribution := &powerreport.Attribution{}
	dnsTransportTag, hasDNSTransport := adapter.DNSTransportTagFromContext(ctx)
	if hasDNSTransport {
		attribution.DNS = dnsTransportTag
		if d.dnsTransportManager != nil {
			transport, loaded := d.dnsTransportManager.Transport(dnsTransportTag)
			if loaded {
				attribution.DNSType = transport.Type()
			}
		}
	}
	metadata := adapter.ContextFrom(ctx)
	if metadata == nil {
		attribution.Destination = destination.String()
		return attribution
	}
	attribution.Inbound = metadata.Inbound
	attribution.InboundType = metadata.InboundType
	attribution.Network = metadata.Network
	if metadata.Source.IsValid() {
		attribution.Source = metadata.Source.String()
	}
	attribution.Domain = metadata.Domain
	attribution.Protocol = metadata.Protocol
	attribution.User = metadata.User
	if metadata.ProcessInfo != nil {
		attribution.Process = &powerreport.ProcessAttribution{
			ProcessID:    metadata.ProcessInfo.ProcessID,
			UserID:       metadata.ProcessInfo.UserId,
			UserName:     metadata.ProcessInfo.UserName,
			ProcessPaths: metadata.ProcessInfo.ProcessPaths,
			PackageNames: metadata.ProcessInfo.PackageNames,
		}
	}
	attribution.Rule = metadata.RouteRule
	attribution.Outbound = metadata.Outbound
	attribution.Chain = common.Map(metadata.OutboundChain, adapter.Outbound.Tag)
	slices.Reverse(attribution.Chain)
	if d.outboundManager != nil {
		if metadata.Outbound != "" {
			outbound, loaded := d.outboundManager.Outbound(metadata.Outbound)
			if loaded {
				attribution.OutboundType = outbound.Type()
			}
		}
	}
	if metadata.Destination.IsValid() {
		attribution.Destination = metadata.Destination.String()
		if metadata.Destination != destination {
			attribution.Server = destination.String()
		}
	} else {
		attribution.Destination = destination.String()
	}
	return attribution
}
