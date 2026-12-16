//go:build with_utls

package tls_test

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/tls"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

func TestClientHelloFragment(t *testing.T) {
	t.Parallel()
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	utls := &option.OutboundUTLSOptions{Enabled: true}
	reality := &option.OutboundRealityOptions{Enabled: true, PublicKey: base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes())}
	for _, client := range []struct {
		name    string
		utls    *option.OutboundUTLSOptions
		reality *option.OutboundRealityOptions
	}{
		{"go", nil, nil},
		{"utls", utls, nil},
		{"reality", utls, reality},
	} {
		for _, method := range []option.TLSFragment{"", C.TLSFragmentSegment, C.TLSFragmentRecord} {
			t.Run(client.name+"/"+string(method), func(t *testing.T) {
				config, err := tls.NewClient(t.Context(), logger.NOP(), "example.com", option.OutboundTLSOptions{
					Enabled:               true,
					UTLS:                  client.utls,
					Reality:               client.reality,
					Fragment:              method,
					FragmentFallbackDelay: badoption.Duration(time.Millisecond),
				})
				require.NoError(t, err)
				local, remote := net.Pipe()
				defer remote.Close()
				require.NoError(t, remote.SetReadDeadline(time.Now().Add(5*time.Second)))
				go func() {
					defer local.Close()
					_, _ = tls.ClientHandshake(t.Context(), local, config.Clone())
				}()
				var data [16384]byte
				n, err := remote.Read(data[:])
				require.NoError(t, err)
				require.GreaterOrEqual(t, n, 9)
				require.Equal(t, byte(22), data[0])
				require.Equal(t, byte(1), data[5])
				recordSize := 5 + int(binary.BigEndian.Uint16(data[3:5]))
				switch method {
				case "":
					require.Equal(t, recordSize, n)
				case C.TLSFragmentSegment:
					require.Less(t, n, recordSize)
				case C.TLSFragmentRecord:
					require.Greater(t, n, recordSize)
				}
			})
		}
	}
}
