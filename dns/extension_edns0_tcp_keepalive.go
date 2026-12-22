package dns

import (
	"time"

	"github.com/miekg/dns"
)

func SetTCPKeepalive(message *dns.Msg, timeout time.Duration) {
	opt := message.IsEdns0()
	if opt == nil {
		message.SetEdns0(dns.DefaultMsgSize, false)
		opt = message.IsEdns0()
	}
	timeoutValue := uint16(timeout / (100 * time.Millisecond))
	for _, option := range opt.Option {
		if keepalive, isKeepalive := option.(*dns.EDNS0_TCP_KEEPALIVE); isKeepalive {
			keepalive.Timeout = timeoutValue
			return
		}
	}
	opt.Option = append(opt.Option, &dns.EDNS0_TCP_KEEPALIVE{
		Code:    dns.EDNS0TCPKEEPALIVE,
		Timeout: timeoutValue,
	})
}

func StripTCPKeepalive(message *dns.Msg) (time.Duration, bool) {
	opt := message.IsEdns0()
	if opt == nil || len(opt.Option) == 0 {
		return 0, false
	}
	var (
		timeout time.Duration
		found   bool
	)
	kept := opt.Option[:0]
	for _, option := range opt.Option {
		if keepalive, isKeepalive := option.(*dns.EDNS0_TCP_KEEPALIVE); isKeepalive {
			timeout = time.Duration(keepalive.Timeout) * 100 * time.Millisecond
			found = true
			continue
		}
		kept = append(kept, option)
	}
	clear(opt.Option[len(kept):])
	opt.Option = kept
	return timeout, found
}
