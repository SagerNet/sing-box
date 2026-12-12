package main

import (
	"context"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-ikev2"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/auth"
	"github.com/sagernet/sing/common/json/badjson"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

const (
	ikev2ServerAddress = "10.8.0.1"
	ikev2ServerID      = "server.test"
	ikev2PreSharedKey  = "sing-box IKEv2 test"
	ikev2Username      = "sekai"
	ikev2Password      = "password"
)

var (
	ikev2ServerPrefix = []netip.Prefix{netip.MustParsePrefix(ikev2ServerAddress + "/24")}
	ikev2Users        = []auth.User{{Username: ikev2Username, Password: ikev2Password}}
)

func TestIKEv2SelfToSelf(t *testing.T) {
	certificates := createOpenVPNCertificateBundle(t)
	for _, testCase := range []struct {
		name          string
		ipv6          bool
		singlePort    bool
		serverOptions option.IKEv2ServerEndpointOptions
		clientOptions option.IKEv2ClientEndpointOptions
	}{
		{
			name: "psk",
			serverOptions: option.IKEv2ServerEndpointOptions{
				LocalID:      ikev2ServerID,
				PreSharedKey: ikev2PreSharedKey,
			},
			clientOptions: option.IKEv2ClientEndpointOptions{
				PreSharedKey: ikev2PreSharedKey,
			},
		},
		{
			name: "psk-ipv6",
			ipv6: true,
			serverOptions: option.IKEv2ServerEndpointOptions{
				LocalID:      ikev2ServerID,
				PreSharedKey: ikev2PreSharedKey,
			},
			clientOptions: option.IKEv2ClientEndpointOptions{
				PreSharedKey: ikev2PreSharedKey,
			},
		},
		{
			name:       "single-port",
			singlePort: true,
			serverOptions: option.IKEv2ServerEndpointOptions{
				LocalID:      ikev2ServerID,
				PreSharedKey: ikev2PreSharedKey,
			},
			clientOptions: option.IKEv2ClientEndpointOptions{
				PreSharedKey: ikev2PreSharedKey,
			},
		},
		{
			name: "udp-encapsulation",
			serverOptions: option.IKEv2ServerEndpointOptions{
				LocalID:      ikev2ServerID,
				PreSharedKey: ikev2PreSharedKey,
			},
			clientOptions: option.IKEv2ClientEndpointOptions{
				Transport:    string(ikev2.TransportUDPEncapsulation),
				PreSharedKey: ikev2PreSharedKey,
			},
		},
		{
			name: "eap-mschapv2",
			serverOptions: option.IKEv2ServerEndpointOptions{
				Users:           ikev2Users,
				CertificatePath: certificates.serverCertPath,
				KeyPath:         certificates.serverKeyPath,
			},
			clientOptions: option.IKEv2ClientEndpointOptions{
				Username:        ikev2Username,
				Password:        ikev2Password,
				CertificatePath: certificates.caPath,
			},
		},
		{
			name: "certificate",
			serverOptions: option.IKEv2ServerEndpointOptions{
				CertificatePath:       certificates.serverCertPath,
				KeyPath:               certificates.serverKeyPath,
				ClientCertificatePath: certificates.caPath,
			},
			clientOptions: option.IKEv2ClientEndpointOptions{
				CertificatePath:       certificates.caPath,
				ClientCertificatePath: certificates.clientCertPath,
				ClientKeyPath:         certificates.clientKeyPath,
			},
		},
		{
			name: "eap-tls",
			serverOptions: option.IKEv2ServerEndpointOptions{
				Certificate: readIKEv2PEMLines(t, certificates.serverCertPath),
				Key:         readIKEv2PEMLines(t, certificates.serverKeyPath),
				EAPTLS: &option.IKEv2ServerEAPTLSOptions{
					ClientCertificatePath: certificates.caPath,
				},
			},
			clientOptions: option.IKEv2ClientEndpointOptions{
				CertificatePath: certificates.caPath,
				EAPTLS: &option.IKEv2ClientEAPTLSOptions{
					CertificatePath:       certificates.caPath,
					ClientCertificatePath: certificates.clientCertPath,
					ClientKeyPath:         certificates.clientKeyPath,
				},
			},
		},
		{
			name: "post-quantum",
			serverOptions: option.IKEv2ServerEndpointOptions{
				LocalID:      ikev2ServerID,
				PreSharedKey: ikev2PreSharedKey,
				IKEv2ProtocolOptions: option.IKEv2ProtocolOptions{
					PostQuantum: string(ikev2.PostQuantumKeyExchangeRequired),
				},
			},
			clientOptions: option.IKEv2ClientEndpointOptions{
				PreSharedKey: ikev2PreSharedKey,
				IKEv2ProtocolOptions: option.IKEv2ProtocolOptions{
					PostQuantum: string(ikev2.PostQuantumKeyExchangeRequired),
				},
			},
		},
		{
			name: "advertise-routes",
			serverOptions: option.IKEv2ServerEndpointOptions{
				LocalID:         ikev2ServerID,
				PreSharedKey:    ikev2PreSharedKey,
				AdvertiseRoutes: []netip.Prefix{netip.MustParsePrefix("10.9.0.0/24")},
			},
			clientOptions: option.IKEv2ClientEndpointOptions{
				PreSharedKey: ikev2PreSharedKey,
			},
		},
		{
			name: "tcp",
			serverOptions: option.IKEv2ServerEndpointOptions{
				TCPEncapsulation: true,
				LocalID:          ikev2ServerID,
				PreSharedKey:     ikev2PreSharedKey,
			},
			clientOptions: option.IKEv2ClientEndpointOptions{
				Transport:    string(ikev2.TransportTCP),
				PreSharedKey: ikev2PreSharedKey,
			},
		},
		{
			name: "tcp-ipv6",
			ipv6: true,
			serverOptions: option.IKEv2ServerEndpointOptions{
				TCPEncapsulation: true,
				LocalID:          ikev2ServerID,
				PreSharedKey:     ikev2PreSharedKey,
			},
			clientOptions: option.IKEv2ClientEndpointOptions{
				Transport:    string(ikev2.TransportTCP),
				PreSharedKey: ikev2PreSharedKey,
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			serverOptions := testCase.serverOptions
			clientOptions := testCase.clientOptions
			if testCase.ipv6 {
				setIKEv2Transport(t, &serverOptions, &clientOptions, netip.IPv6Loopback(), "::1")
			} else {
				setIKEv2Transport(t, &serverOptions, &clientOptions, netip.MustParseAddr("127.0.0.1"), "127.0.0.1")
			}
			if testCase.singlePort {
				serverOptions.NATTraversalPort = serverOptions.ListenPort
				clientOptions.NATTraversalPort = serverOptions.ListenPort
			}
			proxyPort := reserveOpenVPNTCPPort(t)
			startInstance(t, ikev2InstanceOptions(C.TypeIKEv2Server, &serverOptions, reserveOpenVPNTCPPort(t)))
			startInstance(t, ikev2InstanceOptions(C.TypeIKEv2Client, &clientOptions, proxyPort))
			waitForOpenVPNClientReady(t, proxyPort, reserveOpenVPNEchoPort(t), ikev2ServerAddress)
			testSuitOpenVPN(t, proxyPort, reserveOpenVPNEchoPort(t), ikev2ServerAddress)
		})
	}
}

func TestIKEv2Status(t *testing.T) {
	t.Parallel()
	serverOptions := option.IKEv2ServerEndpointOptions{
		LocalID:      ikev2ServerID,
		PreSharedKey: ikev2PreSharedKey,
		DNS:          []netip.Addr{netip.MustParseAddr(ikev2ServerAddress)},
	}
	clientOptions := option.IKEv2ClientEndpointOptions{
		PreSharedKey: ikev2PreSharedKey,
	}
	setIKEv2Transport(t, &serverOptions, &clientOptions, netip.MustParseAddr("127.0.0.1"), "127.0.0.1")
	startInstance(t, ikev2InstanceOptions(C.TypeIKEv2Server, &serverOptions, reserveOpenVPNTCPPort(t)))
	clientEndpoint := requireIKEv2Endpoint(t, startInstance(t, ikev2InstanceOptions(C.TypeIKEv2Client, &clientOptions, reserveOpenVPNTCPPort(t))), "ikev2")
	status := waitForIKEv2Status(t, clientEndpoint, time.Minute, func(status adapter.IKEv2Status) bool {
		return status.State == adapter.IKEv2StateConnected
	})
	require.Empty(t, status.Error)
	require.NotNil(t, status.TunnelInfo)
	require.Equal(t, "127.0.0.1", status.TunnelInfo.Server)
	require.Equal(t, string(ikev2.TransportUDPEncapsulation), status.TunnelInfo.Transport)
	require.Equal(t, clientOptions.NATTraversalPort, status.TunnelInfo.RemoteAddress.Port())
	require.Len(t, status.TunnelInfo.IPv4, 1)
	require.True(t, ikev2ServerPrefix[0].Contains(status.TunnelInfo.IPv4[0].Addr()))
	require.Equal(t, serverOptions.DNS, badoption.Listable[netip.Addr](status.TunnelInfo.DNS))
	require.NotZero(t, status.TunnelInfo.MTU)
	require.False(t, status.TunnelInfo.ConnectedSince.IsZero())
}

func TestIKEv2CertificateStore(t *testing.T) {
	t.Parallel()
	certificates := createOpenVPNCertificateBundle(t)
	serverOptions := option.IKEv2ServerEndpointOptions{
		Users:           ikev2Users,
		CertificatePath: certificates.serverCertPath,
		KeyPath:         certificates.serverKeyPath,
	}
	clientOptions := option.IKEv2ClientEndpointOptions{
		Username: ikev2Username,
		Password: ikev2Password,
	}
	setIKEv2Transport(t, &serverOptions, &clientOptions, netip.MustParseAddr("127.0.0.1"), "127.0.0.1")
	proxyPort := reserveOpenVPNTCPPort(t)
	clientInstanceOptions := ikev2InstanceOptions(C.TypeIKEv2Client, &clientOptions, proxyPort)
	clientInstanceOptions.Certificate = &option.CertificateOptions{
		Store:           C.CertificateStoreNone,
		CertificatePath: []string{certificates.caPath},
	}
	startInstance(t, ikev2InstanceOptions(C.TypeIKEv2Server, &serverOptions, reserveOpenVPNTCPPort(t)))
	startInstance(t, clientInstanceOptions)
	waitForOpenVPNClientReady(t, proxyPort, reserveOpenVPNEchoPort(t), ikev2ServerAddress)
}

func TestIKEv2ServerName(t *testing.T) {
	t.Run("match", func(t *testing.T) {
		t.Parallel()
		proxyPort := reserveOpenVPNTCPPort(t)
		startIKEv2ServerName(t, "ikev2.test", proxyPort)
		waitForOpenVPNClientReady(t, proxyPort, reserveOpenVPNEchoPort(t), ikev2ServerAddress)
	})
	t.Run("mismatch", func(t *testing.T) {
		t.Parallel()
		clientEndpoint := startIKEv2ServerName(t, "other.test", reserveOpenVPNTCPPort(t))
		requireIKEv2DialError(t, clientEndpoint, ikev2.ErrClientAuthenticationFailed)
	})
}

func startIKEv2ServerName(t *testing.T, certificateName string, proxyPort uint16) adapter.IKEv2Endpoint {
	t.Helper()
	caPath, certificatePath, keyPath := createSelfSignedCertificate(t, certificateName)
	serverOptions := option.IKEv2ServerEndpointOptions{
		Users:           ikev2Users,
		CertificatePath: certificatePath,
		KeyPath:         keyPath,
	}
	clientOptions := option.IKEv2ClientEndpointOptions{
		Username:        ikev2Username,
		Password:        ikev2Password,
		CertificatePath: caPath,
		OnDemand:        true,
	}
	setIKEv2Transport(t, &serverOptions, &clientOptions, netip.IPv6Unspecified(), "ikev2.test")
	hosts := new(badjson.TypedMap[string, badoption.Listable[netip.Addr]])
	hosts.Put("ikev2.test", []netip.Addr{netip.IPv6Loopback(), netip.MustParseAddr("127.0.0.1")})
	clientInstanceOptions := ikev2InstanceOptions(C.TypeIKEv2Client, &clientOptions, proxyPort)
	clientInstanceOptions.DNS = &option.DNSOptions{RawDNSOptions: option.RawDNSOptions{
		Servers: []option.DNSServerOptions{{Type: C.DNSTypeHosts, Tag: "hosts", Options: &option.HostsDNSServerOptions{Predefined: hosts}}},
		DNSClientOptions: option.DNSClientOptions{
			Strategy: option.DomainStrategy(C.DomainStrategyPreferIPv6),
		},
	}}
	startInstance(t, ikev2InstanceOptions(C.TypeIKEv2Server, &serverOptions, reserveOpenVPNTCPPort(t)))
	return requireIKEv2Endpoint(t, startInstance(t, clientInstanceOptions), "ikev2")
}

func TestIKEv2RemoteID(t *testing.T) {
	t.Parallel()
	serverOptions := option.IKEv2ServerEndpointOptions{
		LocalID:      ikev2ServerID,
		PreSharedKey: ikev2PreSharedKey,
	}
	clientOptions := option.IKEv2ClientEndpointOptions{
		RemoteID:     "other.test",
		PreSharedKey: ikev2PreSharedKey,
		OnDemand:     true,
	}
	setIKEv2Transport(t, &serverOptions, &clientOptions, netip.MustParseAddr("127.0.0.1"), "127.0.0.1")
	startInstance(t, ikev2InstanceOptions(C.TypeIKEv2Server, &serverOptions, reserveOpenVPNTCPPort(t)))
	clientEndpoint := requireIKEv2Endpoint(t, startInstance(t, ikev2InstanceOptions(C.TypeIKEv2Client, &clientOptions, reserveOpenVPNTCPPort(t))), "ikev2")
	requireIKEv2DialError(t, clientEndpoint, ikev2.ErrClientAuthenticationFailed)
	status := waitForIKEv2Status(t, clientEndpoint, 30*time.Second, func(status adapter.IKEv2Status) bool {
		return status.State == adapter.IKEv2StateError
	})
	require.NotEmpty(t, status.Error)
	require.Nil(t, status.TunnelInfo)
}

func TestIKEv2DNS(t *testing.T) {
	for _, testCase := range []struct {
		name            string
		splitDNSDomains []string
		dnsOptions      option.IKEv2DNSServerOptions
		resolved        []string
		unresolved      []string
	}{
		{
			name:            "split-dns",
			splitDNSDomains: []string{"corp.test"},
			dnsOptions: option.IKEv2DNSServerOptions{
				AcceptDefaultResolvers: true,
				AcceptSearchDomain:     true,
			},
			resolved:   []string{"host", "host.corp.test"},
			unresolved: []string{"other.test"},
		},
		{
			name:       "default-resolvers",
			dnsOptions: option.IKEv2DNSServerOptions{AcceptDefaultResolvers: true},
			resolved:   []string{"host.corp.test", "other.test"},
			unresolved: []string{"host"},
		},
		{
			name:       "default-resolvers-disabled",
			dnsOptions: option.IKEv2DNSServerOptions{},
			unresolved: []string{"host.corp.test", "other.test"},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			serverOptions := option.IKEv2ServerEndpointOptions{
				LocalID:         ikev2ServerID,
				PreSharedKey:    ikev2PreSharedKey,
				DNS:             []netip.Addr{netip.MustParseAddr(ikev2ServerAddress)},
				SplitDNSDomains: testCase.splitDNSDomains,
			}
			clientOptions := option.IKEv2ClientEndpointOptions{
				PreSharedKey: ikev2PreSharedKey,
			}
			setIKEv2Transport(t, &serverOptions, &clientOptions, netip.MustParseAddr("127.0.0.1"), "127.0.0.1")
			hosts := new(badjson.TypedMap[string, badoption.Listable[netip.Addr]])
			hosts.Put("host.corp.test", []netip.Addr{netip.MustParseAddr(ikev2ServerAddress)})
			hosts.Put("other.test", []netip.Addr{netip.MustParseAddr(ikev2ServerAddress)})
			serverInstanceOptions := ikev2InstanceOptions(C.TypeIKEv2Server, &serverOptions, reserveOpenVPNTCPPort(t))
			serverInstanceOptions.DNS = &option.DNSOptions{RawDNSOptions: option.RawDNSOptions{
				Servers: []option.DNSServerOptions{{Type: C.DNSTypeHosts, Tag: "hosts", Options: &option.HostsDNSServerOptions{Predefined: hosts}}},
			}}
			serverInstanceOptions.Route.Rules = append([]option.Rule{{
				Type: C.RuleTypeDefault,
				DefaultOptions: option.DefaultRule{
					RawDefaultRule: option.RawDefaultRule{Port: []uint16{53}},
					RuleAction:     option.RuleAction{Action: C.RuleActionTypeHijackDNS},
				},
			}}, serverInstanceOptions.Route.Rules...)
			proxyPort := reserveOpenVPNTCPPort(t)
			clientInstanceOptions := ikev2InstanceOptions(C.TypeIKEv2Client, &clientOptions, proxyPort)
			dnsServerOptions := testCase.dnsOptions
			dnsServerOptions.Endpoint = clientInstanceOptions.Endpoints[0].Tag
			clientInstanceOptions.DNS = &option.DNSOptions{RawDNSOptions: option.RawDNSOptions{
				Servers: []option.DNSServerOptions{{Type: C.DNSTypeIKEv2, Tag: "ikev2", Options: &dnsServerOptions}},
			}}
			startInstance(t, serverInstanceOptions)
			startInstance(t, clientInstanceOptions)
			echoPort := reserveOpenVPNEchoPort(t)
			closeEcho := startOpenVPNReadinessEcho(t, echoPort)
			defer closeEcho()
			waitForOpenVPNRemoteReady(t, proxyPort, ikev2ServerAddress, echoPort, time.Minute)
			for _, domain := range testCase.resolved {
				require.NoError(t, probeOpenVPNTCP(proxyPort, domain, echoPort), domain)
			}
			for _, domain := range testCase.unresolved {
				require.Error(t, probeOpenVPNTCP(proxyPort, domain, echoPort), domain)
			}
		})
	}
}

