//go:build windows

package interaction

import (
	"log"
	"syscall"
	"time"
	"unsafe"
)

type Decision int

const (
	DecisionConfirm Decision = iota
	DecisionSnooze15
)

type Prompt struct {
	logger *log.Logger
}

var (
	user32             = syscall.NewLazyDLL("user32.dll")
	messageBoxTimeoutW = user32.NewProc("MessageBoxTimeoutW")
)

const (
	mbOkCancel       = 0x00000001
	mbIconQuestion   = 0x00000020
	mbIconExclamation = 0x00000030
	mbSetForeground  = 0x00010000
	mbTopMost        = 0x00040000
	mbSystemModal    = 0x00001000
	idOK             = 1
	idCancel         = 2
)

func NewPrompt(logger *log.Logger) *Prompt {
	return &Prompt{logger: logger}
}

func (p *Prompt) AskModeSwitch(title, message string, timeout time.Duration) Decision {
	ret := timedMessageBox(title, message, mbOkCancel|mbIconExclamation|mbSetForeground|mbTopMost|mbSystemModal, timeout)
	if ret == idCancel {
		return DecisionSnooze15
	}
	return DecisionConfirm
}

func (p *Prompt) AskGate(title, message string, timeout time.Duration) Decision {
	ret := timedMessageBox(title, message, mbOkCancel|mbIconQuestion, timeout)
	if ret == idOK {
		return DecisionConfirm
	}
	return DecisionSnooze15
}

func timedMessageBox(title, text string, style uint32, timeout time.Duration) int {
	ms := uint32(timeout / time.Millisecond)
	if ms == 0 {
		ms = 1000
	}
	ret, _, _ := messageBoxTimeoutW.Call(
		0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(text))),
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(title))),
		uintptr(style),
		0,
		uintptr(ms),
	)
	return int(ret)
}
