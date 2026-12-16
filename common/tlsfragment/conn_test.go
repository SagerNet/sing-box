package tf_test

import (
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/tlsfragment"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

func TestTLSFragment(t *testing.T) {
	t.Parallel()
	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	server.TLS = &tls.Config{CurvePreferences: []tls.CurveID{tls.CurveP384}}
	server.StartTLS()
	defer server.Close()
	config := server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	config.ServerName = "example.com"
	for _, method := range []option.TLSFragment{C.TLSFragmentSegment, C.TLSFragmentDisorder, C.TLSFragmentRecord} {
		t.Run(string(method), func(t *testing.T) {
			conn, err := net.Dial("tcp", server.Listener.Addr().String())
			require.NoError(t, err)
			defer conn.Close()
			require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))
			fragmentConn, err := tf.NewConn(conn, t.Context(), method, time.Millisecond)
			require.NoError(t, err)
			client := tls.Client(fragmentConn, config)
			require.NoError(t, client.HandshakeContext(t.Context()))
			require.NoError(t, client.Close())
		})
	}
}
