//go:build with_sstp

package main

import (
	"bytes"
	"context"
	"net"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-sstp"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/json/badjson"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"

	"github.com/stretchr/testify/require"
)

func sstpEndpointOptions(t *testing.T, certificates vpnCertificateBundle) (option.SSTPServerEndpointOptions, option.SSTPClientEndpointOptions) {
	t.Helper()
	server := option.SSTPServerEndpointOptions{
		ListenOptions: option.ListenOptions{
			Listen:     new(badoption.Addr(netip.MustParseAddr("127.0.0.1"))),
			ListenPort: reserveLoopbackTCPPort(t),
		},
		InboundTLSOptionsContainer: option.InboundTLSOptionsContainer{
			TLS: &option.InboundTLSOptions{Enabled: true, CertificatePath: certificates.serverCertPath, KeyPath: certificates.serverKeyPath},
		},
		Address: []netip.Prefix{netip.MustParsePrefix("10.88.0.1/24")},
		Users:   []option.VPNServerUser{{Username: "alice", Password: "password"}},
	}
	client := option.SSTPClientEndpointOptions{
		ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: server.ListenPort},
		OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
			TLS: &option.OutboundTLSOptions{Enabled: true, ServerName: "localhost", CertificatePath: certificates.caPath},
		},
		Username: server.Users[0].Username,
		Password: server.Users[0].Password,
	}
	return server, client
}

func sstpServerInstanceOptions(server option.SSTPServerEndpointOptions) option.Options {
	return option.Options{
		Endpoints: []option.Endpoint{{Type: C.TypeSSTPServer, Tag: "sstp", Options: &server}},
		Outbounds: []option.Outbound{{Type: C.TypeDirect, Tag: "direct"}},
	}
}

func sstpClientInstanceOptions(client option.SSTPClientEndpointOptions, proxyPort uint16) option.Options {
	config := option.Options{
		Endpoints: []option.Endpoint{{Type: C.TypeSSTPClient, Tag: "sstp", Options: &client}},
		Outbounds: []option.Outbound{{Type: C.TypeDirect, Tag: "direct"}},
	}
	if proxyPort != 0 {
		config.Inbounds = []option.Inbound{{
			Type: C.TypeSOCKS,
			Tag:  "socks-in",
			Options: &option.SocksInboundOptions{ListenOptions: option.ListenOptions{
				Listen:     new(badoption.Addr(netip.MustParseAddr("127.0.0.1"))),
				ListenPort: proxyPort,
			}},
		}}
		config.Route = &option.RouteOptions{Rules: []option.Rule{{
			Type: C.RuleTypeDefault,
			DefaultOptions: option.DefaultRule{
				RawDefaultRule: option.RawDefaultRule{Inbound: []string{"socks-in"}},
				RuleAction:     option.RuleAction{Action: C.RuleActionTypeRoute, RouteOptions: option.RouteActionOptions{Outbound: option.OutboundReference{Tag: "sstp"}}},
			},
		}}}
	}
	return config
}

func startSSTPClient(t *testing.T, config option.Options) adapter.VPNEndpoint {
	t.Helper()
	return requireVPNEndpoint[adapter.VPNEndpoint](t, startInstance(t, config), "sstp")
}

func waitForSSTPTunnel(t *testing.T, endpoint adapter.VPNEndpoint, ready func(*adapter.VPNTunnelInfo) bool) *adapter.VPNTunnelInfo {
	t.Helper()
	timeout := time.After(30 * time.Second)
	for {
		updated := endpoint.StatusUpdated()
		status := endpoint.VPNStatus()
		require.Empty(t, status.Error)
		if ready(status.TunnelInfo) {
			return status.TunnelInfo
		}
		select {
		case <-updated:
		case <-timeout:
			t.Fatalf("timed out waiting for SSTP tunnel, state %q, last error %q, tunnel %+v", status.State(), status.LastError, status.TunnelInfo)
		}
	}
}

