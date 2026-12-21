package option

import (
	"context"
	"net/netip"

	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/json/badoption"
)

type WireGuardEndpointOptions struct {
	System       bool                             `json:"system,omitempty"`
	Name         string                           `json:"name,omitempty"`
	MTU          uint32                           `json:"mtu,omitempty"`
	Address      badoption.Listable[netip.Prefix] `json:"address"`
	PrivateKey   string                           `json:"private_key"`
	ListenPort   uint16                           `json:"listen_port,omitempty"`
	Peers        []WireGuardPeer                  `json:"peers,omitempty"`
	UDPTimeout   badoption.Duration               `json:"udp_timeout,omitempty"`
	UDPMapping   UDPNATBehavior                   `json:"udp_mapping,omitempty"`
	UDPFiltering UDPNATBehavior                   `json:"udp_filtering,omitempty"`
	UDPNATMax    uint32                           `json:"udp_nat_max,omitempty"`
	Workers      int                              `json:"workers,omitempty"`
	OnDemand     bool                             `json:"on_demand,omitempty"`
	DialerOptions
}

type WireGuardPeer struct {
	Tag                         string                       `json:"tag,omitempty"`
	Address                     string                       `json:"address,omitempty"`
	Port                        uint16                       `json:"port,omitempty"`
	PublicKey                   string                       `json:"public_key,omitempty"`
	PreSharedKey                string                       `json:"pre_shared_key,omitempty"`
	AllowedIPs                  LegacyListable[netip.Prefix] `json:"allowed_ips,omitempty"`
	PersistentKeepaliveInterval uint16                       `json:"persistent_keepalive_interval,omitempty"`
	Reserved                    []uint8                      `json:"reserved,omitempty"`
}

// badjson removes empty arrays, but an explicit allowed_ips must never enable peer selection.
func (o *WireGuardEndpointOptions) checkPeerFields(ctx context.Context, content []byte) error {
	var fields struct {
		Peers []struct {
			Tag        json.RawMessage `json:"tag"`
			AllowedIPs json.RawMessage `json:"allowed_ips"`
		} `json:"peers"`
	}
	err := json.UnmarshalContext(ctx, content, &fields)
	if err != nil {
		return err
	}
	if len(fields.Peers) != len(o.Peers) {
		return E.New("invalid WireGuard peer list")
	}
	for i, peer := range fields.Peers {
		if len(peer.AllowedIPs) > 0 && len(o.Peers[i].AllowedIPs) == 0 {
			return E.New("missing allowed ips for peer ", i)
		}
		if len(peer.Tag) > 0 && o.Peers[i].Tag == "" {
			return E.New("empty tag for peer ", i)
		}
	}
	return nil
}
