package tailscale

import (
	"net/netip"

	"github.com/sagernet/sing-tailscale/key"
	"github.com/sagernet/sing-tailscale/tailcat/identity"
)

func NewTailcatPrivateKey() [32]byte {
	return key.NewNode()
}

func TailcatPublicKey(privateKey [32]byte) [32]byte {
	return key.NodePrivate(privateKey).Public()
}

func TailcatDiscoPrivateKey(privateKey [32]byte) [32]byte {
	return identity.DiscoKey(privateKey)
}

func DecodeTailcatKey(value string) ([32]byte, error) {
	return identity.DecodeKey(value)
}

func EncodeTailcatKey(value [32]byte) string {
	return identity.EncodeKey(value)
}

func TailcatAddress(publicKey [32]byte) netip.Addr {
	return identity.Address(publicKey)
}
