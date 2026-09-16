//go:build with_tailscale && unix && !ios

package tailssh

import (
	"path/filepath"

	"github.com/sagernet/sing-box/adapter"
)

func selectShellBackend(platformInterface adapter.PlatformInterface) shellBackend {
	if platformInterface != nil && platformInterface.UsePlatformShell() {
		return &platformShellBackend{platform: platformInterface}
	}
	return &directShellBackend{}
}

type directShellBackend struct{}

func (b *directShellBackend) OpenSession(request shellRequest) (shellSession, error) {
	shell := request.User.Shell
	var args []string
	if request.Command != "" {
		args = []string{shell, "-c", request.Command}
	} else {
		args = []string{"-" + filepath.Base(shell)}
	}
	if request.Term != "" {
		return OpenPtyShell(shell, args, request.Env, request.User.HomeDir, request.User.Uid, request.User.Gid, request.User.Groups, request.Rows, request.Cols, request.WidthPixels, request.HeightPixels)
	}
	return OpenSocketpairShell(shell, args, request.Env, request.User.HomeDir, request.User.Uid, request.User.Gid, request.User.Groups)
}

func (b *directShellBackend) Close() error {
	return nil
}
