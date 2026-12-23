package option

import (
	"net/netip"

	"github.com/sagernet/sing/common/json/badoption"
)

type IKEv2EndpointOptions struct {
	System       bool           `json:"system,omitempty"`
	Name         string         `json:"name,omitempty"`
	MTU          uint32         `json:"mtu,omitempty"`
	UDPMapping   UDPNATBehavior `json:"udp_mapping,omitempty"`
	UDPFiltering UDPNATBehavior `json:"udp_filtering,omitempty"`
	UDPNATMax    uint32         `json:"udp_nat_max,omitempty"`
}

type IKEv2ProtocolOptions struct {
	IKEProposals  badoption.Listable[string] `json:"ike_proposals,omitempty"`
	ESPProposals  badoption.Listable[string] `json:"esp_proposals,omitempty"`
	PostQuantum   string                     `json:"post_quantum,omitempty" enum:"preferred,required"`
	DPDInterval   badoption.Duration         `json:"dpd_interval,omitempty"`
	IKELifetime   badoption.Duration         `json:"ike_lifetime,omitempty"`
	ChildLifetime badoption.Duration         `json:"child_lifetime,omitempty"`
}

type IKEv2ClientEndpointOptions struct {
	DialerOptions
	ServerOptions
	IKEv2EndpointOptions
	IKEv2ProtocolOptions
	Transport             string                     `json:"transport,omitempty" enum:"udp,udp_encapsulation,tcp"`
	NATTraversalPort      uint16                     `json:"nat_traversal_port,omitempty"`
	TCPFallback           bool                       `json:"tcp_fallback,omitempty"`
	TCPFallbackPort       uint16                     `json:"tcp_fallback_port,omitempty"`
	LocalID               string                     `json:"local_id,omitempty"`
	RemoteID              string                     `json:"remote_id,omitempty"`
	Certificate           badoption.Listable[string] `json:"certificate,omitempty"`
	CertificatePath       string                     `json:"certificate_path,omitempty"`
	PreSharedKey          string                     `json:"pre_shared_key,omitempty"`
	Username              string                     `json:"username,omitempty"`
	Password              string                     `json:"password,omitempty"`
	ClientCertificate     badoption.Listable[string] `json:"client_certificate,omitempty"`
	ClientCertificatePath string                     `json:"client_certificate_path,omitempty"`
	ClientKey             badoption.Listable[string] `json:"client_key,omitempty"`
	ClientKeyPath         string                     `json:"client_key_path,omitempty"`
	EAPTLS                *IKEv2ClientEAPTLSOptions  `json:"eap_tls,omitempty"`
	UDPTimeout            badoption.Duration         `json:"udp_timeout,omitempty"`
	OnDemand              bool                       `json:"on_demand,omitempty"`
}

type IKEv2ClientEAPTLSOptions struct {
	Identity              string                     `json:"identity,omitempty"`
	ServerName            string                     `json:"server_name,omitempty"`
	Certificate           badoption.Listable[string] `json:"certificate,omitempty"`
	CertificatePath       string                     `json:"certificate_path,omitempty"`
	ClientCertificate     badoption.Listable[string] `json:"client_certificate,omitempty"`
	ClientCertificatePath string                     `json:"client_certificate_path,omitempty"`
	ClientKey             badoption.Listable[string] `json:"client_key,omitempty"`
	ClientKeyPath         string                     `json:"client_key_path,omitempty"`
}

type IKEv2ServerEndpointOptions struct {
	ListenOptions
	IKEv2EndpointOptions
	IKEv2ProtocolOptions
	NATTraversalPort      uint16                           `json:"nat_traversal_port,omitempty"`
	TCPEncapsulation      bool                             `json:"tcp_encapsulation,omitempty"`
	TCPPort               uint16                           `json:"tcp_port,omitempty"`
	LocalID               string                           `json:"local_id,omitempty"`
	Certificate           badoption.Listable[string]       `json:"certificate,omitempty"`
	CertificatePath       string                           `json:"certificate_path,omitempty"`
	Key                   badoption.Listable[string]       `json:"key,omitempty"`
	KeyPath               string                           `json:"key_path,omitempty"`
	CertificateProvider   *CertificateProviderOptions      `json:"certificate_provider,omitempty"`
	PreSharedKey          string                           `json:"pre_shared_key,omitempty"`
	Users                 []VPNServerUser                  `json:"users,omitempty"`
	ClientCertificate     badoption.Listable[string]       `json:"client_certificate,omitempty"`
	ClientCertificatePath string                           `json:"client_certificate_path,omitempty"`
	EAPTLS                *IKEv2ServerEAPTLSOptions        `json:"eap_tls,omitempty"`
	Address               badoption.Listable[netip.Prefix] `json:"address"`
	AdvertiseRoutes       badoption.Listable[netip.Prefix] `json:"advertise_routes,omitempty"`
	DNS                   badoption.Listable[netip.Addr]   `json:"dns,omitempty"`
	SplitDNSDomains       badoption.Listable[string]       `json:"split_dns_domains,omitempty"`
}

type IKEv2ServerEAPTLSOptions struct {
	ClientCertificate     badoption.Listable[string] `json:"client_certificate,omitempty"`
	ClientCertificatePath string                     `json:"client_certificate_path,omitempty"`
}

type IKEv2DNSServerOptions struct {
	Endpoint               string `json:"endpoint,omitempty"`
	AcceptDefaultResolvers bool   `json:"accept_default_resolvers,omitempty"`
	AcceptSearchDomain     bool   `json:"accept_search_domain,omitempty"`
}
