package sniff

import (
	"slices"

	"github.com/sagernet/sing-box/common/ja3"
)

const extensionSignedCertificateTimestamp uint16 = 18

// Go crypto/tls sends signed_certificate_timestamp in every ClientHello, including the ECH outer one,
// where renegotiation_info is omitted. Chromium does not enable it for QUIC.
// uQUIC mimicking Chromium has the same TLS fingerprint and is identified as Chromium.
func isQUICGo(fingerprint *ja3.ClientHello) bool {
	return slices.Contains(fingerprint.Extensions, extensionSignedCertificateTimestamp)
}
