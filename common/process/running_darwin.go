package process

import (
	"github.com/sagernet/sing/common"

	"golang.org/x/sys/unix"
)

func FindRunning(paths []string) ([]string, error) {
	// PROC_INFO_CALL_LISTPIDS is denied by the App Sandbox, while this sysctl is not.
	processes, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	running := make(map[string]bool)
	for _, process := range processes {
		processPath, err := getExecPathFromPID(uint32(process.Proc.P_pid))
		if err == nil {
			running[processPath] = true
		}
	}
	return common.Filter(paths, func(it string) bool { return running[it] }), nil
}
