//go:build with_netbird

package netbird

import (
	"context"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-netbird"
	"github.com/sagernet/sing-netbird/key"
	E "github.com/sagernet/sing/common/exceptions"
)

const pingTimeout = 20 * time.Second

func (e *Endpoint) StartNetBirdPing(ctx context.Context, publicKey string, send func(*adapter.NetBirdPingResult) error) error {
	ctx, cancel, err := e.client.ActiveContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	peerKey, err := key.ParsePublic(publicKey)
	if err != nil {
		return E.Cause(err, "parse public key")
	}
	return endpoint.StreamPing(ctx, func() *adapter.NetBirdPingResult {
		pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
		defer cancel()
		result, pingErr := e.client.Ping(pingCtx, peerKey)
		if pingErr != nil {
			return &adapter.NetBirdPingResult{Error: pingErr.Error()}
		}
		return convertPingResult(result)
	}, send)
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
