//go:build linux || darwin

package libbox

import (
	"net"
	"net/netip"
)

func tableToEntries(table map[netip.Addr]net.HardwareAddr) []NeighborEntry {
	entries := make([]NeighborEntry, 0, len(table))
	for address, mac := range table {
		entries = append(entries, NeighborEntry{
			Address:    address.String(),
			MacAddress: mac.String(),
		})
	}
	return entries
}
