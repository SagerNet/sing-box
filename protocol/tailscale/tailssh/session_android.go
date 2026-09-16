//go:build with_tailscale && android

package tailssh

import (
	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
)

func CheckServerSupport(platformInterface adapter.PlatformInterface) (string, error) {
	if platformInterface == nil {
		if !isPrivilegedUser() {
			return "", E.New("root is required in the command line client")
		}
		return "", nil
	}
	err := platformInterface.CheckPlatformShell()
	if err != nil {
		return "running without root, SSH sessions are limited to the sing-box user", nil
	}
	return "", nil
}

func lookupSFTPServer(platformInterface adapter.PlatformInterface) (string, error) {
	if platformInterface == nil {
		return "", E.New("sftp-server not found")
	}
	return platformInterface.LookupSFTPServer()
}
