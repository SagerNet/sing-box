//go:build with_netbird

package netbird

import (
	"context"
	"errors"
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-netbird"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
)

var _ adapter.VPNDeviceAuthEndpoint = (*Endpoint)(nil)

func (e *Endpoint) VPNStatus() adapter.VPNStatus {
	return e.vpnStatus(e.client.Snapshot())
}

func (e *Endpoint) vpnStatus(snapshot *netbird.Snapshot) adapter.VPNStatus {
	status := adapter.VPNStatus{
		ProtocolName: C.VPNNetBird,
		Suspended:    snapshot.State == netbird.StateSuspended,
	}
	if snapshot.Error != nil {
		status.Error = snapshot.Error.Error()
	}
	if snapshot.LastError != nil {
		status.LastError = snapshot.LastError.Error()
	}
	if challenge := snapshot.Challenge; challenge != nil {
		status.AuthChallenge = &adapter.VPNAuthChallenge{
			ID:                 challenge.ID,
			Error:              challenge.Error,
			LocalURL:           challenge.LocalURL,
			SupportsDeviceCode: challenge.SupportsDeviceCode,
		}
		if code := challenge.DeviceCode; code != nil {
			status.AuthChallenge.DeviceCode = &adapter.VPNDeviceCode{
				URL:      code.URL,
				UserCode: code.UserCode,
				Deadline: code.Deadline,
			}
		}
	}
	if snapshot.State == netbird.StateRunning {
		status.TunnelInfo = &adapter.VPNTunnelInfo{
			DNS: common.Uniq(common.Map(snapshot.DNS.DefaultResolvers, func(resolver *netbird.Resolver) netip.Addr {
				return resolver.AddrPort().Addr()
			})),
			MTU:            e.device.PortMTU(),
			ConnectedSince: snapshot.OnlineSince,
		}
		status.TunnelInfo.SetAddresses(snapshot.Plan.Addresses)
	}
	return status
}

func (e *Endpoint) StatusUpdated() <-chan struct{} {
	return e.client.Snapshot().Changed
}

func (e *Endpoint) CompleteAuthChallenge(challengeID string, response adapter.VPNAuthResponse) error {
	return E.New("challenge does not accept a response")
}

func (e *Endpoint) RequestDeviceCode(ctx context.Context, challengeID string) error {
	return authChallengeError(e.client.RequestDeviceCode(ctx, challengeID))
}

func (e *Endpoint) CancelAuthChallenge(challengeID string) error {
	return authChallengeError(e.client.CancelChallenge(challengeID))
}

func authChallengeError(err error) error {
	if errors.Is(err, netbird.ErrNoPendingChallenge) || errors.Is(err, netbird.ErrNotReady) {
		return adapter.ErrNoPendingVPNAuthChallenge
	}
	return err
}
