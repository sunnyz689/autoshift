# Development Log

## 2026-04-16

### Prompt simplification

- Removed user-activity gating from mode transitions.
- Mode changes now always show a more prominent confirmation dialog with a 60-second auto-continue timeout.
- Kept activity-detection code in the tree but stopped referencing it for switch decisions.
- Changed `/api/manual` business failures to return HTTP 200 with `ok=false` so the browser no longer surfaces them as failed resource loads.

### Start launch fallback fix

- Reworked Windows start flow to try a normal launch first, then retry with elevated launch if the process is rejected or does not appear within 10 seconds.
- Added explicit process-name propagation into `StartOptions` so readiness checks can observe the right target process.
- Added helper coverage for process-name derivation from executable paths.

### Manual-owned process protection

- Added runtime ownership tracking for start actions.
- Automatic stop/save_stop now skips processes that were not auto-started today or were manually started/claimed, so user-started instances are not killed by background automation.
- Manual start/stop actions update ownership state and the persisted daily history is used to restore ownership after restart.
- Added regression coverage for auto/manual ownership gating.

### Stop execution policy update

- Updated scheduler behavior to avoid automatic stop/save_stop during steady periodic ticks.
- Automatic stop/save_stop now executes in two cases only:
  - schedule mode transition at boundary time
  - explicit user-triggered check (`立即检查一次` from tray or `POST /api/tick`)
- Added `Engine.ManualCheck()` and wired tray/API manual check entry points to use it.
- Added regression test to ensure steady `Tick()` does not run stop actions while `ManualCheck()` does.

### Operation history panel enhancement

- Updated runtime panel history section to show two columns side-by-side:
  - manual action history (`today_manual_history`)
  - automatic action history (`today_operation_history`, filtered by `source=auto`)
- Automatic history now appears directly in the web panel without mixing with manual correction rows.

### Start policy default persistence fix

- Fixed config wizard action mapping so `start_policy=(默认)` is preserved as empty instead of being rewritten to `keep_running`.
- Updated both import and save normalization paths to keep empty `start_policy` for `kind=start` actions.
- New rows added from the UI now default to `(默认)` for `start_policy`.
- Verified by API round-trip: removing `start_policy` on `Proxifier` remained empty after `POST /api/config` and re-read.

### Manual correction mode

- Added per-app manual start/stop actions on the local control page at `http://127.0.0.1:2407/`.
- The control panel now shows current running status for each app and records manual actions in today's history.
- Fixed config save behavior to replace the existing file on Windows so `保存到当前配置并立即生效` works reliably.
- Fixed wizard table field sync: values now update on both `input` and `change`, so clicking save immediately after typing no longer loses the last edit.

### Daily operation persistence

- Added local persistent operation history for both automatic and manual start/stop actions.
- History now includes timestamp, app name, operation, mode, source, result, and message.
- On startup, engine reloads today's history from file to restore "already started" memory and reduce duplicate start attempts after process restart.
- Storage file: `tools/reports/operation-history.jsonl` (or `<log_file dir>/operation-history.jsonl` when `log_file` is set).

### Logger and feedback fix

- Resolved `log_file` relative to the loaded config directory so tray logs always land in a stable, inspectable path.
- Added immediate "正在保存/正在执行" status feedback before config save and manual correction requests.

### Config wizard save fix

- Added `log_file` as an editable field in the config wizard so saving no longer clears the active log path.
- Added a visible "当前配置文件" banner in the control panel to show which runtime config is being edited.
- Save feedback now stays on "正在保存并应用" until the request completes, and then shows the exact written file path.
- The runtime path is also shown inline next to `读取当前运行配置` to reduce editing mistakes.
- Fixed rollback behavior: save now starts from the loaded runtime config and only overwrites edited fields, preserving hidden/advanced fields (for example `args`, `run_as_admin`, `suppress_prompts`) to avoid accidental regressions.

### Verification

- `go test ./...` passed after engine persistence changes.

### Runtime panel and live config apply

- Added localhost control panel server (`internal/controlpanel/server.go`) in tray mode.
- Added tray menu item `打开状态面板` to open the local wizard/status page.
- Added API endpoints:
  - `GET /api/state`: current mode + today's started apps (work/offwork)
  - `GET /api/config`: read active config file
  - `POST /api/config`: validate, write, reload runtime config, and apply one tick immediately
  - `POST /api/tick`: manual tick via API

### Start policy support

- Added `start_policy` to action config:
  - `keep_running`: existing restart-on-health-check behavior
  - `start_once`: start once at mode entry, no periodic restart
- Updated engine health-check logic to skip restart when `start_policy=start_once`.
- Added daily start history tracking in engine for panel display.

### Config wizard enhancement

- Enhanced `tools/config-wizard.html` with:
  - live runtime status panel
  - `读取当前运行配置`
  - `保存到当前配置并立即生效`
  - action-level `start_policy` editing and import/export support

### Verification

- Ran formatting:
  - `gofmt -w main.go tray_windows.go tray_other.go internal/config/config.go internal/config/config_test.go internal/engine/engine.go internal/engine/engine_test.go internal/controlpanel/server.go`
- Ran tests:
  - `go test ./...`
  - Result: passed (`internal/config`, `internal/engine`, `internal/process`)

## 2026-04-15

### Popup suppression hotfix

- Added `suppress_prompts` profile option to disable all popup dialogs.
- Applied suppression in both mode-switch prompt and gate prompt code paths.
- Set `tools/config.json` with `"suppress_prompts": true` for current machine behavior.

### Why

- User reported recurring flashing popup dialogs every few minutes.
- For immediate stability, moved current profile to silent scheduling mode while keeping automation behavior.

### Hidden child-process window hotfix

- Added hidden-window process attributes for Windows child commands used by runtime checks.
- Prevents transient black console windows from `tasklist`, `taskkill`, and activity probe PowerShell calls.
- Files updated:
  - `internal/process/manager_windows.go`
  - `internal/interaction/activity_windows.go`

### WCS baseline maintenance

- Added WCS baseline documents under `docs/`:
  - `project_status.md`
  - `structure.md`
  - `dev_plan.md`
  - `dev_log.md`
  - `error_book.md`
  - `features.md`
  - `CODING_STANDARDS.md`
  - `workflow.md`
  - `prompt.txt`
- Updated `README.md` to include documentation navigation.

### Verification

- Ran `go test ./...` after latest executable and README updates.
- Result: all tests passed in `internal/config`, `internal/engine`, `internal/process`.