func TestSSTPSelfToSelf(t *testing.T) {
	certificates := createVPNCertificateBundle(t)
	for _, testCase := range []struct {
		name          string
		serverAddress netip.Prefix
		route         netip.Prefix
		method        string
	}{
		{"IPv4", netip.MustParsePrefix("10.88.0.1/24"), netip.MustParsePrefix("192.0.2.0/24"), "mschapv2"},
		{"IPv6", netip.MustParsePrefix("fd88::1/64"), netip.MustParsePrefix("2001:db8:1::/64"), "eap-tls"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			server, client := sstpEndpointOptions(t, certificates)
			server.MTU = 1360
			server.Address = []netip.Prefix{testCase.serverAddress}
			server.AdvertiseRoutes = []netip.Prefix{testCase.route}
			if testCase.serverAddress.Addr().Is6() {
				server.Listen = new(badoption.Addr(netip.IPv6Loopback()))
				server.DNS = []netip.Addr{netip.MustParseAddr("fd88::53")}
				server.Users = nil
				server.EAPTLS = &option.SSTPServerEAPTLSOptions{ClientCertificatePath: []string{certificates.caPath}}
				client.Server = "::1"
				client.Username, client.Password = "", ""
				client.EAPTLS = &option.SSTPClientEAPTLSOptions{
					ServerName:            "localhost",
					CertificatePath:       certificates.caPath,
					ClientCertificatePath: certificates.clientCertPath,
					ClientKeyPath:         certificates.clientKeyPath,
				}
			}
			startInstance(t, sstpServerInstanceOptions(server))
			proxyPort := reserveLoopbackTCPPort(t)
			endpoint := startSSTPClient(t, sstpClientInstanceOptions(client, proxyPort))
			routes := endpoint.(adapter.OutboundWithPreferredRoutes)
			info := waitForSSTPTunnel(t, endpoint, func(info *adapter.VPNTunnelInfo) bool {
				return info != nil && routes.PreferredAddress(&adapter.InboundContext{}, testCase.route.Addr().Next())
			})
			addresses := info.IPv4
			if testCase.serverAddress.Addr().Is6() {
				addresses = info.IPv6
			}
			require.True(t, slices.ContainsFunc(addresses, func(prefix netip.Prefix) bool {
				return testCase.serverAddress.Contains(prefix.Addr())
			}), "expected an address in %s, got %v", testCase.serverAddress, addresses)
			require.Equal(t, adapter.VPNStateConnected, endpoint.VPNStatus().State())
			require.Equal(t, testCase.method, info.AuthMethod)
			require.Equal(t, server.MTU, info.MTU)
			require.Equal(t, client.Server, info.Server)
			require.Equal(t, netip.AddrPortFrom(netip.MustParseAddr(client.Server), server.ListenPort), info.RemoteAddress)
			require.True(t, info.LocalAddress.IsValid())
			require.False(t, info.ConnectedSince.IsZero())
			require.False(t, routes.PreferredAddress(&adapter.InboundContext{}, testCase.route.Addr().Prev()))
			for _, dns := range server.DNS {
				require.Contains(t, info.DNS, dns)
			}
			testSuitVPN(t, proxyPort, reserveEchoPort(t), testCase.serverAddress.Addr().String())
		})
	}
}

