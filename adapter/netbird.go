package adapter

import "context"

const (
	NetBirdExitDefault  = "default"
	NetBirdExitDisabled = "disabled"
	NetBirdExitNetwork  = "network"
	NetBirdExitPeer     = "peer"
)

type NetBirdEndpoint interface {
	SubscribeNetBirdStatus(ctx context.Context, fn func(*NetBirdStatus) error) error
	StartNetBirdPing(ctx context.Context, publicKey string, fn func(*NetBirdPingResult) error) error
	SetNetBirdExitNode(ctx context.Context, selection NetBirdExitSelection) error
	SetNetBirdNetworks(ctx context.Context, networkIDs []string, enabled bool) error
	Login(ctx context.Context) error
	Logout(ctx context.Context) error
}

type NetBirdPingResult struct {
	LatencyMs   float64
	IsDirect    bool
	Endpoint    string
	RelayServer string
	Error       string
}

type NetBirdStatus struct {
	VPN        VPNStatus
	Registered bool
	Self       *NetBirdPeer
	Peers      []*NetBirdPeer
	ExitNode   NetBirdExitStatus
	ExitNodes  []*NetBirdNetwork
	Networks   []*NetBirdNetwork
}

type NetBirdPeer struct {
	PublicKey      string
	HostName       string
	FQDN           string
	AgentVersion   string
	NetBirdIPs     []string
	Connection     string
	Relayed        bool
	Endpoint       string
	RelayServer    string
	Expired        bool
	ExitNode       bool
	ExitNodeOption bool
	RxBytes        int64
	TxBytes        int64
}

type NetBirdExitSelection struct {
	Mode      string
	NetworkID string
	PublicKey string
}

type NetBirdExitStatus struct {
	Selection       NetBirdExitSelection
	DefaultExitNode string
	IPv4            *NetBirdActiveExitNode
	IPv6            *NetBirdActiveExitNode
	Error           string
}

type NetBirdActiveExitNode struct {
	NetworkID string
	PublicKey string
}

type NetBirdNetwork struct {
	ID      string
	Enabled bool
	Routes  []*NetBirdNetworkRoute
}

type NetBirdNetworkRoute struct {
	Prefix     string
	Domains    []string
	Addresses  []string
	Peers      []string
	ActivePeer string
}
