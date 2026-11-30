package dhcp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/dns/transport"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/task"
	"github.com/sagernet/sing/service"

	"github.com/insomniacslk/dhcp/dhcpv4"
	mDNS "github.com/miekg/dns"
)

func RegisterTransport(registry *dns.TransportRegistry) {
	dns.RegisterTransport[option.DHCPDNSServerOptions](registry, C.DNSTypeDHCP, NewTransport)
}

var (
	_ adapter.DNSTransport                  = (*Transport)(nil)
	_ adapter.DNSTransportWithConfiguration = (*Transport)(nil)
	_ adapter.DNSTransportWithEnvironment   = (*Transport)(nil)
)

var errInterfaceIsCellular = E.New("interface is cellular")

type Transport struct {
	dns.TransportAdapter
	ctx               context.Context
	startedCtx        atomic.Pointer[context.Context]
	dialer            N.Dialer
	logger            logger.ContextLogger
	networkManager    adapter.NetworkManager
	platformInterface adapter.PlatformInterface
	interfaceName     string
	bindInterface     atomic.Pointer[control.Interface]
	updateAccess      sync.Mutex
	updateCancel      context.CancelFunc
	refreshAccess     sync.Mutex
	savedState        atomic.Pointer[transportState]
	attempts          int
	optional          bool
}

type transportState struct {
	updatedAt        time.Time
	lastError        error
	search           []string
	servers          []M.Socksaddr
	serverTransports []adapter.DNSTransport
	serverScope      *adapter.Scope
}

func NewTransport(ctx context.Context, logger log.ContextLogger, tag string, options option.DHCPDNSServerOptions) (adapter.DNSTransport, error) {
	transportDialer, err := dns.NewLocalDialer(ctx, options.LocalDNSServerOptions)
	if err != nil {
		return nil, err
	}
	return &Transport{
		TransportAdapter:  dns.NewTransportAdapterWithLocalOptions(C.DNSTypeDHCP, tag, options.LocalDNSServerOptions),
		ctx:               ctx,
		dialer:            transportDialer,
		logger:            logger,
		networkManager:    service.FromContext[adapter.NetworkManager](ctx),
		platformInterface: service.FromContext[adapter.PlatformInterface](ctx),
		interfaceName:     options.Interface,
		attempts:          2,
	}, nil
}

func NewRawTransport(transportAdapter dns.TransportAdapter, ctx context.Context, dialer N.Dialer, logger log.ContextLogger) *Transport {
	return &Transport{
		TransportAdapter:  transportAdapter,
		ctx:               ctx,
		dialer:            dialer,
		logger:            logger,
		networkManager:    service.FromContext[adapter.NetworkManager](ctx),
		platformInterface: service.FromContext[adapter.PlatformInterface](ctx),
		attempts:          2,
		optional:          true,
	}
}

func (t *Transport) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateStart {
		return nil
	}
	startedCtx := scope.Context()
	t.startedCtx.Store(&startedCtx)
	scope.Add(t.close)
	if t.interfaceName == "" {
		interfaceMonitor := t.networkManager.InterfaceMonitor()
		if interfaceMonitor == nil {
			return E.New("missing monitor for auto DHCP, set route.auto_detect_interface")
		}
		interfaceCallback := interfaceMonitor.RegisterCallback(func(defaultInterface *control.Interface, flags int) {
			t.interfaceUpdated(startedCtx)
		})
		scope.Add(func() error {
			interfaceMonitor.UnregisterCallback(interfaceCallback)
			return nil
		})
	} else {
		interfaceFinder := t.networkManager.InterfaceFinder()
		if bindInterface, err := interfaceFinder.ByName(t.interfaceName); err == nil && bindInterface.Flags&net.FlagUp != 0 {
			t.bindInterface.Store(bindInterface)
		}
		interfaceCallback := interfaceFinder.RegisterInterfaceUpdateCallback(func(interfaces []control.Interface) {
			t.notifyBindInterfaceUpdate(startedCtx, interfaces)
		})
		scope.Add(func() error {
			interfaceFinder.UnregisterInterfaceUpdateCallback(interfaceCallback)
			return nil
		})
	}
	go func() {
		err := t.fetch(startedCtx)
		if err != nil && startedCtx.Err() == nil {
			if errors.Is(err, errInterfaceIsCellular) && t.optional {
				t.logger.Debug(E.Cause(errInterfaceIsCellular, "dhcp: fetch DNS servers"))
			} else {
				t.logger.Error(E.Cause(err, "dhcp: fetch DNS servers"))
			}
		}
	}()
	return nil
}

