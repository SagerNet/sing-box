//go:build linux

package desktop

import "path/filepath"

const platformName = "Linux"

func normalizeRestrictedPath(path string) string {
	return filepath.Clean(path)
}
