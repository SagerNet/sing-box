//go:build with_netbird

package netbird

import (
	"context"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-netbird"
	"github.com/sagernet/sing-netbird/key"
	E "github.com/sagernet/sing/common/exceptions"
)

const pingTimeout = 20 * time.Second

func (e *Endpoint) StartNetBirdPing(ctx context.Context, publicKey string, fn func(*adapter.NetBirdPingResult)) error {
	peerKey, err := key.ParsePublic(publicKey)
	if err != nil {
		return E.Cause(err, "parse public key")
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		result, pingErr := e.ping(ctx, peerKey)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if pingErr != nil {
			fn(&adapter.NetBirdPingResult{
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

func (e *Endpoint) ping(ctx context.Context, peerKey key.Public) (netbird.PingResult, error) {
	ctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	err := e.resume(ctx)
	if err != nil {
		return netbird.PingResult{}, err
	}
	return e.client.Ping(ctx, peerKey)
}

func convertPingResult(result netbird.PingResult) *adapter.NetBirdPingResult {
	pingResult := &adapter.NetBirdPingResult{
		LatencyMs:   float64(result.Latency) / float64(time.Millisecond),
		RelayServer: result.Connection.RelayServer,
	}
	if !result.Connection.Relayed && result.Connection.Endpoint.IsValid() {
		pingResult.IsDirect = true
		pingResult.Endpoint = result.Connection.Endpoint.String()
	}
	return pingResult
}
