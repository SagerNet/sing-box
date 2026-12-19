package sniff

import (
	"context"
	"encoding/binary"
	"os"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
)

const (
	wireGuardInitiationType     = 1
	wireGuardResponseType       = 2
	wireGuardCookieReplyType    = 3
	wireGuardTransportType      = 4
	wireGuardHandshakeRetryMask = 1 << 31

	wireGuardInitiationSize       = 148
	wireGuardHybridInitiationSize = 1348
	wireGuardResponseSize         = 92
	wireGuardHybridResponseSize   = 1196
	wireGuardCookieReplySize      = 64
	wireGuardTransportSize        = 32
)

func WireGuard(_ context.Context, metadata *adapter.InboundContext, packet []byte) error {
	packet, relayed := unwrapTailscalePeerRelay(packet, geneveProtocolWireGuard)
	transport := relayed && len(packet) >= wireGuardTransportSize && binary.LittleEndian.Uint32(packet) == wireGuardTransportType
	if !transport && !isWireGuardHandshake(packet) {
		return os.ErrInvalid
	}
	metadata.Protocol = C.ProtocolWireGuard
	return nil
}

func isWireGuardHandshake(packet []byte) bool {
	switch len(packet) {
	case wireGuardInitiationSize:
		return binary.LittleEndian.Uint32(packet) == wireGuardInitiationType
	case wireGuardHybridInitiationSize:
		return binary.LittleEndian.Uint32(packet)&^wireGuardHandshakeRetryMask == wireGuardInitiationType
	case wireGuardResponseSize:
		return binary.LittleEndian.Uint32(packet) == wireGuardResponseType
	case wireGuardHybridResponseSize:
		return binary.LittleEndian.Uint32(packet)&^wireGuardHandshakeRetryMask == wireGuardResponseType
	case wireGuardCookieReplySize:
		return binary.LittleEndian.Uint32(packet) == wireGuardCookieReplyType
	default:
		return false
	}
}
