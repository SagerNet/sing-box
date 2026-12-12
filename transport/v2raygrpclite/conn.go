package v2raygrpclite

import (
	std_bufio "bufio"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/baderror"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/common/varbin"
)

// kanged from: https://github.com/Qv2ray/gun-lite

var _ net.Conn = (*GunConn)(nil)

type GunConn struct {
	rawReader     io.Reader
	reader        *std_bufio.Reader
	writer        io.Writer
	flusher       http.Flusher
	create        chan struct{}
	err           error
	cancel        context.CancelFunc
	readRemaining uint64
	onClose       func()
	access        sync.Mutex
	closed        bool
}

func newGunConn(reader io.Reader, writer io.Writer, flusher http.Flusher) *GunConn {
	return &GunConn{
		rawReader: reader,
		reader:    std_bufio.NewReader(reader),
		writer:    writer,
		flusher:   flusher,
	}
}

func newLateGunConn(writer io.Writer, cancel context.CancelFunc) *GunConn {
	return &GunConn{
		create: make(chan struct{}),
		writer: writer,
		cancel: cancel,
	}
}

func (c *GunConn) setup(reader io.Reader, err error) {
	c.access.Lock()
	closed := c.closed
	if closed {
		c.err = net.ErrClosed
	} else {
		if reader != nil {
			c.rawReader = reader
			c.reader = std_bufio.NewReader(reader)
		}
		c.err = err
	}
	close(c.create)
	c.access.Unlock()
	if closed {
		common.Close(reader)
	}
}

func (c *GunConn) Read(b []byte) (n int, err error) {
	n, err = c.read(b)
	return n, baderror.WrapH2(err)
}

func (c *GunConn) read(b []byte) (n int, err error) {
	if c.create != nil {
		<-c.create
		if c.err != nil {
			return 0, c.err
		}
	}

	for c.readRemaining == 0 {
		header, err := c.reader.Peek(5)
		if err != nil {
			return 0, err
		}
		if binary.BigEndian.Uint32(header[1:]) == 0 {
			c.reader.Discard(5)
			continue
		}
		_, err = c.reader.Discard(6)
		if err != nil {
			return 0, err
		}
		c.readRemaining, err = binary.ReadUvarint(c.reader)
		if err != nil {
			return 0, err
		}
	}
	if uint64(len(b)) > c.readRemaining {
		b = b[:c.readRemaining]
	}

	n, err = c.reader.Read(b)
	c.readRemaining -= uint64(n)
	return
}

func (c *GunConn) Write(b []byte) (n int, err error) {
	varLen := varbin.UvarintLen(uint64(len(b)))
	buffer := buf.NewSize(6 + varLen + len(b))
	defer buffer.Release()
	header := buffer.Extend(6 + varLen)
	header[0] = 0x00
	binary.BigEndian.PutUint32(header[1:5], uint32(1+varLen+len(b)))
	header[5] = 0x0A
	binary.PutUvarint(header[6:], uint64(len(b)))
	common.Must1(buffer.Write(b))
	_, err = c.writer.Write(buffer.Bytes())
	if err != nil {
		return 0, baderror.WrapH2(err)
	}
	if c.flusher != nil {
		c.flusher.Flush()
	}
	return len(b), nil
}

func (c *GunConn) WriteBuffer(buffer *buf.Buffer) error {
	defer buffer.Release()
	dataLen := buffer.Len()
	varLen := varbin.UvarintLen(uint64(dataLen))
	header := buffer.ExtendHeader(6 + varLen)
	header[0] = 0x00
	binary.BigEndian.PutUint32(header[1:5], uint32(1+varLen+dataLen))
	header[5] = 0x0A
	binary.PutUvarint(header[6:], uint64(dataLen))
	err := common.Error(c.writer.Write(buffer.Bytes()))
	if err != nil {
		return baderror.WrapH2(err)
	}
	if c.flusher != nil {
		c.flusher.Flush()
	}
	return nil
}

func (c *GunConn) FrontHeadroom() int {
	return 6 + binary.MaxVarintLen64
}

func (c *GunConn) Close() error {
	c.access.Lock()
	if c.closed {
		c.access.Unlock()
		return net.ErrClosed
	}
	c.closed = true
	reader := c.rawReader
	c.access.Unlock()
	err := common.Close(reader, c.writer)
	if c.cancel != nil {
		c.cancel()
	}
	if c.onClose != nil {
		c.onClose()
	}
	return err
}

func (c *GunConn) LocalAddr() net.Addr {
	return M.Socksaddr{}
}

func (c *GunConn) RemoteAddr() net.Addr {
	return M.Socksaddr{}
}

func (c *GunConn) SetDeadline(t time.Time) error {
	return os.ErrInvalid
}

func (c *GunConn) SetReadDeadline(t time.Time) error {
	return os.ErrInvalid
}

func (c *GunConn) SetWriteDeadline(t time.Time) error {
	return os.ErrInvalid
}

func (c *GunConn) NeedAdditionalReadDeadline() bool {
	return true
}
