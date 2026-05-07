package engine

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"wen-autoshift/internal/config"
	"wen-autoshift/internal/interaction"
	"wen-autoshift/internal/process"
)

type Engine struct {
	logger           *log.Logger
	cfg              *config.File
	profileName      string
	profile          config.Profile
	processes        *process.Manager
	prompt           *interaction.Prompt
	currentMode      string
	snoozeUntil      time.Time
	lastTickMode     string
	lastTickAt       time.Time
	statsDate        string
	workStarted      []string
	offworkStarted   []string
	manualHistory    []ManualHistoryEntry
	operationHistory []OperationHistoryEntry
	historyFilePath  string
	startOwnership   map[string]string
	workStartedSet   map[string]struct{}
	offStartedSet    map[string]struct{}
	mu               sync.Mutex
}

type StatusSnapshot struct {
	ProfileName           string                  `json:"profile_name"`
	CurrentMode           string                  `json:"current_mode"`
	WorkStart             string                  `json:"work_start"`
	OffWorkStart          string                  `json:"offwork_start"`
	SnoozeUntil           time.Time               `json:"snooze_until"`
	LastTickAt            time.Time               `json:"last_tick_at"`
	TodayDate             string                  `json:"today_date"`
	TodayWorkStarted      []string                `json:"today_work_started"`
	TodayOffworkStarted   []string                `json:"today_offwork_started"`
	Apps                  []AppSnapshot           `json:"apps"`
	TodayManualHistory    []ManualHistoryEntry    `json:"today_manual_history"`
	TodayOperationHistory []OperationHistoryEntry `json:"today_operation_history"`
}

type OperationHistoryEntry struct {
	At        time.Time `json:"at"`
	AppName   string    `json:"app_name"`
	Operation string    `json:"operation"`
	Mode      string    `json:"mode"`
	Source    string    `json:"source"`
	Result    string    `json:"result"`
	Message   string    `json:"message"`
}

type AppSnapshot struct {
	Name           string `json:"name"`
	ProcessName    string `json:"process_name"`
	StartPath      string `json:"start_path,omitempty"`
	StartPolicy    string `json:"start_policy,omitempty"`
	CanStart       bool   `json:"can_start"`
	CanStop        bool   `json:"can_stop"`
	Running        bool   `json:"running"`
	Enabled        bool   `json:"enabled"`
	SaveBeforeStop bool   `json:"save_before_stop"`
}

type ManualHistoryEntry struct {
	At        time.Time `json:"at"`
	AppName   string    `json:"app_name"`
	Operation string    `json:"operation"`
	Result    string    `json:"result"`
	Message   string    `json:"message"`
}

type manualAppSpec struct {
	name           string
	processName    string
	startPath      string
	startPolicy    string
	canStart       bool
	canStop        bool
	enabled        bool
	saveBeforeStop bool
	startAction    *config.Action
	stopAction     *config.Action
	stopGraceful   bool
	stopWait       int
	seenOrder      int
	running        bool
}

func New(cfg *config.File, requestedProfile string, logger *log.Logger, processes *process.Manager, prompt *interaction.Prompt) (*Engine, error) {
	profileName, profile, err := cfg.ResolveProfile(requestedProfile)
	if err != nil {
		return nil, err
	}

	initialMode := inferMode(profile, time.Now())
	if logger != nil {
		logger.Printf("engine initialized: profile=%s initial_mode=%s work_start=%s offwork_start=%s", profileName, initialMode, profile.WorkStart, profile.OffWorkStart)
	}

	e := &Engine{
		logger:          logger,
		cfg:             cfg,
		profileName:     profileName,
		profile:         profile,
		processes:       processes,
		prompt:          prompt,
		currentMode:     initialMode,
		statsDate:       time.Now().Format("2006-01-02"),
		historyFilePath: defaultHistoryFilePath(cfg.LogFile),
		startOwnership:  map[string]string{},
		workStartedSet:  map[string]struct{}{},
		offStartedSet:   map[string]struct{}{},
	}
	e.loadTodayHistoryFromFile()
	return e, nil
}

