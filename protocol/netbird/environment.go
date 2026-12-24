//go:build with_netbird

package netbird

import (
	"context"
	"crypto/tls"
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/process"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-netbird"
	E "github.com/sagernet/sing/common/exceptions"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/ntp"
	"github.com/sagernet/sing/service"
)

func (e *Endpoint) newEnvironment() (netbird.Environment, error) {
	platformInterface := service.FromContext[adapter.PlatformInterface](e.ctx)
	if e.network.InterfaceMonitor() == nil || platformInterface != nil && platformInterface.UsePlatformNetworkInterfaces() {
		err := e.network.UpdateInterfaces()
		if err != nil {
			return netbird.Environment{}, err
		}
	}
	hostDialer, err := dialer.NewDefault(e.ctx, option.DialerOptions{})
	if err != nil {
		return netbird.Environment{}, err
	}
	controlQueryOptions := e.controlDialer.(dialer.ResolveDialer).QueryOptions()
	controlService := e.newService(&dialer.LoggingDialer{Dialer: e.controlDialer, Logger: e.logger}, controlQueryOptions, e.controlDetour)
	var relayService netbird.Service
	if e.relayDialer == nil {
		relayDialer := dialer.NewResolveDialer(e.ctx, hostDialer, true, "", controlQueryOptions, 0)
		relayService = e.newService(relayDialer, controlQueryOptions, "")
	} else {
		relayOptions := *e.relayDialer
		if relayOptions.DomainResolver == nil || relayOptions.DomainResolver.Server == "" {
			relayOptions.DomainResolver = e.domainResolver
		}
		relayDialer, err := dialer.NewWithOptions(dialer.Options{
			Context:          e.ctx,
			Options:          relayOptions,
			RemoteIsDomain:   true,
			ResolverOnDetour: true,
			NewDialer:        true,
		})
		if err != nil {
			return netbird.Environment{}, E.Cause(err, "create relay dialer")
		}
		relayService = e.newService(relayDialer, relayDialer.(dialer.ResolveDialer).QueryOptions(), relayOptions.Detour.Tag)
	}
	peer, err := e.newPeerEnvironment(hostDialer, controlService.Lookup)
	if err != nil {
		return netbird.Environment{}, E.Cause(err, "create WireGuard dialer")
	}
	environment := netbird.Environment{
		Logger: e.logger,
		Host: netbird.Host{
			Dialer:           hostDialer,
			Lookup:           controlService.Lookup,
			InterfaceFinder:  e.network.InterfaceFinder(),
			InterfaceMonitor: e.network.InterfaceMonitor(),
		},
		Control: controlService,
		Relay:   relayService,
		Peer:    peer,
	}
	if C.IsLinux && !C.IsAndroid || C.IsDarwin && !C.IsIos || C.IsWindows {
		environment.Host.RunningProcesses = func(_ context.Context, paths []string) ([]string, error) {
			return process.FindRunning(paths)
		}
	}
	return environment, nil
}

func (e *Endpoint) newService(serviceDialer N.Dialer, queryOptions adapter.DNSQueryOptions, detour string) netbird.Service {
	return netbird.Service{
		Dialer: serviceDialer,
		Lookup: e.newLookup(queryOptions),
		TLSConfig: &tls.Config{
			RootCAs: adapter.RootPoolFromContext(e.ctx),
			Time:    ntp.TimeFuncFromContext(e.ctx),
		},
		Direct: detour == "",
	}
}

func (e *Endpoint) newPeerEnvironment(peerDialer *dialer.DefaultDialer, lookup func(ctx context.Context, domain string) ([]netip.Addr, error)) (netbird.PeerEnvironment, error) {
	options := e.wireGuardDialer
	if options != nil && options.DomainResolver != nil && options.DomainResolver.Server != "" {
		queryOptions, err := dialer.NewDNSQueryOptions(e.ctx, options.DomainResolver, true)
		if err != nil {
			return netbird.PeerEnvironment{}, err
		}
		lookup = e.newLookup(queryOptions)
	}
	if options != nil && options.Detour.Tag != "" {
		detour, err := dialer.NewWithOptions(dialer.Options{
			Context: e.ctx,
			Options: *options,
		})
		if err != nil {
			return netbird.PeerEnvironment{}, err
		}
		return netbird.PeerEnvironment{UDPDetour: detour, Lookup: lookup}, nil
	}
	if options != nil {
		var err error
		peerDialer, err = dialer.NewDefault(e.ctx, *options)
		if err != nil {
			return netbird.PeerEnvironment{}, err
		}
	}
	finder, monitor, err := peerDialer.InterfaceFinder(e.ctx)
	if err != nil {
		return netbird.PeerEnvironment{}, err
	}
	return netbird.PeerEnvironment{
		UDPListener:      peerDialer,
		InterfaceFinder:  finder,
		InterfaceMonitor: monitor,
		BindInterface:    peerDialer.BindInterface(),
		GatewayAddresses: peerDialer.GatewayAddresses,
		BindDialer:       peerDialer.Bind,
		Lookup:           lookup,
	}, nil
}

func (e *Endpoint) newLookup(queryOptions adapter.DNSQueryOptions) func(ctx context.Context, domain string) ([]netip.Addr, error) {
	return func(ctx context.Context, domain string) ([]netip.Addr, error) {
		return e.dnsRouter.Lookup(ctx, domain, queryOptions)
	}
}
