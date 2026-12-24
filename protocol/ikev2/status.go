package ikev2

import (
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
)

var _ adapter.VPNEndpoint = (*ClientEndpoint)(nil)

func (c *ClientEndpoint) VPNStatus() adapter.VPNStatus {
	clientStatus := c.client.Status()
	status := adapter.VPNStatus{
		ProtocolName: C.VPNIKEv2,
		Suspended:    clientStatus.Suspended,
	}
	if clientStatus.TerminalError != nil {
		status.Error = clientStatus.TerminalError.Error()
	}
	if clientStatus.LastError != nil {
		status.LastError = clientStatus.LastError.Error()
	}
	if clientStatus.Ready {
		status.TunnelInfo = &adapter.VPNTunnelInfo{
			Server:         c.server,
			Transport:      string(clientStatus.Transport),
			LocalAddress:   clientStatus.LocalAddress,
			RemoteAddress:  clientStatus.RemoteAddress,
			DNS:            clientStatus.Configuration.DNS,
			MTU:            clientStatus.Configuration.MTU,
			ConnectedSince: clientStatus.EstablishedAt,
		}
		status.TunnelInfo.SetAddresses(clientStatus.Configuration.Addresses)
	}
	return status
}

func (c *ClientEndpoint) StatusUpdated() <-chan struct{} {
	return c.client.StatusUpdated()
}
