package sourceaddr

import (
	"net"
	"net/netip"
	"sync"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"
)

type address struct {
	addr          netip.Addr
	interfaceName string
	preferred     bool
	lifetime      uint32
}

type Table struct {
	access     sync.Mutex
	interfaces []control.Interface
	addresses  []address
	updated    time.Time
}

func (t *Table) Update(interfaces []control.Interface) {
	t.access.Lock()
	defer t.access.Unlock()
	t.interfaces = interfaces
	t.updated = time.Time{}
}

func (t *Table) snapshot() ([]address, error) {
	t.access.Lock()
	defer t.access.Unlock()
	if !t.updated.IsZero() && (C.IsLinux || time.Since(t.updated) < time.Second) {
		return t.addresses, nil
	}
	interfaces := t.interfaces
	if interfaces == nil {
		netInterfaces, err := net.Interfaces()
		if err != nil {
			return nil, err
		}
		for _, iif := range netInterfaces {
			if C.IsLinux && !C.IsAndroid || C.IsWindows {
				interfaces = append(interfaces, control.InterfaceFromNetAddrs(iif, nil))
			} else {
				iface, err := control.InterfaceFromNet(iif)
				if err != nil {
					return nil, err
				}
				interfaces = append(interfaces, iface)
			}
		}
	}
	addresses, err := systemAddresses(common.Filter(interfaces, func(it control.Interface) bool {
		return it.Flags&net.FlagUp != 0
	}))
	if err != nil {
		return nil, err
	}
	if t.interfaces != nil {
		t.addresses = addresses
		t.updated = time.Now()
	}
	return addresses, nil
}

func (t *Table) Lookup(prefix netip.Prefix, interfaceName string) (netip.Addr, error) {
	addresses, err := t.snapshot()
	if err != nil {
		return netip.Addr{}, E.Cause(err, "list source addresses")
	}
	var best address
	for _, candidate := range addresses {
		if interfaceName != "" && candidate.interfaceName != interfaceName || !prefix.Contains(candidate.addr) {
			continue
		}
		if !candidate.addr.IsGlobalUnicast() && !candidate.addr.IsLinkLocalUnicast() && !candidate.addr.IsLoopback() {
			continue
		}
		if !best.addr.IsValid() || candidate.preferOver(best) {
			best = candidate
		}
	}
	if !best.addr.IsValid() {
		if interfaceName != "" {
			return netip.Addr{}, E.New("no source address matching ", prefix, " on ", interfaceName)
		}
		return netip.Addr{}, E.New("no source address matching ", prefix)
	}
	if best.addr.Is6() && best.addr.IsLinkLocalUnicast() {
		return best.addr.WithZone(best.interfaceName), nil
	}
	return best.addr, nil
}

func (a address) preferOver(other address) bool {
	if a.addr.IsGlobalUnicast() != other.addr.IsGlobalUnicast() {
		return a.addr.IsGlobalUnicast()
	}
	if a.preferred != other.preferred {
		return a.preferred
	}
	return a.lifetime > other.lifetime
}
