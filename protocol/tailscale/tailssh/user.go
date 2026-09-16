//go:build with_tailscale

package tailssh

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
)

func resolveLocalUser(ctx context.Context, platformInterface adapter.PlatformInterface, username string) (*adapter.PlatformUser, error) {
	var (
		localUser *adapter.PlatformUser
		err       error
	)
	if platformInterface != nil && platformInterface.UsePlatformShell() {
		localUser, err = platformInterface.LookupUser(username)
	} else {
		localUser, err = resolveLocalUserNative(ctx, username)
	}
	if err != nil {
		return nil, err
	}
	if localUser.Shell == "" {
		localUser.Shell = defaultShell()
	}
	return localUser, nil
}