func TestSSTPUserRoutes(t *testing.T) {
	t.Parallel()
	type peer struct {
		user      option.VPNServerUser
		mtu       uint32
		proxyPort uint16
		echoPort  uint16
	}
	peers := []peer{
		{
			user: option.VPNServerUser{Username: "alice", Password: "alice-password", Address: []netip.Prefix{netip.MustParsePrefix("10.88.0.10/32")}},
			mtu:  1360,
		},
		{
			user: option.VPNServerUser{Username: "bob", Password: "bob-password", Address: []netip.Prefix{netip.MustParsePrefix("10.88.0.20/32")}},
			mtu:  1500,
		},
	}
	server, client := sstpEndpointOptions(t, createVPNCertificateBundle(t))
	server.MPPE = true
	server.Users = common.Map(peers, func(p peer) option.VPNServerUser { return p.user })
	client.AuthMethods = []string{"peap"}
	client.Identity = "anonymous"
	config := sstpServerInstanceOptions(server)
	config.Route = &option.RouteOptions{}
	for i := range peers {
		p := &peers[i]
		p.echoPort = reserveEchoPort(t)
		startHostEchoServers(t, p.echoPort)
		config.Route.Rules = append(config.Route.Rules, option.Rule{
			Type: C.RuleTypeDefault,
			DefaultOptions: option.DefaultRule{
				RawDefaultRule: option.RawDefaultRule{AuthUser: []string{p.user.Username}, Port: []uint16{p.echoPort}},
				RuleAction: option.RuleAction{
					Action: C.RuleActionTypeRoute,
					RouteOptions: option.RouteActionOptions{
						Outbound:                     option.OutboundReference{Tag: "direct"},
						RawRouteOptionsActionOptions: option.RawRouteOptionsActionOptions{OverrideAddress: "127.0.0.1"},
					},
				},
			},
		})
	}
	config.Route.Rules = append(config.Route.Rules, option.Rule{
		Type: C.RuleTypeDefault,
		DefaultOptions: option.DefaultRule{
			RawDefaultRule: option.RawDefaultRule{Inbound: []string{"sstp"}},
			RuleAction:     option.RuleAction{Action: C.RuleActionTypeReject, RejectOptions: option.RejectActionOptions{Method: C.RuleActionRejectMethodDefault}},
		},
	})
	instance := startInstance(t, config)
	serverEndpoint, found := instance.Outbound().Outbound("sstp")
	require.True(t, found)
	const mppeOverhead = 4
	for i := range peers {
		p := &peers[i]
		client.Username, client.Password = p.user.Username, p.user.Password
		client.MTU = p.mtu
		p.proxyPort = reserveLoopbackTCPPort(t)
		endpoint := startSSTPClient(t, sstpClientInstanceOptions(client, p.proxyPort))
		info := waitForSSTPTunnel(t, endpoint, func(info *adapter.VPNTunnelInfo) bool { return info != nil })
		require.Len(t, info.IPv4, 1)
		require.Equal(t, p.user.Address[0].Addr(), info.IPv4[0].Addr())
		require.Equal(t, p.mtu-mppeOverhead, info.MTU)
		require.Equal(t, "peap", info.AuthMethod)
	}
	for i, p := range peers {
		const destination = "192.0.2.1"
		testRemoteEchoThroughSocks(t, p.proxyPort, destination, p.echoPort)
		require.Error(t, probeVPNTCP(p.proxyPort, destination, peers[1-i].echoPort))

		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		conn, err := serverEndpoint.DialContext(ctx, N.NetworkUDP, M.SocksaddrFrom(p.user.Address[0].Addr(), p.echoPort))
		cancel()
		require.NoError(t, err)
		require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))
		require.NoError(t, writeAndReadPacketEcho(conn, []byte(p.user.Username)))
		require.NoError(t, conn.Close())
	}
}

func TestSSTPDNSReconnect(t *testing.T) {
	t.Run("search-domains", func(t *testing.T) {
		testSSTPDNSReconnect(t, option.SSTPDNSServerOptions{Endpoint: "sstp", AcceptSearchDomain: true})
	})
	t.Run("default-resolvers", func(t *testing.T) {
		testSSTPDNSReconnect(t, option.SSTPDNSServerOptions{Endpoint: "sstp", AcceptSearchDomain: true, AcceptDefaultResolvers: true})
	})
}

