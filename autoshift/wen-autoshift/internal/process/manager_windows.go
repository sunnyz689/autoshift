//go:build windows

package process

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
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
	RunAsAdmin *bool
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
	path := expandPathWindows(opt.Path)
	if path == "" {
		return fmt.Errorf("start path is empty")
	}
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("start path %q not found: %w", path, err)
	}

	processName := strings.TrimSpace(opt.ProcessName)
	if processName == "" {
		processName = processNameFromPath(path)
	}

	if opt.RunAsAdmin != nil && *opt.RunAsAdmin {
		if err := m.startElevated(ctx, path, opt.Args, opt.WorkingDir); err != nil {
			return err
		}
		return m.waitForProcessStart(ctx, processName, 10*time.Second)
	}

	if err := m.startDirect(ctx, path, opt.Args, opt.WorkingDir); err != nil {
		if m.logger != nil {
			m.logger.Printf("unelevated start failed for %s: %v", path, err)
		}
		if elevErr := m.startElevated(ctx, path, opt.Args, opt.WorkingDir); elevErr != nil {
			return elevErr
		}
		return m.waitForProcessStart(ctx, processName, 10*time.Second)
	}
	if m.waitForProcessStart(ctx, processName, 10*time.Second) == nil {
		return nil
	}
	if m.logger != nil {
		m.logger.Printf("unelevated start had no visible response within 10s, retrying elevated launch: %s", path)
	}
	if err := m.startElevated(ctx, path, opt.Args, opt.WorkingDir); err != nil {
		return err
	}
	return m.waitForProcessStart(ctx, processName, 10*time.Second)
}

func (m *Manager) startDirect(ctx context.Context, path string, args []string, workingDir string) error {
	cmd := exec.CommandContext(ctx, path, args...)
	if workingDir != "" {
		cmd.Dir = expandPathWindows(workingDir)
	} else {
		cmd.Dir = filepath.Dir(path)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	if m.logger != nil {
		m.logger.Printf("started %s pid=%d", path, cmd.Process.Pid)
	}
	return nil
}

func (m *Manager) startElevated(ctx context.Context, path string, args []string, workingDir string) error {
	script := buildPowerShellRunAsScript(path, args, workingDir)
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-WindowStyle", "Hidden", "-Command", script)
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	if m.logger != nil {
		m.logger.Printf("requested elevated launch for %s", path)
	}
	return nil
}

func (m *Manager) waitForProcessStart(ctx context.Context, processName string, timeout time.Duration) error {
	name := strings.TrimSpace(processName)
	if name == "" {
		return nil
	}
	deadline := time.Now().Add(timeout)
	var stableSince time.Time
	for {
		running, err := m.IsRunning(name)
		if err == nil && running {
			if stableSince.IsZero() {
				stableSince = time.Now()
			}
			if time.Since(stableSince) >= 2*time.Second {
				return nil
			}
		} else {
			stableSince = time.Time{}
		}
		if time.Now().After(deadline) {
			if err != nil {
				return fmt.Errorf("timeout waiting for %s to start: %w", name, err)
			}
			return fmt.Errorf("timeout waiting for %s to start", name)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func (m *Manager) Stop(ctx context.Context, opt StopOptions) error {
	name := strings.TrimSpace(opt.ProcessName)
	if name == "" {
		return nil
	}

	running, err := m.IsRunning(name)
	if err != nil {
		return err
	}
	if !running {
		if m.logger != nil {
			m.logger.Printf("skip stop %s: process not running", name)
		}
		return nil
	}

	image := name
	if !strings.HasSuffix(strings.ToLower(image), ".exe") {
		image += ".exe"
	}

	waitSeconds := opt.WaitSeconds
	if waitSeconds <= 0 {
		waitSeconds = 8
	}
	waitTimeout := time.Duration(waitSeconds) * time.Second

	graceful := opt.Graceful
	if graceful {
		if err := m.execTaskKill(ctx, image, false); err == nil {
			if err := m.WaitForExit(ctx, name, waitTimeout); err == nil {
				return nil
			}
			if m.logger != nil {
				m.logger.Printf("graceful stop timeout for %s, falling back to force kill", name)
			}
		} else if m.logger != nil {
			m.logger.Printf("graceful stop failed for %s: %v", name, err)
		}
	}

	if err := m.execTaskKill(ctx, image, true); err != nil {
		return err
	}
	return m.WaitForExit(ctx, name, waitTimeout)
}

func (m *Manager) IsRunning(processName string) (bool, error) {
	name := strings.TrimSpace(processName)
	if name == "" {
		return false, nil
	}
	image := name
	if !strings.HasSuffix(strings.ToLower(image), ".exe") {
		image += ".exe"
	}

	cmd := exec.Command("tasklist", "/FI", fmt.Sprintf("IMAGENAME eq %s", image), "/FO", "CSV", "/NH")
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return false, fmt.Errorf("tasklist: %w: %s", err, string(out))
	}
	text := strings.ToLower(string(out))
	return strings.Contains(text, strings.ToLower(image)), nil
}

func (m *Manager) WaitForExit(ctx context.Context, processName string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		running, err := m.IsRunning(processName)
		if err != nil {
			return err
		}
		if !running {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timeout waiting for %s to exit", processName)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func (m *Manager) execTaskKill(ctx context.Context, image string, force bool) error {
	args := []string{"/IM", image, "/T"}
	if force {
		args = append(args, "/F")
	}
	cmd := exec.CommandContext(ctx, "taskkill", args...)
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("taskkill %s: %w: %s", image, err, strings.TrimSpace(string(out)))
	}
	if m.logger != nil {
		m.logger.Printf("stopped %s force=%v", image, force)
	}
	return nil
}

func hideWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

func processNameFromPath(path string) string {
	name := strings.TrimSpace(filepath.Base(strings.TrimSpace(path)))
	if name == "" {
		return ""
	}
	if ext := filepath.Ext(name); ext != "" {
		name = strings.TrimSuffix(name, ext)
	}
	return name
}

func expandPathWindows(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	expanded := os.ExpandEnv(trimmed)
	if strings.Contains(expanded, "%") {
		expanded = expandPercentVars(expanded)
	}
	return expanded
}

func expandPercentVars(s string) string {
	var out strings.Builder
	i := 0
	for i < len(s) {
		if s[i] != '%' {
			out.WriteByte(s[i])
			i++
			continue
		}
		j := strings.IndexByte(s[i+1:], '%')
		if j < 0 {
			out.WriteString(s[i:])
			break
		}
		j += i + 1
		key := s[i+1 : j]
		if key == "" {
			out.WriteString(s[i : j+1])
			i = j + 1
			continue
		}
		if repl := os.Getenv(key); repl != "" {
			out.WriteString(repl)
		} else {
			out.WriteString(s[i : j+1])
		}
		i = j + 1
	}
	return out.String()
}

func buildPowerShellRunAsScript(path string, args []string, workingDir string) string {
	var builder strings.Builder
	builder.WriteString("Start-Process -FilePath ")
	builder.WriteString(psSingleQuote(path))
	if len(args) > 0 {
		builder.WriteString(" -ArgumentList @(")
		for i, arg := range args {
			if i > 0 {
				builder.WriteString(",")
			}
			builder.WriteString(psSingleQuote(arg))
		}
		builder.WriteString(")")
	}
	if trimmed := strings.TrimSpace(workingDir); trimmed != "" {
		builder.WriteString(" -WorkingDirectory ")
		builder.WriteString(psSingleQuote(trimmed))
	}
	builder.WriteString(" -Verb RunAs | Out-Null")
	return builder.String()
}

func psSingleQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
