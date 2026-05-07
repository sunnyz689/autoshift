# AutoShift Wen Pilot

This folder contains a standalone Go pilot for the `wen` computer.

## Documentation

- Project status: `docs/project_status.md`
- Structure map: `docs/structure.md`
- Development plan: `docs/dev_plan.md`
- Development log: `docs/dev_log.md`
- Error handbook: `docs/error_book.md`
- Feature index: `docs/features.md`
- Coding standards: `docs/CODING_STANDARDS.md`
- Workflow: `docs/workflow.md`
- AI prompt: `docs/prompt.txt`

## What it does

- Loads a JSON profile.
- Switches between `work` and `offwork` modes based on time.
- Starts and stops apps in a configurable order.
- Prompts the user when a mode change is about to interrupt active use.
- Keeps a simple health check loop for configured start actions.

## Current scope

This is a pilot, not the final full system.

- WorkBuddy automatic sign-in is scaffolded as a gate, but the real sign-in automation still needs a concrete UI/API flow.
- Apps without a known path are left disabled in the sample config.
- The status panel and runtime config API are available in tray mode.
- The manual correction panel is available at `http://127.0.0.1:2407/` in tray mode.

## Run

1. Edit `config.json` and fill in the real executable paths and process names.
2. Run the agent:

```powershell
cd "f:\sys\o\OneDrive - LightGroup\programs\2_bytools\claudecode\autoshift\wen-autoshift"
go run .
```

On Windows, tray mode is enabled by default. You will see an AutoShift icon in the system tray (bottom-right).

- Tray menu: `打开状态面板`, `立即检查一次`, `退出`
- To run without tray: `go run . -tray=false`

To build a double-clickable tray-only EXE (no console window):

```powershell
powershell -ExecutionPolicy Bypass -File .\tools\build-tray-exe.ps1
```

Then double-click `release\AutoShift.exe`.

3. For a single evaluation cycle, use:

```powershell
go run . -once
```

If some app groups cannot be stopped due to Windows permissions (for example AppBao/Androws family), run the agent elevated:

```powershell
powershell -ExecutionPolicy Bypass -File .\tools\run-agent-admin.ps1
```

This launcher starts AutoShift elevated in a hidden background window (tray mode still active).

For open/close verification, use the two-phase test script (start all -> wait -> stop all). Elevated launch with a 20-second settle window:

```powershell
powershell -ExecutionPolicy Bypass -File .\tools\run-switch-tests-admin.ps1 -SettleSeconds 20
```

## Visual Config Page

You can use the visual wizard page to collect and generate `config.json` instead of editing JSON manually.

1. Recommended: open `http://127.0.0.1:2407/` from tray so the page is connected to the live runtime API.
2. Or open `tools/config-wizard.html` directly in browser for offline JSON generation.
3. Fill the fields and app rows.
4. Use the built-in guide popup (`怎么找路径和进程名`) to learn how to collect executable paths and process names.
5. In tray-opened mode, click `保存到当前配置并立即生效` to write config and trigger immediate runtime reload.
6. The runtime page shows the current config file next to `读取当前运行配置`, and save feedback will say exactly which file was written.
7. Use the `手动矫正模式` table to manually start or stop a single app and record that action in today's history.
8. Offline mode still supports `下载 config.json`.

## Configuration notes

- `work_mode` is used when the clock is between `work_start` and `offwork_start`.
- `offwork_mode` is used outside that range.
- `gate` actions are used to pause closing until the user confirms WorkBuddy has been signed in.
- `save_stop` currently performs a graceful stop, and is the extension point for future UI automation.
- `start_policy` supports `keep_running` (health-check restart) and `start_once` (start only once in current mode, no restart).
- `run_as_admin=false` on a `start` action forces unelevated launch (useful for apps like OneDrive that should not run elevated).
- Before each mode transition, AutoShift checks user activity (`mouse movement`, `recent input`, `media playing`) and prompts if activity is detected. If no response in 1 minute, it proceeds automatically.
- `suppress_prompts=true` disables all popup dialogs (both transition prompts and gate prompts) and lets the schedule run silently.
- The control panel now shows the current runtime config path and preserves `log_file` when saving, so the active log destination stays visible and stable.
- Daily open/close operations (auto and manual) are persisted to local file `tools/reports/operation-history.jsonl` (or next to `log_file` if configured), including timestamps for troubleshooting and duplicate-start avoidance across restarts.
- Tray logs are written to `tools/autoshift.log` relative to the config file directory after the tray process is restarted with the updated config.