func testSSTPDNSReconnect(t *testing.T, dnsOptions option.SSTPDNSServerOptions) {
	t.Parallel()
	server, client := sstpEndpointOptions(t, createVPNCertificateBundle(t))
	client.OnDemand = true
	proxyPort := reserveLoopbackTCPPort(t)
	echoPort := reserveEchoPort(t)
	closeEcho := startReadinessEcho(t, echoPort)
	defer closeEcho()
	var endpoint adapter.VPNEndpoint
	var connectedSince time.Time
	var previousHost string
	var previousResolver netip.Addr
	for _, network := range []struct {
		address string
		dns     string
		domain  string
	}{
		{"10.88.0.1/24", "192.0.2.53", "first.sstp.test"},
		{"10.88.1.1/24", "192.0.2.54", "second.sstp.test"},
	} {
		address := netip.MustParsePrefix(network.address)
		resolver := netip.MustParseAddr(network.dns)
		server.Address = []netip.Prefix{address}
		server.DNS = []netip.Addr{resolver}
		server.SearchDomains = []string{network.domain}
		host := "service." + network.domain
		outside := "other-" + network.domain
		hosts := new(badjson.TypedMap[string, badoption.Listable[netip.Addr]])
		hosts.Put(host, []netip.Addr{address.Addr()})
		hosts.Put(outside, []netip.Addr{address.Addr()})
		config := sstpServerInstanceOptions(server)
		config.DNS = &option.DNSOptions{RawDNSOptions: option.RawDNSOptions{
			Servers: []option.DNSServerOptions{{Type: C.DNSTypeHosts, Tag: "hosts", Options: &option.HostsDNSServerOptions{Predefined: hosts}}},
		}}
		config.Route = &option.RouteOptions{Rules: []option.Rule{{
			Type: C.RuleTypeDefault,
			DefaultOptions: option.DefaultRule{
				RawDefaultRule: option.RawDefaultRule{
					Port:     []uint16{53},
					AuthUser: []string{client.Username},
					IPCIDR:   []*badoption.Prefixable{new(badoption.Prefixable(netip.PrefixFrom(resolver, 32)))},
				},
				RuleAction: option.RuleAction{Action: C.RuleActionTypeHijackDNS},
			},
		}, {
			Type: C.RuleTypeDefault,
			DefaultOptions: option.DefaultRule{
				RawDefaultRule: option.RawDefaultRule{Port: []uint16{53}},
				RuleAction:     option.RuleAction{Action: C.RuleActionTypeReject, RejectOptions: option.RejectActionOptions{Method: C.RuleActionRejectMethodDefault}},
			},
		}}}
		instance := startInstance(t, config)
		if endpoint == nil {
			clientConfig := sstpClientInstanceOptions(client, proxyPort)
			clientConfig.DNS = &option.DNSOptions{RawDNSOptions: option.RawDNSOptions{
				Servers: []option.DNSServerOptions{{
					Type:    C.DNSTypeSSTP,
					Tag:     "vpn-dns",
					Options: &dnsOptions,
				}},
			}}
			endpoint = startSSTPClient(t, clientConfig)
			require.NoError(t, probeVPNTCP(proxyPort, "service", echoPort))
		}
		routes := endpoint.(adapter.OutboundWithPreferredRoutes)
		info := waitForSSTPTunnel(t, endpoint, func(info *adapter.VPNTunnelInfo) bool {
			return info != nil && info.ConnectedSince.After(connectedSince) && routes.PreferredDomain(&adapter.InboundContext{}, host)
		})
		connectedSince = info.ConnectedSince
		require.Len(t, info.IPv4, 1)
		require.True(t, address.Contains(info.IPv4[0].Addr()))
		require.Equal(t, []netip.Addr{resolver}, info.DNS)
		require.True(t, routes.PreferredAddress(&adapter.InboundContext{}, resolver))
		if previousHost != "" {
			require.False(t, routes.PreferredDomain(&adapter.InboundContext{}, previousHost))
			require.False(t, routes.PreferredAddress(&adapter.InboundContext{}, previousResolver))
		}
		previousHost, previousResolver = host, resolver
		require.NoError(t, probeVPNTCP(proxyPort, host, echoPort))
		require.NoError(t, probeVPNTCP(proxyPort, "service", echoPort))
		conn, err := endpoint.DialContext(t.Context(), N.NetworkTCP, M.ParseSocksaddrHostPort(outside, echoPort))
		if dnsOptions.AcceptDefaultResolvers {
			require.NoError(t, err)
			require.NoError(t, conn.Close())
		} else {
			require.ErrorIs(t, err, dns.RcodeNameError)
		}
		require.NoError(t, instance.Close())
		waitForSSTPTunnel(t, endpoint, func(info *adapter.VPNTunnelInfo) bool { return info == nil })
		require.False(t, routes.PreferredAddress(&adapter.InboundContext{}, resolver))
		require.False(t, routes.PreferredDomain(&adapter.InboundContext{}, host))
	}
}

