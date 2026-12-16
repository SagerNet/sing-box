package rule

import (
	"slices"
	"strings"

	"github.com/sagernet/sing-box/adapter"
)

var _ RuleItem = (*GatewayMACAddressItem)(nil)

type GatewayMACAddressItem struct {
	networkManager adapter.NetworkManager
	addresses      []string
	addressMap     map[string]bool
}

func NewGatewayMACAddressItem(networkManager adapter.NetworkManager, addressList []string) *GatewayMACAddressItem {
	return &GatewayMACAddressItem{
		networkManager: networkManager,
		addresses:      addressList,
		addressMap:     newMACAddressMap(addressList),
	}
}

func (r *GatewayMACAddressItem) Match(metadata *adapter.InboundContext) bool {
	return slices.ContainsFunc(r.networkManager.GatewayMACAddresses(), func(address string) bool {
		return r.addressMap[address]
	})
}

func (r *GatewayMACAddressItem) String() string {
	if len(r.addresses) == 1 {
		return "gateway_mac_address=" + r.addresses[0]
	}
	return "gateway_mac_address=[" + strings.Join(r.addresses, " ") + "]"
}
