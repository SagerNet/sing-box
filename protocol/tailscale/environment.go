//go:build with_tailscale

package tailscale

import (
	"context"
	"crypto/tls"
	"net"
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tailscale"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/ntp"
	"github.com/sagernet/sing/service"
)

func newEnvironment(ctx context.Context, logger logger.ContextLogger, outboundDialer N.Dialer, derpOptions, wireGuardOptions *option.DialerOptions) (tailscale.Environment, error) {
	networkManager := service.FromContext[adapter.NetworkManager](ctx)
	platformInterface := service.FromContext[adapter.PlatformInterface](ctx)
	if networkManager.InterfaceMonitor() == nil || platformInterface != nil && platformInterface.UsePlatformNetworkInterfaces() {
		err := networkManager.UpdateInterfaces()
		if err != nil {
			return tailscale.Environment{}, err
		}
	}
	directDialer, err := dialer.NewDefault(ctx, option.DialerOptions{})
	if err != nil {
		return tailscale.Environment{}, err
	}
	dnsRouter := service.FromContext[adapter.DNSRouter](ctx)
	queryOptions := outboundDialer.(dialer.ResolveDialer).QueryOptions()
	var derpDialer N.Dialer = directDialer
	if derpOptions != nil {
		derpDialer, err = dialer.NewWithOptions(dialer.Options{
			Context: ctx,
			Options: *derpOptions,
		})
		if err != nil {
			return tailscale.Environment{}, E.Cause(err, "create DERP dialer")
		}
		if resolver := derpOptions.DomainResolver; resolver != nil && resolver.Server != "" {
			queryOptions, err = dialer.NewDNSQueryOptions(ctx, resolver, true)
			if err != nil {
				return tailscale.Environment{}, E.Cause(err, "create DERP domain resolver")
			}
		}
	}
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
			return tailscale.Environment{}, E.Cause(err, "create WireGuard dialer")
		}
	}
	return tailscale.Environment{
		Logger:       logger,
		DERPDialer:   derpDialer,
		DirectDialer: directDialer,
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
		UDPDetour:        udpDetour,
		InterfaceFinder:  networkManager.InterfaceFinder(),
		GatewayAddresses: udpDialer.GatewayAddresses,
		BindDialer:       udpDialer.Bind,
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
