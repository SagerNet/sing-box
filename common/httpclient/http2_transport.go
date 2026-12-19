package httpclient

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"

	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

var errHTTP2Fallback = E.New("fallback to HTTP/1.1")

type http2Transport struct {
	h2Transport *http.Transport
	h1Transport *http1Transport
	*versionFallback
}

func newHTTP2Transport(rawDialer N.Dialer, baseTLSConfig tls.Config, options option.HTTP2Options, fallback *versionFallback) *http2Transport {
	transport := &http2Transport{
		h1Transport:     newHTTP1Transport(rawDialer, baseTLSConfig),
		versionFallback: fallback,
	}
	nextProtos := []string{"h2"}
	if fallback != nil {
		nextProtos = append(nextProtos, "http/1.1")
	}
	transport.h2Transport = NewHTTP2Transport(newHTTP2Config(options), func(ctx context.Context, network, addr string) (net.Conn, error) {
		if fallback != nil && fallback.isH2Fallback(addr) {
			return nil, errHTTP2Fallback
		}
		conn, err := dialTLS(ctx, rawDialer, baseTLSConfig, M.ParseSocksaddr(addr), nextProtos, "h2")
		if fallback != nil && errors.Is(err, errHTTP2Fallback) {
			fallback.markH2Fallback(addr)
		}
		return conn, err
	})
	return transport
}

func (t *versionFallback) isH2Fallback(authority string) bool {
	t.fallbackAccess.RLock()
	_, found := t.fallbackAuthority[authority]
	t.fallbackAccess.RUnlock()
	return found
}

func (t *versionFallback) markH2Fallback(authority string) {
	t.fallbackAccess.Lock()
	if t.fallbackAuthority == nil {
		t.fallbackAuthority = make(map[string]struct{})
	}
	t.fallbackAuthority[authority] = struct{}{}
	t.fallbackAccess.Unlock()
}

type fallbackRequestBody struct {
	io.ReadCloser
	connected atomic.Bool
}

func (b *fallbackRequestBody) Close() error {
	if b.connected.Load() {
		return b.ReadCloser.Close()
	}
	return nil
}

func (t *http2Transport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Scheme != "https" || requestRequiresHTTP1(request) {
		return t.h1Transport.RoundTrip(request)
	}
	if t.versionFallback == nil {
		return t.h2Transport.RoundTrip(request)
	}
	if t.isH2Fallback(requestAuthority(request)) {
		return t.h1Transport.RoundTrip(request)
	}
	h2Request := request
	var body *fallbackRequestBody
	if request.Body != nil && request.Body != http.NoBody {
		body = &fallbackRequestBody{ReadCloser: request.Body}
		h2Request = request.WithContext(httptrace.WithClientTrace(request.Context(), &httptrace.ClientTrace{
			GotConn: func(httptrace.GotConnInfo) { body.connected.Store(true) },
		}))
		h2Request.Body = body
	}
	response, err := t.h2Transport.RoundTrip(h2Request)
	if body != nil && body.connected.Load() {
		return response, err
	}
	if errors.Is(err, errHTTP2Fallback) {
		return t.h1Transport.RoundTrip(request)
	}
	if body != nil {
		request.Body.Close()
	}
	return response, err
}

func (t *http2Transport) CloseIdleConnections() {
	t.h1Transport.CloseIdleConnections()
	t.h2Transport.CloseIdleConnections()
}

func (t *http2Transport) Close() error {
	t.CloseIdleConnections()
	return nil
}
