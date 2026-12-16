package tf

import (
	C "github.com/sagernet/sing-box/constant"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"

	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

func (c *Conn) writeDisorder(b []byte, prefixLen int) (int, error) {
	start, end := prefixLen, prefixLen+1
	if C.IsWindows {
		// Windows may retransmit the entire unacknowledged tail, so split inside the server name.
		serverName := IndexTLSServerName(b[prefixLen:])
		if serverName != nil && len(serverName.ServerName) > 3 {
			start = prefixLen + serverName.Index + 1
			end = start + 2
		}
	}
	if start > 0 {
		n, err := c.Conn.Write(b[:start])
		if err != nil {
			return n, err
		}
	}
	n, err := c.writeWithLowTTL(b[start:end])
	if err != nil {
		return start + n, err
	}
	n, err = c.Conn.Write(b[end:])
	return end + n, err
}

func (c *Conn) writeWithLowTTL(b []byte) (int, error) {
	var (
		ttl    int
		setTTL func(int) error
		err    error
	)
	if M.AddrFromNet(c.tcpConn.RemoteAddr()).Unmap().Is4() {
		conn := ipv4.NewConn(c.tcpConn)
		ttl, err = conn.TTL()
		setTTL = conn.SetTTL
	} else {
		conn := ipv6.NewConn(c.tcpConn)
		ttl, err = conn.HopLimit()
		setTTL = conn.SetHopLimit
	}
	if err != nil {
		return 0, E.Cause(err, "get TCP hop limit")
	}
	err = setTTL(1)
	if err != nil {
		return 0, E.Cause(err, "set TCP hop limit")
	}
	n, err := c.Conn.Write(b)
	if err == nil {
		err = c.waitForSend()
	}
	return n, E.Append(err, setTTL(ttl), func(err error) error {
		return E.Cause(err, "restore TCP hop limit")
	})
}
