package http

import (
	"bytes"
	"io"
	"net"
	"net/http"

	"github.com/sagernet/sing/common"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
)

var proxySchemeFields = map[string][]byte{
	"http":  encodeProxyScheme("http"),
	"https": encodeProxyScheme("https"),
}

func encodeProxyScheme(scheme string) []byte {
	var block bytes.Buffer
	common.Must(hpack.NewEncoder(&block).WriteField(hpack.HeaderField{Name: "proxy-scheme", Value: scheme, Sensitive: true}))
	return block.Bytes()
}

// net/http discards :scheme when it builds Request.URL from :path. Since
// Go 1.27.2 Request.TLS describes the proxy connection for both schemes.
// Carry the scheme in the final, never-indexed field of each request block.
type http2ProxyConn struct {
	net.Conn
	framer    *http2.Framer
	decoder   *hpack.Decoder
	pending   bytes.Buffer
	remaining int
	forward   bool
	scheme    []byte
}

func newHTTP2ProxyConn(conn net.Conn) *http2ProxyConn {
	c := &http2ProxyConn{Conn: conn, remaining: len(http2.ClientPreface)}
	c.framer = http2.NewFramer(&c.pending, io.TeeReader(conn, &c.pending))
	c.framer.SetMaxReadFrameSize(1 << 20)
	c.decoder = hpack.NewDecoder(4096, func(field hpack.HeaderField) {
		switch field.Name {
		case ":method":
			c.forward = field.Value != http.MethodConnect
		case ":scheme":
			c.scheme = proxySchemeFields[field.Value]
		}
		if !field.IsPseudo() || c.forward && c.scheme != nil {
			c.decoder.SetEmitEnabled(false)
		}
	})
	c.decoder.SetMaxStringLength(maxHeaderBytes)
	return c
}

func (c *http2ProxyConn) Read(p []byte) (int, error) {
	if c.pending.Len() > 0 {
		return c.pending.Read(p)
	}
	if c.remaining > 0 {
		n, err := c.Conn.Read(p[:min(len(p), c.remaining)])
		c.remaining -= n
		return n, err
	}
	header, err := c.framer.ReadFrameHeader()
	if err != nil {
		return 0, err
	}
	if header.Type != http2.FrameHeaders && header.Type != http2.FrameContinuation {
		c.remaining = int(header.Length)
		return c.pending.Read(p)
	}
	frame, err := c.framer.ReadFrameForHeader(header)
	if err != nil {
		return 0, err
	}
	fragment := frame.(interface{ HeaderBlockFragment() []byte }).HeaderBlockFragment()
	_, err = c.decoder.Write(fragment)
	if err != nil {
		return 0, err
	}
	if header.Flags.Has(http2.FlagHeadersEndHeaders) {
		err = c.decoder.Close()
		if err != nil {
			return 0, err
		}
		if c.forward && c.scheme != nil {
			c.pending.Bytes()[4] &^= byte(http2.FlagHeadersEndHeaders)
			err = c.framer.WriteContinuation(header.StreamID, true, c.scheme)
			if err != nil {
				return 0, err
			}
		}
		c.forward, c.scheme = false, nil
		c.decoder.SetEmitEnabled(true)
	}
	return c.pending.Read(p)
}

func takeHTTP2Scheme(header http.Header) string {
	values := header["Proxy-Scheme"]
	if len(values) == 0 {
		return ""
	}
	if len(values) == 1 {
		delete(header, "Proxy-Scheme")
	} else {
		header["Proxy-Scheme"] = values[:len(values)-1]
	}
	return values[len(values)-1]
}