func (e *Engine) Run(ctx context.Context) error {
	interval := time.Duration(e.cfg.TickSeconds) * time.Second
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	if err := e.Tick(ctx); err != nil {
		return err
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := e.Tick(ctx); err != nil && !errorsIsDeferred(err) {
				return err
			}
		}
	}
}

func (e *Engine) Tick(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	now := time.Now()
	e.rollStatsDateIfNeeded(now)
	e.lastTickAt = now
	if !e.snoozeUntil.IsZero() && now.Before(e.snoozeUntil) {
		if e.logger != nil {
			e.logger.Printf("snoozed until %s", e.snoozeUntil.Format(time.RFC3339))
		}
		return nil
	}
	if !e.snoozeUntil.IsZero() && now.After(e.snoozeUntil) {
		e.snoozeUntil = time.Time{}
	}

	desired := inferMode(e.profile, now)
	if e.currentMode == "" {
		e.currentMode = desired
	}

	if e.currentMode == desired {
		e.logSteadyState(now, desired)
		return e.monitorDesiredState(ctx, now)
	}

	if !e.profile.SuppressPrompts {
		decision := e.prompt.AskModeSwitch("AutoShift 模式切换", fmt.Sprintf("即将切换模式：%s -> %s\n\n点击 OK 立即切换，Cancel 推迟 15 分钟。\n60 秒内不操作将自动继续切换。", e.currentMode, desired), 60*time.Second)
		if decision == interaction.DecisionSnooze15 {
			e.deferFor(time.Duration(e.profile.SnoozeMinutes) * time.Minute)
			return nil
		}
	}

	if e.logger != nil {
		e.logger.Printf("transition %s -> %s", e.currentMode, desired)
	}
	if err := e.executeMode(ctx, desired); err != nil {
		if errorsIsDeferred(err) {
			return nil
		}
		return err
	}
	e.currentMode = desired
	return e.monitorDesiredState(ctx, now)
}

// ManualCheck runs a full mode evaluation immediately.
// Unlike periodic Tick, this applies the current desired mode actions even when mode is unchanged.
func (e *Engine) ManualCheck(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	now := time.Now()
	e.rollStatsDateIfNeeded(now)
	e.lastTickAt = now

	desired := inferMode(e.profile, now)
	if e.currentMode == "" {
		e.currentMode = desired
	}

	if e.logger != nil {
		e.logger.Printf("manual check requested: current=%s desired=%s", e.currentMode, desired)
	}

	if err := e.executeMode(ctx, desired); err != nil {
		if errorsIsDeferred(err) {
			return nil
		}
		return err
	}
	e.currentMode = desired
	return e.monitorDesiredState(ctx, now)
}

func (e *Engine) executeMode(ctx context.Context, modeName string) error {
	mode, err := e.modeByName(modeName)
	if err != nil {
		return err
	}

	for _, action := range mode.Actions {
		if action.DelaySeconds > 0 {
			if err := sleepContext(ctx, time.Duration(action.DelaySeconds)*time.Second); err != nil {
				return err
			}
		}
		if err := e.executeAction(ctx, action); err != nil {
			if action.Kind == config.KindStop || action.Kind == config.KindSaveStop {
				if e.logger != nil {
					e.logger.Printf("best-effort stop failed for %s: %v", action.Name, err)
				}
				continue
			}
			return err
		}
	}
	return nil
}

