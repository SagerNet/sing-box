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
		case *daemon.VPNAuthChallenge_Links:
			block.addLine("Challenge", "links")
			for _, link := range activeAuthURLs(request.Links) {
				if link.Local {
					block.addLine("Local URL", link.Url)
				} else {
					block.addLine("URL", link.Url)
				}
				addDetail("Code", link.Code)
				if link.Deadline != 0 {
					block.addLine("URL expires", "in "+formatAuthDeadline(link.Deadline))
				}
			}
			if request.Links.CanRequestDeviceCode {
				block.addLine("Device code", "available")
			}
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
			block.addLine("Challenge", "message")
		}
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
	if challenge != nil && v.authCommand != "" {
		writeStderrLine("")
		writeStderrLine(`run "sing-box api ` + v.authCommand + `" to continue`)
	}
}

func formatAuthDeadline(deadline int64) string {
	return max(time.Until(time.Unix(deadline, 0)).Truncate(time.Second), 0).String()
}
