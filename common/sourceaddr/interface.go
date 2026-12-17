//go:build !darwin && !windows

package sourceaddr

import "github.com/sagernet/sing/common/control"

func interfaceAddresses(interfaces []control.Interface) []address {
	var addresses []address
	for _, iif := range interfaces {
		for _, prefix := range iif.Addresses {
			addresses = append(addresses, address{addr: prefix.Addr(), interfaceName: iif.Name})
		}
	}
	return addresses
}
