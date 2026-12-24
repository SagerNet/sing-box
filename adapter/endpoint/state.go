//go:build with_tailscale || with_netbird

package endpoint

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/filelock"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/service/filemanager"
)

func SameStateDirectory(ctx context.Context, first, second string) bool {
	if first == second {
		return true
	}
	firstInfo, err := filemanager.Stat(ctx, first)
	if err != nil {
		return false
	}
	secondInfo, err := filemanager.Stat(ctx, second)
	return err == nil && os.SameFile(firstInfo, secondInfo)
}

func LockStateDirectory(ctx context.Context, scope *adapter.Scope, name, directory, lockFileName string) error {
	lockFile, err := filemanager.OpenFile(ctx, filepath.Join(directory, lockFileName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return E.Cause(err, "open ", name, " state directory lock")
	}
	err = filelock.TryLock(lockFile)
	if err != nil {
		lockFile.Close()
		if errors.Is(err, filelock.ErrLocked) {
			return E.New(name, " state directory is already in use: ", directory)
		}
		return E.Cause(err, "lock ", name, " state directory ", directory)
	}
	scope.Add(func() error {
		return E.Errors(filelock.Unlock(lockFile), lockFile.Close())
	})
	return nil
}
