//go:build !windows

package main

import (
	"fmt"
	"log"

	"wen-autoshift/internal/engine"
)

func runWithTray(runner *engine.Engine, logger *log.Logger, configPath string, requestedProfile string) error {
	_ = runner
	_ = logger
	_ = configPath
	_ = requestedProfile
	return fmt.Errorf("tray mode is only supported on windows")
}
