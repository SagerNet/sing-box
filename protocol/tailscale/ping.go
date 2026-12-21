//go:build with_tailscale

package tailscale

import (
	"context"
	"net/netip"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-tailscale"
)

func (t *Endpoint) StartTailscalePing(ctx context.Context, peerIP string, fn func(*adapter.TailscalePingResult)) error {
	ip, err := netip.ParseAddr(peerIP)
	if err != nil {
		return err
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		result, pingErr := t.client.Ping(ctx, ip)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if pingErr != nil {
			fn(&adapter.TailscalePingResult{
				Error: pingErr.Error(),
			})
		} else {
			fn(convertPingResult(result))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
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
