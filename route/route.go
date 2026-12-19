package route

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/interrupt"
	"github.com/sagernet/sing-box/common/sniff"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	R "github.com/sagernet/sing-box/route/rule"
	"github.com/sagernet/sing-mux"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-vmess"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	"github.com/sagernet/sing/common/bufio/deadline"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/uot"
)

const maxSniffPacketBuffers = 16

var defaultPacketSniffers = []sniff.PacketSniffer{
	sniff.DomainNameQuery,
	sniff.QUICClientHello,
	sniff.STUNMessage,
	sniff.WireGuard,
	sniff.TailscaleDisco,
	sniff.UTP,
	sniff.UDPTracker,
	sniff.DTLSRecord,
	sniff.NTP,
}

// Deprecated: use RouteConnectionEx instead.
func (r *Router) RouteConnection(ctx context.Context, conn net.Conn, metadata adapter.InboundContext) error {
	done := make(chan any)
	r.RouteConnectionEx(ctx, conn, metadata, N.OnceClose(func(it error) {
		close(done)
	}))
	select {
	case <-done:
	case <-r.ctx.Done():
	}
	return nil
}

func (r *Router) RouteConnectionEx(ctx context.Context, conn net.Conn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	err := r.routeConnection(ctx, conn, metadata, onClose)
	if err != nil {
		N.CloseOnHandshakeFailure(conn, onClose, err)
		if E.IsClosedOrCanceled(err) || R.IsRejected(err) {
			r.logger.DebugContext(ctx, "connection closed: ", err)
		} else {
			r.logger.ErrorContext(ctx, err)
		}
	}
}

func (r *Router) routeConnection(ctx context.Context, conn net.Conn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) error {
	//nolint:staticcheck
	if metadata.InboundDetour != "" {
		if metadata.LastInbound == metadata.InboundDetour {
			return E.New("routing loop on detour: ", metadata.InboundDetour)
		}
		detour, loaded := r.inbound.Get(metadata.InboundDetour)
		if !loaded {
			return E.New("inbound detour not found: ", metadata.InboundDetour)
		}
		injectable, isInjectable := detour.(adapter.TCPInjectableInbound)
		if !isInjectable {
			return E.New("inbound detour is not TCP injectable: ", metadata.InboundDetour)
		}
		metadata.LastInbound = metadata.Inbound
		metadata.Inbound = metadata.InboundDetour
		metadata.InboundDetour = ""
		injectable.NewConnection(ctx, conn, metadata, onClose)
		return nil
	}
	metadata.Network = N.NetworkTCP
	switch metadata.Destination.Fqdn {
	case mux.Destination.Fqdn:
		return E.New("global multiplex is deprecated since sing-box v1.7.0, enable multiplex in Inbound fields instead.")
	case vmess.MuxDestination.Fqdn:
		return E.New("global multiplex (v2ray legacy) not supported since sing-box v1.7.0.")
	case uot.MagicAddress:
		return E.New("global UoT not supported since sing-box v1.7.0.")
	case uot.LegacyMagicAddress:
		return E.New("global UoT (legacy) not supported since sing-box v1.7.0.")
	}
	if metadata.InboundType == C.TypeTun && metadata.Protocol == C.ProtocolDNS {
		N.CloseOnHandshakeFailure(conn, onClose, r.hijackDNSStream(ctx, conn, metadata))
		return nil
	}
	if deadline.NeedAdditionalReadDeadline(conn) {
		conn = deadline.NewConn(conn)
	}
	selectedRule, _, buffers, _, _, err := r.matchRule(ctx, &metadata, conn, nil)
	if err != nil {
		buf.ReleaseMulti(buffers)
		return err
	}
	var selectedOutbound adapter.Outbound
	if selectedRule != nil {
		switch action := selectedRule.Action().(type) {
		case *R.RuleActionRoute:
			var loaded bool
			selectedOutbound, loaded = r.outbound.Outbound(action.Outbound)
			if !loaded {
				buf.ReleaseMulti(buffers)
				return E.New("outbound not found: ", action.Outbound)
			}
		case *R.RuleActionBypass:
			if action.Outbound == "" {
				break
			}
			var loaded bool
			selectedOutbound, loaded = r.outbound.Outbound(action.Outbound)
			if !loaded {
				buf.ReleaseMulti(buffers)
				return E.New("outbound not found: ", action.Outbound)
			}
		case *R.RuleActionReject:
			buf.ReleaseMulti(buffers)
			if action.Method == C.RuleActionRejectMethodReply {
				return E.New("reject method `reply` is not supported for TCP connections")
			}
			return action.Error(ctx)
		case *R.RuleActionHijackDNS:
			for _, buffer := range slices.Backward(buffers) {
				conn = bufio.NewCachedConn(conn, buffer)
			}
			N.CloseOnHandshakeFailure(conn, onClose, r.hijackDNSStream(ctx, conn, metadata))
			return nil
		}
	}
	if selectedRule == nil {
		selectedOutbound = r.outbound.Default()
	}
	chain, err := resolveOutbound(selectedOutbound, &metadata)
	if err != nil {
		buf.ReleaseMulti(buffers)
		return err
	}
	for _, buffer := range slices.Backward(buffers) {
		conn = bufio.NewCachedConn(conn, buffer)
	}
	if selectedRule != nil {
		metadata.RouteRule = selectedRule.String()
	}
	metadata.RouteOutbound = selectedOutbound.Tag()
	metadata.OutboundChain = chain
	for _, tracker := range r.trackers {
		conn = tracker.RoutedConnection(ctx, conn, metadata, selectedRule, selectedOutbound)
	}
	ctx = interrupt.ContextWithIsExternalConnection(ctx, true)
	onClose = registerInterrupt(chain, conn, onClose)
	outbound := chain[len(chain)-1]
	if outboundHandler, isHandler := outbound.(adapter.ConnectionHandler); isHandler {
		outboundHandler.NewConnection(ctx, conn, metadata, onClose)
	} else {
		r.connection.NewConnection(ctx, outbound, conn, metadata, onClose)
	}
	return nil
}

