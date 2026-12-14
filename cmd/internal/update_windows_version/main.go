package main

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"

	"github.com/sagernet/sing-box/cmd/internal/build_shared"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common"
)

var (
	flagRunInCI    bool
	flagRunNightly bool
)

func init() {
	flag.BoolVar(&flagRunInCI, "ci", false, "Run in CI")
	flag.BoolVar(&flagRunNightly, "nightly", false, "Run nightly")
}

var versionPattern = regexp.MustCompile(`<Version>([^<]*)</Version>`)

func main() {
	flag.Parse()
	newVersion := common.Must1(build_shared.ReadTag())
	windowsPath := "../sing-box-for-windows"
	if flagRunInCI {
		windowsPath = "clients/windows"
	}
	propsPath := filepath.Join(common.Must1(filepath.Abs(windowsPath)), "Directory.Build.props")
	content := common.Must1(os.ReadFile(propsPath))
	match := versionPattern.FindSubmatch(content)
	if match == nil {
		log.Fatal("missing <Version> in ", propsPath)
	}
	currentVersion := string(match[1])
	if currentVersion == newVersion {
		log.Info("version not changed")
		return
	}
	log.Info("updated version from ", currentVersion, " to ", newVersion)
	if flagRunInCI && !flagRunNightly {
		log.Fatal("version changed, commit changes first.")
	}
	content = versionPattern.ReplaceAllLiteral(content, []byte("<Version>"+newVersion+"</Version>"))
	common.Must(os.WriteFile(propsPath, content, 0o644))
}
