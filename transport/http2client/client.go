package http2client

import (
	"context"
	"math"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"golang.org/x/net/http/httpguts"
)

type DialFunc func(ctx context.Context) (conn net.Conn, isHTTP2 bool, err error)

type Client struct {
	dial      DialFunc
	config    Config
	access    sync.Mutex
	conns     []*clientConn
	dialing   *dialOffer
	closeIdle atomic.Bool
}

type dialOffer struct {
	done   chan struct{}
	cancel context.CancelFunc
	err    error
}

type Config struct {
	StreamReceiveWindow        uint64
	ConnectionReceiveWindow    uint64
	ConnectionRotationInterval time.Duration
	MaxConcurrentStreams       int
	SendPingTimeout            time.Duration
	PingTimeout                time.Duration
}

func NewDialFunc(dialer N.Dialer, serverAddr M.Socksaddr) DialFunc {
	return func(ctx context.Context) (net.Conn, bool, error) {
		conn, err := dialer.DialContext(ctx, N.NetworkTCP, serverAddr)
		return conn, true, err
	}
}

func NewClient(config Config, dial DialFunc) *Client {
	if config.StreamReceiveWindow == 0 {
		config.StreamReceiveWindow = defaultStreamWindow
	}
	if config.ConnectionReceiveWindow < initialWindow {
		config.ConnectionReceiveWindow = defaultConnectionWindow
	}
	config.StreamReceiveWindow = min(config.StreamReceiveWindow, math.MaxInt32)
	config.ConnectionReceiveWindow = min(config.ConnectionReceiveWindow, math.MaxInt32)
	if config.PingTimeout <= 0 {
		config.PingTimeout = defaultPingTimeout
	}
	return &Client{dial: dial, config: config}
}

func (c *Client) Open(ctx context.Context, request Request) (*StreamConn, net.Conn, error) {
	authority, err := httpguts.PunycodeHostPort(request.Authority)
	if err != nil {
		return nil, nil, E.Cause(err, "encode HTTP/2 authority")
	}
	request.Authority = authority
	keep := adapter.KeepSessionFromContext(ctx)
	var dialed *clientConn
	for {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		c.access.Lock()
		stream, pending, err := c.tryOpen(request, keep)
		if stream != nil || err != nil {
			c.access.Unlock()
			return stream, nil, err
		}
		if pending != nil {
			c.access.Unlock()
			if err := pending.waitSettings(ctx); err != nil {
				return nil, nil, err
			}
			continue
		}
		if dialed != nil && dialed.isClosed() {
			c.access.Unlock()
			return nil, nil, dialed.err
		}
		offer := c.dialing
		if offer == nil {
			dialCtx, cancel := context.WithCancel(adapter.ContextForMultiplexSession(ctx))
			offer = &dialOffer{done: make(chan struct{}), cancel: cancel}
			c.dialing = offer
			c.access.Unlock()
			var fallback net.Conn
			dialed, fallback, err = c.dialConn(dialCtx, offer)
			cancel()
			if err != nil || fallback != nil {
				return nil, fallback, err
			}
			continue
		}
		c.access.Unlock()
		select {
		case <-offer.done:
			if offer.err != nil {
				return nil, nil, offer.err
			}
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
}

func (c *Client) tryOpen(request Request, keep bool) (*StreamConn, *clientConn, error) {
	c.conns = slices.DeleteFunc(c.conns, (*clientConn).isClosed)
	var pending *clientConn
	for _, cc := range c.conns {
		cc.access.Lock()
		switch cc.state(request.Protocol != "") {
		case connWaitSettings:
			pending = cc
		case connReady:
			stream, err := cc.openStream(request, keep)
			cc.access.Unlock()
			return stream, nil, err
		}
		cc.access.Unlock()
	}
	return nil, pending, nil
}

func (c *Client) dialConn(ctx context.Context, offer *dialOffer) (*clientConn, net.Conn, error) {
	conn, isHTTP2, err := c.dial(ctx)
	c.access.Lock()
	defer close(offer.done)
	if c.dialing != offer {
		c.access.Unlock()
		if conn != nil {
			conn.Close()
		}
		offer.err = net.ErrClosed
		return nil, nil, offer.err
	}
	defer c.access.Unlock()
	c.dialing = nil
	if err != nil {
		if ctx.Err() == nil {
			offer.err = err
		}
		return nil, nil, err
	}
	if !isHTTP2 {
		return nil, conn, nil
	}
	cc := newClientConn(conn, c.config, &c.closeIdle)
	c.conns = append(c.conns, cc)
	return cc, nil, nil
}

func (c *Client) SetKeepIdleConnections(keep bool) {
	c.closeIdle.Store(!keep)
	if !keep {
		c.CloseIdleConnections()
	}
}

func (c *Client) CloseIdleConnections() {
	c.access.Lock()
	defer c.access.Unlock()
	c.conns = slices.DeleteFunc(c.conns, (*clientConn).closeIfIdle)
}

func (c *Client) Close() error {
	c.access.Lock()
	conns := c.conns
	c.conns = nil
	offer := c.dialing
	c.dialing = nil
	c.access.Unlock()
	if offer != nil {
		offer.cancel()
	}
	for _, conn := range conns {
		conn.close(net.ErrClosed)
	}
	return nil
}