func resolveOutbound(outbound adapter.Outbound, metadata *adapter.InboundContext) ([]adapter.Outbound, error) {
	network := metadata.Network
	chain := []adapter.Outbound{outbound}
	for {
		group, isGroup := outbound.(adapter.OutboundGroup)
		if !isGroup {
			break
		}
		outbound = group.Selected(network)
		if outbound == nil {
			return nil, E.New(strings.ToUpper(network), " is not supported by outbound: ", group.Tag())
		}
		chain = append(chain, outbound)
	}
	if !common.Contains(outbound.Network(), network) {
		return nil, E.New(strings.ToUpper(network), " is not supported by outbound: ", outbound.Tag())
	}
	if metadata.DestinationAddressesRouteOnly && !outboundRequiresIP(outbound, metadata) {
		metadata.DestinationAddresses = nil
	}
	return chain, nil
}

func outboundRequiresIP(outbound adapter.Outbound, metadata *adapter.InboundContext) bool {
	switch outbound := outbound.(type) {
	case adapter.FlowOutbound:
		return true
	case adapter.IPOnlyOutbound:
		return outbound.IPOnly(metadata)
	default:
		return false
	}
}

func registerInterrupt(chain []adapter.Outbound, closer io.Closer, onClose N.CloseHandlerFunc) N.CloseHandlerFunc {
	var removers []func()
	for _, outbound := range chain {
		group, isGroup := outbound.(adapter.OutboundGroup)
		if !isGroup {
			continue
		}
		removers = append(removers, group.AttachConnection(closer))
	}
	if len(removers) == 0 {
		return onClose
	}
	return N.AppendClose(onClose, func(it error) {
		for _, remove := range removers {
			remove()
		}
	})
}

func (r *Router) RoutePacketConnection(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext) error {
	done := make(chan any)
	r.RoutePacketConnectionEx(ctx, conn, metadata, N.OnceClose(func(it error) {
		close(done)
	}))
	select {
	case <-done:
	case <-r.ctx.Done():
	}
	return nil
}

func (r *Router) RoutePacketConnectionEx(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	conn, err := r.routePacketConnection(ctx, conn, metadata, onClose)
	if err != nil {
		N.CloseOnHandshakeFailure(conn, onClose, err)
		if E.IsClosedOrCanceled(err) || R.IsRejected(err) {
			r.logger.DebugContext(ctx, "connection closed: ", err)
		} else {
			r.logger.ErrorContext(ctx, err)
		}
	}
}

