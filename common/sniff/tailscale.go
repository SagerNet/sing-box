package sniff

import (
	"context"
	"encoding/binary"
	"os"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
)

const (
	geneveProtocolDisco     = 0x7A11
	geneveProtocolWireGuard = 0x7A12
)

func TailscaleDisco(_ context.Context, metadata *adapter.InboundContext, packet []byte) error {
	packet, _ = unwrapTailscalePeerRelay(packet, geneveProtocolDisco)
	const magic = "TS💬"
	if len(packet) < len(magic)+32+24 || string(packet[:len(magic)]) != magic {
		return os.ErrInvalid
	}
	metadata.Protocol = C.ProtocolTailscaleDisco
	metadata.Client = C.ClientTailscale
	return nil
}

func unwrapTailscalePeerRelay(packet []byte, protocol uint16) ([]byte, bool) {
	if len(packet) < 8 || packet[0] != 0 || binary.BigEndian.Uint16(packet[2:4]) != protocol || packet[7] != 0 {
		return packet, false
	}
	if packet[1] != 0 && !(protocol == geneveProtocolDisco && packet[1] == 0x80) {
		return packet, false
	}
	return packet[8:], true
}
