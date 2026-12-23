package option

import (
	"context"
	"net/netip"
	"net/url"
	"reflect"

	"github.com/sagernet/sing-box/schema"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/json/badjson"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
)

type TailscaleEndpointOptions struct {
	DialerOptions
	StateDirectory             string                                `json:"state_directory,omitempty"`
	AuthKey                    string                                `json:"auth_key,omitempty"`
	ControlURL                 string                                `json:"control_url,omitempty"`
	Ephemeral                  bool                                  `json:"ephemeral,omitempty"`
	Hostname                   string                                `json:"hostname,omitempty"`
	AcceptRoutes               bool                                  `json:"accept_routes,omitempty"`
	ExitNode                   string                                `json:"exit_node,omitempty"`
	ExitNodeAllowLANAccess     bool                                  `json:"exit_node_allow_lan_access,omitempty"`
	AdvertiseRoutes            badoption.Listable[netip.Prefix]      `json:"advertise_routes,omitempty"`
	AdvertiseExitNode          bool                                  `json:"advertise_exit_node,omitempty"`
	AdvertiseTags              LegacyListable[string]                `json:"advertise_tags,omitempty"`
	DERPDialer                 *DialerOptions                        `json:"derp_dialer,omitempty"`
	DERPRegion                 int                                   `json:"derp_region,omitempty"`
	DERPServers                badoption.Listable[DERPServerOptions] `json:"derp_servers,omitempty"`
	DisableControlDERPServers  bool                                  `json:"disable_control_derp_servers,omitempty"`
	WireGuardDialer            *DialerOptions                        `json:"wireguard_dialer,omitempty"`
	ListenPort                 uint16                                `json:"listen_port,omitempty"`
	RelayServerPort            *uint16                               `json:"relay_server_port,omitempty"`
	RelayServerStaticEndpoints []netip.AddrPort                      `json:"relay_server_static_endpoints,omitempty"`
	SystemInterface            bool                                  `json:"system_interface,omitempty"`
	SystemInterfaceName        string                                `json:"system_interface_name,omitempty"`
	SystemInterfaceMTU         uint32                                `json:"system_interface_mtu,omitempty"`
	UDPTimeout                 UDPTimeoutCompat                      `json:"udp_timeout,omitempty"`
	SSHServer                  *TailscaleSSHServerOptions            `json:"ssh_server,omitempty"`
	TaildropDirectory          string                                `json:"taildrop_directory,omitempty"`
	OnDemand                   bool                                  `json:"on_demand,omitempty"`
}

type _TailscaleSSHServerOptions struct {
	Enabled           bool `json:"enabled,omitempty"`
	DisablePTY        bool `json:"disable_pty,omitempty"`
	DisableSFTP       bool `json:"disable_sftp,omitempty"`
	DisableForwarding bool `json:"disable_forwarding,omitempty"`
}

type TailscaleSSHServerOptions _TailscaleSSHServerOptions

func (o TailscaleSSHServerOptions) MarshalJSON() ([]byte, error) {
	if !o.DisablePTY && !o.DisableSFTP && !o.DisableForwarding {
		return json.Marshal(o.Enabled)
	}
	return json.Marshal(_TailscaleSSHServerOptions(o))
}

func (o *TailscaleSSHServerOptions) UnmarshalJSON(bytes []byte) error {
	err := json.Unmarshal(bytes, &o.Enabled)
	if err == nil {
		return nil
	}
	return json.UnmarshalDisallowUnknownFields(bytes, (*_TailscaleSSHServerOptions)(o))
}

func (o TailscaleSSHServerOptions) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	objectForm := schema.StrictObject()
	err := builder.FlattenStruct(objectForm, reflect.TypeFor[TailscaleSSHServerOptions]())
	if err != nil {
		return nil, err
	}
	return schema.AnyOf(schema.BooleanNode(), objectForm), nil
}

type TailscaleDNSServerOptions struct {
	Endpoint               string `json:"endpoint,omitempty"`
	AcceptDefaultResolvers bool   `json:"accept_default_resolvers,omitempty"`
	AcceptSearchDomain     bool   `json:"accept_search_domain,omitempty"`
}

type TailscaleCertificateProviderOptions struct {
	Endpoint string `json:"endpoint,omitempty"`
}

type DERPServiceOptions struct {
	ListenOptions
	InboundTLSOptionsContainer
	ConfigPath           string                                          `json:"config_path,omitempty"`
	VerifyClientEndpoint badoption.Listable[string]                      `json:"verify_client_endpoint,omitempty"`
	VerifyClientURL      badoption.Listable[*DERPVerifyClientURLOptions] `json:"verify_client_url,omitempty"`
	VerifyClientInbound  badoption.Listable[string]                      `json:"verify_client_inbound,omitempty"`
	VerifyClientKey      badoption.Listable[string]                      `json:"verify_client_key,omitempty"`
	Home                 string                                          `json:"home,omitempty"`
	MeshWith             badoption.Listable[*DERPMeshOptions]            `json:"mesh_with,omitempty"`
	MeshPSK              string                                          `json:"mesh_psk,omitempty"`
	MeshPSKFile          string                                          `json:"mesh_psk_file,omitempty"`
	STUN                 *DERPSTUNListenOptions                          `json:"stun,omitempty"`
}