func (r *Router) routePacketConnection(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) (N.PacketConn, error) {
	//nolint:staticcheck
	if metadata.InboundDetour != "" {
		if metadata.LastInbound == metadata.InboundDetour {
			return conn, E.New("routing loop on detour: ", metadata.InboundDetour)
		}
		detour, loaded := r.inbound.Get(metadata.InboundDetour)
		if !loaded {
			return conn, E.New("inbound detour not found: ", metadata.InboundDetour)
		}
		injectable, isInjectable := detour.(adapter.UDPInjectableInbound)
		if !isInjectable {
			return conn, E.New("inbound detour is not UDP injectable: ", metadata.InboundDetour)
		}
		metadata.LastInbound = metadata.Inbound
		metadata.Inbound = metadata.InboundDetour
		metadata.InboundDetour = ""
		injectable.NewPacketConnection(ctx, conn, metadata, onClose)
		return conn, nil
	}
	// TODO: move to UoT
	metadata.Network = N.NetworkUDP

	if metadata.InboundType == C.TypeTun && metadata.Protocol == C.ProtocolDNS {
		return conn, r.hijackDNSPacket(ctx, conn, nil, metadata, onClose)
	}
	origConn := conn
	selectedRule, _, _, packetBuffers, conn, err := r.matchRule(ctx, &metadata, nil, conn)
	if err != nil {
		N.ReleaseMultiPacketBuffer(packetBuffers)
		return conn, err
	}
	if replaceable, isReplaceable := conn.(N.ReaderWithUpstream); isReplaceable && replaceable.ReaderReplaceable() {
		conn = origConn
	}
	var selectedOutbound adapter.Outbound
	var selectReturn bool
	if selectedRule != nil {
		switch action := selectedRule.Action().(type) {
		case *R.RuleActionRoute:
			var loaded bool
			selectedOutbound, loaded = r.outbound.Outbound(action.Outbound)
			if !loaded {
				N.ReleaseMultiPacketBuffer(packetBuffers)
				return conn, E.New("outbound not found: ", action.Outbound)
			}
		case *R.RuleActionBypass:
			if action.Outbound == "" {
				break
			}
			var loaded bool
			selectedOutbound, loaded = r.outbound.Outbound(action.Outbound)
			if !loaded {
				N.ReleaseMultiPacketBuffer(packetBuffers)
				return conn, E.New("outbound not found: ", action.Outbound)
			}
		case *R.RuleActionReject:
			N.ReleaseMultiPacketBuffer(packetBuffers)
			if action.Method == C.RuleActionRejectMethodReply {
				return conn, E.New("reject method `reply` is not supported for UDP connections")
			}
			return conn, action.Error(ctx)
		case *R.RuleActionHijackDNS:
			return conn, r.hijackDNSPacket(ctx, conn, packetBuffers, metadata, onClose)
		}
	}
	if selectedRule == nil || selectReturn {
		selectedOutbound = r.outbound.Default()
	}
	chain, err := resolveOutbound(selectedOutbound, &metadata)
	if err != nil {
		N.ReleaseMultiPacketBuffer(packetBuffers)
		return conn, err
	}
	for _, buffer := range slices.Backward(packetBuffers) {
		conn = bufio.NewCachedPacketConn(conn, buffer.Buffer, buffer.Destination)
		N.PutPacketBuffer(buffer)
	}
	if selectedRule != nil {
		metadata.RouteRule = selectedRule.String()
	}
	metadata.RouteOutbound = selectedOutbound.Tag()
	metadata.OutboundChain = chain
	for _, tracker := range r.trackers {
		conn = tracker.RoutedPacketConnection(ctx, conn, metadata, selectedRule, selectedOutbound)
	}
	if metadata.FakeIP {
		conn = newFakeIPNATPacketConn(bufio.NewNetPacketConn(conn), metadata.OriginDestination, metadata.Destination)
	}
	ctx = interrupt.ContextWithIsExternalConnection(ctx, true)
	onClose = registerInterrupt(chain, conn, onClose)
	outbound := chain[len(chain)-1]
	if outboundHandler, isHandler := outbound.(adapter.PacketConnectionHandler); isHandler {
		outboundHandler.NewPacketConnection(ctx, conn, metadata, onClose)
	} else {
		r.connection.NewPacketConnection(ctx, outbound, conn, metadata, onClose)
	}
	return conn, nil
}