func (t *Transport) close() error {
	t.updateAccess.Lock()
	updateCancel := t.updateCancel
	t.updateCancel = nil
	t.updateAccess.Unlock()
	if updateCancel != nil {
		updateCancel()
	}
	t.refreshAccess.Lock()
	defer t.refreshAccess.Unlock()
	state := t.savedState.Swap(nil)
	if state != nil && state.serverScope != nil {
		return state.serverScope.Close()
	}
	return nil
}

func (t *Transport) lifecycleContext() context.Context {
	if startedCtx := t.startedCtx.Load(); startedCtx != nil {
		return *startedCtx
	}
	return nil
}

func (t *Transport) Reset() {
	state := t.savedState.Load()
	if state != nil && state.lastError == nil {
		for _, serverTransport := range state.serverTransports {
			serverTransport.Reset()
		}
		if time.Since(state.updatedAt) >= C.DHCPTTL {
			t.startRefresh()
		}
		return
	}
	t.startRefreshForce()
}

func (t *Transport) ServerAddresses() []netip.Addr {
	state := t.loadState()
	if state == nil {
		return nil
	}
	return common.Map(state.servers, func(it M.Socksaddr) netip.Addr {
		return it.Addr
	})
}

func (t *Transport) SearchDomains() []string {
	state := t.loadState()
	if state == nil {
		return nil
	}
	return state.search
}

func (t *Transport) Environment() []string {
	state := t.savedState.Load()
	if state == nil || state.lastError != nil {
		return nil
	}
	environment := make([]string, 0, len(state.servers)+len(state.search))
	for _, server := range state.servers {
		environment = append(environment, server.String())
	}
	return append(environment, state.search...)
}

func (t *Transport) Exchange(ctx context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	done := make(chan struct{})
	var (
		response *mDNS.Msg
		err      error
	)
	t.ExchangeAsync(ctx, message, func(callbackResponse *mDNS.Msg, callbackErr error) {
		response = callbackResponse
		err = callbackErr
		close(done)
	})
	<-done
	return response, err
}

func (t *Transport) ExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	state := t.savedState.Load()
	if state == nil || len(state.serverTransports) == 0 {
		go t.exchangeCold(ctx, message, callback)
		return
	}
	if time.Since(state.updatedAt) >= C.DHCPTTL {
		t.startRefresh()
	}
	t.exchangeWithTransports(ctx, message, state, callback)
}

func (t *Transport) exchangeCold(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	fetchCtx := t.lifecycleContext()
	if fetchCtx == nil {
		fetchCtx = ctx
	}
	err := t.fetch(fetchCtx)
	if err != nil {
		callback(nil, E.Cause(err, "dhcp: fetch DNS servers"))
		return
	}
	state := t.savedState.Load()
	if state == nil || len(state.serverTransports) == 0 {
		callback(nil, E.New("dhcp: empty DNS servers from response"))
		return
	}
	t.exchangeWithTransports(ctx, message, state, callback)
}

func (t *Transport) Fetch() []M.Socksaddr {
	state := t.loadState()
	if state == nil {
		return nil
	}
	return state.servers
}

