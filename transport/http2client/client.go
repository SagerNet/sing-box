package http2client

import (
	"context"
	"net"
	"net/http"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/pipe"
)

type clientConn interface {
	http.RoundTripper
	Reserve() error
	Close() error
}

type Client struct {
	dial      func(ctx context.Context) (clientConn, net.Conn, error)
	access    sync.Mutex
	sessions  []*Session
	dialing   *dialOffer
	closeIdle atomic.Bool
}

type Session struct {
	client     *Client
	clientConn clientConn
	streams    int
}

type dialOffer struct {
	done chan struct{}
	err  error
}

func NewClient(dialer N.Dialer, serverAddr M.Socksaddr, transport *http.Transport) *Client {
	transport.Protocols = new(http.Protocols)
	transport.Protocols.SetUnencryptedHTTP2(true)
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, network, serverAddr)
	}
	return &Client{
		dial: func(ctx context.Context) (clientConn, net.Conn, error) {
			conn, err := transport.NewClientConn(ctx, "http", serverAddr.String())
			return conn, nil, err
		},
	}
}

type DialFunc func(ctx context.Context) (conn net.Conn, isHTTP2 bool, err error)

func NewTunnelClient(config *http.HTTP2Config, dial DialFunc) (*Client, error) {
	newConn, err := newTunnelTransport(&http.Transport{HTTP2: config, DisableCompression: true})
	if err != nil {
		return nil, err
	}
	return &Client{
		dial: func(ctx context.Context) (clientConn, net.Conn, error) {
			conn, isHTTP2, err := dial(ctx)
			if err != nil || !isHTTP2 {
				return nil, conn, err
			}
			clientConn, err := newConn(conn)
			if err != nil {
				conn.Close()
				return nil, nil, E.Cause(err, "create HTTP/2 connection")
			}
			return clientConn, nil, nil
		},
	}, nil
}

func (c *Client) Acquire(ctx context.Context) (*Session, net.Conn, error) {
	for {
		c.access.Lock()
		var reserved *Session
		c.sessions = slices.DeleteFunc(c.sessions, func(session *Session) bool {
			if reserved != nil {
				return false
			}
			if session.clientConn.Reserve() == nil {
				reserved = session
				return false
			}
			if session.streams > 0 {
				return false
			}
			session.clientConn.Close()
			return true
		})
		if reserved != nil {
			reserved.streams++
			c.access.Unlock()
			return reserved, nil, nil
		}
		offer := c.dialing
		if offer == nil {
			offer = &dialOffer{done: make(chan struct{})}
			c.dialing = offer
			c.access.Unlock()
			return c.dialSession(ctx, offer)
		}
		c.access.Unlock()
		select {
		case <-offer.done:
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
		if offer.err != nil {
			return nil, nil, offer.err
		}
	}
}

func (c *Client) dialSession(ctx context.Context, offer *dialOffer) (*Session, net.Conn, error) {
	clientConn, conn, err := c.dial(adapter.ContextForMultiplexSession(ctx))
	c.access.Lock()
	defer c.access.Unlock()
	defer close(offer.done)
	current := c.dialing == offer
	if current {
		c.dialing = nil
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		offer.err = err
		return nil, nil, err
	}
	if clientConn == nil {
		return nil, conn, nil
	}
	if !current {
		clientConn.Close()
		return nil, nil, net.ErrClosed
	}
	clientConn.Reserve()
	session := &Session{client: c, clientConn: clientConn, streams: 1}
	c.sessions = append(c.sessions, session)
	return session, nil, nil
}

func (c *Client) release(session *Session, keepSession bool) {
	c.access.Lock()
	defer c.access.Unlock()
	session.streams--
	if session.streams == 0 && !keepSession && c.closeIdle.Load() {
		session.clientConn.Close()
	}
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
	for _, session := range c.sessions {
		if session.streams == 0 {
			session.clientConn.Close()
		}
	}
}

func (c *Client) Close() error {
	c.access.Lock()
	defer c.access.Unlock()
	for _, session := range c.sessions {
		session.clientConn.Close()
	}
	c.sessions = nil
	c.dialing = nil
	return nil
}

func (s *Session) newStream(ctx context.Context, request *http.Request) (*StreamConn, *http.Request) {
	keepSession := adapter.KeepSessionFromContext(ctx)
	requestBody, writer := pipe.Pipe()
	streamCtx, cancel := context.WithCancel(context.Background())
	request.Body = requestBody
	stream := &StreamConn{
		writer:      writer,
		requestBody: requestBody,
		created:     make(chan struct{}),
		cancel:      cancel,
		onClose:     func() { s.client.release(s, keepSession) },
	}
	return stream, request.WithContext(streamCtx)
}

func (s *Session) RoundTrip(ctx context.Context, request *http.Request) (*StreamConn, *http.Response, error) {
	stream, request := s.newStream(ctx, request)
	stop := context.AfterFunc(ctx, stream.cancel)
	response, err := s.clientConn.RoundTrip(request)
	if !stop() {
		if err == nil {
			response.Body.Close()
		}
		err = ctx.Err()
	}
	if err != nil {
		stream.Close()
		return nil, nil, err
	}
	stream.setup(response.Body, nil)
	return stream, response, nil
}

func (s *Session) Open(ctx context.Context, request *http.Request, responseTimeout time.Duration) *StreamConn {
	stream, request := s.newStream(ctx, request)
	var responseTimer *time.Timer
	if responseTimeout != 0 {
		responseTimer = time.AfterFunc(responseTimeout, stream.cancel)
	}
	go func() {
		response, err := s.clientConn.RoundTrip(request)
		if responseTimer != nil && !responseTimer.Stop() {
			if err == nil {
				response.Body.Close()
			}
			err = os.ErrDeadlineExceeded
		}
		if err == nil && response.StatusCode != http.StatusOK {
			response.Body.Close()
			err = E.New("unexpected status: ", response.Status)
		}
		if err != nil {
			stream.setup(nil, err)
			stream.writer.Close()
			stream.requestBody.Close()
			return
		}
		stream.setup(response.Body, nil)
	}()
	return stream
}
