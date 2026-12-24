package option

import "github.com/sagernet/sing/common/json/badoption"

type NetBirdEndpointOptions struct {
	DialerOptions
	System          bool                       `json:"system,omitempty"`
	Name            string                     `json:"name,omitempty"`
	MTU             uint32                     `json:"mtu,omitempty"`
	UDPMapping      UDPNATBehavior             `json:"udp_mapping,omitempty"`
	UDPFiltering    UDPNATBehavior             `json:"udp_filtering,omitempty"`
	UDPNATMax       uint32                     `json:"udp_nat_max,omitempty"`
	StateDirectory  string                     `json:"state_directory,omitempty"`
	ManagementURL   string                     `json:"management_url,omitempty"`
	SetupKey        string                     `json:"setup_key,omitempty"`
	Hostname        string                     `json:"hostname,omitempty"`
	ExtraDNSLabels  badoption.Listable[string] `json:"extra_dns_labels,omitempty"`
	PreSharedKey    string                     `json:"pre_shared_key,omitempty"`
	PostQuantum     string                     `json:"post_quantum,omitempty" enum:"preferred,required"`
	ListenPort      uint16                     `json:"listen_port,omitempty"`
	ExitNode        string                     `json:"exit_node,omitempty"`
	RelayDialer     *DialerOptions             `json:"relay_dialer,omitempty"`
	WireGuardDialer *DialerOptions             `json:"wireguard_dialer,omitempty"`
	UDPTimeout      badoption.Duration         `json:"udp_timeout,omitempty"`
	OnDemand        bool                       `json:"on_demand,omitempty"`
}

type NetBirdDNSServerOptions struct {
	Endpoint               string `json:"endpoint,omitempty"`
	AcceptDefaultResolvers bool   `json:"accept_default_resolvers,omitempty"`
	AcceptSearchDomain     bool   `json:"accept_search_domain,omitempty"`
}
