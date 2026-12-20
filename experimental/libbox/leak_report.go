//go:build darwin || linux || windows

package libbox

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/sagernet/sing-box/common/leakcheck"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common/byteformats"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/memory"
)

type leakReportMetadata struct {
	crashReportMetadata
	Kind             string `json:"kind"`
	Reason           string `json:"reason"`
	ClosingAt        string `json:"closingAt,omitempty"`
	StoppedAt        string `json:"stoppedAt,omitempty"`
	LeakedGoroutines int    `json:"leakedGoroutines,string,omitempty"`
	MemoryUsage      string `json:"memoryUsage,omitempty"`
	AvailableMemory  string `json:"availableMemory,omitempty"`
}

var leakReportOwner struct {
	sync.RWMutex
	generation uint64
}

func invalidateLeakReports() {
	leakReportOwner.Lock()
	leakReportOwner.generation++
	leakReportOwner.Unlock()
}

func NewLeakReporter() func(leakcheck.Result) {
	leakReportOwner.RLock()
	defer leakReportOwner.RUnlock()
	owner := leakReportOwner.generation
	reportsDir := filepath.Join(sWorkingPath, "crash_reports")
	base := baseReportMetadata()
	configPath := configSnapshotPath()
	configInfo, _ := os.Stat(configPath)
	return func(result leakcheck.Result) {
		leakReportOwner.RLock()
		defer leakReportOwner.RUnlock()
		if owner != leakReportOwner.generation {
			return
		}
		err := archiveReport(reportsDir, result.CheckedAt, func(directory string) error {
			metadata := leakReportMetadata{
				crashReportMetadata: crashReportMetadata{
					reportMetadata: base,
					CrashedAt:      result.CheckedAt.UTC().Format(time.RFC3339),
				},
				Kind:             "leak",
				Reason:           result.Reason,
				LeakedGoroutines: result.LeakedGoroutines,
			}
			metadata.StartedAt = result.StartedAt.UTC().Format(time.RFC3339)
			if result.Reason == leakcheck.ReasonCloseTimeout {
				metadata.ClosingAt = result.ClosingAt.UTC().Format(time.RFC3339)
			} else {
				metadata.StoppedAt = result.StoppedAt.UTC().Format(time.RFC3339)
			}
			if result.Session == leakcheck.CurrentSession() {
				metadata.MemoryUsage = byteformats.FormatMemoryBytes(memory.Total())
				if available := memory.Available(); available > 0 {
					metadata.AvailableMemory = byteformats.FormatMemoryBytes(available)
				}
				writeRuntimeSnapshot(directory, "")
				if len(result.Configuration) > 0 {
					writeReportFile(directory, configSnapshotFileName, result.Configuration)
				} else if configInfo != nil && (result.Reason == leakcheck.ReasonStop || !configInfo.ModTime().Before(result.StartedAt)) {
					copyConfigSnapshotFrom(directory, configPath, configInfo)
				}
				if result.Session != leakcheck.CurrentSession() {
					return context.Canceled
				}
			}
			err := writeReportFile(directory, "leak.txt", result.Stacks)
			if err != nil {
				return err
			}
			return writeReportMetadata(directory, metadata)
		})
		if err != nil && !E.IsClosedOrCanceled(err) {
			log.StdLogger().Error(E.Cause(err, "archive leak report"))
		}
	}
}
