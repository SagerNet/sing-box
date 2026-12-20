//go:build darwin || linux || windows

package libbox

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	C "github.com/sagernet/sing-box/constant"
	E "github.com/sagernet/sing/common/exceptions"
)

type reportMetadata struct {
	Source              string          `json:"source,omitempty"`
	BundleIdentifier    string          `json:"bundleIdentifier,omitempty"`
	ProcessName         string          `json:"processName,omitempty"`
	ProcessPath         string          `json:"processPath,omitempty"`
	StartedAt           string          `json:"startedAt,omitempty"`
	AppVersion          string          `json:"appVersion,omitempty"`
	AppMarketingVersion string          `json:"appMarketingVersion,omitempty"`
	CoreVersion         string          `json:"coreVersion,omitempty"`
	GoVersion           string          `json:"goVersion,omitempty"`
	Platform            json.RawMessage `json:"platform,omitempty"`
}

func baseReportMetadata() reportMetadata {
	processPath, _ := os.Executable()
	processName := filepath.Base(processPath)
	if processName == "." {
		processName = ""
	}
	return reportMetadata{
		Source:              sCrashReportSource,
		ProcessName:         processName,
		ProcessPath:         processPath,
		AppVersion:          sAppVersion,
		AppMarketingVersion: sAppMarketingVersion,
		CoreVersion:         C.Version,
		GoVersion:           GoVersion(),
		Platform:            sPlatformMetadata,
	}
}

func writeReportFile(destPath string, name string, content []byte) error {
	filePath := filepath.Join(destPath, name)
	err := os.WriteFile(filePath, content, 0o666)
	if err != nil {
		return err
	}
	chownReport(filePath)
	return nil
}

func writeReportMetadata(destPath string, metadata any) error {
	data, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	return writeReportFile(destPath, "metadata.json", data)
}

func copyConfigSnapshot(destPath string) {
	copyConfigSnapshotFrom(destPath, configSnapshotPath(), nil)
}

func copyConfigSnapshotFrom(destPath string, snapshotPath string, original os.FileInfo) {
	content, err := os.ReadFile(snapshotPath)
	if err != nil || len(bytes.TrimSpace(content)) == 0 {
		return
	}
	if original != nil {
		current, err := os.Stat(snapshotPath)
		if err != nil || !os.SameFile(original, current) || original.Size() != current.Size() || !original.ModTime().Equal(current.ModTime()) {
			return
		}
	}
	writeReportFile(destPath, configSnapshotFileName, content)
}

func platformSnapshotPath() string {
	return filepath.Join(sWorkingPath, "PlatformMetadata-"+sCrashReportSource+".json")
}

func savePlatformSnapshot() {
	snapshotPath := platformSnapshotPath()
	if sPlatformMetadata == nil {
		os.Remove(snapshotPath)
		return
	}
	os.WriteFile(snapshotPath, sPlatformMetadata, 0o666)
	chownReport(snapshotPath)
}

func readPlatformSnapshot() json.RawMessage {
	content, err := os.ReadFile(platformSnapshotPath())
	if err != nil || !json.Valid(content) {
		return nil
	}
	return content
}

func chownReport(path string) {
	if runtime.GOOS != "android" && runtime.GOOS != "windows" {
		os.Chown(path, os.Getuid(), os.Getgid())
	}
}

func archiveReport(reportsDir string, timestamp time.Time, write func(string) error) error {
	err := os.MkdirAll(reportsDir, 0o777)
	if err != nil {
		return err
	}
	chownReport(reportsDir)
	directory, err := os.MkdirTemp(filepath.Dir(reportsDir), ".report-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(directory)
	chownReport(directory)
	err = write(directory)
	if err != nil {
		return err
	}
	baseName := timestamp.UTC().Format("2006-01-02T15-04-05")
	for i := 0; i <= 1000; i++ {
		name := baseName
		if i > 0 {
			name += "-" + strconv.Itoa(i)
		}
		target := filepath.Join(reportsDir, name)
		err = os.Rename(directory, target)
		if err == nil {
			return nil
		}
		if _, statErr := os.Lstat(target); statErr != nil {
			return err
		}
	}
	return E.New("no available report path for ", baseName)
}
