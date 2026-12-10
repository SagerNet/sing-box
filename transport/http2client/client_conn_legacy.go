//go:build !go1.27 || http2legacy || !badlinkname

package http2client

import (
	"net"
	"net/http"

	"golang.org/x/net/http2"
)

type clientConn struct {
	*http2.ClientConn
}

func newClientConn(transport *http2.Transport, conn net.Conn) (*clientConn, error) {
	http2Conn, err := transport.NewClientConn(conn)
	if err != nil {
		return nil, err
	}
	return &clientConn{ClientConn: http2Conn}, nil
}

func (c *clientConn) reserveNewRequest() bool {
	return c.ReserveNewRequest()
}

func (c *clientConn) roundTrip(request *http.Request) (*http.Response, error) {
	return c.RoundTrip(request)
}
