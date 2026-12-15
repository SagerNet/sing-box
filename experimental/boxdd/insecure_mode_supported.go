//go:build windows || linux

package main

import (
	"context"

	"github.com/sagernet/sing-box/experimental/desktop"
)

func registerSecurityPolicy(ctx context.Context, daemon *Daemon) {
	policy := desktop.RegisterSecurityPolicy(ctx, workingDirectory, workingDirectory, daemon.insecureModeEnabled)
	daemon.setRestrictedDirectory = func(directory string) {
		policy.SetDirectories(directory, directory)
	}
}

func insecureModeAvailable() bool {
	return true
}

func (d *Daemon) insecureModeEnabled() bool {
	settings, err := loadDaemonSettings(workingDirectory)
	if err != nil {
		return false
	}
	return settings.InsecureModeEnabled
}
