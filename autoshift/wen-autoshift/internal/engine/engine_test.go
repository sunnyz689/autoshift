package engine

import (
	"context"
	"log"
	"testing"
	"time"

	"wen-autoshift/internal/config"
	"wen-autoshift/internal/interaction"
	"wen-autoshift/internal/process"
)

func TestInferMode(t *testing.T) {
	profile := config.Profile{WorkStart: "08:30", OffWorkStart: "17:30"}

	if got := inferMode(profile, time.Date(2026, 4, 15, 9, 0, 0, 0, time.Local)); got != "work" {
		t.Fatalf("expected work, got %s", got)
	}
	if got := inferMode(profile, time.Date(2026, 4, 15, 18, 0, 0, 0, time.Local)); got != "offwork" {
		t.Fatalf("expected offwork, got %s", got)
	}
}

func TestNewLoadsProfile(t *testing.T) {
	cfg := &config.File{
		MachineName: "wen",
		TickSeconds: 30,
		Profiles: map[string]config.Profile{
			"wen": {
				WorkStart:    "08:30",
				OffWorkStart: "17:30",
				WorkMode:     config.Mode{Name: "work"},
				OffWorkMode:  config.Mode{Name: "offwork"},
			},
		},
	}

	runner, err := New(cfg, "wen", log.Default(), process.NewManager(log.Default()), interaction.NewPrompt(log.Default()))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if runner == nil {
		t.Fatal("runner is nil")
	}
}

func TestRecordStartDeduplicatesByMode(t *testing.T) {
	e := &Engine{
		currentMode:    "work",
		statsDate:      "2026-04-16",
		workStartedSet: map[string]struct{}{},
		offStartedSet:  map[string]struct{}{},
	}

	e.recordStart(config.Action{Name: "vscode", Kind: config.KindStart})
	e.recordStart(config.Action{Name: "vscode", Kind: config.KindStart})

	if len(e.workStarted) != 1 {
		t.Fatalf("expected 1 work start item, got %d", len(e.workStarted))
	}

	e.currentMode = "offwork"
	e.recordStart(config.Action{Name: "onedrive", Kind: config.KindStart})
	if len(e.offworkStarted) != 1 {
		t.Fatalf("expected 1 offwork start item, got %d", len(e.offworkStarted))
	}
}

func TestSnapshotReturnsCopiedSlices(t *testing.T) {
	e := &Engine{
		profileName:    "wen",
		profile:        config.Profile{WorkStart: "08:30", OffWorkStart: "17:30"},
		currentMode:    "work",
		statsDate:      "2026-04-16",
		workStarted:    []string{"vscode"},
		offworkStarted: []string{"onedrive"},
		workStartedSet: map[string]struct{}{},
		offStartedSet:  map[string]struct{}{},
	}

	s := e.Snapshot()
	s.TodayWorkStarted[0] = "changed"

	if e.workStarted[0] != "vscode" {
		t.Fatalf("expected source slice to be unchanged, got %s", e.workStarted[0])
	}
}

func TestManualCheckRunsStopActionsWhileTickSteadyDoesNot(t *testing.T) {
	e := &Engine{
		profile: config.Profile{
			WorkStart:    "00:00",
			OffWorkStart: "23:59",
			WorkMode: config.Mode{
				Name: "work",
				Actions: []config.Action{
					{Name: "only-stop", Kind: config.KindStop, Enabled: true},
				},
			},
			OffWorkMode: config.Mode{Name: "offwork"},
		},
		currentMode:   "work",
		statsDate:     time.Now().Format("2006-01-02"),
		historyFilePath: "",
		workStartedSet: map[string]struct{}{},
		offStartedSet:  map[string]struct{}{},
	}

	if err := e.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if len(e.operationHistory) != 0 {
		t.Fatalf("expected no stop history on steady Tick, got %d", len(e.operationHistory))
	}

	if err := e.ManualCheck(context.Background()); err != nil {
		t.Fatalf("ManualCheck: %v", err)
	}
	if len(e.operationHistory) != 1 {
		t.Fatalf("expected 1 stop history on ManualCheck, got %d", len(e.operationHistory))
	}
	if e.operationHistory[0].Operation != "stop" {
		t.Fatalf("expected stop operation, got %s", e.operationHistory[0].Operation)
	}
	if e.operationHistory[0].Result != "skip" {
		t.Fatalf("expected skip result for empty process_name stop, got %s", e.operationHistory[0].Result)
	}
}

func TestOwnershipGatesAutoStop(t *testing.T) {
	e := &Engine{startOwnership: map[string]string{}}

	if !e.shouldSkipAutoStopLocked("workbuddy") {
		t.Fatal("expected unknown process to skip auto stop")
	}

	e.markAutoOwnershipLocked("workbuddy")
	if e.shouldSkipAutoStopLocked("workbuddy") {
		t.Fatal("expected auto-owned process to allow auto stop")
	}

	e.markManualOwnershipLocked("workbuddy")
	if !e.shouldSkipAutoStopLocked("workbuddy") {
		t.Fatal("expected manual-owned process to skip auto stop")
	}

	e.clearOwnershipLocked("workbuddy")
	if !e.shouldSkipAutoStopLocked("workbuddy") {
		t.Fatal("expected cleared ownership to skip auto stop")
	}
}
