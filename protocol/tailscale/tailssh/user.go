//go:build with_tailscale

package tailssh

import (
	"errors"
	"os/user"

	"github.com/sagernet/sing-box/adapter"
	tsssh "github.com/sagernet/sing-tailscale/tailssh"
	E "github.com/sagernet/sing/common/exceptions"
)

type systemUser struct {
	*adapter.PlatformUser
}

func (u systemUser) IsRoot() bool {
	return u.Username == "root" || u.Uid == 0
}

func (u systemUser) SameAccount(other systemUser) bool {
	return u.Username == other.Username && u.Uid == other.Uid && u.Gid == other.Gid
}

func (s *Server) lookupUser(username string) (systemUser, error) {
	var (
		platformUser *adapter.PlatformUser
		err          error
	)
	if s.platformInterface != nil && s.platformInterface.UsePlatformShell() {
		platformUser, err = s.platformInterface.LookupUser(username)
	} else {
		platformUser, err = resolveLocalUserNative(s.serverCtx, username)
	}
	if err != nil {
		_, nameMissing := errors.AsType[user.UnknownUserError](err)
		_, uidMissing := errors.AsType[user.UnknownUserIdError](err)
		if nameMissing || uidMissing {
			err = E.Cause1(tsssh.ErrUserNotFound, err)
		}
		return systemUser{}, err
	}
	if platformUser.Shell == "" {
		platformUser.Shell = defaultShell()
	}
	return systemUser{platformUser}, nil
}