func (r *Router) PreMatch(metadata adapter.InboundContext, firstPacket []byte) adapter.PreMatchResult {
	ctx := log.ContextWithNewID(r.ctx)
	metadata.PreMatch = true
	continueResult := adapter.PreMatchResult{Action: adapter.PreMatchContinue}
	packetDestination := metadata.Destination
	err := r.prepareMatchMetadata(ctx, &metadata)
	if err != nil {
		return continueResult
	}
	for currentRuleIndex, currentRule := range r.rules {
		metadata.ResetRuleCache()
		if !currentRule.Match(&metadata) {
			continue
		}
		ruleDescription := currentRule.String()
		if ruleDescription != "" {
			r.logger.DebugContext(ctx, "pre-match[", currentRuleIndex, "] ", currentRule, " => ", currentRule.Action())
		} else {
			r.logger.DebugContext(ctx, "pre-match[", currentRuleIndex, "] => ", currentRule.Action())
		}
		switch action := currentRule.Action().(type) {
		case *R.RuleActionSniff:
			if metadata.Network == N.NetworkICMP {
				continue
			}
			if metadata.Network != N.NetworkUDP || len(firstPacket) == 0 {
				return continueResult
			}
			if sniff.Skip(&metadata) || metadata.Protocol != "" {
				continue
			}
			if len(action.PacketSniffers) == 0 && len(action.StreamSniffers) > 0 {
				continue
			}
			if slices.Equal(metadata.SnifferNames, action.SnifferNames) && metadata.SniffError != nil {
				continue
			}
			packetSniffers := action.PacketSniffers
			if len(packetSniffers) == 0 {
				packetSniffers = defaultPacketSniffers
			}
			sniffErr := sniff.PeekPacket(ctx, &metadata, firstPacket, packetSniffers...)
			metadata.SnifferNames = action.SnifferNames
			metadata.SniffError = sniffErr
			if sniffErr != nil {
				if errors.Is(sniffErr, sniff.ErrNeedMoreData) {
					return continueResult
				}
				continue
			}
			if metadata.Domain != "" && metadata.Client != "" {
				r.logger.DebugContext(ctx, "sniffed packet protocol: ", metadata.Protocol, ", domain: ", metadata.Domain, ", client: ", metadata.Client)
			} else if metadata.Domain != "" {
				r.logger.DebugContext(ctx, "sniffed packet protocol: ", metadata.Protocol, ", domain: ", metadata.Domain)
			} else if metadata.Client != "" {
				r.logger.DebugContext(ctx, "sniffed packet protocol: ", metadata.Protocol, ", client: ", metadata.Client)
			} else {
				r.logger.DebugContext(ctx, "sniffed packet protocol: ", metadata.Protocol)
			}
		case *R.RuleActionRouteOptions:
			applyRouteOptionsOverride(&metadata, action)
		case *R.RuleActionRoute:
			applyRouteOptionsOverride(&metadata, &action.RuleActionRouteOptions)
			return r.preMatchFlow(ctx, &metadata, packetDestination, currentRule, action.Outbound)
		case *R.RuleActionBypass:
			applyRouteOptionsOverride(&metadata, &action.RuleActionRouteOptions)
			if action.Outbound == "" {
				if metadata.Destination.IsDomain() || metadata.Destination != packetDestination {
					return continueResult
				}
				return adapter.PreMatchResult{Action: adapter.PreMatchBypass}
			}
			if metadata.Destination.IsDomain() || metadata.Destination != packetDestination {
				return r.preMatchFlow(ctx, &metadata, packetDestination, currentRule, action.Outbound)
			}
			result := r.preMatchFlow(ctx, &metadata, packetDestination, currentRule, action.Outbound)
			if result.Action != adapter.PreMatchFlow {
				return adapter.PreMatchResult{Action: adapter.PreMatchBypass}
			}
			result.Action = adapter.PreMatchBypass
			return result
		case *R.RuleActionReject:
			rejectErr := action.Error(r.ctx)
			if rejectErr == nil && metadata.Network == N.NetworkICMP {
				return continueResult
			}
			if errors.Is(rejectErr, R.ErrDrop) {
				return adapter.PreMatchResult{Action: adapter.PreMatchDrop}
			}
			return adapter.PreMatchResult{Action: adapter.PreMatchReject}
		case *R.RuleActionHijackDNS:
			if metadata.Network != N.NetworkUDP {
				return continueResult
			}
			return adapter.PreMatchResult{Action: adapter.PreMatchHijackDNS}
		case *R.RuleActionResolve:
			resolveErr := r.actionResolve(adapter.WithContext(ctx, &metadata), &metadata, action)
			if resolveErr != nil {
				r.logger.DebugContext(ctx, "pre-match[", currentRuleIndex, "] ", currentRule, " => ", action, ": ", resolveErr)
				return adapter.PreMatchResult{Action: adapter.PreMatchReject}
			}
		default:
			return continueResult
		}
	}
	return r.preMatchFlow(ctx, &metadata, packetDestination, nil, "")
}

func applyRouteOptionsOverride(metadata *adapter.InboundContext, routeOptions *R.RuleActionRouteOptions) {
	if routeOptions.OverrideAddress.IsValid() {
		metadata.DestinationAddresses = nil
		metadata.DestinationAddressesRouteOnly = false
		metadata.Destination = M.Socksaddr{
			Addr: routeOptions.OverrideAddress.Addr,
			Port: metadata.Destination.Port,
			Fqdn: routeOptions.OverrideAddress.Fqdn,
		}
	}
	if routeOptions.OverridePort > 0 {
		metadata.Destination = M.Socksaddr{
			Addr: metadata.Destination.Addr,
			Port: routeOptions.OverridePort,
			Fqdn: metadata.Destination.Fqdn,
		}
	}
	if routeOptions.UDPTimeout > 0 {
		metadata.UDPTimeout = routeOptions.UDPTimeout
	}
}

