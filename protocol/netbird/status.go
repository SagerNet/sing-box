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

var _ adapter.VPNDeviceCodeRequester = (*Endpoint)(nil)

func (e *Endpoint) VPNStatus() adapter.VPNStatus {
	return e.vpnStatus(e.client.Snapshot())
}

func (e *Endpoint) vpnStatus(snapshot *netbird.Snapshot) adapter.VPNStatus {
	status := adapter.VPNStatus{
		ProtocolName: C.VPNNetBird,
		Suspended:    snapshot.Suspended,
	}
	if snapshot.Suspended {
		return status
	}
	if snapshot.Error != nil && !E.IsClosed(snapshot.Error) {
		status.Error = snapshot.Error.Error()
	}
	if snapshot.LastError != nil {
		status.LastError = snapshot.LastError.Error()
	}
	if challenge := snapshot.Challenge; challenge != nil {
		links := &adapter.VPNAuthLinks{
			CanRequestDeviceCode: challenge.SupportsDeviceCode && challenge.DeviceCode == nil,
		}
		if challenge.LocalURL != "" {
			links.URLs = append(links.URLs, adapter.VPNAuthURL{URL: challenge.LocalURL, Local: true})
		}
		if code := challenge.DeviceCode; code != nil {
			links.URLs = append(links.URLs, adapter.VPNAuthURL{
				URL:      code.URL,
				Code:     code.UserCode,
				Deadline: code.Deadline,
			})
		}
		status.AuthChallenge = &adapter.VPNAuthChallenge{ID: challenge.ID, Error: challenge.Error, Links: links}
	}
	if snapshot.Online {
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

func (e *Endpoint) RequestDeviceCode(ctx context.Context, challengeID string) error {
	err := e.client.RequestDeviceCode(ctx, challengeID)
	if errors.Is(err, netbird.ErrNoPendingChallenge) {
		return adapter.ErrNoPendingVPNAuthChallenge
	}
	return err
}
