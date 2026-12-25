package build_shared

import (
	"bytes"
	"os"
	"path/filepath"

	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/shell"
)

func StageWintun(architecture string, outputDirectory string) error {
	moduleDirectory, err := shell.Exec("go", "list", "-m", "-f", "{{.Dir}}", "github.com/sagernet/sing-tun").ReadOutput()
	if err != nil {
		return E.Cause(err, "locate sing-tun module directory")
	}
	if architecture == "386" {
		architecture = "x86"
	}
	assetDirectory := filepath.Join(moduleDirectory, "internal", "wintun")
	err = os.MkdirAll(filepath.Join(outputDirectory, "licenses"), 0o755)
	if err != nil {
		return err
	}
	for source, target := range map[string]string{
		filepath.Join(architecture, "wintun.dll"): "wintun.dll",
		"LICENSE.txt": filepath.Join("licenses", "wintun.txt"),
	} {
		content, err := os.ReadFile(filepath.Join(assetDirectory, source))
		if err != nil {
			return err
		}
		err = StageFile(filepath.Join(outputDirectory, target), content)
		if err != nil {
			return err
		}
	}
	return nil
}

func StageFile(targetPath string, content []byte) error {
	staged, err := os.ReadFile(targetPath)
	if err == nil && bytes.Equal(staged, content) {
		return nil
	}
	return os.WriteFile(targetPath, content, 0o644)
}