func shouldRefresh(state *transportState) bool {
	if state == nil {
		return true
	}
	if state.lastError != nil {
		return time.Since(state.updatedAt) >= C.DHCPTimeout
	}
	return time.Since(state.updatedAt) >= C.DHCPTTL
}

func (t *Transport) loadState() *transportState {
	state := t.savedState.Load()
	if shouldRefresh(state) {
		t.startRefresh()
	}
	if state == nil || state.lastError != nil {
		return nil
	}
	return state
}

func (t *Transport) fetch(ctx context.Context) error {
	state := t.savedState.Load()
	if state != nil {
		if state.lastError != nil {
			if time.Since(state.updatedAt) < C.DHCPTimeout {
				return state.lastError
			}
		} else if time.Since(state.updatedAt) < C.DHCPTTL {
			return nil
		}
	}
	t.refreshAccess.Lock()
	defer t.refreshAccess.Unlock()
	state = t.savedState.Load()
	if state != nil {
		if state.lastError != nil {
			if time.Since(state.updatedAt) < C.DHCPTimeout {
				return state.lastError
			}
		} else if time.Since(state.updatedAt) < C.DHCPTTL {
			return nil
		}
	}
	return t.updateServersLocked(ctx)
}

func (t *Transport) startRefresh() {
	t.startRefresh0(false)
}

func (t *Transport) startRefreshForce() {
	t.startRefresh0(true)
}

func (t *Transport) startRefresh0(force bool) {
	ctx := t.lifecycleContext()
	if ctx == nil || ctx.Err() != nil {
		return
	}
	if !t.refreshAccess.TryLock() {
		return
	}
	go func() {
		defer t.refreshAccess.Unlock()
		if ctx.Err() != nil {
			return
		}
		state := t.savedState.Load()
		if !force && !shouldRefresh(state) {
			return
		}
		if force && state != nil && state.lastError == nil && time.Since(state.updatedAt) < C.DHCPTTL {
			return
		}
		err := t.updateServersLocked(ctx)
		if err != nil && ctx.Err() == nil {
			if errors.Is(err, errInterfaceIsCellular) && t.optional {
				t.logger.Debug(E.Cause(err, "dhcp: refresh DNS servers"))
			} else {
				t.logger.Error(E.Cause(err, "dhcp: refresh DNS servers"))
			}
		}
	}()
}

func (t *Transport) fetchInterface() (*control.Interface, error) {
	if t.interfaceName == "" {
		if t.networkManager.InterfaceMonitor() == nil {
			return nil, E.New("missing monitor for auto DHCP, set route.auto_detect_interface")
		}
		if t.platformInterface != nil && t.platformInterface.UsePlatformNetworkInterfaces() {
			defaultInterface := t.networkManager.DefaultNetworkInterface()
			if defaultInterface == nil {
				return nil, E.New("missing default interface")
			}
			if defaultInterface.Type == C.InterfaceTypeCellular {
				return nil, errInterfaceIsCellular
			}
			return &defaultInterface.Interface, nil
		} else {
			defaultInterface := t.networkManager.InterfaceMonitor().DefaultInterface()
			if defaultInterface == nil {
				return nil, E.New("missing default interface")
			}
			return defaultInterface, nil
		}
	} else {
		iface, err := t.networkManager.InterfaceFinder().ByName(t.interfaceName)
		if err != nil {
			return nil, err
		}
		if iface.Flags&net.FlagUp == 0 {
			return nil, E.New("interface ", t.interfaceName, " is down")
		}
		return iface, nil
	}
}

