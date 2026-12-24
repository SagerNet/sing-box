package process

import (
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/sagernet/sing/common"

	"golang.org/x/sys/windows"
)

func FindRunning(paths []string) ([]string, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snapshot)
	running := make(map[string]bool)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		name := windows.UTF16ToString(entry.ExeFile[:])
		if !common.Any(paths, func(it string) bool { return strings.EqualFold(filepath.Base(it), name) }) {
			continue
		}
		processPath, err := getProcessPath(entry.ProcessID)
		if err == nil {
			running[strings.ToLower(processPath)] = true
		}
	}
	if err != windows.ERROR_NO_MORE_FILES {
		return nil, err
	}
	return common.Filter(paths, func(it string) bool { return running[strings.ToLower(it)] }), nil
}
