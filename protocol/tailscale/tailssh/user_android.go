//go:build with_tailscale && android

package tailssh

import (
	"context"
	"os/user"

	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/service"
)

func resolveLocalUserNative(ctx context.Context, username string) (*adapter.PlatformUser, error) {
	switch username {
	case "root":
		return &adapter.PlatformUser{Username: username, HomeDir: "/"}, nil
	case "shell":
		return &adapter.PlatformUser{Username: username, Uid: 2000, Gid: 2000, HomeDir: "/data/local"}, nil
	}
	packageManager := service.FromContext[adapter.NetworkManager](ctx).PackageManager()
	if packageManager == nil {
		return nil, E.New("package list unavailable")
	}
	uid, loaded := packageManager.IDByPackage(username)
	if !loaded {
		return nil, user.UnknownUserError(username)
	}
	return &adapter.PlatformUser{
		Username: username,
		Uid:      int(uid),
		Gid:      int(uid),
		HomeDir:  "/data/data/" + username,
	}, nil
}

func defaultShell() string {
	return "/system/bin/sh"
}