type _DERPVerifyClientURLBase struct {
	URL string `json:"url,omitempty"`
}

type _DERPVerifyClientURLOptions struct {
	_DERPVerifyClientURLBase
	HTTPClientOptions
}

type DERPVerifyClientURLOptions _DERPVerifyClientURLOptions

func (d DERPVerifyClientURLOptions) ServerIsDomain() bool {
	verifyURL, err := url.Parse(d.URL)
	if err != nil {
		return false
	}
	return M.ParseSocksaddr(verifyURL.Hostname()).IsDomain()
}

func (d DERPVerifyClientURLOptions) MarshalJSON() ([]byte, error) {
	if d.URL != "" && d.HTTPClientOptions.IsEmpty() {
		return json.Marshal(d.URL)
	}
	return badjson.MarshallObjects(d._DERPVerifyClientURLBase, HTTPClient(d.HTTPClientOptions))
}

func (d *DERPVerifyClientURLOptions) UnmarshalJSON(bytes []byte) error {
	var stringValue string
	err := json.Unmarshal(bytes, &stringValue)
	if err == nil {
		*d = DERPVerifyClientURLOptions{
			_DERPVerifyClientURLBase: _DERPVerifyClientURLBase{URL: stringValue},
		}
		return nil
	}
	err = json.Unmarshal(bytes, &d._DERPVerifyClientURLBase)
	if err != nil {
		return err
	}
	var client HTTPClient
	err = badjson.UnmarshallExcluded(bytes, &d._DERPVerifyClientURLBase, &client)
	if err != nil {
		return err
	}
	d.HTTPClientOptions = HTTPClientOptions(client)
	return nil
}

func (d DERPVerifyClientURLOptions) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	objectForm, err := describeHTTPClientObject(builder)
	if err != nil {
		return nil, err
	}
	objectForm.Properties.Put("url", schema.StringNode())
	return schema.AnyOf(schema.StringNode(), objectForm), nil
}

type _DERPServerOptions struct {
	ServerOptions
	STUNPort uint16 `json:"stun_port,omitempty"`
	OutboundTLSOptionsContainer
}

type DERPServerOptions _DERPServerOptions

func (o DERPServerOptions) MarshalJSON() ([]byte, error) {
	if o == (DERPServerOptions{ServerOptions: ServerOptions{Server: o.Server}}) {
		return json.Marshal(o.Server)
	}
	return json.Marshal(_DERPServerOptions(o))
}

func (o *DERPServerOptions) UnmarshalJSONContext(ctx context.Context, content []byte) error {
	var server string
	err := json.Unmarshal(content, &server)
	if err == nil {
		*o = DERPServerOptions{ServerOptions: ServerOptions{Server: server}}
		return nil
	}
	return json.UnmarshalContextDisallowUnknownFields(ctx, content, (*_DERPServerOptions)(o))
}

func (o DERPServerOptions) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	objectForm := schema.StrictObject()
	err := builder.FlattenStruct(objectForm, reflect.TypeFor[DERPServerOptions]())
	if err != nil {
		return nil, err
	}
	return schema.AnyOf(schema.StringNode(), objectForm), nil
}

type DERPMeshOptions struct {
	ServerOptions
	Host string `json:"host,omitempty"`
	OutboundTLSOptionsContainer
	DialerOptions
}

type _DERPSTUNListenOptions struct {
	Enabled bool `json:"enabled,omitempty"`
	ListenOptions
}

type DERPSTUNListenOptions _DERPSTUNListenOptions

func (d DERPSTUNListenOptions) MarshalJSON() ([]byte, error) {
	if d.Enabled && d.ListenPort != 0 && d.ListenOptions == (ListenOptions{ListenPort: d.ListenPort}) {
		return json.Marshal(d.ListenPort)
	}
	return json.Marshal(_DERPSTUNListenOptions(d))
}

func (d *DERPSTUNListenOptions) UnmarshalJSON(bytes []byte) error {
	var portValue uint16
	err := json.Unmarshal(bytes, &portValue)
	if err == nil {
		d.Enabled = true
		d.ListenPort = portValue
		return nil
	}
	return json.Unmarshal(bytes, (*_DERPSTUNListenOptions)(d))
}

func (d DERPSTUNListenOptions) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	objectForm := schema.StrictObject()
	err := builder.FlattenStruct(objectForm, reflect.TypeFor[DERPSTUNListenOptions]())
	if err != nil {
		return nil, err
	}
	return schema.AnyOf(schema.UnsignedNode(16), objectForm), nil
}
