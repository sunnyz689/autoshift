//go:build windows

package interaction

import (
	"context"
	"log"
	"os/exec"
	"syscall"
	"time"
	"unsafe"
)

type ActivitySnapshot struct {
	MouseMoved  bool
	RecentInput bool
	MediaPlaying bool
}

type point struct {
	X int32
	Y int32
}

type lastInputInfo struct {
	CbSize uint32
	DwTime uint32
}

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	kernel32ProcGetTickCount64 = kernel32.NewProc("GetTickCount64")
	user32ProcGetCursorPos     = user32.NewProc("GetCursorPos")
	user32ProcGetLastInputInfo = user32.NewProc("GetLastInputInfo")
)

func DetectUserOperating(ctx context.Context, logger *log.Logger) (bool, ActivitySnapshot) {
	snapshot := ActivitySnapshot{}
	snapshot.RecentInput = recentInputWithin(90 * time.Second)
	snapshot.MouseMoved = mouseMovedWithin(700 * time.Millisecond)
	snapshot.MediaPlaying = mediaPlaying(ctx, logger)
	active := snapshot.RecentInput || snapshot.MouseMoved || snapshot.MediaPlaying
	return active, snapshot
}

func recentInputWithin(window time.Duration) bool {
	info := lastInputInfo{CbSize: uint32(unsafe.Sizeof(lastInputInfo{}))}
	ret, _, _ := user32ProcGetLastInputInfo.Call(uintptr(unsafe.Pointer(&info)))
	if ret == 0 {
		return false
	}
	nowTick, _, _ := kernel32ProcGetTickCount64.Call()
	idleMs := uint64(nowTick) - uint64(info.DwTime)
	return idleMs <= uint64(window/time.Millisecond)
}

func mouseMovedWithin(sampleWindow time.Duration) bool {
	first, ok := cursorPos()
	if !ok {
		return false
	}
	time.Sleep(sampleWindow)
	second, ok := cursorPos()
	if !ok {
		return false
	}
	return first.X != second.X || first.Y != second.Y
}

func cursorPos() (point, bool) {
	var pt point
	ret, _, _ := user32ProcGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	if ret == 0 {
		return point{}, false
	}
	return pt, true
}

func mediaPlaying(ctx context.Context, logger *log.Logger) bool {
	psScript := `$ErrorActionPreference='SilentlyContinue';` +
		`Add-Type -AssemblyName System.Runtime.WindowsRuntime;` +
		`$null=[Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager,Windows.Media.Control,ContentType=WindowsRuntime];` +
		`$mgr=[Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager]::RequestAsync().GetAwaiter().GetResult();` +
		`$sessions=$mgr.GetSessions();` +
		`foreach($s in $sessions){$info=$s.GetPlaybackInfo();if($info -and $info.PlaybackStatus -eq [Windows.Media.Control.GlobalSystemMediaTransportControlsSessionPlaybackStatus]::Playing){exit 0}};` +
		`exit 1`

	checkCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	cmd := exec.CommandContext(checkCtx, "powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", psScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	err := cmd.Run()
	if err == nil {
		return true
	}
	if logger != nil {
		logger.Printf("media detection fallback (not playing or unavailable): %v", err)
	}
	return false
}