func (e *Engine) executeAction(ctx context.Context, action config.Action) error {
	if !action.Enabled && action.Kind != config.KindGate {
		if e.logger != nil {
			e.logger.Printf("skip disabled action %s", action.Name)
		}
		return nil
	}

	appName := actionAppName(action)

	switch action.Kind {
	case config.KindStart:
		path := action.ExpandedPath()
		if path == "" {
			if e.logger != nil {
				e.logger.Printf("skip start %s because exec_path is empty", action.Name)
			}
			e.appendOperationHistoryLocked(OperationHistoryEntry{At: time.Now(), AppName: appName, Operation: "start", Mode: e.currentMode, Source: "auto", Result: "skip", Message: "exec_path is empty"})
			return nil
		}
		if action.StartPolicy == config.StartPolicyStartOnce && e.hasStartedTodayInModeLocked(appName, e.currentMode) {
			e.appendOperationHistoryLocked(OperationHistoryEntry{At: time.Now(), AppName: appName, Operation: "start", Mode: e.currentMode, Source: "auto", Result: "skip", Message: "already started once today"})
			return nil
		}
		if action.ProcessName != "" {
			running, err := e.processes.IsRunning(action.ProcessName)
			if err != nil {
				e.appendOperationHistoryLocked(OperationHistoryEntry{At: time.Now(), AppName: appName, Operation: "start", Mode: e.currentMode, Source: "auto", Result: "fail", Message: err.Error()})
				return err
			}
			if running {
				e.markManualOwnershipLocked(appName)
				e.appendOperationHistoryLocked(OperationHistoryEntry{At: time.Now(), AppName: appName, Operation: "start", Mode: e.currentMode, Source: "auto", Result: "skip", Message: "process already running"})
				return nil
			}
		}
		if err := e.processes.Start(ctx, process.StartOptions{Path: path, ProcessName: action.ProcessName, Args: action.Args, WorkingDir: action.WorkingDir, RunAsAdmin: action.RunAsAdmin}); err != nil {
			e.appendOperationHistoryLocked(OperationHistoryEntry{At: time.Now(), AppName: appName, Operation: "start", Mode: e.currentMode, Source: "auto", Result: "fail", Message: err.Error()})
			return err
		}
		e.recordStart(action)
		e.markAutoOwnershipLocked(appName)
		e.appendOperationHistoryLocked(OperationHistoryEntry{At: time.Now(), AppName: appName, Operation: "start", Mode: e.currentMode, Source: "auto", Result: "ok", Message: "started"})
		return nil
	case config.KindStop:
		if action.ProcessName == "" {
			e.appendOperationHistoryLocked(OperationHistoryEntry{At: time.Now(), AppName: appName, Operation: "stop", Mode: e.currentMode, Source: "auto", Result: "skip", Message: "process_name is empty"})
			return nil
		}
		if e.shouldSkipAutoStopLocked(appName) {
			e.appendOperationHistoryLocked(OperationHistoryEntry{At: time.Now(), AppName: appName, Operation: "stop", Mode: e.currentMode, Source: "auto", Result: "skip", Message: "process was started manually or is not auto-owned today"})
			return nil
		}
		err := e.processes.Stop(ctx, process.StopOptions{ProcessName: action.ProcessName, Graceful: false})
		if err != nil {
			e.appendOperationHistoryLocked(OperationHistoryEntry{At: time.Now(), AppName: appName, Operation: "stop", Mode: e.currentMode, Source: "auto", Result: "fail", Message: err.Error()})
			return err
		}
		e.appendOperationHistoryLocked(OperationHistoryEntry{At: time.Now(), AppName: appName, Operation: "stop", Mode: e.currentMode, Source: "auto", Result: "ok", Message: "stopped"})
		return nil
	case config.KindSaveStop:
		if action.ProcessName == "" {
			e.appendOperationHistoryLocked(OperationHistoryEntry{At: time.Now(), AppName: appName, Operation: "stop", Mode: e.currentMode, Source: "auto", Result: "skip", Message: "process_name is empty"})
			return nil
		}
		if action.SaveBeforeStop && e.logger != nil {
			e.logger.Printf("save-before-stop requested for %s", action.Name)
		}
		if e.shouldSkipAutoStopLocked(appName) {
			e.appendOperationHistoryLocked(OperationHistoryEntry{At: time.Now(), AppName: appName, Operation: "stop", Mode: e.currentMode, Source: "auto", Result: "skip", Message: "process was started manually or is not auto-owned today"})
			return nil
		}
		err := e.processes.Stop(ctx, process.StopOptions{ProcessName: action.ProcessName, Graceful: true, WaitSeconds: 20})
		if err != nil {
			e.appendOperationHistoryLocked(OperationHistoryEntry{At: time.Now(), AppName: appName, Operation: "stop", Mode: e.currentMode, Source: "auto", Result: "fail", Message: err.Error()})
			return err
		}
		e.appendOperationHistoryLocked(OperationHistoryEntry{At: time.Now(), AppName: appName, Operation: "stop", Mode: e.currentMode, Source: "auto", Result: "ok", Message: "save_stop completed"})
		return nil
	case config.KindGate:
		if action.ProcessName != "" {
			running, err := e.processes.IsRunning(action.ProcessName)
			if err != nil {
				return err
			}
			if !running {
				return nil
			}
		}
		if e.profile.SuppressPrompts {
			if e.logger != nil {
				e.logger.Printf("skip gate prompt for %s because suppress_prompts=true", action.Name)
			}
			return nil
		}

		decision := e.prompt.AskGate("AutoShift", gateText(action), time.Duration(e.profile.PromptTimeoutSeconds)*time.Second)
		if decision == interaction.DecisionSnooze15 {
			e.deferFor(time.Duration(e.profile.SnoozeMinutes) * time.Minute)
			return deferredError{reason: "manual gate deferred"}
		}
		return nil
	case config.KindNoop:
		return nil
	default:
		return fmt.Errorf("unsupported action kind %q", action.Kind)
	}
}

