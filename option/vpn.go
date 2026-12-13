package option

import (
	"net/netip"
	"slices"

	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json/badoption"
)

type VPNServerUser struct {
	Username string                           `json:"username"`
	Password string                           `json:"password"`
	Address  badoption.Listable[netip.Prefix] `json:"address,omitempty"`
}

func BuildVPNAddressPools(users []VPNServerUser, addresses []netip.Prefix) (map[string][]netip.Prefix, error) {
	var pools map[string][]netip.Prefix
	var prefixes []netip.Prefix
	for userIndex, user := range users {
		if len(user.Address) == 0 {
			continue
		}
		if user.Username == "" {
			return nil, E.New("users[", userIndex, "].address requires a username")
		}
		if previous, loaded := pools[user.Username]; loaded {
			if !slices.Equal(previous, user.Address) {
				return nil, E.New("users[", userIndex, "].address conflicts with another entry for the same username")
			}
			continue
		}
		for prefixIndex, prefix := range user.Address {
			if !prefix.IsValid() || prefix != prefix.Masked() {
				return nil, E.New("users[", userIndex, "].address[", prefixIndex, "]: expected a network prefix, got ", prefix)
			}
			if !slices.ContainsFunc(addresses, func(address netip.Prefix) bool {
				return address.Bits() <= prefix.Bits() && address.Contains(prefix.Addr())
			}) {
				return nil, E.New("users[", userIndex, "].address[", prefixIndex, "]: ", prefix, " is outside the server address pools")
			}
		}
		if pools == nil {
			pools = make(map[string][]netip.Prefix)
		}
		pools[user.Username] = user.Address
		prefixes = append(prefixes, user.Address...)
	}
	slices.SortFunc(prefixes, netip.Prefix.Compare)
	for index := 1; index < len(prefixes); index++ {
		if prefixes[index-1].Overlaps(prefixes[index]) {
			return nil, E.New("overlapping user address pools: ", prefixes[index-1], " and ", prefixes[index])
		}
	}
	return pools, nil
}
