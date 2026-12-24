package wireguard

import (
	"context"
	"io"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/iponly"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/deprecated"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing-wireguard"
	"github.com/sagernet/sing-wireguard/udp"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/x/list"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"

	"go4.org/netipx"
)

var (
	_ adapter.OutboundWithPreferredRoutes = (*Endpoint)(nil)
	_ adapter.InterfaceUpdateListener     = (*Endpoint)(nil)
	_ adapter.OutboundWithMultiplex       = (*Endpoint)(nil)
	_ adapter.OnDemandEndpoint            = (*Endpoint)(nil)
	_ dialer.PacketDialerWithDestination  = (*Endpoint)(nil)
)

func RegisterEndpoint(registry *endpoint.Registry) {
	endpoint.Register[option.WireGuardEndpointOptions](registry, C.TypeWireGuard, NewEndpoint)
}

type Endpoint struct {
	endpoint.Adapter
	ctx            context.Context
	router         adapter.Router
	dnsRouter      adapter.DNSRouter
	logger         logger.ContextLogger
	localAddresses []netip.Prefix
	system         bool
	onDemand       bool
	suspended      atomic.Bool
	network        adapter.NetworkManager
	outboundDialer N.Dialer
	udpDialer      *dialer.DefaultDialer
	watchBind      bool
	privateKey     [32]byte
	listenPort     uint16
	workers        int
	peers          []peerConfig
	legacyRouting  bool
	hasDomainPeer  bool
	deviceOptions  device.Options
	device         device.Device
	wgDevice       *wireguard.Device[struct{}]
	link           *udp.Link[struct{}]
	pause          pause.Manager
	pauseCallback  *list.Element[pause.Callback]
	stateAccess    sync.Mutex
	active         bool
	bindAccess     sync.Mutex
	started        atomic.Bool
}

type peerConfig struct {
	tag      string
	stack    *peerStack
	options  wireguard.PeerOptions
	address  M.Socksaddr
	reserved [3]byte
}