func (e *Engine) monitorDesiredState(ctx context.Context, now time.Time) error {
	mode, err := e.modeByName(e.currentMode)
	if err != nil {
		return err
	}

	for _, action := range mode.Actions {
		if action.Kind != config.KindStart {
			continue
		}
		if action.StartPolicy == config.StartPolicyStartOnce {
			continue
		}
		if !action.Enabled {
			continue
		}
		running, err := e.processes.IsRunning(action.ProcessName)
		if err != nil {
			return err
		}
		if running {
			continue
		}
		if err := e.executeAction(ctx, action); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) modeByName(name string) (config.Mode, error) {
	switch name {
	case "work":
		return e.profile.WorkMode, nil
	case "offwork":
		return e.profile.OffWorkMode, nil
	default:
		return config.Mode{}, fmt.Errorf("unknown mode %q", name)
	}
}

func (e *Engine) Snapshot() StatusSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()

	now := time.Now()
	e.rollStatsDateIfNeeded(now)

	return StatusSnapshot{
		ProfileName:           e.profileName,
		CurrentMode:           e.currentMode,
		WorkStart:             e.profile.WorkStart,
		OffWorkStart:          e.profile.OffWorkStart,
		SnoozeUntil:           e.snoozeUntil,
		LastTickAt:            e.lastTickAt,
		TodayDate:             e.statsDate,
		TodayWorkStarted:      append([]string(nil), e.workStarted...),
		TodayOffworkStarted:   append([]string(nil), e.offworkStarted...),
		Apps:                  e.snapshotAppsLocked(),
		TodayManualHistory:    append([]ManualHistoryEntry(nil), e.manualHistory...),
		TodayOperationHistory: append([]OperationHistoryEntry(nil), e.operationHistory...),
	}
}

