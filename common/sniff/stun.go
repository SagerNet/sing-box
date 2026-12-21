package sniff

import (
	"context"
	"encoding/binary"
	"os"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-tailscale/stun"
)

func STUNMessage(_ context.Context, metadata *adapter.InboundContext, packet []byte) error {
	if !stun.Is(packet) {
		return os.ErrInvalid
	}
	length := 20 + int(binary.BigEndian.Uint16(packet[2:4]))
	if len(packet) < length {
		return os.ErrInvalid
	}
	metadata.Protocol = C.ProtocolSTUN
	if _, err := stun.ParseBindingRequest(packet[:length]); err == nil {
		metadata.Client = C.ClientTailscale
	}
	return nil
}
