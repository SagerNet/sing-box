package kernelports

import (
	"net/netip"
	"slices"
	"sync/atomic"

	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-tun/gtcpip/header"
	E "github.com/sagernet/sing/common/exceptions"
)

var ErrExhausted = E.New("kernel ports: no more ports can be reserved")

func (p *Pool) ranges(protocol uint8) *atomic.Pointer[[]tun.SelectorRange] {
	if protocol == uint8(header.UDPProtocolNumber) {
		return &p.udp
	}
	return &p.tcp
}

func (p *Pool) PortSelectorRanges(protocol uint8) []tun.SelectorRange {
	ranges := p.ranges(protocol).Load()
	if ranges == nil {
		return nil
	}
	return *ranges
}

func (p *Pool) ExpandSelectorRanges(protocol uint8) bool {
	_, err := p.Acquire(protocol)
	return err == nil
}

func (p *Pool) Contains(protocol uint8, port uint16) bool {
	return slices.ContainsFunc(p.PortSelectorRanges(protocol), func(selectorRange tun.SelectorRange) bool {
		return port >= selectorRange.Start && port-selectorRange.Start < selectorRange.Count
	})
}

type selector struct {
	protocol uint8
	address  netip.AddrPort
}

func (p *Pool) ReserveSelector(protocol uint8, address netip.AddrPort) bool {
	if protocol != uint8(header.TCPProtocolNumber) && protocol != uint8(header.UDPProtocolNumber) {
		return true
	}
	key := selector{protocol, address}
	p.access.Lock()
	defer p.access.Unlock()
	if _, exists := p.reserved[key]; exists || p.reserved == nil || !p.available(protocol, address) {
		return false
	}
	p.reserved[key] = struct{}{}
	return true
}

func (p *Pool) ReleaseSelector(protocol uint8, address netip.AddrPort) {
	p.access.Lock()
	delete(p.reserved, selector{protocol, address})
	p.access.Unlock()
}

var (
	_ tun.PortWithSelectorRange       = (*Pool)(nil)
	_ tun.PortWithSelectorReservation = (*Pool)(nil)
)
