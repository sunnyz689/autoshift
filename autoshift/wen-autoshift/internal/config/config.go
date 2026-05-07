package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	KindStart    = "start"
	KindStop     = "stop"
	KindSaveStop = "save_stop"
	KindGate     = "gate"
	KindNoop     = "noop"

	StartPolicyKeepRunning = "keep_running"
	StartPolicyStartOnce   = "start_once"
)

type File struct {
	MachineName string             `json:"machine_name"`
	LogFile     string             `json:"log_file"`
	TickSeconds int                `json:"tick_seconds"`
	Profiles    map[string]Profile `json:"profiles"`
}

type Profile struct {
	WorkStart             string `json:"work_start"`
	OffWorkStart          string `json:"offwork_start"`
	PromptOnActive        bool   `json:"prompt_on_active"`
	SuppressPrompts       bool   `json:"suppress_prompts"`
	PromptTimeoutSeconds  int    `json:"prompt_timeout_seconds"`
	SnoozeMinutes         int    `json:"snooze_minutes"`
	StartupStaggerSeconds int    `json:"startup_stagger_seconds"`
	HealthCheckSeconds    int    `json:"health_check_seconds"`
	WorkMode              Mode   `json:"work_mode"`
	OffWorkMode           Mode   `json:"offwork_mode"`
}

type Mode struct {
	Name    string   `json:"name"`
	Actions []Action `json:"actions"`
}

type Action struct {
	Name              string   `json:"name"`
	Kind              string   `json:"kind"`
	StartPolicy       string   `json:"start_policy,omitempty"`
	ExecPath          string   `json:"exec_path"`
	Args              []string `json:"args"`
	WorkingDir        string   `json:"working_dir"`
	ProcessName       string   `json:"process_name"`
	RunAsAdmin        *bool    `json:"run_as_admin,omitempty"`
	Enabled           bool     `json:"enabled"`
	DelaySeconds      int      `json:"delay_seconds"`
	RetryCount        int      `json:"retry_count"`
	RetryDelaySeconds int      `json:"retry_delay_seconds"`
	SaveBeforeStop    bool     `json:"save_before_stop"`
	GateMessage       string   `json:"gate_message"`
}

func Load(path string) (*File, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cfg File
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return &cfg, nil
}

func (f *File) Validate() error {
	if f == nil {
		return fmt.Errorf("config is nil")
	}
	if len(f.Profiles) == 0 {
		return fmt.Errorf("at least one profile is required")
	}
	if f.TickSeconds <= 0 {
		f.TickSeconds = 30
	}
	for name, profile := range f.Profiles {
		if err := profile.Validate(); err != nil {
			return fmt.Errorf("profile %s: %w", name, err)
		}
		f.Profiles[name] = profile
	}
	return nil
}

func (f *File) ResolveProfile(name string) (string, Profile, error) {
	if name != "" {
		if profile, ok := f.Profiles[name]; ok {
			return name, profile, nil
		}
		return "", Profile{}, fmt.Errorf("profile %q not found", name)
	}
	if f.MachineName != "" {
		if profile, ok := f.Profiles[strings.ToLower(f.MachineName)]; ok {
			return strings.ToLower(f.MachineName), profile, nil
		}
		if profile, ok := f.Profiles[f.MachineName]; ok {
			return f.MachineName, profile, nil
		}
	}
	for name, profile := range f.Profiles {
		return name, profile, nil
	}
	return "", Profile{}, fmt.Errorf("no profile available")
}

func (p Profile) Validate() error {
	if p.WorkStart == "" {
		return fmt.Errorf("work_start is required")
	}
	if p.OffWorkStart == "" {
		return fmt.Errorf("offwork_start is required")
	}
	if _, err := time.Parse("15:04", p.WorkStart); err != nil {
		return fmt.Errorf("invalid work_start: %w", err)
	}
	if _, err := time.Parse("15:04", p.OffWorkStart); err != nil {
		return fmt.Errorf("invalid offwork_start: %w", err)
	}
	if p.PromptTimeoutSeconds <= 0 {
		p.PromptTimeoutSeconds = 60
	}
	if p.SnoozeMinutes <= 0 {
		p.SnoozeMinutes = 15
	}
	if p.StartupStaggerSeconds < 0 {
		p.StartupStaggerSeconds = 0
	}
	if p.HealthCheckSeconds <= 0 {
		p.HealthCheckSeconds = 60
	}
	if err := p.WorkMode.Validate(); err != nil {
		return fmt.Errorf("work_mode: %w", err)
	}
	if err := p.OffWorkMode.Validate(); err != nil {
		return fmt.Errorf("offwork_mode: %w", err)
	}
	return nil
}

func (m Mode) Validate() error {
	if m.Name == "" {
		return fmt.Errorf("name is required")
	}
	for _, action := range m.Actions {
		if err := action.Validate(); err != nil {
			return fmt.Errorf("action %s: %w", action.Name, err)
		}
	}
	return nil
}

func (a Action) Validate() error {
	if a.Name == "" {
		return fmt.Errorf("name is required")
	}
	if a.Kind == "" {
		return fmt.Errorf("kind is required")
	}
	switch a.Kind {
	case KindStart, KindStop, KindSaveStop, KindGate, KindNoop:
	default:
		return fmt.Errorf("unsupported kind %q", a.Kind)
	}
	if a.DelaySeconds < 0 {
		return fmt.Errorf("delay_seconds cannot be negative")
	}
	if a.RetryCount < 0 {
		return fmt.Errorf("retry_count cannot be negative")
	}
	if a.RetryDelaySeconds < 0 {
		return fmt.Errorf("retry_delay_seconds cannot be negative")
	}
	if a.StartPolicy != "" {
		switch a.StartPolicy {
		case StartPolicyKeepRunning, StartPolicyStartOnce:
		default:
			return fmt.Errorf("unsupported start_policy %q", a.StartPolicy)
		}
	}
	return nil
}

func (a Action) ExpandedPath() string {
	return os.ExpandEnv(strings.TrimSpace(a.ExecPath))
}
