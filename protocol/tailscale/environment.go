//go:build with_tailscale

package tailscale

import (
	"context"
	"crypto/tls"
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tailscale"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/ntp"
	"github.com/sagernet/sing/service"
)

func newEnvironment(ctx context.Context, logger logger.ContextLogger, derpDialer N.Dialer, queryOptions adapter.DNSQueryOptions, wireGuardOptions *option.DialerOptions) (tailscale.Environment, error) {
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
	if derpDialer == nil {
		derpDialer = directDialer
	}
	dnsRouter := service.FromContext[adapter.DNSRouter](ctx)
	environment := tailscale.Environment{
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
		InterfaceFinder: networkManager.InterfaceFinder(),
	}
	if wireGuardOptions != nil && wireGuardOptions.Detour.Tag != "" {
		environment.UDPDetour, err = dialer.NewWithOptions(dialer.Options{
			Context: ctx,
			Options: *wireGuardOptions,
		})
		if err != nil {
			return tailscale.Environment{}, E.Cause(err, "create WireGuard dialer")
		}
		return environment, nil
	}
	peerDialer := directDialer
	if wireGuardOptions != nil {
		peerDialer, err = dialer.NewDefault(ctx, *wireGuardOptions)
		if err != nil {
			return tailscale.Environment{}, E.Cause(err, "create WireGuard dialer")
		}
	}
	environment.PeerInterfaceFinder, environment.PeerInterfaceMonitor, err = peerDialer.InterfaceFinder(ctx)
	if err != nil {
		return tailscale.Environment{}, err
	}
	environment.UDPListener = peerDialer
	environment.BindInterface = peerDialer.BindInterface()
	environment.GatewayAddresses = peerDialer.GatewayAddresses
	environment.BindDialer = peerDialer.Bind
	return environment, nil
}
