//go:build with_netbird

package netbird

import (
	"context"
	"crypto/tls"
	"net"
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-netbird"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/ntp"
	"github.com/sagernet/sing/service"
)

func newEnvironment(ctx context.Context, logger logger.ContextLogger, controlDialer N.Dialer, relayDialer N.Dialer, queryOptions adapter.DNSQueryOptions, wireGuardOptions *option.DialerOptions) (netbird.Environment, error) {
	networkManager := service.FromContext[adapter.NetworkManager](ctx)
	platformInterface := service.FromContext[adapter.PlatformInterface](ctx)
	if platformInterface != nil && platformInterface.UsePlatformNetworkInterfaces() {
		err := networkManager.UpdateInterfaces()
		if err != nil {
			return netbird.Environment{}, err
		}
	}
	directDialer, err := dialer.NewDefault(ctx, option.DialerOptions{})
	if err != nil {
		return netbird.Environment{}, err
	}
	if relayDialer == nil {
		relayDialer = dialer.NewResolveDialer(ctx, directDialer, true, "", queryOptions, 0)
	}
	dnsRouter := service.FromContext[adapter.DNSRouter](ctx)
	udpDialer := directDialer
	var udpDetour N.Dialer
	if wireGuardOptions != nil {
		if wireGuardOptions.Detour.Tag == "" {
			udpDialer, err = dialer.NewDefault(ctx, *wireGuardOptions)
		} else {
			udpDetour, err = dialer.NewWithOptions(dialer.Options{
				Context: ctx,
				Options: *wireGuardOptions,
			})
		}
		if err != nil {
			return netbird.Environment{}, E.Cause(err, "create WireGuard dialer")
		}
	}
	var defaultGateway func() netip.Addr
	if platformInterface != nil && platformInterface.UsePlatformNetworkInterfaces() {
		defaultGateway = func() netip.Addr {
			defaultInterface := networkManager.DefaultNetworkInterface()
			if defaultInterface != nil {
				for _, gateway := range defaultInterface.Gateways {
					if gateway.Unmap().Is4() {
						return gateway.Unmap()
					}
				}
			}
			return netip.Addr{}
		}
	}
	return netbird.Environment{
		Logger:        logger,
		ControlDialer: &loggingDialer{Dialer: controlDialer, logger: logger},
		RelayDialer:   relayDialer,
		DirectDialer:  directDialer,
		Lookup: func(ctx context.Context, domain string) ([]netip.Addr, error) {
			return dnsRouter.Lookup(ctx, domain, queryOptions)
		},
		TLSConfig: &tls.Config{
			RootCAs: adapter.RootPoolFromContext(ctx),
			Time:    ntp.TimeFuncFromContext(ctx),
		},
		ListenPacket: func(ctx context.Context, network string, address netip.AddrPort) (net.PacketConn, error) {
			return udpDialer.ListenUDP(ctx, logger, network, address)
		},
		UDPListener:     udpDialer,
		UDPDetour:       udpDetour,
		InterfaceFinder: networkManager.InterfaceFinder(),
		DefaultGateway:  defaultGateway,
	}, nil
}

type loggingDialer struct {
	N.Dialer
	logger logger.ContextLogger
}

func (d *loggingDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	switch N.NetworkName(network) {
	case N.NetworkTCP:
		d.logger.InfoContext(ctx, "output connection to ", destination)
	case N.NetworkUDP:
		d.logger.InfoContext(ctx, "output packet connection to ", destination)
	}
	return d.Dialer.DialContext(ctx, network, destination)
}

func (d *loggingDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	d.logger.InfoContext(ctx, "output packet connection")
	return d.Dialer.ListenPacket(ctx, destination)
}
