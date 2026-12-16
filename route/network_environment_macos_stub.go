//go:build darwin && (ios || !cgo)

package route

import (
	"net"
	"net/netip"
)

func systemGatewayMACAddress(interfaceIndex int, gateway netip.Addr) net.HardwareAddr {
	return nil
}
