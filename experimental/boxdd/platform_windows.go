package main

import (
	"os"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/experimental/desktop"

	"golang.org/x/sys/windows"
)

type windowsPlatformInterface struct {
	*desktop.WindowsPlatform
	daemon       *Daemon
	daemonSigner []byte
}

func newPlatformInterface(daemonInstance *Daemon) (daemonPlatform, error) {
	platform, err := desktop.NewWindowsPlatform(listenAddress == "", func() *daemon.StartedService { return daemonInstance.startedService })
	if err != nil {
		return nil, err
	}
	return &windowsPlatformInterface{WindowsPlatform: platform, daemon: daemonInstance}, nil
}

func (p *windowsPlatformInterface) PrepareOwner(identity peerIdentity) error {
	return p.WindowsPlatform.PrepareOwner(identity.UserID, identity.SessionID, func() (windows.Token, error) {
		return p.daemon.duplicatePeerImpersonationToken(identity)
	})
}

func (p *windowsPlatformInterface) RestoreOwner(state ownerState) error {
	return p.WindowsPlatform.RestoreOwner(state.UserID, state.SessionID)
}

func (p *windowsPlatformInterface) HandleSessionChange(eventType uint32, sessionID uint32, state ownerState) (uint32, bool, error) {
	return p.WindowsPlatform.HandleSessionChange(eventType, sessionID, state.UserID)
}

func (d *Daemon) handlePlatformSessionChange(eventType uint32, sessionID uint32) error {
	d.lifecycleAccess.Lock()
	defer d.lifecycleAccess.Unlock()
	if d.closed || d.platform == nil {
		return nil
	}
	state, err := loadOwnerState()
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	newSessionID, changed, err := d.platform.HandleSessionChange(eventType, sessionID, state)
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	return saveOwner(state.UserID, newSessionID)
}

var _ daemonPlatform = (*windowsPlatformInterface)(nil)