func TestIKEv2ServerRestart(t *testing.T) {
	t.Parallel()
	serverOptions := option.IKEv2ServerEndpointOptions{
		LocalID:      ikev2ServerID,
		PreSharedKey: ikev2PreSharedKey,
	}
	clientOptions := option.IKEv2ClientEndpointOptions{
		PreSharedKey: ikev2PreSharedKey,
	}
	setIKEv2Transport(t, &serverOptions, &clientOptions, netip.MustParseAddr("127.0.0.1"), "127.0.0.1")
	proxyPort := reserveOpenVPNTCPPort(t)
	serverInstance := startInstance(t, ikev2InstanceOptions(C.TypeIKEv2Server, &serverOptions, reserveOpenVPNTCPPort(t)))
	startInstance(t, ikev2InstanceOptions(C.TypeIKEv2Client, &clientOptions, proxyPort))
	waitForOpenVPNClientReady(t, proxyPort, reserveOpenVPNEchoPort(t), ikev2ServerAddress)
	require.NoError(t, serverInstance.Close())
	restartedServerOptions := serverOptions
	restartedServerOptions.Address = []netip.Prefix{netip.MustParsePrefix("10.8.1.1/24")}
	startInstance(t, ikev2InstanceOptions(C.TypeIKEv2Server, &restartedServerOptions, reserveOpenVPNTCPPort(t)))
	echoPort := reserveOpenVPNEchoPort(t)
	closeEcho := startOpenVPNReadinessEcho(t, echoPort)
	defer closeEcho()
	waitForOpenVPNRemoteReady(t, proxyPort, "10.8.1.1", echoPort, 15*time.Second)
}