func (r *Router) preMatchFlow(ctx context.Context, metadata *adapter.InboundContext, packetDestination M.Socksaddr, matchedRule adapter.Rule, outboundTag string) adapter.PreMatchResult {
	continueResult := adapter.PreMatchResult{Action: adapter.PreMatchContinue}
	var outbound adapter.Outbound
	if outboundTag == "" {
		outbound = r.outbound.Default()
	} else {
		var loaded bool
		outbound, loaded = r.outbound.Outbound(outboundTag)
		if !loaded {
			return continueResult
		}
	}
	chain, err := resolveOutbound(outbound, metadata)
	if err != nil {
		return continueResult
	}
	outbound = chain[len(chain)-1]
	flowOutbound, isFlowOutbound := outbound.(adapter.FlowOutbound)
	if !isFlowOutbound {
		return continueResult
	}
	flowAction := flowOutbound.PreMatchFlow(metadata.Network, metadata.Destination.Addr)
	if flowAction != adapter.PreMatchFlow {
		return adapter.PreMatchResult{Action: flowAction, Outbound: outbound}
	}
	result := adapter.PreMatchResult{Action: adapter.PreMatchFlow, Outbound: outbound}
	if metadata.Network == N.NetworkUDP {
		if metadata.UDPTimeout > 0 {
			result.UDPTimeout = metadata.UDPTimeout
		} else {
			protocol := metadata.Protocol
			if protocol == "" {
				protocol = C.PortProtocols[metadata.Destination.Port]
			}
			if protocol != "" {
				result.UDPTimeout = C.ProtocolTimeouts[protocol]
			}
		}
	}
	if metadata.Destination.IsDomain() {
		if !metadata.FakeIP {
			return continueResult
		}
		var newDestination netip.Addr
		for _, address := range metadata.DestinationAddresses {
			if address.Is4() == packetDestination.IsIPv4() {
				newDestination = address
				break
			}
		}
		if !newDestination.IsValid() {
			if len(metadata.DestinationAddresses) == 0 {
				r.logger.WarnContext(ctx, "pre-match: reject ", metadata.Network, " connection from ", metadata.Source.AddrString(), " to fake destination ", metadata.Destination.Fqdn, ": a resolve action is required before routing to outbound/", outbound.Type(), "[", outbound.Tag(), "]")
			} else {
				r.logger.DebugContext(ctx, "pre-match: reject ", metadata.Network, " connection from ", metadata.Source.AddrString(), " to fake destination ", metadata.Destination.Fqdn, ": no resolved address for this address family")
			}
			return adapter.PreMatchResult{Action: adapter.PreMatchReject}
		}
		flowAction = flowOutbound.PreMatchFlow(metadata.Network, newDestination)
		if flowAction != adapter.PreMatchFlow {
			return adapter.PreMatchResult{Action: flowAction, Outbound: outbound}
		}
		result.Destination = netip.AddrPortFrom(newDestination, metadata.Destination.Port)
	} else if metadata.Destination != packetDestination {
		result.Destination = metadata.Destination.AddrPort()
	}
	metadata.OutboundChain = chain
	metadataCopy := *metadata
	result.NewTracker = func() tun.FlowTracker {
		r.logger.InfoContext(ctx, "pre-match: forward ", metadataCopy.Network, " connection from ", metadataCopy.Source, " to ", metadataCopy.Destination, " via outbound/", outbound.Type(), "[", outbound.Tag(), "]")
		flowTrackers := make([]tun.FlowTracker, 0, len(r.trackers)+2)
		flowTrackers = append(flowTrackers, adapter.NewFlowLogger(ctx, r.logger))
		flowInterrupter := newFlowInterrupter(chain)
		if flowInterrupter != nil {
			flowTrackers = append(flowTrackers, flowInterrupter)
		}
		for _, tracker := range r.trackers {
			flowTracker := tracker.RoutedFlow(ctx, metadataCopy, matchedRule, outbound)
			if flowTracker != nil {
				flowTrackers = append(flowTrackers, flowTracker)
			}
		}
		if len(flowTrackers) == 1 {
			return flowTrackers[0]
		}
		return &multiFlowTracker{trackers: flowTrackers}
	}
	return result
}

func (r *Router) prepareMatchMetadata(ctx context.Context, metadata *adapter.InboundContext) error {
	r.searchProcessInfo(ctx, metadata)
	if r.neighborResolver != nil && metadata.SourceMACAddress == nil && metadata.Source.Addr.IsValid() {
		mac, macFound := r.neighborResolver.LookupMAC(metadata.Source.Addr)
		if macFound {
			metadata.SourceMACAddress = mac
		}
		hostname, hostnameFound := r.neighborResolver.LookupHostname(metadata.Source.Addr)
		if hostnameFound {
			metadata.SourceHostname = hostname
			if macFound {
				r.logger.InfoContext(ctx, "found neighbor: ", mac, ", hostname: ", hostname)
			} else {
				r.logger.InfoContext(ctx, "found neighbor hostname: ", hostname)
			}
		} else if macFound {
			r.logger.InfoContext(ctx, "found neighbor: ", mac)
		}
	}
	if metadata.Destination.Addr.IsValid() && r.dnsTransport.FakeIP() != nil && r.dnsTransport.FakeIP().Store().Contains(metadata.Destination.Addr) {
		domain, loaded := r.dnsTransport.FakeIP().Store().Lookup(metadata.Destination.Addr)
		if !loaded {
			return E.New("missing fakeip record, try enable `experimental.cache_file`")
		}
		if domain != "" {
			metadata.OriginDestination = metadata.Destination
			metadata.Destination = M.Socksaddr{
				Fqdn: domain,
				Port: metadata.Destination.Port,
			}
			metadata.FakeIP = true
			r.logger.DebugContext(ctx, "found fakeip domain: ", domain)
		}
	} else if metadata.Domain == "" {
		domain, loaded := r.dns.LookupReverseMapping(metadata.Destination.Addr)
		if loaded {
			metadata.Domain = domain
			r.logger.DebugContext(ctx, "found reverse mapped domain: ", metadata.Domain)
		}
	}
	if metadata.Destination.IsIPv4() {
		metadata.IPVersion = 4
	} else if metadata.Destination.IsIPv6() {
		metadata.IPVersion = 6
	}
	return nil
}

