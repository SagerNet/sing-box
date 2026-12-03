package tf

import (
	"bytes"
	"context"
	"encoding/binary"
	"math/rand"
	"net"
	"strings"
	"time"

	C "github.com/sagernet/sing-box/constant"
	N "github.com/sagernet/sing/common/network"

	"golang.org/x/net/publicsuffix"
)

type Conn struct {
	net.Conn
	tcpConn                 *net.TCPConn
	ctx                     context.Context
	firstClientHelloWritten bool
	dummyCCSWritten         bool
	handshakeFinished       bool
	splitPacket             bool
	splitRecord             bool
	fallbackDelay           time.Duration
}

func NewConn(conn net.Conn, ctx context.Context, splitPacket bool, splitRecord bool, fallbackDelay time.Duration) *Conn {
	if fallbackDelay == 0 {
		fallbackDelay = C.TLSFragmentFallbackDelay
	}
	tcpConn, _ := N.UnwrapReader(conn).(*net.TCPConn)
	return &Conn{
		Conn:          conn,
		tcpConn:       tcpConn,
		ctx:           ctx,
		splitPacket:   splitPacket,
		splitRecord:   splitRecord,
		fallbackDelay: fallbackDelay,
	}
}

func (c *Conn) Write(b []byte) (n int, err error) {
	if c.handshakeFinished || len(b) == 0 {
		return c.Conn.Write(b)
	}
	var prefixLen int
	if !c.firstClientHelloWritten {
		serverName := IndexTLSServerName(b)
		if serverName == nil {
			c.handshakeFinished = true
			return c.Conn.Write(b)
		}
		c.firstClientHelloWritten = true
		err = c.writeClientHello(b, 0, serverName)
		if err != nil {
			return 0, err
		}
		return len(b), nil
	}
	if !c.dummyCCSWritten && isDummyChangeCipherSpec(b) {
		c.dummyCCSWritten = true
		if len(b) == dummyCCSRecordLen {
			return c.Conn.Write(b)
		}
		prefixLen = dummyCCSRecordLen
	}
	c.handshakeFinished = true
	serverName := IndexTLSServerName(b[prefixLen:])
	if serverName == nil {
		return c.Conn.Write(b)
	}
	err = c.writeClientHello(b, prefixLen, serverName)
	if err != nil {
		return 0, err
	}
	return len(b), nil
}

func (c *Conn) writeClientHello(b []byte, prefixLen int, serverName *MyServerName) error {
	if c.splitPacket && c.tcpConn != nil {
		err := c.tcpConn.SetNoDelay(true)
		if err != nil {
			return err
		}
	}
	hello := b[prefixLen:]
	recordLen := recordLayerHeaderLen + int(binary.BigEndian.Uint16(hello[3:5]))
	record := hello[:recordLen]
	trailing := hello[recordLen:]
	splits := strings.Split(serverName.ServerName, ".")
	currentIndex := serverName.Index
	if publicSuffix := publicsuffix.List.PublicSuffix(serverName.ServerName); publicSuffix != "" {
		splits = splits[:len(splits)-strings.Count(serverName.ServerName, ".")]
	}
	if len(splits) > 1 && splits[0] == "..." {
		currentIndex += len(splits[0]) + 1
		splits = splits[1:]
	}
	var splitIndexes []int
	for i, split := range splits {
		splitAt := rand.Intn(len(split))
		splitIndexes = append(splitIndexes, currentIndex+splitAt)
		currentIndex += len(split)
		if i != len(splits)-1 {
			currentIndex++
		}
	}
	var buffer bytes.Buffer
	if c.splitRecord && !c.splitPacket && prefixLen > 0 {
		buffer.Write(b[:prefixLen])
	}
	for i := 0; i <= len(splitIndexes); i++ {
		var payload []byte
		if c.splitRecord {
			if c.splitPacket {
				buffer.Reset()
				if i == 0 && prefixLen > 0 {
					buffer.Write(b[:prefixLen])
				}
			}
			var fragment []byte
			if i == 0 {
				fragment = record[recordLayerHeaderLen:splitIndexes[i]]
			} else if i == len(splitIndexes) {
				fragment = record[splitIndexes[i-1]:]
			} else {
				fragment = record[splitIndexes[i-1]:splitIndexes[i]]
			}
			buffer.Write(record[:3])
			binary.Write(&buffer, binary.BigEndian, uint16(len(fragment)))
			buffer.Write(fragment)
			if i == len(splitIndexes) && len(trailing) > 0 {
				buffer.Write(trailing)
			}
			if c.splitPacket {
				payload = buffer.Bytes()
			}
		} else {
			if i == 0 {
				payload = b[:prefixLen+splitIndexes[i]]
			} else if i == len(splitIndexes) {
				payload = b[prefixLen+splitIndexes[i-1]:]
			} else {
				payload = record[splitIndexes[i-1]:splitIndexes[i]]
			}
		}
		if c.splitPacket {
			if c.tcpConn != nil && i != len(splitIndexes) {
				err := writeAndWaitAck(c.ctx, c.tcpConn, payload, c.fallbackDelay)
				if err != nil {
					return err
				}
			} else {
				_, err := c.Conn.Write(payload)
				if err != nil {
					return err
				}
				if i != len(splitIndexes) {
					time.Sleep(c.fallbackDelay)
				}
			}
		}
	}
	if c.splitRecord && !c.splitPacket {
		_, err := c.Conn.Write(buffer.Bytes())
		if err != nil {
			return err
		}
	}
	if c.tcpConn != nil {
		err := c.tcpConn.SetNoDelay(false)
		if err != nil {
			return err
		}
	}
	return nil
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