func (t *Transport) updateServersLocked(ctx context.Context) error {
	iface, err := t.fetchInterface()
	if err != nil {
		t.storeFailureLocked(err)
		return E.Cause(err, "prepare interface")
	}
	t.logger.Info("dhcp: query DNS servers on ", iface.Name)
	fetchCtx, cancel := context.WithTimeout(ctx, C.DHCPTimeout)
	err = t.fetchServers0(fetchCtx, iface)
	cancel()
	if err != nil {
		if ctx.Err() != nil {
			return err
		}
		t.storeFailureLocked(err)
		return err
	}
	state := t.savedState.Load()
	if state == nil || len(state.servers) == 0 {
		err = E.New("dhcp: empty DNS servers response")
		t.storeFailureLocked(err)
		return err
	}
	return nil
}

func (t *Transport) storeFailureLocked(err error) {
	previousState := t.savedState.Swap(&transportState{
		updatedAt: time.Now(),
		lastError: err,
	})
	if previousState != nil && previousState.serverScope != nil {
		previousState.serverScope.Close()
	}
}

func (t *Transport) notifyBindInterfaceUpdate(ctx context.Context, interfaces []control.Interface) {
	var bindInterface *control.Interface
	bindInterfaceIndex := slices.IndexFunc(interfaces, func(it control.Interface) bool {
		return it.Name == t.interfaceName && it.Flags&net.FlagUp != 0
	})
	if bindInterfaceIndex != -1 {
		bindInterface = &interfaces[bindInterfaceIndex]
	}
	t.updateAccess.Lock()
	changed := tun.InterfaceChanged(t.bindInterface.Load(), bindInterface)
	if changed {
		t.bindInterface.Store(bindInterface)
	}
	t.updateAccess.Unlock()
	if changed && ctx.Err() == nil {
		t.interfaceUpdated(ctx)
	}
}

func (t *Transport) interfaceUpdated(ctx context.Context) {
	updateContext, updateCancel := context.WithCancel(ctx)
	t.updateAccess.Lock()
	previousCancel := t.updateCancel
	t.updateCancel = updateCancel
	t.updateAccess.Unlock()
	if previousCancel != nil {
		previousCancel()
	}
	go func() {
		defer updateCancel()
		t.refreshAccess.Lock()
		previousState := t.savedState.Swap(nil)
		if previousState != nil && previousState.serverScope != nil {
			previousState.serverScope.Close()
		}
		err := t.updateServersLocked(updateContext)
		t.refreshAccess.Unlock()
		if err == nil || updateContext.Err() != nil {
			return
		}
		if errors.Is(err, errInterfaceIsCellular) && t.optional {
			t.logger.Debug(E.Cause(errInterfaceIsCellular, "dhcp: update DNS servers"))
		} else {
			t.logger.Error("dhcp: update DNS servers: ", err)
		}
	}()
}

