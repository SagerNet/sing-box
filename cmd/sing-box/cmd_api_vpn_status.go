package main

import (
	"strings"
	"time"

	"github.com/sagernet/sing-box/daemon"
	F "github.com/sagernet/sing/common/format"
)

func (v *vpnCommand) writeStatus(endpoint *daemon.VPNEndpointStatus) {
	var block blockWriter
	block.addLine("Endpoint", endpoint.EndpointTag)
	if v.endpointType == "" {
		block.addLine("Protocol", endpoint.ProtocolName)
	}
	block.addLine("State", endpoint.State)
	addDetail := func(label string, value string) {
		if value != "" {
			block.addLine(label, value)
		}
	}
	challenge := endpoint.AuthChallenge
	tunnel := endpoint.TunnelInfo
	switch {
	case challenge != nil:
		switch request := challenge.Challenge.(type) {
		case *daemon.VPNAuthChallenge_Form:
			block.addLine("Challenge", F.ToString("form (", len(request.Form.Fields), " fields)"))
		case *daemon.VPNAuthChallenge_OpenURL:
			block.addLine("Challenge", "open-url")
			block.addLine("URL", request.OpenURL)
		case *daemon.VPNAuthChallenge_Browser:
			switch request.Browser.Mode.(type) {
			case *daemon.VPNBrowserRequest_Callback:
				block.addLine("Challenge", "browser (callback)")
			case *daemon.VPNBrowserRequest_Cookies:
				block.addLine("Challenge", "browser (cookies)")
			case *daemon.VPNBrowserRequest_Headers:
				block.addLine("Challenge", "browser (headers)")
			default:
				block.addLine("Challenge", "browser")
			}
		default:
			if challenge.SupportsDeviceCode {
				block.addLine("Challenge", "device code (not requested)")
			} else {
				block.addLine("Challenge", "message")
			}
		}
		addDetail("Code", challenge.GetDeviceCode().GetUserCode())
		addDetail("Local URL", challenge.LocalURL)
		addDetail("Message", challenge.Message)
		if challenge.Deadline != 0 {
			block.addLine("Deadline", "in "+formatAuthDeadline(challenge.Deadline))
		}
		addDetail("Error", challenge.Error)
	case tunnel != nil:
		addDetail("Server", tunnel.Server)
		addDetail("Flavor", tunnel.Flavor)
		addDetail("Transport", tunnel.Transport)
		addDetail("Network", tunnel.Network)
		addDetail("Cipher", tunnel.Cipher)
		addDetail("Authentication", tunnel.AuthMethod)
		addDetail("Local address", tunnel.LocalAddress)
		addDetail("Remote address", tunnel.RemoteAddress)
		addDetail("IPv4", strings.Join(tunnel.Ipv4, ", "))
		addDetail("IPv6", strings.Join(tunnel.Ipv6, ", "))
		addDetail("DNS", strings.Join(tunnel.Dns, ", "))
		if tunnel.Mtu > 0 {
			block.addLine("MTU", F.ToString(tunnel.Mtu))
		}
		if tunnel.ConnectedSince != 0 {
			since := time.Unix(tunnel.ConnectedSince, 0).Local()
			block.addLine("Connected since", since.Format(time.RFC3339)+" ("+time.Since(since).Truncate(time.Second).String()+")")
		}
	case endpoint.Error != "":
		block.addLine("Error", endpoint.Error)
	default:
		addDetail("Last error", endpoint.LastError)
	}
	block.flush()
	if challenge != nil {
		writeStderrLine("")
		writeStderrLine(`run "sing-box api ` + v.domain + ` auth" to continue`)
	}
}

func formatAuthDeadline(deadline int64) string {
	return max(time.Until(time.Unix(deadline, 0)).Truncate(time.Second), 0).String()
}
