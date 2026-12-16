package tf

import (
	"context"
	"encoding/binary"
	"math/rand"
	"net"
	"strings"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	N "github.com/sagernet/sing/common/network"
)

type Conn struct {
	net.Conn
	tcpConn                 *net.TCPConn
	ctx                     context.Context
	method                  option.TLSFragment
	fallbackDelay           time.Duration
	firstClientHelloWritten bool
	dummyCCSWritten         bool
	handshakeFinished       bool
}

func NewConn(conn net.Conn, ctx context.Context, method option.TLSFragment, fallbackDelay time.Duration) (*Conn, error) {
	c := &Conn{Conn: conn, ctx: ctx, method: method}
	switch method {
	case C.TLSFragmentSegment:
		c.tcpConn, _ = N.CastWriter[*net.TCPConn](conn)
		if fallbackDelay == 0 {
			fallbackDelay = C.TLSFragmentFallbackDelay
		}
		c.fallbackDelay = fallbackDelay
	case C.TLSFragmentDisorder:
		writer, _ := N.UnwrapCountWriter(conn, nil)
		c.tcpConn, _ = N.CastWriter[*net.TCPConn](writer)
		if c.tcpConn == nil {
			return nil, E.New("TLS disorder requires a direct TCP connection")
		}
	}
	return c, nil
}

func (c *Conn) Write(b []byte) (int, error) {
	if c.handshakeFinished || len(b) == 0 {
		return c.Conn.Write(b)
	}
	var prefixLen int
	if c.firstClientHelloWritten && !c.dummyCCSWritten && isDummyChangeCipherSpec(b) {
		c.dummyCCSWritten = true
		if len(b) == dummyCCSRecordLen {
			return c.Conn.Write(b)
		}
		prefixLen = dummyCCSRecordLen
	}
	hello := b[prefixLen:]
	c.handshakeFinished = c.firstClientHelloWritten
	c.firstClientHelloWritten = true
	if c.method == C.TLSFragmentDisorder {
		if len(hello) <= recordLayerHeaderLen || hello[0] != contentType || hello[1] != 3 || hello[recordLayerHeaderLen] != handshakeType {
			c.handshakeFinished = true
			return c.Conn.Write(b)
		}
		return c.writeDisorder(b, prefixLen)
	}
	serverName := IndexTLSServerName(hello)
	if serverName == nil {
		c.handshakeFinished = true
		return c.Conn.Write(b)
	}
	label, _, _ := strings.Cut(serverName.ServerName, ".")
	if label == "" {
		return c.Conn.Write(b)
	}
	split := prefixLen + serverName.Index + rand.Intn(len(label))
	if c.method == C.TLSFragmentRecord {
		return c.writeRecords(b, prefixLen, split)
	}
	return c.writeSegments(b, split)
}

func (c *Conn) writeSegments(b []byte, split int) (int, error) {
	if c.tcpConn != nil {
		err := writeAndWaitAck(c.ctx, c.tcpConn, b[:split], c.fallbackDelay)
		if err != nil {
			return 0, err
		}
	} else {
		n, err := c.Conn.Write(b[:split])
		if err != nil {
			return n, err
		}
		time.Sleep(c.fallbackDelay)
	}
	n, err := c.Conn.Write(b[split:])
	return split + n, err
}

func (c *Conn) writeRecords(b []byte, prefixLen, split int) (int, error) {
	header := b[prefixLen : prefixLen+recordLayerHeaderLen]
	firstLen := split - prefixLen - recordLayerHeaderLen
	secondLen := int(binary.BigEndian.Uint16(header[3:])) - firstLen
	records := make([]byte, 0, len(b)+recordLayerHeaderLen)
	records = append(records, b[:split]...)
	binary.BigEndian.PutUint16(records[prefixLen+3:], uint16(firstLen))
	records = append(records, header[:3]...)
	records = binary.BigEndian.AppendUint16(records, uint16(secondLen))
	records = append(records, b[split:]...)
	_, err := c.Conn.Write(records)
	if err != nil {
		return 0, err
	}
	return len(b), nil
}

func (c *Conn) ReaderReplaceable() bool {
	return true
}

func (c *Conn) WriterReplaceable() bool {
	return c.handshakeFinished
}

func (c *Conn) Upstream() any {
	return c.Conn
}
