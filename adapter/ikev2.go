package adapter

import (
	"net/netip"
	"time"
)

const (
	IKEv2StateConnecting = "connecting"
	IKEv2StateConnected  = "connected"
	IKEv2StateError      = "error"
)

type IKEv2Endpoint interface {
	Endpoint
	IKEv2Status() IKEv2Status
	StatusUpdated() <-chan struct{}
}

type IKEv2Status struct {
	State      string
	Error      string
	LastError  string
	TunnelInfo *IKEv2TunnelInfo
}

type IKEv2TunnelInfo struct {
	Server         string
	Transport      string
	LocalAddress   netip.AddrPort
	RemoteAddress  netip.AddrPort
	IPv4           []netip.Prefix
	IPv6           []netip.Prefix
	DNS            []netip.Addr
	MTU            uint32
	ConnectedSince time.Time
}