func (e *Engine) ManualAction(ctx context.Context, appName, operation string) (ManualHistoryEntry, error) {
	name := strings.TrimSpace(appName)
	operation = strings.ToLower(strings.TrimSpace(operation))
	if name == "" {
		return ManualHistoryEntry{}, fmt.Errorf("app name is required")
	}
	if operation != "start" && operation != "stop" {
		return ManualHistoryEntry{}, fmt.Errorf("unsupported manual operation %q", operation)
	}

	app, err := e.resolveManualApp(name)
	entry := ManualHistoryEntry{At: time.Now(), AppName: name, Operation: operation}
	e.mu.Lock()
	mode := e.currentMode
	e.mu.Unlock()
	if err != nil {
		entry.Result = "fail"
		entry.Message = err.Error()
		e.appendOperationHistory(OperationHistoryEntry{At: entry.At, AppName: name, Operation: operation, Mode: mode, Source: "manual", Result: "fail", Message: entry.Message})
		return entry, err
	}

	var execErr error
	switch operation {
	case "start":
		if !app.canStart || app.startAction == nil {
			execErr = fmt.Errorf("%s does not have a start action", name)
			break
		}
		if app.processName != "" {
			running, runErr := e.processes.IsRunning(app.processName)
			if runErr != nil {
				execErr = runErr
				break
			}
			if running {
				e.mu.Lock()
				e.markManualOwnershipLocked(app.name)
				e.mu.Unlock()
				execErr = fmt.Errorf("%s is already running", name)
				break
			}
		}
		execErr = e.processes.Start(ctx, process.StartOptions{Path: app.startPath, ProcessName: app.processName, Args: app.startAction.Args, WorkingDir: app.startAction.WorkingDir, RunAsAdmin: app.startAction.RunAsAdmin})
		if execErr == nil {
			e.mu.Lock()
			e.recordStart(*app.startAction)
			e.markManualOwnershipLocked(app.name)
			e.mu.Unlock()
		}
	case "stop":
		if !app.canStop || app.processName == "" {
			execErr = fmt.Errorf("%s does not have a stop target", name)
			break
		}
		execErr = e.processes.Stop(ctx, process.StopOptions{ProcessName: app.processName, Graceful: app.stopGraceful, WaitSeconds: app.stopWait})
		if execErr == nil {
			e.mu.Lock()
			e.clearOwnershipLocked(app.name)
			e.mu.Unlock()
		}
	}

	if execErr != nil {
		entry.Result = "fail"
		entry.Message = execErr.Error()
		e.appendOperationHistory(OperationHistoryEntry{At: entry.At, AppName: name, Operation: operation, Mode: mode, Source: "manual", Result: "fail", Message: entry.Message})
		return entry, execErr
	}

	entry.Result = "ok"
	entry.Message = fmt.Sprintf("%s %s ok", name, operation)
	e.appendOperationHistory(OperationHistoryEntry{At: entry.At, AppName: name, Operation: operation, Mode: mode, Source: "manual", Result: "ok", Message: entry.Message})
	return entry, nil
}