func (r *Router) matchRule(
	ctx context.Context, metadata *adapter.InboundContext,
	inputConn net.Conn, inputPacketConn N.PacketConn,
) (
	selectedRule adapter.Rule, selectedRuleIndex int,
	buffers []*buf.Buffer, packetBuffers []*N.PacketBuffer,
	outputPacketConn N.PacketConn, fatalErr error,
) {
	outputPacketConn = inputPacketConn
	fatalErr = r.prepareMatchMetadata(ctx, metadata)
	if fatalErr != nil {
		return
	}

match:
	for currentRuleIndex, currentRule := range r.rules {
		metadata.ResetRuleCache()
		if !currentRule.Match(metadata) {
			continue
		}
		ruleDescription := currentRule.String()
		if ruleDescription != "" {
			r.logger.DebugContext(ctx, "match[", currentRuleIndex, "] ", currentRule, " => ", currentRule.Action())
		} else {
			r.logger.DebugContext(ctx, "match[", currentRuleIndex, "] => ", currentRule.Action())
		}
		var routeOptions *R.RuleActionRouteOptions
		switch action := currentRule.Action().(type) {
		case *R.RuleActionRoute:
			routeOptions = &action.RuleActionRouteOptions
		case *R.RuleActionRouteOptions:
			routeOptions = action
		case *R.RuleActionBypass:
			if action.Outbound != "" {
				routeOptions = &action.RuleActionRouteOptions
			}
		}
		if routeOptions != nil {
			// TODO: add nat
			if (routeOptions.OverrideAddress.IsValid() || routeOptions.OverridePort > 0) && !metadata.RouteOriginalDestination.IsValid() {
				metadata.RouteOriginalDestination = metadata.Destination
			}
			applyRouteOptionsOverride(metadata, routeOptions)
			if routeOptions.NetworkStrategy != nil {
				metadata.NetworkStrategy = routeOptions.NetworkStrategy
			}
			if routeOptions.FallbackDelay != 0 {
				metadata.FallbackDelay = routeOptions.FallbackDelay
			}
			if routeOptions.UDPDisableDomainUnmapping {
				metadata.UDPDisableDomainUnmapping = true
			}
			if routeOptions.UDPConnect {
				metadata.UDPConnect = true
			}
			if routeOptions.UDPTimeout > 0 {
				metadata.UDPTimeout = routeOptions.UDPTimeout
			}
			if routeOptions.TLSFragment != "" {
				metadata.TLSFragment = routeOptions.TLSFragment
				metadata.TLSFragmentFallbackDelay = routeOptions.TLSFragmentFallbackDelay
			}
			if routeOptions.TLSSpoof != "" {
				metadata.TLSSpoof = routeOptions.TLSSpoof
				metadata.TLSSpoofMethod = routeOptions.TLSSpoofMethod
			}
		}
		switch action := currentRule.Action().(type) {
		case *R.RuleActionSniff:
			newBuffer, newPacketBuffers, newPacketConn, newErr := r.actionSniff(ctx, metadata, action, inputConn, inputPacketConn, buffers, packetBuffers)
			if newBuffer != nil {
				buffers = append(buffers, newBuffer)
			} else if len(newPacketBuffers) > 0 {
				packetBuffers = append(packetBuffers, newPacketBuffers...)
			}
			inputPacketConn = newPacketConn
			outputPacketConn = newPacketConn
			if newErr != nil {
				fatalErr = newErr
				return
			}
		case *R.RuleActionResolve:
			fatalErr = r.actionResolve(ctx, metadata, action)
			if fatalErr != nil {
				return
			}
		}
		actionType := currentRule.Action().Type()
		if actionType == C.RuleActionTypeRoute ||
			actionType == C.RuleActionTypeReject ||
			actionType == C.RuleActionTypeHijackDNS {
			selectedRule = currentRule
			selectedRuleIndex = currentRuleIndex
			break match
		}
		if actionType == C.RuleActionTypeBypass {
			bypassAction := currentRule.Action().(*R.RuleActionBypass)
			if bypassAction.Outbound == "" {
				continue match
			}
			selectedRule = currentRule
			selectedRuleIndex = currentRuleIndex
			break match
		}
	}
	return
}

