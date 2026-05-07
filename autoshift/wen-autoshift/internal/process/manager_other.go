//go:build !windows

package process

import (
	"context"
	"fmt"
	"log"
	"os/exec"
	"time"
)

type Manager struct {
	logger *log.Logger
}

type StartOptions struct {
	Path       string
	ProcessName string
	Args       []string
	WorkingDir string
}

type StopOptions struct {
	ProcessName string
	Graceful    bool
	WaitSeconds int
}

func NewManager(logger *log.Logger) *Manager {
	return &Manager{logger: logger}
}

func (m *Manager) Start(ctx context.Context, opt StartOptions) error {
	cmd := exec.CommandContext(ctx, opt.Path, opt.Args...)
	if opt.WorkingDir != "" {
		cmd.Dir = opt.WorkingDir
	}
	return cmd.Start()
}

func (m *Manager) Stop(ctx context.Context, opt StopOptions) error {
	return fmt.Errorf("process stop is only implemented on windows in this pilot")
}

func (m *Manager) IsRunning(processName string) (bool, error) {
	return false, nil
}

func (m *Manager) WaitForExit(ctx context.Context, processName string, timeout time.Duration) error {
	return nil
}