func (e *Engine) ReloadConfig(cfg *config.File, requestedProfile string) error {
	if cfg == nil {
		return fmt.Errorf("config is nil")
	}
	if err := cfg.Validate(); err != nil {
		return err
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	profileName, profile, err := cfg.ResolveProfile(requestedProfile)
	if err != nil {
		return err
	}

	e.cfg = cfg
	e.profileName = profileName
	e.profile = profile
	if e.currentMode == "" {
		e.currentMode = inferMode(profile, time.Now())
	}
	if e.logger != nil {
		e.logger.Printf("config reloaded: profile=%s work_start=%s offwork_start=%s", e.profileName, e.profile.WorkStart, e.profile.OffWorkStart)
	}
	return nil
}

func (e *Engine) resolveManualApp(name string) (manualAppSpec, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	apps := e.buildManualAppSpecsLocked()
	for _, app := range apps {
		if strings.EqualFold(app.name, name) {
			return app, nil
		}
	}
	return manualAppSpec{}, fmt.Errorf("app %q not found", name)
}

func (e *Engine) snapshotAppsLocked() []AppSnapshot {
	apps := e.buildManualAppSpecsLocked()
	result := make([]AppSnapshot, 0, len(apps))
	for _, app := range apps {
		running := false
		if app.processName != "" {
			status, err := e.processes.IsRunning(app.processName)
			if err == nil {
				running = status
			}
		}
		result = append(result, AppSnapshot{
			Name:           app.name,
			ProcessName:    app.processName,
			StartPath:      app.startPath,
			StartPolicy:    app.startPolicy,
			CanStart:       app.canStart,
			CanStop:        app.canStop,
			Running:        running,
			Enabled:        app.enabled,
			SaveBeforeStop: app.saveBeforeStop,
		})
	}
	return result
}

func (e *Engine) buildManualAppSpecsLocked() []manualAppSpec {
	appsByName := map[string]*manualAppSpec{}
	order := 0
	appendAction := func(action config.Action) {
		if action.Kind != config.KindStart && action.Kind != config.KindStop && action.Kind != config.KindSaveStop {
			return
		}
		if action.Name == "" && action.ProcessName == "" && action.ExecPath == "" {
			return
		}
		key := strings.ToLower(strings.TrimSpace(action.Name))
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(action.ProcessName))
		}
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(action.ExecPath))
		}
		if key == "" {
			return
		}
		app, ok := appsByName[key]
		if !ok {
			order++
			app = &manualAppSpec{seenOrder: order}
			appsByName[key] = app
		}
		if app.name == "" {
			app.name = action.Name
		}
		if app.name == "" {
			app.name = action.ProcessName
		}
		if app.name == "" {
			app.name = action.ExecPath
		}
		if action.ProcessName != "" && app.processName == "" {
			app.processName = action.ProcessName
		}
		if action.Kind == config.KindStart && action.ExecPath != "" {
			app.canStart = true
			app.startPath = action.ExpandedPath()
			app.startPolicy = action.StartPolicy
			if action.ProcessName != "" {
				app.processName = action.ProcessName
			}
			startAction := action
			app.startAction = &startAction
			if action.Enabled {
				app.enabled = true
			}
		}
		if (action.Kind == config.KindStop || action.Kind == config.KindSaveStop) && action.ProcessName != "" {
			app.canStop = true
			stopAction := action
			app.stopAction = &stopAction
			app.stopGraceful = action.Kind == config.KindSaveStop
			app.stopWait = 20
			if action.Kind == config.KindSaveStop {
				app.saveBeforeStop = action.SaveBeforeStop
			}
			if app.processName == "" {
				app.processName = action.ProcessName
			}
			if action.Enabled {
				app.enabled = true
			}
		}
	}

	for _, action := range e.profile.WorkMode.Actions {
		appendAction(action)
	}
	for _, action := range e.profile.OffWorkMode.Actions {
		appendAction(action)
	}

	apps := make([]manualAppSpec, 0, len(appsByName))
	for _, app := range appsByName {
		apps = append(apps, *app)
	}
	sort.SliceStable(apps, func(i, j int) bool { return apps[i].seenOrder < apps[j].seenOrder })
	return apps
}

func (e *Engine) appendOperationHistory(entry OperationHistoryEntry) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.appendOperationHistoryLocked(entry)
}

func (e *Engine) appendOperationHistoryLocked(entry OperationHistoryEntry) {
	e.rollStatsDateIfNeeded(entry.At)
	e.operationHistory = append(e.operationHistory, entry)
	if entry.Source == "manual" {
		e.manualHistory = append(e.manualHistory, ManualHistoryEntry{
			At:        entry.At,
			AppName:   entry.AppName,
			Operation: entry.Operation,
			Result:    entry.Result,
			Message:   entry.Message,
		})
		if entry.Result == "ok" && entry.Operation == "start" {
			e.markManualOwnershipLocked(entry.AppName)
		}
		if entry.Result == "ok" && entry.Operation == "stop" {
			e.clearOwnershipLocked(entry.AppName)
		}
	}
	if err := e.persistHistoryEntry(entry); err != nil && e.logger != nil {
		e.logger.Printf("persist operation history failed: %v", err)
	}
}

