//go:build with_tailscale

package tailscale

import (
	"context"
	"net/netip"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-tailscale"
)

func (t *Endpoint) StartTailscalePing(ctx context.Context, peerIP string, send func(*adapter.TailscalePingResult) error) error {
	ip, err := netip.ParseAddr(peerIP)
	if err != nil {
		return err
	}
	return endpoint.StreamPing(ctx, func() *adapter.TailscalePingResult {
		result, pingErr := t.client.Ping(ctx, ip)
		if pingErr != nil {
			return &adapter.TailscalePingResult{Error: pingErr.Error()}
		}
		return convertPingResult(result)
	}, send)
}

func convertPingResult(result tailscale.PingResult) *adapter.TailscalePingResult {
	pingResult := &adapter.TailscalePingResult{
		LatencyMs:      float64(result.Latency) / float64(time.Millisecond),
		PeerRelay:      result.PeerRelay(),
		DERPRegionID:   int32(result.DERPRegionID),
		DERPRegionCode: result.DERPRegionCode,
	}
	if result.VNI == 0 && result.Endpoint.IsValid() {
		pingResult.IsDirect = true
		pingResult.Endpoint = result.Endpoint.String()
	}
	return pingResult
}