func NewEndpoint(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.WireGuardEndpointOptions) (adapter.Endpoint, error) {
	ep := &Endpoint{
		Adapter:        endpoint.NewAdapterWithDialerOptions(C.TypeWireGuard, tag, []string{N.NetworkTCP, N.NetworkUDP, N.NetworkICMP}, options.DialerOptions),
		ctx:            ctx,
		router:         router,
		dnsRouter:      service.FromContext[adapter.DNSRouter](ctx),
		logger:         logger,
		localAddresses: options.Address,
		system:         options.System,
		onDemand:       options.OnDemand,
		listenPort:     options.ListenPort,
		workers:        options.Workers,
	}
	if options.Detour.Tag != "" && options.ListenPort != 0 {
		return nil, E.New("`listen_port` is conflict with `detour`")
	}
	outboundDialer, err := dialer.NewWithOptions(dialer.Options{
		Context: ctx,
		Options: options.DialerOptions,
		RemoteIsDomain: common.Any(options.Peers, func(it option.WireGuardPeer) bool {
			return it.Address != "" && !M.ParseAddr(it.Address).IsValid()
		}),
		ResolverOnDetour: true,
	})
	if err != nil {
		return nil, err
	}
	ep.outboundDialer = outboundDialer
	if options.Detour.Tag == "" {
		ep.udpDialer, err = dialer.NewDefault(ctx, options.DialerOptions)
		if err != nil {
			return nil, err
		}
		ep.watchBind = options.NetNs != "" || ep.udpDialer.BindInterface() != ""
	}
	if options.PrivateKey == "" {
		return nil, E.New("missing private key")
	}
	ep.privateKey, err = wireguard.ParseKey(options.PrivateKey)
	if err != nil {
		return nil, E.Cause(err, "parse private key")
	}
	ep.legacyRouting = common.Any(options.Peers, func(peer option.WireGuardPeer) bool {
		return peer.AllowedIPs != nil
	})
	if ep.legacyRouting {
		deprecated.Report(ctx, deprecated.OptionWireGuardAllowedIPs)
	}
	peerTags := make(map[string]bool)
	for peerIndex, rawPeer := range options.Peers {
		if rawPeer.Tag != "" {
			if ep.legacyRouting {
				return nil, E.New("peer tag is not supported with allowed_ips")
			}
			if peerTags[rawPeer.Tag] {
				return nil, E.New("duplicate WireGuard peer tag: ", rawPeer.Tag)
			}
			peerTags[rawPeer.Tag] = true
		}
		peer := peerConfig{
			tag: rawPeer.Tag,
			options: wireguard.PeerOptions{
				AllowedIPs:          rawPeer.AllowedIPs,
				PersistentKeepalive: time.Duration(rawPeer.PersistentKeepaliveInterval) * time.Second,
			},
			address: M.ParseSocksaddrHostPort(rawPeer.Address, rawPeer.Port),
		}
		peer.options.PublicKey, err = wireguard.ParseKey(rawPeer.PublicKey)
		if err != nil {
			return nil, E.Cause(err, "parse public key for peer ", peerIndex)
		}
		if rawPeer.PreSharedKey != "" {
			peer.options.PreSharedKey, err = wireguard.ParseKey(rawPeer.PreSharedKey)
			if err != nil {
				return nil, E.Cause(err, "parse pre shared key for peer ", peerIndex)
			}
		}
		if ep.legacyRouting {
			if len(rawPeer.AllowedIPs) == 0 {
				return nil, E.New("missing allowed ips for peer ", peerIndex)
			}
		} else if peerIndex == 0 {
			peer.options.AllowedIPs = []netip.Prefix{
				netip.PrefixFrom(netip.IPv4Unspecified(), 0),
				netip.PrefixFrom(netip.IPv6Unspecified(), 0),
			}
		} else {
			peer.stack = &peerStack{endpoint: ep}
		}
		if len(rawPeer.Reserved) > 0 {
			if len(rawPeer.Reserved) != 3 {
				return nil, E.New("invalid reserved value for peer ", peerIndex, ", required 3 bytes, got ", len(rawPeer.Reserved))
			}
			peer.reserved = [3]byte(rawPeer.Reserved)
		}
		if peer.address.IsDomain() {
			ep.hasDomainPeer = true
		}
		ep.peers = append(ep.peers, peer)
	}
	var allowedPrefixBuilder netipx.IPSetBuilder
	for _, peer := range ep.peers {
		for _, prefix := range peer.options.AllowedIPs {
			allowedPrefixBuilder.AddPrefix(prefix)
		}
	}
	allowedIPSet, err := allowedPrefixBuilder.IPSet()
	if err != nil {
		return nil, err
	}
	var udpTimeout time.Duration
	if options.UDPTimeout != 0 {
		udpTimeout = time.Duration(options.UDPTimeout)
	} else {
		udpTimeout = C.UDPTimeout
	}
	mtu := options.MTU
	if mtu == 0 {
		mtu = 1408
	}
	networkManager := service.FromContext[adapter.NetworkManager](ctx)
	ep.network = networkManager
	ep.deviceOptions = device.Options{
		Context:         ctx,
		Logger:          logger,
		System:          options.System,
		Handler:         ep,
		UDPTimeout:      udpTimeout,
		ICMPTimeout:     C.ICMPTimeout,
		UDPMapping:      tun.NATMapping(options.UDPMapping),
		UDPFiltering:    tun.NATFiltering(options.UDPFiltering),
		UDPNATMax:       options.UDPNATMax,
		InterfaceFinder: networkManager.InterfaceFinder(),
		Name:            options.Name,
		NamePrefix:      "wg",
		MTU:             mtu,
		Configuration: device.Configuration{
			MTU:     mtu,
			Address: options.Address,
			Routes:  allowedIPSet.Prefixes(),
		},
	}
	return ep, nil
}

