package adapter

import (
	"context"
	"net/netip"
	"time"

	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
)

const (
	VPNStateConnecting  = "connecting"
	VPNStateAuthPending = "auth-pending"
	VPNStateConnected   = "connected"
	VPNStateSuspended   = "suspended"
	VPNStateError       = "error"
)

var ErrNoPendingVPNAuthChallenge = E.New("no pending VPN authentication challenge")

type VPNEndpoint interface {
	Endpoint
	VPNStatus() VPNStatus
	StatusUpdated() <-chan struct{}
}

type VPNAuthEndpoint interface {
	VPNEndpoint
	CompleteAuthChallenge(challengeID string, response VPNAuthResponse) error
	CancelAuthChallenge(challengeID string) error
}

type VPNDeviceAuthEndpoint interface {
	VPNAuthEndpoint
	RequestDeviceCode(ctx context.Context, challengeID string) error
}

type VPNStatus struct {
	ProtocolName  string
	Suspended     bool
	AuthChallenge *VPNAuthChallenge
	Error         string
	LastError     string
	TunnelInfo    *VPNTunnelInfo
}

func (s VPNStatus) State() string {
	switch {
	case s.AuthChallenge != nil:
		return VPNStateAuthPending
	case s.Error != "":
		return VPNStateError
	case s.TunnelInfo != nil:
		return VPNStateConnected
	case s.Suspended:
		return VPNStateSuspended
	default:
		return VPNStateConnecting
	}
}

type VPNTunnelInfo struct {
	Server         string
	Flavor         string
	Transport      string
	Network        string
	Cipher         string
	AuthMethod     string
	LocalAddress   netip.AddrPort
	RemoteAddress  netip.AddrPort
	IPv4           []netip.Prefix
	IPv6           []netip.Prefix
	DNS            []netip.Addr
	MTU            uint32
	ConnectedSince time.Time
}

func (i *VPNTunnelInfo) SetAddresses(addresses []netip.Prefix) {
	i.IPv4 = common.Filter(addresses, func(address netip.Prefix) bool {
		return address.Addr().Is4()
	})
	i.IPv6 = common.Filter(addresses, func(address netip.Prefix) bool {
		return address.Addr().Is6()
	})
}

type VPNAuthChallenge struct {
	ID                 string
	Banner             string
	Message            string
	Error              string
	Username           string
	Deadline           time.Time
	Form               *VPNAuthForm
	OpenURL            string
	Browser            *VPNBrowserRequest
	LocalURL           string
	SupportsDeviceCode bool
	DeviceCode         *VPNDeviceCode
}

type VPNDeviceCode struct {
	URL      string
	UserCode string
	Deadline time.Time
}

type VPNAuthForm struct {
	Fields []VPNAuthFormField
}

type VPNAuthFormField struct {
	SubmissionKey string
	Name          string
	Label         string
	Kind          string
	Value         string
	Options       []VPNAuthFormChoice
}

type VPNAuthFormChoice struct {
	Value string
	Label string
}

type VPNBrowserRequest struct {
	URL      string
	CacheID  string
	Callback *VPNBrowserCallback
	Cookies  *VPNBrowserCookies
	Headers  *VPNBrowserHeaders
}

type VPNBrowserCallback struct {
	Prefixes []string
}

type VPNBrowserCookies struct {
	FinalURL   string
	Names      []string
	EarlyNames []string
}

type VPNBrowserHeaders struct {
	Required     []string
	Alternatives []string
}

type VPNAuthResponse struct {
	Form    *VPNAuthFormResponse
	Browser *VPNBrowserResult
}

type VPNAuthFormResponse struct {
	Values map[string]string
}

type VPNBrowserResult struct {
	FinalURL string
	Cookies  []VPNBrowserCookie
	Headers  []VPNBrowserHeader
}

type VPNBrowserCookie struct {
	Name  string
	Value string
}

type VPNBrowserHeader struct {
	Name   string
	Values []string
}
