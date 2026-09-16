//go:build with_tailscale && unix && !android && !ios

package tailssh

import (
	"os"

	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
)

func CheckServerSupport(platformInterface adapter.PlatformInterface) (string, error) {
	if platformInterface != nil && platformInterface.UnderNetworkExtension() {
		if !platformInterface.UsePlatformShell() {
			return "", E.New("SSH server is not supported in the App Store version of sing-box")
		}
		err := platformInterface.CheckPlatformShell()
		if err != nil {
			return "", E.Cause(err, "missing Root Helper")
		}
		return "", nil
	}
	if !isPrivilegedUser() {
		return "running without root, SSH sessions are limited to the current user", nil
	}
	return "", nil
}

func lookupSFTPServer(_ adapter.PlatformInterface) (string, error) {
	for _, path := range []string{
		"/usr/libexec/sftp-server",
		"/usr/lib/openssh/sftp-server",
		"/usr/lib/ssh/sftp-server",
		"/usr/libexec/openssh/sftp-server",
	} {
		_, err := os.Stat(path)
		if err == nil {
			return path, nil
		}
	}
	return "", E.New("sftp-server not found")
}
