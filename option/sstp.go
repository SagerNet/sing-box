package option

import (
	"net/netip"

	"github.com/sagernet/sing/common/json/badoption"
)

type SSTPEndpointOptions struct {
	System       bool                       `json:"system,omitempty"`
	Name         string                     `json:"name,omitempty"`
	MTU          uint32                     `json:"mtu,omitempty"`
	UDPMapping   UDPNATBehavior             `json:"udp_mapping,omitempty"`
	UDPFiltering UDPNATBehavior             `json:"udp_filtering,omitempty"`
	UDPNATMax    uint32                     `json:"udp_nat_max,omitempty"`
	AuthMethods  badoption.Listable[string] `json:"auth_methods,omitempty" enum:"mschapv2,eap-mschapv2,peap,mschap,chap,pap,eap-tls,eap-md5"`
	MPPE         bool                       `json:"mppe,omitempty"`
}

type SSTPClientEndpointOptions struct {
	DialerOptions
	ServerOptions
	SSTPEndpointOptions
	OutboundTLSOptionsContainer
	Host       string                   `json:"host,omitempty"`
	Username   string                   `json:"username,omitempty"`
	Password   string                   `json:"password,omitempty"`
	Identity   string                   `json:"identity,omitempty"`
	EAPTLS     *SSTPClientEAPTLSOptions `json:"eap_tls,omitempty"`
	UDPTimeout badoption.Duration       `json:"udp_timeout,omitempty"`
	OnDemand   bool                     `json:"on_demand,omitempty"`
}

type SSTPClientEAPTLSOptions struct {
	ServerName            string                     `json:"server_name,omitempty"`
	Insecure              bool                       `json:"insecure,omitempty"`
	Certificate           badoption.Listable[string] `json:"certificate,omitempty"`
	CertificatePath       string                     `json:"certificate_path,omitempty"`
	ClientCertificate     badoption.Listable[string] `json:"client_certificate,omitempty"`
	ClientCertificatePath string                     `json:"client_certificate_path,omitempty"`
	ClientKey             badoption.Listable[string] `json:"client_key,omitempty"`
	ClientKeyPath         string                     `json:"client_key_path,omitempty"`
}

type SSTPServerEndpointOptions struct {
	ListenOptions
	SSTPEndpointOptions
	InboundTLSOptionsContainer
	Address         badoption.Listable[netip.Prefix] `json:"address"`
	AdvertiseRoutes []netip.Prefix                   `json:"advertise_routes,omitempty"`
	Users           []VPNServerUser                  `json:"users,omitempty"`
	DNS             badoption.Listable[netip.Addr]   `json:"dns,omitempty"`
	SearchDomains   badoption.Listable[string]       `json:"search_domains,omitempty"`
	WINS            badoption.Listable[netip.Addr]   `json:"wins,omitempty"`
	EAPTLS          *SSTPServerEAPTLSOptions         `json:"eap_tls,omitempty"`
}

type SSTPServerEAPTLSOptions struct {
	ClientCertificate     badoption.Listable[string] `json:"client_certificate,omitempty"`
	ClientCertificatePath badoption.Listable[string] `json:"client_certificate_path,omitempty"`
}

type SSTPDNSServerOptions struct {
	Endpoint               string `json:"endpoint"`
	AcceptDefaultResolvers bool   `json:"accept_default_resolvers,omitempty"`
	AcceptSearchDomain     bool   `json:"accept_search_domain,omitempty"`
}
