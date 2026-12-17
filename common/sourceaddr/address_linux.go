package sourceaddr

import (
	"os"
	"strconv"
	"strings"

	"github.com/sagernet/netlink"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"

	"golang.org/x/sys/unix"
)

func systemAddresses(interfaces []control.Interface) ([]address, error) {
	addrs, err := netlink.AddrList(nil, netlink.FAMILY_ALL)
	if err != nil {
		if C.IsAndroid && E.IsMulti(err, unix.EPERM, unix.EACCES) {
			return interfaceAddresses(interfaces), nil
		}
		return nil, err
	}
	interfaceNames := make(map[int]string, len(interfaces))
	for _, iif := range interfaces {
		interfaceNames[iif.Index] = iif.Name
	}
	temporary := make(map[int]bool)
	addresses := make([]address, 0, len(addrs))
	for _, addr := range addrs {
		if addr.Flags&(unix.IFA_F_TENTATIVE|unix.IFA_F_DADFAILED|unix.IFA_F_DEPRECATED) != 0 || addr.PreferedLft == 0 {
			continue
		}
		name, loaded := interfaceNames[addr.LinkIndex]
		if !loaded {
			continue
		}
		ip := M.AddrFromIP(addr.IP)
		preferred := addr.Flags&unix.IFA_F_SECONDARY == 0
		if ip.Is6() {
			preferTemporary, loaded := temporary[addr.LinkIndex]
			if !loaded {
				value, _ := os.ReadFile("/proc/sys/net/ipv6/conf/" + name + "/use_tempaddr")
				mode, _ := strconv.Atoi(strings.TrimSpace(string(value)))
				preferTemporary = mode > 1
				temporary[addr.LinkIndex] = preferTemporary
			}
			preferred = (addr.Flags&unix.IFA_F_TEMPORARY != 0) == preferTemporary
		}
		addresses = append(addresses, address{
			addr:          ip,
			interfaceName: name,
			preferred:     preferred,
			lifetime:      uint32(addr.PreferedLft),
		})
	}
	return addresses, nil
}
