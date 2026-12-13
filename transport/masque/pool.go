package masque

import (
	"net/netip"
	"sync"

	E "github.com/sagernet/sing/common/exceptions"

	"go4.org/netipx"
)

type addressPool struct {
	access    sync.Mutex
	prefix    netip.Prefix
	shared    addressCursor
	users     map[string]*addressCursor
	allocated map[netip.Addr]struct{}
}

type addressCursor struct {
	ranges []netipx.IPRange
	index  int
	next   netip.Addr
}

func newAddressPool(address netip.Prefix, userPools map[string][]netip.Prefix, reserved *netipx.IPSet) (*addressPool, error) {
	prefix := address.Masked()
	var builder netipx.IPSetBuilder
	builder.AddPrefix(prefix)
	builder.Remove(address.Addr())
	builder.Remove(prefix.Addr())
	if address.Addr().Is4() {
		builder.Remove(netipx.PrefixLastIP(prefix))
	}
	usable, err := builder.IPSet()
	if err != nil {
		return nil, err
	}
	if len(usable.Ranges()) == 0 {
		return nil, E.New("address ", address, " leaves no addresses to assign")
	}
	pool := &addressPool{
		prefix:    prefix,
		users:     make(map[string]*addressCursor),
		allocated: make(map[netip.Addr]struct{}),
	}
	for username, prefixes := range userPools {
		var userBuilder netipx.IPSetBuilder
		for _, userPrefix := range prefixes {
			if userPrefix.Addr().Is4() != address.Addr().Is4() {
				continue
			}
			if !usable.OverlapsPrefix(userPrefix) {
				return nil, E.New("address pool ", userPrefix, " for user ", username, " has no usable addresses")
			}
			userBuilder.AddPrefix(userPrefix)
		}
		userBuilder.Intersect(usable)
		userSet, _ := userBuilder.IPSet()
		if ranges := userSet.Ranges(); len(ranges) > 0 {
			pool.users[username] = &addressCursor{ranges: ranges}
		}
	}
	builder.RemoveSet(reserved)
	shared, _ := builder.IPSet()
	pool.shared.ranges = shared.Ranges()
	return pool, nil
}

func (p *addressPool) allocate(username string) (netip.Addr, bool) {
	p.access.Lock()
	defer p.access.Unlock()
	cursor := p.users[username]
	if cursor == nil {
		cursor = &p.shared
	}
	if len(cursor.ranges) == 0 {
		return netip.Addr{}, false
	}
	if !cursor.next.IsValid() {
		cursor.next = cursor.ranges[0].From()
	}
	start := cursor.next
	for {
		candidate := cursor.next
		if candidate == cursor.ranges[cursor.index].To() {
			cursor.index = (cursor.index + 1) % len(cursor.ranges)
			cursor.next = cursor.ranges[cursor.index].From()
		} else {
			cursor.next = candidate.Next()
		}
		if _, inUse := p.allocated[candidate]; !inUse {
			p.allocated[candidate] = struct{}{}
			return candidate, true
		}
		if cursor.next == start {
			return netip.Addr{}, false
		}
	}
}

func (p *addressPool) release(address netip.Addr) {
	p.access.Lock()
	defer p.access.Unlock()
	delete(p.allocated, address)
}
