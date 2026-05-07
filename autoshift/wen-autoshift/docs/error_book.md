# Error Book

## E001: Process stop access denied

- Symptom: `taskkill` reports access denied for app families (for example Androws/AppBao chain).
- Root cause: target process privilege/session differs from current caller context.
- Resolution:
  1. Run agent or test script elevated when needed.
  2. Keep stop actions best-effort with graceful then force fallback.
  3. Add family process actions where parent app auto-respawns child processes.

## E002: OneDrive started in wrong privilege context

- Symptom: OneDrive behaves unexpectedly when started elevated.
- Root cause: app expects standard user session context.
- Resolution:
  1. Set `run_as_admin=false` for OneDrive start action.
  2. Use unelevated launch path even when agent itself runs elevated.

## E003: Tray icon visibility confusion

- Symptom: user thinks agent is not running after double-click launch.
- Root cause: icon is in hidden tray section or build was console target.
- Resolution:
  1. Build with windowsgui target via `tools/build-tray-exe.ps1`.
  2. Check hidden tray area and `tools/autoshift.log` for runtime signals.

## E004: Recurring flashing popup dialogs

- Symptom: several popup windows flash briefly every few minutes.
- Root cause: prompt-oriented runtime can produce repeated popup interactions in active schedules.
- Resolution:
  1. Added profile option `suppress_prompts`.
  2. Set `suppress_prompts=true` in local runtime config to run silently.
  3. Keep `prompt_on_active` available for future re-enable when interactive confirmation is needed.

## E005: Recurring black command-window flicker

- Symptom: small black windows flash briefly every few minutes while tray app is running.
- Root cause: `tasklist` / `taskkill` / `powershell` child processes spawned by a `windowsgui` parent can create transient console windows.
- Resolution:
  1. Force hidden child-process creation via `SysProcAttr.HideWindow=true`.
  2. Applied to process checks (`tasklist`), stop operations (`taskkill`), and media detection PowerShell probe.

## E006: start_policy `(默认)` turns into `keep_running` after save

- Symptom: user selects `(默认)` for `start_policy` in config wizard, but after refresh it shows `keep_running`.
- Root cause: UI import and normalization logic forcibly mapped empty `start_policy` to `keep_running`.
- Resolution:
  1. Preserve empty `start_policy` for `kind=start` during import.
  2. During save normalization, omit `start_policy` when the UI value is empty.
  3. Set newly added action rows to default `start_policy=""` so `(默认)` is stable.

## E007: User-started process gets auto-closed by stop actions

- Symptom: a process that the user started manually is later closed by AutoShift during background scheduling.
- Root cause: stop/save_stop actions had no ownership awareness and treated all running processes as eligible targets.
- Resolution:
  1. Track start ownership for processes started by AutoShift vs. manual claims.
  2. Skip automatic stop/save_stop for processes that were not auto-started today or were manually claimed.
  3. Restore ownership state from today's persisted history on startup.

## E008: AutoShift launch does not show a visible window

- Symptom: starting an app from AutoShift shows many running processes or no visible window, while double-clicking the desktop shortcut opens it normally.
- Root cause: the previous launch path used shell-style wrapper behavior that did not match direct desktop launch closely enough, and there was no fallback when the first launch did not visibly succeed.
- Resolution:
  1. Propagate the target process name into start options.
  2. Try a normal launch first, then retry with elevated launch if the app is rejected or not visible within 10 seconds.
  3. Prefer direct process launch behavior that is closer to double-click semantics.

## E009: Mode switch waits on activity detection before prompting

- Symptom: users expected an immediate confirmation prompt on mode changes, but AutoShift first checked mouse/input/media activity.
- Root cause: transition logic gated the prompt behind user-activity detection.
- Resolution:
  1. Remove activity detection from transition gating.
  2. Always show the switch confirmation dialog on mode changes unless prompts are suppressed.
  3. Use a 60-second timeout that auto-continues when unanswered.
