package config

import "testing"

func TestValidate(t *testing.T) {
	cfg := &File{
		MachineName: "wen",
		TickSeconds: 30,
		Profiles: map[string]Profile{
			"wen": {
				WorkStart:    "08:30",
				OffWorkStart: "17:30",
				WorkMode:     Mode{Name: "work", Actions: []Action{{Name: "noop", Kind: KindNoop, Enabled: true}}},
				OffWorkMode:  Mode{Name: "offwork", Actions: []Action{{Name: "noop", Kind: KindNoop, Enabled: true}}},
			},
		},
	}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestValidateRejectsInvalidStartPolicy(t *testing.T) {
	cfg := &File{
		MachineName: "wen",
		TickSeconds: 30,
		Profiles: map[string]Profile{
			"wen": {
				WorkStart:    "08:30",
				OffWorkStart: "17:30",
				WorkMode:     Mode{Name: "work", Actions: []Action{{Name: "start-app", Kind: KindStart, StartPolicy: "always", Enabled: true}}},
				OffWorkMode:  Mode{Name: "offwork", Actions: []Action{{Name: "noop", Kind: KindNoop, Enabled: true}}},
			},
		},
	}

	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid start_policy to fail validation")
	}
}
