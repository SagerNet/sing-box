package process

import (
	"strconv"

	"github.com/sagernet/sing/common"
)

func FindRunning(paths []string) ([]string, error) {
	names, err := readDirNames(pathProc)
	if err != nil {
		return nil, err
	}
	running := make(map[string]bool)
	for _, name := range names {
		pid, err := strconv.Atoi(name)
		if err != nil {
			continue
		}
		processPath, err := readProcessExe(pid)
		if err == nil {
			running[processPath] = true
		}
	}
	return common.Filter(paths, func(it string) bool { return running[it] }), nil
}
