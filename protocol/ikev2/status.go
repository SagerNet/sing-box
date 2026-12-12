package ikev2

import (
	"net/netip"
	"slices"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common"
)

var _ adapter.IKEv2Endpoint = (*ClientEndpoint)(nil)

func (c *ClientEndpoint) IKEv2Status() adapter.IKEv2Status {
	var status adapter.IKEv2Status
	clientStatus := c.client.Status()
	if clientStatus.TerminalError != nil {
		status.Error = clientStatus.TerminalError.Error()
	}
	if clientStatus.LastError != nil {
		status.LastError = clientStatus.LastError.Error()
	}
	switch {
	case status.Error != "":
		status.State = adapter.IKEv2StateError
	case clientStatus.Ready:
		status.State = adapter.IKEv2StateConnected
		status.TunnelInfo = &adapter.IKEv2TunnelInfo{
			Server:        c.server,
			Transport:     string(clientStatus.Transport),
			LocalAddress:  clientStatus.LocalAddress,
			RemoteAddress: clientStatus.RemoteAddress,
			IPv4: common.Filter(clientStatus.Configuration.Addresses, func(address netip.Prefix) bool {
				return address.Addr().Is4()
			}),
			IPv6: common.Filter(clientStatus.Configuration.Addresses, func(address netip.Prefix) bool {
				return address.Addr().Is6()
			}),
			DNS:            slices.Clone(clientStatus.Configuration.DNS),
			MTU:            clientStatus.Configuration.MTU,
			ConnectedSince: clientStatus.EstablishedAt,
		}
	default:
		status.State = adapter.IKEv2StateConnecting
	}
	return status
}

func (c *ClientEndpoint) StatusUpdated() <-chan struct{} {
	return c.client.StatusUpdated()
}
