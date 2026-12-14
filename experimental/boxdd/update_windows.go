//go:build windows

package main

func (d *Daemon) installUpdate(identity peerIdentity, installerPath string) (*InstallUpdateResponse, error) {
	platform := d.platform.(*windowsPlatformInterface)
	result, err := platform.InstallUpdate(installerPath, identity.SessionID, platform.daemonSigner)
	if err != nil {
		return nil, err
	}
	return &InstallUpdateResponse{Result: InstallUpdateResult(result)}, nil
}