func setIKEv2Transport(t *testing.T, serverOptions *option.IKEv2ServerEndpointOptions, clientOptions *option.IKEv2ClientEndpointOptions, listenAddress netip.Addr, server string) {
	t.Helper()
	serverOptions.Listen = common.Ptr(badoption.Addr(listenAddress))
	serverOptions.ListenPort = reserveOpenVPNUDPPort(t)
	serverOptions.NATTraversalPort = reserveOpenVPNUDPPort(t)
	serverOptions.TCPPort = reserveOpenVPNTCPPort(t)
	serverOptions.Address = ikev2ServerPrefix
	clientOptions.Server = server
	switch ikev2.Transport(clientOptions.Transport) {
	case ikev2.TransportTCP:
		clientOptions.ServerPort = serverOptions.TCPPort
	case ikev2.TransportUDPEncapsulation:
		clientOptions.ServerPort = serverOptions.NATTraversalPort
	default:
		clientOptions.ServerPort = serverOptions.ListenPort
		clientOptions.NATTraversalPort = serverOptions.NATTraversalPort
	}
}

func requireIKEv2Endpoint(t *testing.T, instance *box.Box, tag string) adapter.IKEv2Endpoint {
	t.Helper()
	endpoint, loaded := instance.Endpoint().Get(tag)
	require.True(t, loaded)
	ikev2Endpoint, supported := endpoint.(adapter.IKEv2Endpoint)
	require.True(t, supported)
	return ikev2Endpoint
}

