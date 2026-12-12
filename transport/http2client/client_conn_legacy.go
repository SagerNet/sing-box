//go:build !go1.27 || http2legacy || !badlinkname

package http2client

import (
	"net"
	"net/http"

	E "github.com/sagernet/sing/common/exceptions"

	"golang.org/x/net/http2"
)

type legacyClientConn struct {
	*http2.ClientConn
}

func newTunnelTransport(transport *http.Transport) (func(net.Conn) (clientConn, error), error) {
	h2Transport, err := http2.ConfigureTransports(transport)
	if err != nil {
		return nil, E.Cause(err, "configure HTTP/2 transport")
	}
	return func(conn net.Conn) (clientConn, error) {
		http2Conn, err := h2Transport.NewClientConn(conn)
		if err != nil {
			return nil, err
		}
		return legacyClientConn{http2Conn}, nil
	}, nil
}

func (c legacyClientConn) Reserve() error {
	if !c.ReserveNewRequest() {
		return E.New("HTTP/2 connection unavailable")
	}
	return nil
}
