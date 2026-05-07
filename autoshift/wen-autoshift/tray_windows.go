//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"log"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/getlantern/systray"
	"wen-autoshift/internal/controlpanel"
	"wen-autoshift/internal/engine"
)

func runWithTray(runner *engine.Engine, logger *log.Logger, configPath string, requestedProfile string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	wizardPath := filepath.Join(filepath.Dir(configPath), "config-wizard.html")
	panel, err := controlpanel.Start(runner, logger, configPath, requestedProfile, wizardPath)
	if err != nil {
		return fmt.Errorf("start control panel server: %w", err)
	}
	defer func() {
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer shutdownCancel()
		_ = panel.Close(shutdownCtx)
	}()

	go func() {
		if err := runner.Run(ctx); err != nil && err != context.Canceled {
			if logger != nil {
				logger.Printf("engine stopped with error: %v", err)
			}
		}
	}()

	systray.Run(func() {
		systray.SetIcon(buildTrayIcon())
		systray.SetTitle("AutoShift")
		systray.SetTooltip("AutoShift is running")

		status := systray.AddMenuItem("状态: 运行中", "AutoShift status")
		status.Disable()
		panelURL := panel.BaseURL()
		openPanel := systray.AddMenuItem("打开状态面板", "Open status and config panel")
		systray.AddSeparator()

		checkNow := systray.AddMenuItem("立即检查一次", "Run one schedule evaluation now")
		exitItem := systray.AddMenuItem("退出", "Exit AutoShift")

		go func() {
			for {
				select {
				case <-openPanel.ClickedCh:
					if err := openBrowser(panelURL); err != nil {
						if logger != nil {
							logger.Printf("open control panel failed: %v", err)
						}
						systray.SetTooltip("AutoShift: 打开面板失败，请查看日志")
					} else {
						systray.SetTooltip("AutoShift: 状态面板已打开")
					}
				case <-checkNow.ClickedCh:
					if logger != nil {
						logger.Printf("manual tick requested from tray")
					}
					if err := runner.ManualCheck(context.Background()); err != nil {
						if logger != nil {
							logger.Printf("manual tick failed: %v", err)
						}
						systray.SetTooltip("AutoShift: manual check failed, see log")
					} else {
						systray.SetTooltip("AutoShift: manual check completed")
					}
				case <-exitItem.ClickedCh:
					cancel()
					systray.Quit()
					return
				}
			}
		}()
	}, func() {
		cancel()
	})

	return nil
}

func openBrowser(url string) error {
	if url == "" {
		return fmt.Errorf("url is empty")
	}
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	return cmd.Start()
}

func buildTrayIcon() []byte {
	const (
		w = 16
		h = 16
	)

	xorSize := w * h * 4
	andRow := ((w + 31) / 32) * 4
	andSize := andRow * h
	imgSize := 40 + xorSize + andSize

	buf := &bytes.Buffer{}

	_ = binary.Write(buf, binary.LittleEndian, uint16(0))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))

	buf.WriteByte(byte(w))
	buf.WriteByte(byte(h))
	buf.WriteByte(0)
	buf.WriteByte(0)
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint16(32))
	_ = binary.Write(buf, binary.LittleEndian, uint32(imgSize))
	_ = binary.Write(buf, binary.LittleEndian, uint32(6+16))

	_ = binary.Write(buf, binary.LittleEndian, uint32(40))
	_ = binary.Write(buf, binary.LittleEndian, int32(w))
	_ = binary.Write(buf, binary.LittleEndian, int32(h*2))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint16(32))
	_ = binary.Write(buf, binary.LittleEndian, uint32(0))
	_ = binary.Write(buf, binary.LittleEndian, uint32(xorSize+andSize))
	_ = binary.Write(buf, binary.LittleEndian, int32(0))
	_ = binary.Write(buf, binary.LittleEndian, int32(0))
	_ = binary.Write(buf, binary.LittleEndian, uint32(0))
	_ = binary.Write(buf, binary.LittleEndian, uint32(0))

	for y := h - 1; y >= 0; y-- {
		for x := 0; x < w; x++ {
			dx := x - w/2
			dy := y - h/2
			r2 := dx*dx + dy*dy
			if r2 <= 49 {
				buf.WriteByte(0x90)
				buf.WriteByte(0x87)
				buf.WriteByte(0x16)
				buf.WriteByte(0xFF)
			} else {
				buf.WriteByte(0x00)
				buf.WriteByte(0x00)
				buf.WriteByte(0x00)
				buf.WriteByte(0x00)
			}
		}
	}

	buf.Write(make([]byte, andSize))
	return buf.Bytes()
}
