package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"wen-autoshift/internal/config"
	"wen-autoshift/internal/engine"
	"wen-autoshift/internal/interaction"
	"wen-autoshift/internal/process"
)

func main() {
	configPath := flag.String("config", "tools/config.json", "path to the AutoShift configuration file")
	profileName := flag.String("profile", "", "profile name to run")
	once := flag.Bool("once", false, "run one evaluation cycle and exit")
	tray := flag.Bool("tray", runtime.GOOS == "windows", "run as system tray app (windows)")
	flag.Parse()

	resolvedConfigPath, err := resolveConfigPath(*configPath)
	if err != nil {
		log.Fatalf("resolve config path: %v", err)
	}

	cfg, err := config.Load(resolvedConfigPath)
	if err != nil {
		log.Fatalf("load config (%s): %v", resolvedConfigPath, err)
	}

	logger, cleanup := buildLogger(cfg.LogFile, filepath.Dir(resolvedConfigPath))
	defer cleanup()

	processManager := process.NewManager(logger)
	prompt := interaction.NewPrompt(logger)

	runner, err := engine.New(cfg, *profileName, logger, processManager, prompt)
	if err != nil {
		logger.Fatalf("create engine: %v", err)
	}

	if *once {
		if err := runner.Tick(context.Background()); err != nil {
			logger.Fatalf("run once: %v", err)
		}
		return
	}

	if *tray {
		if err := runWithTray(runner, logger, resolvedConfigPath, *profileName); err != nil {
			logger.Fatalf("run tray: %v", err)
		}
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := runner.Run(ctx); err != nil && err != context.Canceled {
		logger.Fatalf("run engine: %v", err)
	}
}

func resolveConfigPath(input string) (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve executable path: %w", err)
	}
	exeDir := filepath.Dir(exePath)

	candidates := []string{
		input,
		filepath.Join(exeDir, input),
		"tools/config.json",
		filepath.Join(exeDir, "tools", "config.json"),
		"config.json",
		filepath.Join(exeDir, "config.json"),
		filepath.Join(exeDir, "..", "tools", "config.json"),
	}

	checked := make(map[string]struct{})
	for _, c := range candidates {
		if c == "" {
			continue
		}
		clean := filepath.Clean(c)
		if _, seen := checked[clean]; seen {
			continue
		}
		checked[clean] = struct{}{}
		if _, err := os.Stat(clean); err == nil {
			return clean, nil
		}
	}

	return "", fmt.Errorf("config file not found; checked: %v", candidates)
}

func buildLogger(logFile string, baseDir string) (*log.Logger, func()) {
	if logFile == "" {
		return log.New(os.Stdout, "[autoshift] ", log.LstdFlags|log.Lmicroseconds), func() {}
	}

	if !filepath.IsAbs(logFile) && baseDir != "" {
		logFile = filepath.Join(baseDir, logFile)
	}
	if dir := filepath.Dir(logFile); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return log.New(os.Stdout, "[autoshift] ", log.LstdFlags|log.Lmicroseconds), func() {}
		}
	}

	file, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return log.New(os.Stdout, "[autoshift] ", log.LstdFlags|log.Lmicroseconds), func() {}
	}

	logger := log.New(file, "[autoshift] ", log.LstdFlags|log.Lmicroseconds)
	return logger, func() { _ = file.Close() }
}
