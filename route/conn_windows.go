package route

import (
	"sync/atomic"

	N "github.com/sagernet/sing/common/network"
)

func (c *trackedConn) NotifyClose(callback func()) {
	var notified atomic.Bool
	notify := func() {
		if !notified.Swap(true) {
			callback()
		}
	}
	stop := N.NotifyClose(c.Conn, notify)
	localClose := func() {
		if stop != nil {
			stop()
		}
		notify()
	}
	c.manager.access.Lock()
	if c.element == nil {
		c.manager.access.Unlock()
		localClose()
		return
	}
	c.onClose = append(c.onClose, localClose)
	c.manager.access.Unlock()
}
