package process

import (
	"log"
	"os"
	"strings"
	"testing"
)

func TestNewManager(t *testing.T) {
	if got := NewManager(log.Default()); got == nil {
		t.Fatal("manager is nil")
	}
}

func TestProcessNameFromPath(t *testing.T) {
	if got := processNameFromPath(`F:\slow_sw\ai\WorkBuddy\WorkBuddy.exe`); got != "WorkBuddy" {
		t.Fatalf("expected WorkBuddy, got %s", got)
	}
	if got := processNameFromPath("workbuddy.exe"); got != "workbuddy" {
		t.Fatalf("expected workbuddy, got %s", got)
	}
}

func TestBuildPowerShellRunAsScript(t *testing.T) {
	script := buildPowerShellRunAsScript(`F:\slow_sw\tools\Proxifier\Proxifier.exe`, []string{"-a", "x y", "quote'check"}, `C:\Work Dir`)
	if script == "" {
		t.Fatal("script is empty")
	}
	for _, want := range []string{"Start-Process", "-Verb RunAs", "'F:\\slow_sw\\tools\\Proxifier\\Proxifier.exe'", "'x y'", "'quote''check'", "'C:\\Work Dir'"} {
		if !strings.Contains(script, want) {
			t.Fatalf("expected script to contain %q, got %s", want, script)
		}
	}
}

func TestExpandPathWindowsPercentVars(t *testing.T) {
	old := os.Getenv("LOCALAPPDATA")
	defer func() { _ = os.Setenv("LOCALAPPDATA", old) }()
	_ = os.Setenv("LOCALAPPDATA", `C:\Users\wind\AppData\Local`)

	got := expandPathWindows(`%LOCALAPPDATA%\Microsoft\OneDrive\OneDrive.exe`)
	want := `C:\Users\wind\AppData\Local\Microsoft\OneDrive\OneDrive.exe`
	if got != want {
		t.Fatalf("expected %s, got %s", want, got)
	}
}