func (w *Endpoint) initialize() error {
	wgDevice, err := wireguard.NewDevice(wireguard.Options[struct{}]{
		Logger:     w.logger,
		PrivateKey: w.privateKey,
		MTU:        int(w.deviceOptions.MTU),
		Workers:    w.workers,
		WriteInbound: func(_ *wireguard.Peer[struct{}], packetBuffers []*buf.Buffer) error {
			return w.device.WriteInboundBuffers(packetBuffers)
		},
		NewOutboundQueue: func(write func(packetBuffers []*buf.Buffer)) io.Closer {
			return w.device.NewOutboundQueue(write)
		},
	})
	if err != nil {
		return E.Cause(err, "create WireGuard device")
	}
	deviceOptions := w.deviceOptions
	deviceOptions.MemoryPressure = oomkiller.MemoryPressure(w.ctx)
	deviceOptions.PacketFrontHeadroom = wgDevice.FrontHeadroom()
	deviceOptions.PacketRearHeadroom = wgDevice.RearHeadroom()
	deviceOptions.RouteByDestination = func(destination netip.Addr) *tun.OutboundQueue {
		queue := wgDevice.OutboundQueue(destination)
		if queue == nil {
			return nil
		}
		return queue.(*tun.OutboundQueue)
	}
	tunnelDevice, err := device.New(deviceOptions)
	if err != nil {
		wgDevice.Close()
		return E.Cause(err, "create tunnel device")
	}
	tunnelDevice.SetPacketWriter(w.writePacketBuffers)
	w.device = tunnelDevice
	w.wgDevice = wgDevice
	w.link = w.newLink(wgDevice)
	peers := make([]wireguard.PeerOptions, len(w.peers))
	for i, peer := range w.peers {
		peers[i] = peer.options
		peers[i].Endpoint = w.link.Endpoint(peer.address, peer.reserved)
	}
	err = wgDevice.SetPeers(peers, func(index int, peer *wireguard.Peer[struct{}]) {
		if stack := w.peers[index].stack; stack != nil {
			stack.peer = peer
			peer.SetUnmatchedReceiver(stack.writeInbound)
		}
	})
	if err != nil {
		return E.Errors(err, w.link.Close(), tunnelDevice.Close())
	}
	return nil
}

func (w *Endpoint) newLink(wgDevice *wireguard.Device[struct{}]) *udp.Link[struct{}] {
	options := udp.Options{
		Logger:        w.logger,
		FrontHeadroom: tun.MaxReturnHeadroom,
		Lookup: func(ctx context.Context, domain string) ([]netip.Addr, error) {
			return w.dnsRouter.Lookup(ctx, domain, w.outboundDialer.(dialer.ResolveDialer).QueryOptions())
		},
	}
	if w.udpDialer == nil {
		options.UDPDetour = w.outboundDialer
		return udp.NewLink(w.ctx, wgDevice, options, w.listenPort)
	}
	options.UDPListener = w.udpDialer
	powerManager := service.FromContext[*powerreport.Manager](w.ctx)
	if powerManager != nil {
		recorder := powerManager.Recorder()
		if recorder != nil {
			attribution := &powerreport.Attribution{Endpoint: w.Tag()}
			counter := recorder.TrafficCounter(powerreport.TrafficEndpoint, w.Tag())
			options.OnActivity = func(inbound bool, firstSize int, total int64) {
				if inbound {
					counter.CountIn(total)
					recorder.Touch(powerreport.DirectionInbound, firstSize, attribution)
				} else {
					counter.CountOut(total)
					recorder.Touch(powerreport.DirectionOutbound, firstSize, attribution)
				}
			}
		}
	}
	return udp.NewLink(w.ctx, wgDevice, options, w.listenPort)
}

func (w *Endpoint) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	switch stage {
	case adapter.StartStateInitialize:
		err := w.initialize()
		if err != nil {
			return err
		}
		scope.Add(w.device.Close)
		scope.Add(w.close)
	case adapter.StartStateStart:
		if w.system && !w.hasDomainPeer {
			return w.start(scope)
		}
	case adapter.StartStatePostStart:
		if !w.system || w.hasDomainPeer {
			err := w.start(scope)
			if err != nil {
				return err
			}
		}
		w.started.Store(true)
		scope.Add(func() error {
			w.bindAccess.Lock()
			w.started.Store(false)
			w.bindAccess.Unlock()
			return nil
		})
	}
	return nil
}

