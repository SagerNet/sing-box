package oomkiller

import (
	"os"

	"github.com/sagernet/sing-box/common/filelock"
)

func lockDraft(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o666)
	if err != nil {
		return nil, err
	}
	err = filelock.TryLock(file)
	if err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

func unlockDraft(file *os.File) {
	filelock.Unlock(file)
	file.Close()
}
