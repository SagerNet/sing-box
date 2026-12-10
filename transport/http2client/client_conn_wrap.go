//go:build go1.27 && !http2legacy && badlinkname

package http2client

import (
	"net"
	"net/http"
	_ "unsafe"

	"golang.org/x/net/http2"
)

// Same method set as net/http.genericClientConn, the interface returned by
// (*net/http.Transport).http2NewClientConn.
type genericClientConn interface {
	Available() int
	Close() error
	Err() error
	InFlight() int
	Release()
	Reserve() error
	RoundTrip(request *http.Request) (*http.Response, error)
}

type clientConn struct {
	genericClientConn
}

func newClientConn(transport *http2.Transport, conn net.Conn) (*clientConn, error) {
	h1Transport := http2TransportInit(transport)
	transportFromH1Transport(h1Transport)
	genericConn, err := transportHTTP2NewClientConn(h1Transport, conn, nil)
	if err != nil {
		return nil, err
	}
	return &clientConn{genericConn}, nil
}

func (c *clientConn) reserveNewRequest() bool {
	return c.Reserve() == nil
}

func (c *clientConn) roundTrip(request *http.Request) (*http.Response, error) {
	return c.RoundTrip(request)
}

//go:linkname http2TransportInit golang.org/x/net/http2.(*Transport).init
func http2TransportInit(transport *http2.Transport) *http.Transport

//go:linkname transportFromH1Transport net/http/internal/http2_test.transportFromH1Transport
func transportFromH1Transport(transport *http.Transport) any

//go:linkname transportHTTP2NewClientConn net/http.(*Transport).http2NewClientConn
func transportHTTP2NewClientConn(transport *http.Transport, conn net.Conn, internalStateHook func()) (genericClientConn, error)
