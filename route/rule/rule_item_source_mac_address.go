package rule

import (
	"net"
	"strings"

	"github.com/sagernet/sing-box/adapter"
)

var _ RuleItem = (*SourceMACAddressItem)(nil)

type SourceMACAddressItem struct {
	addresses  []string
	addressMap map[string]bool
}

func NewSourceMACAddressItem(addressList []string) *SourceMACAddressItem {
	return &SourceMACAddressItem{
		addresses:  addressList,
		addressMap: newMACAddressMap(addressList),
	}
}

func newMACAddressMap(addressList []string) map[string]bool {
	addressMap := make(map[string]bool, len(addressList))
	for _, address := range addressList {
		parsed, err := net.ParseMAC(address)
		if err == nil {
			address = parsed.String()
		}
		addressMap[address] = true
	}
	return addressMap
}

func (r *SourceMACAddressItem) Match(metadata *adapter.InboundContext) bool {
	if metadata.SourceMACAddress == nil {
		return false
	}
	return r.addressMap[metadata.SourceMACAddress.String()]
}

func (r *SourceMACAddressItem) String() string {
	var description string
	if len(r.addresses) == 1 {
		description = "source_mac_address=" + r.addresses[0]
	} else {
		description = "source_mac_address=[" + strings.Join(r.addresses, " ") + "]"
	}
	return description
}
