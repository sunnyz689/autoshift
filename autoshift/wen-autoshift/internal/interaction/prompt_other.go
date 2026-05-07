//go:build !windows

package interaction

import (
	"log"
	"time"
)

type Decision int

const (
	DecisionConfirm Decision = iota
	DecisionSnooze15
)

type Prompt struct {
	logger *log.Logger
}

func NewPrompt(logger *log.Logger) *Prompt {
	return &Prompt{logger: logger}
}

func (p *Prompt) AskModeSwitch(title, message string, timeout time.Duration) Decision {
	if p.logger != nil {
		p.logger.Printf("prompt mode switch: %s - %s", title, message)
	}
	return DecisionConfirm
}

func (p *Prompt) AskGate(title, message string, timeout time.Duration) Decision {
	if p.logger != nil {
		p.logger.Printf("prompt gate: %s - %s", title, message)
	}
	return DecisionSnooze15
}
