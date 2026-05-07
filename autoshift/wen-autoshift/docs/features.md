# Features

## Scheduler and mode management

- Time-window based `work` / `offwork` mode determination.
- Periodic checks and transition execution.
- Steady periodic checks only maintain start-app health (`start_policy=keep_running`) and do not execute stop/save_stop actions.
- Stop/save_stop actions run only on schedule boundary transitions or explicit user manual check (`立即检查一次` / `POST /api/tick`).
- Runtime status snapshot API for current mode and today start history.
- Persisted daily operation history (start/stop/manual) with timestamp for diagnostics.

## Process orchestration

- Configurable `start`, `stop`, `save_stop`, `gate`, `noop` actions.
- Action-level `start_policy` (`keep_running` / `start_once`) for start behavior.
- Ordered execution with per-action settings.
- Automatic stop/save_stop skips processes that were not auto-started today or were manually claimed, so user-started processes are not killed by background automation.
- Graceful and forced stop fallback strategy.

## Interaction and safety

- Transition prompt with a fixed 60-second timeout that auto-continues if not answered.
- Activity detection code remains in the tree but is no longer used for mode-switch gating.

## Privilege handling

- Action-level privilege control via `run_as_admin`.
- Unelevated launch support for apps that should not run elevated.
- Start actions now try a normal launch first, then retry with elevated launch if the process is rejected or still not visible within 10 seconds.

## Operations and tooling

- Tray background runtime on Windows.
- Tray menu entry to open local control panel (`打开状态面板`).
- Manual correction mode for one-click app start/stop with current running status and daily history.
- Hidden elevated launcher scripts.
- Switch test scripts with report output.
- Visual config wizard (`tools/config-wizard.html`) with live state panel, runtime config load/save, and immediate apply.
- Tray-only executable build (`release/AutoShift.exe`).