func (r *Router) actionSniff(
	ctx context.Context, metadata *adapter.InboundContext, action *R.RuleActionSniff,
	inputConn net.Conn, inputPacketConn N.PacketConn, inputBuffers []*buf.Buffer, inputPacketBuffers []*N.PacketBuffer,
) (buffer *buf.Buffer, packetBuffers []*N.PacketBuffer, outputPacketConn N.PacketConn, fatalErr error) {
	outputPacketConn = inputPacketConn
	if sniff.Skip(metadata) {
		r.logger.DebugContext(ctx, "sniff skipped due to port considered as server-first")
		return
	} else if metadata.Protocol != "" {
		r.logger.DebugContext(ctx, "duplicate sniff skipped")
		return
	}
	if inputConn != nil {
		if len(action.StreamSniffers) == 0 && len(action.PacketSniffers) > 0 {
			return
		} else if slices.Equal(metadata.SnifferNames, action.SnifferNames) && metadata.SniffError != nil && !errors.Is(metadata.SniffError, sniff.ErrNeedMoreData) {
			r.logger.DebugContext(ctx, "packet sniff skipped due to previous error: ", metadata.SniffError)
			return
		}
		var streamSniffers []sniff.StreamSniffer
		if len(action.StreamSniffers) > 0 {
			streamSniffers = action.StreamSniffers
		} else {
			streamSniffers = []sniff.StreamSniffer{
				sniff.TLSClientHello,
				sniff.HTTPHost,
				sniff.StreamDomainNameQuery,
				sniff.BitTorrent,
				sniff.SSH,
				sniff.RDP,
			}
		}
		sniffBuffer := buf.NewPacket()
		err := sniff.PeekStream(
			ctx,
			metadata,
			inputConn,
			inputBuffers,
			sniffBuffer,
			action.Timeout,
			streamSniffers...,
		)
		metadata.SnifferNames = action.SnifferNames
		metadata.SniffError = err
		if err == nil {
			if metadata.Domain != "" && metadata.Client != "" {
				r.logger.DebugContext(ctx, "sniffed protocol: ", metadata.Protocol, ", domain: ", metadata.Domain, ", client: ", metadata.Client)
			} else if metadata.Domain != "" {
				r.logger.DebugContext(ctx, "sniffed protocol: ", metadata.Protocol, ", domain: ", metadata.Domain)
			} else {
				r.logger.DebugContext(ctx, "sniffed protocol: ", metadata.Protocol)
			}
		}
		if !sniffBuffer.IsEmpty() {
			buffer = sniffBuffer
		} else {
			sniffBuffer.Release()
		}
	} else if inputPacketConn != nil {
		if len(action.PacketSniffers) == 0 && len(action.StreamSniffers) > 0 {
			return
		} else if slices.Equal(metadata.SnifferNames, action.SnifferNames) && metadata.SniffError != nil && !errors.Is(metadata.SniffError, sniff.ErrNeedMoreData) {
			r.logger.DebugContext(ctx, "packet sniff skipped due to previous error: ", metadata.SniffError)
			return
		}
		defer func() {
			metadata.SniffContext = nil
		}()
		quicMoreData := func() bool {
			return slices.Equal(metadata.SnifferNames, action.SnifferNames) && errors.Is(metadata.SniffError, sniff.ErrNeedMoreData)
		}
		var packetSniffers []sniff.PacketSniffer
		if len(action.PacketSniffers) > 0 {
			packetSniffers = action.PacketSniffers
		} else {
			packetSniffers = defaultPacketSniffers
		}
		sniffTimeout := C.ReadPayloadTimeout
		if action.Timeout > 0 {
			sniffTimeout = action.Timeout
		}
		var err error
		for _, packetBuffer := range inputPacketBuffers {
			if quicMoreData() {
				err = sniff.PeekPacket(
					ctx,
					metadata,
					packetBuffer.Buffer.Bytes(),
					sniff.QUICClientHello,
				)
			} else {
				err = sniff.PeekPacket(
					ctx, metadata,
					packetBuffer.Buffer.Bytes(),
					packetSniffers...,
				)
			}
			metadata.SnifferNames = action.SnifferNames
			metadata.SniffError = err
			if errors.Is(err, sniff.ErrNeedMoreData) {
				// TODO: replace with generic message when there are more multi-packet protocols
				r.logger.DebugContext(ctx, "attempt to sniff fragmented QUIC client hello")
				continue
			}
			goto finally
		}
		if cachedReader, isCached := inputPacketConn.(N.CachedPacketReader); isCached {
			for len(inputPacketBuffers)+len(packetBuffers) < maxSniffPacketBuffers {
				packetBuffer := cachedReader.ReadCachedPacket()
				if packetBuffer == nil {
					break
				}
				if packetBuffer.Buffer == nil {
					N.PutPacketBuffer(packetBuffer)
					continue
				}
				if quicMoreData() {
					err = sniff.PeekPacket(
						ctx,
						metadata,
						packetBuffer.Buffer.Bytes(),
						sniff.QUICClientHello,
					)
				} else {
					err = sniff.PeekPacket(
						ctx, metadata,
						packetBuffer.Buffer.Bytes(),
						packetSniffers...,
					)
				}
				packetBuffers = append(packetBuffers, packetBuffer)
				metadata.SnifferNames = action.SnifferNames
				metadata.SniffError = err
				if errors.Is(err, sniff.ErrNeedMoreData) {
					// TODO: replace with generic message when there are more multi-packet protocols
					r.logger.DebugContext(ctx, "attempt to sniff fragmented QUIC client hello")
					continue
				}
				goto finally
			}
		}
		if len(inputPacketBuffers)+len(packetBuffers) < maxSniffPacketBuffers {
			readDeadline := time.Now().Add(sniffTimeout)
			err = inputPacketConn.SetReadDeadline(readDeadline)
			if err != nil {
				if !errors.Is(err, os.ErrInvalid) {
					fatalErr = err
					return
				}
				inputPacketConn = deadline.NewPacketConn(bufio.NewNetPacketConn(inputPacketConn))
				outputPacketConn = inputPacketConn
				err = inputPacketConn.SetReadDeadline(readDeadline)
				if err != nil {
					fatalErr = err
					return
				}
			}
			closeTarget := inputPacketConn
			defer func() {
				_ = closeTarget.SetReadDeadline(time.Time{})
			}()
			stop := context.AfterFunc(ctx, func() {
				_ = closeTarget.Close()
			})
			defer stop()
			for len(inputPacketBuffers)+len(packetBuffers) < maxSniffPacketBuffers {
				sniffBuffer := buf.NewPacket()
				var destination M.Socksaddr
				destination, err = inputPacketConn.ReadPacket(sniffBuffer)
				if err != nil {
					sniffBuffer.Release()
					if ctx.Err() != nil {
						fatalErr = ctx.Err()
						return
					}
					if !E.IsTimeout(err) {
						fatalErr = err
						return
					}
					goto finally
				}
				if quicMoreData() {
					err = sniff.PeekPacket(
						ctx,
						metadata,
						sniffBuffer.Bytes(),
						sniff.QUICClientHello,
					)
				} else {
					err = sniff.PeekPacket(
						ctx, metadata,
						sniffBuffer.Bytes(),
						packetSniffers...,
					)
				}
				packetBuffer := N.NewPacketBuffer()
				*packetBuffer = N.PacketBuffer{
					Buffer:      sniffBuffer,
					Destination: destination,
				}
				packetBuffers = append(packetBuffers, packetBuffer)
				metadata.SnifferNames = action.SnifferNames
				metadata.SniffError = err
				if errors.Is(err, sniff.ErrNeedMoreData) {
					// TODO: replace with generic message when there are more multi-packet protocols
					r.logger.DebugContext(ctx, "attempt to sniff fragmented QUIC client hello")
					continue
				}
				goto finally
			}
		}
	finally:
		if err == nil {
			if metadata.Domain != "" && metadata.Client != "" {
				r.logger.DebugContext(ctx, "sniffed packet protocol: ", metadata.Protocol, ", domain: ", metadata.Domain, ", client: ", metadata.Client)
			} else if metadata.Domain != "" {
				r.logger.DebugContext(ctx, "sniffed packet protocol: ", metadata.Protocol, ", domain: ", metadata.Domain)
			} else if metadata.Client != "" {
				r.logger.DebugContext(ctx, "sniffed packet protocol: ", metadata.Protocol, ", client: ", metadata.Client)
			} else {
				r.logger.DebugContext(ctx, "sniffed packet protocol: ", metadata.Protocol)
			}
		}
	}
	return
}

func (r *Router) actionResolve(ctx context.Context, metadata *adapter.InboundContext, action *R.RuleActionResolve) error {
	if metadata.Destination.IsDomain() {
		var transport adapter.DNSTransport
		if action.Server != "" {
			var loaded bool
			transport, loaded = r.dnsTransport.Transport(action.Server)
			if !loaded {
				return E.New("DNS server not found: ", action.Server)
			}
		}
		addresses, err := r.dns.Lookup(adapter.WithContext(ctx, metadata), metadata.Destination.Fqdn, adapter.DNSQueryOptions{
			Transport:              transport,
			Strategy:               action.Strategy,
			DisableCache:           action.DisableCache,
			DisableOptimisticCache: action.DisableOptimisticCache,
			RewriteTTL:             action.RewriteTTL,
			Timeout:                action.Timeout,
			ClientSubnet:           action.ClientSubnet,
		})
		if err != nil {
			return err
		}
		metadata.DestinationAddresses = addresses
		metadata.DestinationAddressesRouteOnly = action.RouteOnly
		r.logger.DebugContext(ctx, "resolved [", strings.Join(F.MapToString(metadata.DestinationAddresses), " "), "]")
	}
	return nil
}