func (t *Transport) fetchServers0(ctx context.Context, iface *control.Interface) error {
	var listener net.ListenConfig
	listener.Control = control.Append(listener.Control, control.BindToInterface(t.networkManager.InterfaceFinder(), iface.Name, iface.Index))
	listener.Control = control.Append(listener.Control, control.ReuseAddr())
	listenAddr := "0.0.0.0:68"
	if runtime.GOOS == "linux" || runtime.GOOS == "android" {
		listenAddr = "255.255.255.255:68"
	}
	var (
		packetConn net.PacketConn
		err        error
	)
	for range 5 {
		packetConn, err = listener.ListenPacket(ctx, "udp4", listenAddr)
		if err == nil || !errors.Is(err, syscall.EADDRINUSE) {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	if err != nil {
		return err
	}
	defer packetConn.Close()

	discovery, err := dhcpv4.NewDiscovery(iface.HardwareAddr, dhcpv4.WithBroadcast(true), dhcpv4.WithRequestedOptions(
		dhcpv4.OptionDomainName,
		dhcpv4.OptionDomainNameServer,
		dhcpv4.OptionDNSDomainSearchList,
	))
	if err != nil {
		return err
	}

	_, err = packetConn.WriteTo(discovery.ToBytes(), &net.UDPAddr{IP: net.IPv4bcast, Port: 67})
	if err != nil {
		return err
	}

	var group task.Group
	group.Append0(func(groupCtx context.Context) error {
		return t.fetchServersResponse(ctx, iface, packetConn, discovery.TransactionID)
	})
	group.Cleanup(func() {
		packetConn.Close()
	})
	return group.Run(ctx)
}

func (t *Transport) fetchServersResponse(ctx context.Context, iface *control.Interface, packetConn net.PacketConn, transactionID dhcpv4.TransactionID) error {
	buffer := buf.NewSize(dhcpv4.MaxMessageSize)
	defer buffer.Release()

	for {
		buffer.Reset()
		_, _, err := buffer.ReadPacketFrom(packetConn)
		if err != nil {
			if errors.Is(err, io.ErrShortBuffer) {
				continue
			}
			return err
		}

		dhcpPacket, err := dhcpv4.FromBytes(buffer.Bytes())
		if err != nil {
			t.logger.Trace("dhcp: parse DHCP response: ", err)
			return err
		}

		if dhcpPacket.MessageType() != dhcpv4.MessageTypeOffer {
			t.logger.Trace("dhcp: expected OFFER response, but got ", dhcpPacket.MessageType())
			continue
		}

		if dhcpPacket.TransactionID != transactionID {
			t.logger.Trace("dhcp: expected transaction ID ", transactionID, ", but got ", dhcpPacket.TransactionID)
			continue
		}

		return t.recreateServersLocked(ctx, iface, dhcpPacket)
	}
}

func (t *Transport) recreateServersLocked(ctx context.Context, iface *control.Interface, dhcpPacket *dhcpv4.DHCPv4) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	previousState := t.savedState.Load()
	newState := &transportState{updatedAt: time.Now()}
	searchList := dhcpPacket.DomainSearch()
	if searchList != nil && len(searchList.Labels) > 0 {
		newState.search = common.Filter(common.Map(searchList.Labels, mDNS.Fqdn), func(it string) bool {
			return it != "."
		})
	} else if dhcpPacket.DomainName() != "" {
		domainName := mDNS.Fqdn(dhcpPacket.DomainName())
		if domainName != "." {
			newState.search = []string{domainName}
		}
	}
	newState.servers = common.Map(dhcpPacket.DNS(), func(it net.IP) M.Socksaddr {
		return M.SocksaddrFrom(M.AddrFromIP(it), 53)
	})
	serversUnchanged := previousState != nil && slices.Equal(previousState.servers, newState.servers)
	if len(newState.servers) > 0 && !serversUnchanged {
		t.logger.Info("dhcp: updated DNS servers from ", iface.Name, ": [", strings.Join(common.Map(newState.servers, M.Socksaddr.String), ","), "], search: [", strings.Join(newState.search, ","), "]")
	}
	if serversUnchanged && previousState.serverTransports != nil {
		newState.serverTransports = previousState.serverTransports
		newState.serverScope = previousState.serverScope
		t.savedState.Store(newState)
		return nil
	}
	scopeCtx := t.lifecycleContext()
	if scopeCtx == nil {
		scopeCtx = ctx
	}
	serverScope := adapter.NewScope(scopeCtx, t.logger)
	serverTransports := make([]adapter.DNSTransport, 0, len(newState.servers))
	for _, serverAddr := range newState.servers {
		serverTransport := transport.NewUDPRaw(t.logger, dns.NewTransportAdapter(C.DNSTypeUDP, "", nil), t.dialer, serverAddr)
		err := serverTransport.Start(adapter.StartStateStart, serverScope)
		if err != nil {
			return E.Errors(E.Cause(err, "initialize transport for ", serverAddr), serverScope.Close())
		}
		serverTransports = append(serverTransports, serverTransport)
	}
	newState.serverTransports = serverTransports
	newState.serverScope = serverScope
	t.savedState.Store(newState)
	if previousState != nil && previousState.serverScope != nil {
		previousState.serverScope.Close()
	}
	return nil
}