func (e *Engine) hasStartedTodayInModeLocked(appName, mode string) bool {
	name := strings.TrimSpace(appName)
	if name == "" {
		return false
	}
	if mode == "work" {
		_, ok := e.workStartedSet[name]
		return ok
	}
	_, ok := e.offStartedSet[name]
	return ok
}

func (e *Engine) persistHistoryEntry(entry OperationHistoryEntry) error {
	path := strings.TrimSpace(e.historyFilePath)
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	b, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		return err
	}
	return nil
}

func (e *Engine) loadTodayHistoryFromFile() {
	path := strings.TrimSpace(e.historyFilePath)
	if path == "" {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		if !os.IsNotExist(err) && e.logger != nil {
			e.logger.Printf("read history file failed: %v", err)
		}
		return
	}
	defer func() { _ = f.Close() }()

	today := time.Now().Format("2006-01-02")
	s := bufio.NewScanner(f)
	buf := make([]byte, 0, 64*1024)
	s.Buffer(buf, 2*1024*1024)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" {
			continue
		}
		var entry OperationHistoryEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		if entry.At.Format("2006-01-02") != today {
			continue
		}
		e.operationHistory = append(e.operationHistory, entry)
		if entry.Source == "manual" {
			e.manualHistory = append(e.manualHistory, ManualHistoryEntry{
				At:        entry.At,
				AppName:   entry.AppName,
				Operation: entry.Operation,
				Result:    entry.Result,
				Message:   entry.Message,
			})
			if entry.Result == "ok" && entry.Operation == "start" {
				e.markManualOwnershipLocked(entry.AppName)
			}
			if entry.Result == "ok" && entry.Operation == "stop" {
				e.clearOwnershipLocked(entry.AppName)
			}
		}
		if entry.Result == "ok" && entry.Operation == "start" {
			e.markAutoOwnershipLocked(entry.AppName)
			if entry.Mode == "work" {
				if _, ok := e.workStartedSet[entry.AppName]; !ok {
					e.workStartedSet[entry.AppName] = struct{}{}
					e.workStarted = append(e.workStarted, entry.AppName)
				}
			} else {
				if _, ok := e.offStartedSet[entry.AppName]; !ok {
					e.offStartedSet[entry.AppName] = struct{}{}
					e.offworkStarted = append(e.offworkStarted, entry.AppName)
				}
			}
		}
	}
	if err := s.Err(); err != nil && e.logger != nil {
		e.logger.Printf("scan history file failed: %v", err)
	}
}

func (e *Engine) rollStatsDateIfNeeded(now time.Time) {
	today := now.Format("2006-01-02")
	if e.statsDate == today {
		return
	}
	e.statsDate = today
	e.workStarted = nil
	e.offworkStarted = nil
	e.manualHistory = nil
	e.operationHistory = nil
	e.workStartedSet = map[string]struct{}{}
	e.offStartedSet = map[string]struct{}{}
	e.startOwnership = map[string]string{}
}

func defaultHistoryFilePath(logFile string) string {
	logFile = strings.TrimSpace(os.ExpandEnv(logFile))
	if logFile != "" {
		dir := filepath.Dir(logFile)
		if dir != "" && dir != "." {
			return filepath.Join(dir, "operation-history.jsonl")
		}
	}
	return filepath.Join("tools", "reports", "operation-history.jsonl")
}

func actionAppName(action config.Action) string {
	name := strings.TrimSpace(action.Name)
	if name != "" {
		return name
	}
	name = strings.TrimSpace(action.ProcessName)
	if name != "" {
		return name
	}
	return strings.TrimSpace(action.ExecPath)
}

