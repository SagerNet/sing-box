//go:build windows

package desktop

import (
	"path/filepath"
	"strings"
)

const platformName = "Windows"

func normalizeRestrictedPath(path string) string {
	return strings.ToLower(filepath.Clean(path))
}
