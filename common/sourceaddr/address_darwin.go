package sourceaddr

import (
	"time"
	"unsafe"

	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"

	"golang.org/x/sys/unix"
)

const (
	siocgifaflagIn6     = 0xc1206949
	siocgifalifetimeIn6 = 0xc1206951

	in6IFFAnycast    = 0x0001
	in6IFFTentative  = 0x0002
	in6IFFDuplicated = 0x0004
	in6IFFDetached   = 0x0008
	in6IFFDeprecated = 0x0010
	in6IFFTemporary  = 0x0080
	in6IFFOptimistic = 0x0200
	in6IFFCLAT46     = 0x1000
)

type in6Ifreq struct {
	name [unix.IFNAMSIZ]byte
	addr unix.RawSockaddrInet6
	_    [288 - unix.IFNAMSIZ - unix.SizeofSockaddrInet6]byte
}

type in6AddrLifetime struct {
	_         int64
	preferred int64
	_         uint32
	pltime    uint32
}

//go:linkname unixIoctlPtr golang.org/x/sys/unix.ioctlPtr
func unixIoctlPtr(fd int, request uint, arg unsafe.Pointer) error

func systemAddresses(interfaces []control.Interface) ([]address, error) {
	fd, err := unix.Socket(unix.AF_INET6, unix.SOCK_DGRAM, 0)
	if err != nil {
		return nil, E.Cause(err, "open IPv6 socket")
	}
	defer unix.Close(fd)
	preference, err := unix.SysctlUint32("net.inet6.ip6.prefer_tempaddr")
	preferTemporary := err != nil || preference != 0
	now := time.Now().Unix()
	var addresses []address
	for _, iif := range interfaces {
		var request in6Ifreq
		copy(request.name[:], iif.Name)
		for _, prefix := range iif.Addresses {
			candidate := address{addr: prefix.Addr(), interfaceName: iif.Name}
			if candidate.addr.Is6() && !request.readAddress(fd, &candidate, preferTemporary, now) {
				continue
			}
			addresses = append(addresses, candidate)
		}
	}
	return addresses, nil
}

func (r *in6Ifreq) readAddress(fd int, candidate *address, preferTemporary bool, now int64) bool {
	sockaddr := unix.RawSockaddrInet6{Len: unix.SizeofSockaddrInet6, Family: unix.AF_INET6, Addr: candidate.addr.As16()}
	r.addr = sockaddr
	err := unixIoctlPtr(fd, siocgifaflagIn6, unsafe.Pointer(r))
	if err != nil {
		return err == unix.EPERM || err == unix.EACCES
	}
	flags := *(*uint32)(unsafe.Pointer(&r.addr))
	if flags&(in6IFFAnycast|in6IFFTentative|in6IFFDuplicated|in6IFFDetached|in6IFFDeprecated|in6IFFOptimistic|in6IFFCLAT46) != 0 {
		return false
	}
	candidate.preferred = (flags&in6IFFTemporary != 0) == preferTemporary
	r.addr = sockaddr
	err = unixIoctlPtr(fd, siocgifalifetimeIn6, unsafe.Pointer(r))
	if err != nil {
		return err == unix.EPERM || err == unix.EACCES
	}
	lifetime := (*in6AddrLifetime)(unsafe.Pointer(&r.addr))
	if lifetime.preferred == 0 {
		candidate.lifetime = lifetime.pltime
	} else if lifetime.preferred <= now {
		return false
	} else {
		candidate.lifetime = uint32(lifetime.preferred - now)
	}
	return true
}
