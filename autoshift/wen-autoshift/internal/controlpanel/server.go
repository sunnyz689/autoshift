package controlpanel

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"wen-autoshift/internal/config"
	"wen-autoshift/internal/engine"
)

type Server struct {
	baseURL string
	server  *http.Server
}

type stateResponse struct {
	Now   string                `json:"now"`
	State engine.StatusSnapshot `json:"state"`
}

type manualRequest struct {
	AppName   string `json:"app_name"`
	Operation string `json:"operation"`
}

func Start(runner *engine.Engine, logger *log.Logger, configPath string, requestedProfile string, wizardPath string) (*Server, error) {
	if runner == nil {
		return nil, fmt.Errorf("runner is nil")
	}
	if configPath == "" {
		return nil, fmt.Errorf("config path is empty")
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		writeJSON(w, http.StatusOK, stateResponse{
			Now:   time.Now().Format(time.RFC3339),
			State: runner.Snapshot(),
		})
	})

	mux.HandleFunc("/api/tick", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if err := runner.ManualCheck(r.Context()); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, stateResponse{Now: time.Now().Format(time.RFC3339), State: runner.Snapshot()})
	})

	mux.HandleFunc("/api/manual", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}

		defer r.Body.Close()
		var req manualRequest
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("invalid manual payload: %v", err))
			return
		}
		if logger != nil {
			logger.Printf("api/manual request: app=%s operation=%s", req.AppName, req.Operation)
		}

		entry, err := runner.ManualAction(r.Context(), req.AppName, req.Operation)
		if err != nil {
			if logger != nil {
				logger.Printf("api/manual failed: app=%s operation=%s err=%v", req.AppName, req.Operation, err)
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":      false,
				"error":   err.Error(),
				"history": entry,
				"state":   runner.Snapshot(),
			})
			return
		}
		if logger != nil {
			logger.Printf("api/manual ok: app=%s operation=%s", req.AppName, req.Operation)
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"history": entry,
			"state":   runner.Snapshot(),
		})
	})

	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if logger != nil {
				logger.Printf("api/config GET request")
			}
			raw, err := os.ReadFile(configPath)
			if err != nil {
				if logger != nil {
					logger.Printf("api/config GET read failed: path=%s err=%v", configPath, err)
				}
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("read config: %v", err))
				return
			}
			var data any
			if err := json.Unmarshal(raw, &data); err != nil {
				if logger != nil {
					logger.Printf("api/config GET parse failed: path=%s err=%v", configPath, err)
				}
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("parse config: %v", err))
				return
			}
			if logger != nil {
				logger.Printf("api/config GET ok: path=%s bytes=%d", configPath, len(raw))
			}
			writeJSON(w, http.StatusOK, map[string]any{"config": data, "path": configPath})
		case http.MethodPost:
			if logger != nil {
				logger.Printf("api/config POST request")
			}
			defer r.Body.Close()

			var cfg config.File
			dec := json.NewDecoder(r.Body)
			dec.DisallowUnknownFields()
			if err := dec.Decode(&cfg); err != nil {
				if logger != nil {
					logger.Printf("api/config POST decode failed: path=%s err=%v", configPath, err)
				}
				writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("invalid config payload: %v", err))
				return
			}
			if err := cfg.Validate(); err != nil {
				if logger != nil {
					logger.Printf("api/config POST validate failed: path=%s err=%v", configPath, err)
				}
				writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("config validate failed: %v", err))
				return
			}

			encoded, err := json.MarshalIndent(cfg, "", "  ")
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("encode config: %v", err))
				return
			}
			encoded = append(encoded, '\n')

			if err := writeFileAtomic(configPath, encoded, 0o644); err != nil {
				if logger != nil {
					logger.Printf("api/config POST write failed: path=%s err=%v", configPath, err)
				}
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("write config: %v", err))
				return
			}

			loaded, err := config.Load(configPath)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("reload config from file: %v", err))
				return
			}
			if err := runner.ReloadConfig(loaded, requestedProfile); err != nil {
				if logger != nil {
					logger.Printf("api/config POST apply runtime failed: path=%s profile=%s err=%v", configPath, requestedProfile, err)
				}
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("apply config in runtime: %v", err))
				return
			}
			if err := runner.Tick(context.Background()); err != nil {
				if logger != nil {
					logger.Printf("api/config POST apply tick failed: path=%s err=%v", configPath, err)
				}
				writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("apply tick: %v", err))
				return
			}
			if logger != nil {
				logger.Printf("api/config POST ok: path=%s bytes=%d", configPath, len(encoded))
			}

			writeJSON(w, http.StatusOK, map[string]any{
				"ok":    true,
				"path":  configPath,
				"state": runner.Snapshot(),
			})
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	})

	if wizardPath != "" {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/" && r.URL.Path != "/wizard" {
				http.NotFound(w, r)
				return
			}
			http.ServeFile(w, r, wizardPath)
		})
	}

	ln, err := net.Listen("tcp", "127.0.0.1:2407")
	if err != nil {
		return nil, err
	}

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			if logger != nil {
				logger.Printf("control panel server stopped with error: %v", err)
			}
		}
	}()

	baseURL := fmt.Sprintf("http://%s", ln.Addr().String())
	if logger != nil {
		logger.Printf("control panel ready: %s (config=%s wizard=%s)", baseURL, configPath, filepath.Clean(wizardPath))
	}

	return &Server{baseURL: baseURL, server: srv}, nil
}

func (s *Server) BaseURL() string {
	if s == nil {
		return ""
	}
	return s.baseURL
}

func (s *Server) Close(ctx context.Context) error {
	if s == nil || s.server == nil {
		return nil
	}
	return s.server.Shutdown(ctx)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message})
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "config-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	return os.Rename(tmpPath, path)
}
