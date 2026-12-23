package option

import "github.com/sagernet/sing/common/json/badoption"

type TailcatDERPOptions struct {
	DERPMapURL  string                                `json:"derp_map_url,omitempty"`
	DERPRegion  int                                   `json:"derp_region,omitempty"`
	DERPServers badoption.Listable[DERPServerOptions] `json:"derp_servers,omitempty"`
	HTTPClient  *HTTPClientOptions                    `json:"http_client,omitempty"`
}

type TailcatUser struct {
	Name      string `json:"name,omitempty"`
	PublicKey string `json:"public_key"`
}

type TailcatInboundOptions struct {
	PrivateKey   string        `json:"private_key"`
	PreSharedKey string        `json:"pre_shared_key,omitempty"`
	Users        []TailcatUser `json:"users,omitempty"`
	TailcatDERPOptions
	DialerOptions
}

type TailcatOutboundOptions struct {
	PrivateKey      string `json:"private_key,omitempty"`
	ServerPublicKey string `json:"server_public_key"`
	ServerDiscoKey  string `json:"server_disco_key"`
	PreSharedKey    string `json:"pre_shared_key,omitempty"`
	TailcatDERPOptions
	DialerOptions
}