func waitForIKEv2Status(t *testing.T, endpoint adapter.IKEv2Endpoint, timeout time.Duration, predicate func(status adapter.IKEv2Status) bool) adapter.IKEv2Status {
	t.Helper()
	timeoutChannel := time.After(timeout)
	for {
		statusUpdated := endpoint.StatusUpdated()
		status := endpoint.IKEv2Status()
		if predicate(status) {
			return status
		}
		select {
		case <-statusUpdated:
		case <-timeoutChannel:
			t.Fatalf("timed out waiting for IKEv2 endpoint status, last state %q, error %q, last error %q", status.State, status.Error, status.LastError)
		}
	}
}

func requireIKEv2DialError(t *testing.T, clientEndpoint adapter.Endpoint, target error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := clientEndpoint.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddrHostPort(ikev2ServerAddress, 80))
	require.ErrorIs(t, err, target)
}

func readIKEv2PEMLines(t *testing.T, path string) []string {
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return strings.Split(strings.TrimSpace(string(content)), "\n")
}

func ikev2InstanceOptions(endpointType string, endpointOptions any, proxyPort uint16) option.Options {
	return option.Options{
		Endpoints: []option.Endpoint{
			{
				Type:    endpointType,
				Tag:     "ikev2",
				Options: endpointOptions,
			},
		},
		Inbounds: []option.Inbound{
			{
				Type: C.TypeSOCKS,
				Tag:  "socks-in",
				Options: &option.SocksInboundOptions{
					ListenOptions: option.ListenOptions{
						Listen:     common.Ptr(badoption.Addr(netip.MustParseAddr("127.0.0.1"))),
						ListenPort: proxyPort,
					},
				},
			},
		},
		Outbounds: []option.Outbound{
			{
				Type: C.TypeDirect,
				Tag:  "direct",
			},
		},
		Route: &option.RouteOptions{
			Rules: []option.Rule{
				{
					Type: C.RuleTypeDefault,
					DefaultOptions: option.DefaultRule{
						RawDefaultRule: option.RawDefaultRule{
							Inbound: []string{"socks-in"},
						},
						RuleAction: option.RuleAction{
							Action: C.RuleActionTypeRoute,
							RouteOptions: option.RouteActionOptions{
								Outbound: "ikev2",
							},
						},
					},
				},
				{
					Type: C.RuleTypeDefault,
					DefaultOptions: option.DefaultRule{
						RawDefaultRule: option.RawDefaultRule{
							Inbound: []string{"ikev2"},
						},
						RuleAction: option.RuleAction{
							Action: C.RuleActionTypeRoute,
							RouteOptions: option.RouteActionOptions{
								Outbound: "direct",
							},
						},
					},
				},
			},
		},
	}
}