func (e *Engine) recordStart(action config.Action) {
	if action.Kind != config.KindStart {
		return
	}
	name := action.Name
	if name == "" {
		name = action.ProcessName
	}
	if name == "" {
		name = action.ExecPath
	}
	if name == "" {
		return
	}

	if e.currentMode == "work" {
		if _, exists := e.workStartedSet[name]; exists {
			return
		}
		e.workStartedSet[name] = struct{}{}
		e.workStarted = append(e.workStarted, name)
		return
	}

	if _, exists := e.offStartedSet[name]; exists {
		return
	}
	e.offStartedSet[name] = struct{}{}
	e.offworkStarted = append(e.offworkStarted, name)
}

func (e *Engine) markAutoOwnershipLocked(name string) {
	key := ownershipKey(name)
	if key == "" {
		return
	}
	if e.startOwnership == nil {
		e.startOwnership = map[string]string{}
	}
	if e.startOwnership[key] != "manual" {
		e.startOwnership[key] = "auto"
	}
}

func (e *Engine) markManualOwnershipLocked(name string) {
	key := ownershipKey(name)
	if key == "" {
		return
	}
	if e.startOwnership == nil {
		e.startOwnership = map[string]string{}
	}
	e.startOwnership[key] = "manual"
}

func (e *Engine) clearOwnershipLocked(name string) {
	key := ownershipKey(name)
	if key == "" || e.startOwnership == nil {
		return
	}
	delete(e.startOwnership, key)
}

func (e *Engine) shouldSkipAutoStopLocked(name string) bool {
	key := ownershipKey(name)
	if key == "" {
		return true
	}
	if e.startOwnership == nil {
		return true
	}
	owner, ok := e.startOwnership[key]
	return !ok || owner != "auto"
}

func ownershipKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func inferMode(profile config.Profile, now time.Time) string {
	workStart := parseClock(profile.WorkStart)
	offStart := parseClock(profile.OffWorkStart)
	current := now.Hour()*60 + now.Minute()
	workMin := workStart.Hour()*60 + workStart.Minute()
	offMin := offStart.Hour()*60 + offStart.Minute()
	if current >= workMin && current < offMin {
		return "work"
	}
	return "offwork"
}

func parseClock(value string) time.Time {
	t, err := time.Parse("15:04", value)
	if err != nil {
		return time.Date(2000, 1, 1, 0, 0, 0, 0, time.Local)
	}
	return t
}

func gateText(action config.Action) string {
	text := action.GateMessage
	if text == "" {
		text = fmt.Sprintf("%s 是否已经完成手动签到？OK=继续关闭，Cancel=推迟15分钟。", action.Name)
	}
	return text
}

func (e *Engine) deferFor(duration time.Duration) {
	e.snoozeUntil = time.Now().Add(duration)
	if e.logger != nil {
		e.logger.Printf("defer next action until %s", e.snoozeUntil.Format(time.RFC3339))
	}
}

func (e *Engine) logSteadyState(now time.Time, mode string) {
	if e.logger == nil {
		return
	}
	nextWork := nextClock(now, e.profile.WorkStart)
	nextOff := nextClock(now, e.profile.OffWorkStart)
	nextSwitch := nextOff
	if mode == "offwork" {
		nextSwitch = nextWork
	}
	e.logger.Printf("steady mode=%s now=%s next_switch=%s", mode, now.Format("15:04:05"), nextSwitch.Format("2006-01-02 15:04:05"))
}

func nextClock(now time.Time, hm string) time.Time {
	t, err := time.Parse("15:04", hm)
	if err != nil {
		return now
	}
	next := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	if !next.After(now) {
		next = next.Add(24 * time.Hour)
	}
	return next
}

type deferredError struct {
	reason string
}

func (e deferredError) Error() string { return e.reason }

func errorsIsDeferred(err error) bool {
	_, ok := err.(deferredError)
	return ok
}

func sleepContext(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