func (w *Endpoint) start(scope *adapter.Scope) error {
	if w.watchBind {
		ctx := scope.Context()
		finder, monitor, err := w.udpDialer.InterfaceFinder(ctx)
		if err != nil {
			return err
		}
		if name := w.udpDialer.BindInterface(); name != "" {
			bound := func(interfaces []control.Interface) control.Interface {
				return common.Find(interfaces, func(it control.Interface) bool { return it.Name == name })
			}
			var previous common.TypedValue[control.Interface]
			previous.Store(bound(finder.Interfaces()))
			element := finder.RegisterInterfaceUpdateCallback(func(interfaces []control.Interface) {
				current := bound(interfaces)
				if !previous.Swap(current).Equals(current) {
					go w.updateBind(ctx)
				}
			})
			scope.Add(func() error {
				finder.UnregisterInterfaceUpdateCallback(element)
				return nil
			})
		} else {
			element := monitor.RegisterCallback(func(*control.Interface, int) { go w.updateBind(ctx) })
			scope.Add(func() error {
				monitor.UnregisterCallback(element)
				return nil
			})
		}
	}
	w.suspended.Store(w.onDemand)
	err := w.device.Start()
	if err != nil {
		return err
	}
	w.stateAccess.Lock()
	defer w.stateAccess.Unlock()
	w.pause = service.FromContext[pause.Manager](w.ctx)
	if w.pause != nil {
		w.pauseCallback = w.pause.RegisterCallback(w.onPauseUpdated)
	}
	if !w.suspended.Load() && (w.pause == nil || !w.pause.IsNetworkPaused()) {
		err = w.link.Start()
		if err != nil {
			return err
		}
	}
	w.active = true
	return nil
}

func (w *Endpoint) close() error {
	w.stateAccess.Lock()
	w.active = false
	if w.pauseCallback != nil {
		w.pause.UnregisterCallback(w.pauseCallback)
		w.pauseCallback = nil
	}
	w.stateAccess.Unlock()
	err := w.link.Close()
	for _, peer := range w.peers {
		if peer.stack != nil {
			err = E.Errors(err, peer.stack.close())
		}
	}
	return err
}

func (w *Endpoint) MultiplexEnabled() bool {
	return true
}

func (w *Endpoint) InterfaceUpdated(ctx context.Context) {
	if w.watchBind || !w.started.Load() {
		return
	}
	go w.updateBind(ctx)
}

func (w *Endpoint) OnDemand() bool {
	return w.onDemand
}

func (w *Endpoint) SetKeepIdleConnections(keep bool) {
	w.stateAccess.Lock()
	defer w.stateAccess.Unlock()
	suspended := !keep
	if !w.active || w.suspended.Load() == suspended {
		return
	}
	if suspended {
		w.suspended.Store(true)
		w.link.Suspend()
		return
	}
	if w.pause == nil || !w.pause.IsNetworkPaused() {
		w.startLink()
	}
	w.suspended.Store(false)
}

func (w *Endpoint) startLink() {
	err := w.link.Start()
	if err != nil {
		w.logger.Error(E.Cause(err, "start WireGuard"))
	}
}

func (w *Endpoint) updateBind(ctx context.Context) {
	w.bindAccess.Lock()
	defer w.bindAccess.Unlock()
	if ctx.Err() != nil || !w.started.Load() {
		return
	}
	w.stateAccess.Lock()
	defer w.stateAccess.Unlock()
	if !w.active {
		return
	}
	err := w.link.Rebind()
	if err != nil {
		w.logger.Error(E.Cause(err, "update bind"))
	}
}

func (w *Endpoint) onPauseUpdated(event int) {
	switch event {
	case pause.EventNetworkPause, pause.EventNetworkWake:
		go w.updateNetworkPause(event == pause.EventNetworkPause)
	}
}

func (w *Endpoint) updateNetworkPause(paused bool) {
	w.stateAccess.Lock()
	defer w.stateAccess.Unlock()
	if !w.active || paused != w.pause.IsNetworkPaused() {
		return
	}
	if paused {
		w.link.Suspend()
	} else if !w.suspended.Load() {
		w.startLink()
	}
}

func (w *Endpoint) writePacketBuffers(packetBuffers []*buf.Buffer) error {
	if w.suspended.Load() {
		buf.ReleaseMulti(packetBuffers)
		return nil
	}
	unmatched := w.wgDevice.WriteBuffers(packetBuffers)
	if len(unmatched) > 0 {
		w.writeUnmatched(unmatched)
	}
	return nil
}