func TestSSTPOnDemand(t *testing.T) {
	t.Parallel()
	server, client := sstpEndpointOptions(t, createVPNCertificateBundle(t))
	server.Address = append(server.Address, netip.MustParsePrefix("fd88::1/64"))
	client.OnDemand = true
	client.MTU = 1360
	startInstance(t, sstpServerInstanceOptions(server))
	config := sstpClientInstanceOptions(client, 0)
	config.Route = &option.RouteOptions{Final: option.OutboundReference{Tag: "sstp"}}
	ctx := pause.WithDefaultManager(include.Context(t.Context()))
	manager := service.FromContext[pause.Manager](ctx)
	manager.DevicePause()
	instance, err := box.New(box.Options{Context: ctx, Options: config})
	require.NoError(t, err)
	require.NoError(t, instance.Start())
	t.Cleanup(func() { instance.Close() })
	clientEndpoint := requireVPNEndpoint[adapter.VPNEndpoint](t, instance, "sstp")
	echoPort := reserveEchoPort(t)
	startHostEchoServers(t, echoPort)
	for _, request := range []struct {
		network string
		address netip.Addr
		echo    func(net.Conn, []byte) error
	}{
		{N.NetworkUDP, server.Address[1].Addr(), writeAndReadPacketEcho},
		{N.NetworkTCP, server.Address[0].Addr(), writeAndReadEcho},
	} {
		destination := M.SocksaddrFrom(request.address, echoPort)
		require.Equal(t, adapter.VPNStateSuspended, clientEndpoint.VPNStatus().State())
		_, err := clientEndpoint.DialContext(t.Context(), request.network, destination)
		require.ErrorIs(t, err, endpoint.ErrSuspended)
		require.Equal(t, adapter.VPNStateSuspended, clientEndpoint.VPNStatus().State())

		manager.DeviceWake()
		waitForSSTPTunnel(t, clientEndpoint, func(info *adapter.VPNTunnelInfo) bool {
			return info != nil && len(info.IPv4) > 0 && len(info.IPv6) > 0
		})
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		conn, err := clientEndpoint.DialContext(ctx, request.network, destination)
		cancel()
		require.NoError(t, err)
		require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))
		require.NoError(t, request.echo(conn, bytes.Repeat([]byte("sstp"), 1024)))
		require.NoError(t, conn.Close())
		require.Equal(t, adapter.VPNStateConnected, clientEndpoint.VPNStatus().State())
		manager.DevicePause()
		waitForSSTPTunnel(t, clientEndpoint, func(info *adapter.VPNTunnelInfo) bool { return info == nil })
	}
	client.Password = "incorrect"
	invalid := startSSTPClient(t, sstpClientInstanceOptions(client, reserveLoopbackTCPPort(t)))
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	_, err = invalid.DialContext(ctx, N.NetworkTCP, M.SocksaddrFrom(server.Address[0].Addr(), echoPort))
	require.ErrorIs(t, err, sstp.ErrAuthenticationFailed)
	require.Equal(t, adapter.VPNStateError, invalid.VPNStatus().State())
	require.Nil(t, clientEndpoint.VPNStatus().TunnelInfo)
}
