package libbox

import (
	"net"
	"net/netip"

	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common"
)

const (
	DNSModeDisabled = tun.DNSModeDisabled
	DNSModeNative   = tun.DNSModeNative
	DNSModeHijack   = tun.DNSModeHijack
)

type TunOptions struct {
	Inet4Address             []RoutePrefix
	Inet6Address             []RoutePrefix
	DNSMode                  string
	DNSServerAddress         []string
	MTU                      int32
	AutoRoute                bool
	StrictRoute              bool
	Inet4RouteAddress        []RoutePrefix
	Inet6RouteAddress        []RoutePrefix
	Inet4RouteExcludeAddress []RoutePrefix
	Inet6RouteExcludeAddress []RoutePrefix
	Inet4RouteRange          []RoutePrefix
	Inet6RouteRange          []RoutePrefix
	IncludePackage           []string
	ExcludePackage           []string
	HTTPProxyEnabled         bool
	HTTPProxyServer          string
	HTTPProxyServerPort      int32
	HTTPProxyBypassDomain    []string
	HTTPProxyMatchDomain     []string
}

type RoutePrefix struct {
	Address string
	Prefix  int32
	Mask    string
}

func mapRoutePrefix(prefixes []netip.Prefix) []RoutePrefix {
	return common.Map(prefixes, func(prefix netip.Prefix) RoutePrefix {
		bits := 32
		if prefix.Addr().Is6() {
			bits = 128
		}
		return RoutePrefix{
			Address: prefix.Addr().String(),
			Prefix:  int32(prefix.Bits()),
			Mask:    net.IP(net.CIDRMask(prefix.Bits(), bits)).String(),
		}
	})
}

func newTunOptions(options *tun.Options, platformOptions option.TunPlatformOptions) (TunOptions, error) {
	routeRanges, err := options.BuildAutoRouteRanges(true)
	if err != nil {
		return TunOptions{}, err
	}
	tunOptions := TunOptions{
		Inet4Address:             mapRoutePrefix(options.Inet4Address),
		Inet6Address:             mapRoutePrefix(options.Inet6Address),
		DNSMode:                  options.DNSModeOrDefault(),
		MTU:                      int32(options.MTU),
		AutoRoute:                options.AutoRoute,
		StrictRoute:              options.StrictRoute,
		Inet4RouteAddress:        mapRoutePrefix(options.Inet4RouteAddress),
		Inet6RouteAddress:        mapRoutePrefix(options.Inet6RouteAddress),
		Inet4RouteExcludeAddress: mapRoutePrefix(options.Inet4RouteExcludeAddress),
		Inet6RouteExcludeAddress: mapRoutePrefix(options.Inet6RouteExcludeAddress),
		Inet4RouteRange: mapRoutePrefix(common.Filter(routeRanges, func(it netip.Prefix) bool {
			return it.Addr().Is4()
		})),
		Inet6RouteRange: mapRoutePrefix(common.Filter(routeRanges, func(it netip.Prefix) bool {
			return it.Addr().Is6()
		})),
		IncludePackage: options.IncludePackage,
		ExcludePackage: options.ExcludePackage,
	}
	if options.AutoRoute && tunOptions.DNSMode != tun.DNSModeDisabled {
		dnsServers, err := options.DNSServerAddress()
		if err != nil {
			return TunOptions{}, err
		}
		tunOptions.DNSServerAddress = common.Map(dnsServers, netip.Addr.String)
	}
	if httpProxy := platformOptions.HTTPProxy; httpProxy != nil && httpProxy.Enabled {
		tunOptions.HTTPProxyEnabled = true
		tunOptions.HTTPProxyServer = httpProxy.Server
		tunOptions.HTTPProxyServerPort = int32(httpProxy.ServerPort)
		tunOptions.HTTPProxyBypassDomain = httpProxy.BypassDomain
		tunOptions.HTTPProxyMatchDomain = httpProxy.MatchDomain
	}
	return tunOptions, nil
}