func (w *Endpoint) writeUnmatched(packetBuffers []*buf.Buffer) {
	headroom := w.device.FrontHeadroom()
	inet4Address, inet6Address := w.device.PortAddresses()
	replies := make([]*buf.Buffer, 0, len(packetBuffers))
	for _, packetBuffer := range packetBuffers {
		packet := packetBuffer.Bytes()
		sourceAddress := inet4Address
		if header.IPVersion(packet) == header.IPv6Version {
			sourceAddress = inet6Address
		}
		reply, built := tun.BuildICMPError(packet, tun.ICMPErrorNoRoute, sourceAddress, 0, headroom)
		if !built {
			continue
		}
		replyBuffer := buf.As(reply)
		replyBuffer.Advance(headroom)
		replies = append(replies, replyBuffer)
	}
	buf.ReleaseMulti(packetBuffers)
	if len(replies) == 0 {
		return
	}
	err := w.device.WriteInboundBuffers(replies)
	if err != nil {
		w.logger.Debug(E.Cause(err, "write ICMP error"))
	}
}

func (w *Endpoint) PreMatchFlow(network string, destination netip.Addr) adapter.PreMatchAction {
	return adapter.PreMatchFlow
}

func (w *Endpoint) PortAddresses() (netip.Addr, netip.Addr) {
	return w.device.PortAddresses()
}

func (w *Endpoint) PortMTU() uint32 {
	return w.device.PortMTU()
}

func (w *Endpoint) UpstreamPort() any {
	return w.device
}

func (w *Endpoint) AttachReturn(returnPath tun.Return) error {
	return w.device.AttachReturn(returnPath)
}

func (w *Endpoint) DetachReturn(returnPath tun.Return) error {
	return w.device.DetachReturn(returnPath)
}

func (w *Endpoint) JudgeFlow(network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	return w.judgeFlow(w.system, network, source, destination, firstPacket)
}

func (w *Endpoint) judgeFlow(system bool, network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	for _, localPrefix := range w.localAddresses {
		if destination.Addr() == localPrefix.Addr() {
			if system {
				return tun.FlowVerdict{Action: tun.ActionAccept}
			}
			return adapter.JudgeHostFlow(w.ctx, w.network, w.logger, network, source, destination)
		}
	}
	return adapter.JudgeFlow(w.router, adapter.InboundContext{Inbound: w.Tag(), InboundType: w.Type()}, network, source, destination, firstPacket)
}

func (w *Endpoint) NewDNSPacket(payload []byte, source M.Socksaddr, destination M.Socksaddr, writer N.PacketWriter) {
	ctx := log.ContextWithNewID(w.ctx)
	var metadata adapter.InboundContext
	metadata.Inbound = w.Tag()
	metadata.InboundType = w.Type()
	metadata.Network = N.NetworkUDP
	metadata.Source = source
	metadata.Destination = destination
	metadata.Protocol = C.ProtocolDNS
	w.logger.InfoContext(ctx, "inbound DNS packet from ", source)
	w.router.HijackDNSPacket(ctx, payload, writer, metadata)
}

func (w *Endpoint) WritePackets(packets [][]byte) error {
	if !w.started.Load() || w.suspended.Load() {
		return E.New("WireGuard is not ready yet")
	}
	unmatched := w.wgDevice.WritePackets(packets)
	if len(unmatched) > 0 {
		w.writeUnmatched(unmatched)
	}
	return nil
}

func (w *Endpoint) NewConnectionEx(ctx context.Context, conn net.Conn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	var metadata adapter.InboundContext
	metadata.Inbound = w.Tag()
	metadata.InboundType = w.Type()
	metadata.Source = source
	for _, localPrefix := range w.localAddresses {
		if destination.Addr == localPrefix.Addr() {
			metadata.OriginDestination = destination
			if destination.Addr.Is4() {
				destination.Addr = netip.AddrFrom4([4]uint8{127, 0, 0, 1})
			} else {
				destination.Addr = netip.IPv6Loopback()
			}
			break
		}
	}
	metadata.Destination = destination
	w.logger.InfoContext(ctx, "inbound connection from ", source)
	w.logger.InfoContext(ctx, "inbound connection to ", metadata.Destination)
	w.router.RouteConnectionEx(ctx, conn, metadata, onClose)
}

