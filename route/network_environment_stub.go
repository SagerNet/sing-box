//go:build !darwin && !linux && !windows

package route

import (
	"net"
	"net/netip"
)

func systemNeighborHardwareAddresses(interfaceIndex int, addresses []netip.Addr) map[netip.Addr]net.HardwareAddr {
	return nil
}
