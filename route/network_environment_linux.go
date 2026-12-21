package route

import (
	"net"
	"net/netip"
	"slices"

	"github.com/sagernet/netlink"
)

func systemNeighborHardwareAddresses(interfaceIndex int, addresses []netip.Addr) map[netip.Addr]net.HardwareAddr {
	neighbors, err := netlink.NeighList(interfaceIndex, netlink.FAMILY_ALL)
	if err != nil {
		return nil
	}
	hardwareAddresses := make(map[netip.Addr]net.HardwareAddr)
	for _, neighbor := range neighbors {
		if neighbor.State&(netlink.NUD_INCOMPLETE|netlink.NUD_FAILED) != 0 {
			continue
		}
		if len(neighbor.HardwareAddr) == 0 {
			continue
		}
		neighborAddress, valid := netip.AddrFromSlice(neighbor.IP)
		if !valid {
			continue
		}
		neighborAddress = neighborAddress.Unmap()
		if !slices.Contains(addresses, neighborAddress) {
			continue
		}
		hardwareAddresses[neighborAddress] = neighbor.HardwareAddr
	}
	return hardwareAddresses
}