func (w *Endpoint) NewPacketConnectionEx(ctx context.Context, conn N.PacketConn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	var metadata adapter.InboundContext
	metadata.Inbound = w.Tag()
	metadata.InboundType = w.Type()
	metadata.Source = source
	metadata.Destination = destination
	for _, localPrefix := range w.localAddresses {
		if destination.Addr == localPrefix.Addr() {
			metadata.OriginDestination = destination
			if destination.Addr.Is4() {
				metadata.Destination.Addr = netip.AddrFrom4([4]uint8{127, 0, 0, 1})
			} else {
				metadata.Destination.Addr = netip.IPv6Loopback()
			}
			conn = bufio.NewNATPacketConn(bufio.NewNetPacketConn(conn), metadata.OriginDestination, metadata.Destination)
		}
	}
	w.logger.InfoContext(ctx, "inbound packet connection from ", source)
	w.logger.InfoContext(ctx, "inbound packet connection to ", destination)
	w.router.RoutePacketConnectionEx(ctx, conn, metadata, onClose)
}

func (w *Endpoint) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	switch network {
	case N.NetworkTCP:
		w.logger.InfoContext(ctx, "outbound connection to ", destination)
	case N.NetworkUDP:
		w.logger.InfoContext(ctx, "outbound packet connection to ", destination)
	}
	if !w.started.Load() {
		return nil, E.New("WireGuard is not ready yet")
	}
	if w.suspended.Load() {
		return nil, endpoint.ErrSuspended
	}
	if destination.IsDomain() {
		destinationAddresses, err := w.dnsRouter.Lookup(ctx, destination.Fqdn, adapter.DNSQueryOptions{})
		if err != nil {
			return nil, err
		}
		return N.DialSerial(ctx, w.device, network, destination, destinationAddresses)
	} else if !destination.Addr.IsValid() {
		return nil, E.New("invalid destination: ", destination)
	}
	return w.device.DialContext(ctx, network, destination)
}

func (w *Endpoint) ListenPacketWithDestination(ctx context.Context, destination M.Socksaddr) (net.PacketConn, netip.Addr, error) {
	w.logger.InfoContext(ctx, "outbound packet connection to ", destination)
	if !w.started.Load() {
		return nil, netip.Addr{}, E.New("WireGuard is not ready yet")
	}
	if w.suspended.Load() {
		return nil, netip.Addr{}, endpoint.ErrSuspended
	}
	if destination.IsDomain() {
		destinationAddresses, err := w.dnsRouter.Lookup(ctx, destination.Fqdn, adapter.DNSQueryOptions{})
		if err != nil {
			return nil, netip.Addr{}, err
		}
		packetConn, destinationAddress, err := N.ListenSerial(ctx, w.device, destination, destinationAddresses)
		if err != nil {
			return nil, netip.Addr{}, err
		}
		return iponly.NewPacketConn(w.logger, packetConn), destinationAddress, nil
	}
	packetConn, err := w.device.ListenPacket(ctx, destination)
	if err != nil {
		return nil, netip.Addr{}, err
	}
	if destination.IsIP() {
		return iponly.NewPacketConn(w.logger, packetConn), destination.Addr, nil
	}
	return iponly.NewPacketConn(w.logger, packetConn), netip.Addr{}, nil
}

func (w *Endpoint) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	packetConn, destinationAddress, err := w.ListenPacketWithDestination(ctx, destination)
	if err != nil {
		return nil, err
	}
	if destinationAddress.IsValid() && destination != M.SocksaddrFrom(destinationAddress, destination.Port) {
		return bufio.NewNATPacketConn(bufio.NewPacketConn(packetConn), M.SocksaddrFrom(destinationAddress, destination.Port), destination), nil
	}
	return packetConn, nil
}

func (w *Endpoint) PreferredDomain(metadata *adapter.InboundContext, domain string) bool {
	return false
}

func (w *Endpoint) PreferredAddress(metadata *adapter.InboundContext, address netip.Addr) bool {
	if !w.started.Load() {
		return false
	}
	return w.wgDevice.Lookup(address) != nil
}
