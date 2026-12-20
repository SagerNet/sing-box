package desktop

import (
	"encoding/json"
	"io/fs"
	"path"
	"strings"
	"time"
)

type ReportInfo struct {
	Timestamp int64
	Kind      string
}

func ReadReportInfo(directory fs.FS, timestampKey string) ReportInfo {
	var info ReportInfo
	content, err := fs.ReadFile(directory, "metadata.json")
	if err == nil {
		var metadata map[string]any
		if json.Unmarshal(content, &metadata) == nil {
			info.Kind, _ = metadata["kind"].(string)
			timestamp, _ := metadata[timestampKey].(string)
			if parsed, err := time.Parse(time.RFC3339, timestamp); err == nil && !parsed.IsZero() {
				info.Timestamp = parsed.UnixMilli()
				return info
			}
		}
	}
	if stat, err := fs.Stat(directory, "."); err == nil {
		info.Timestamp = stat.ModTime().UnixMilli()
	}
	return info
}

func IsCrashReportAttachment(name string) bool {
	return name == "runtime.json" || path.Ext(name) == ".pb" || strings.EqualFold(path.Ext(name), ".dmp")
}
