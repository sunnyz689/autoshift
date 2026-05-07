# Development Plan

## Completed

- [x] Config-driven mode switch engine.
- [x] App start/stop action execution.
- [x] Windows prompt integration with timeout behavior.
- [x] User activity detection before transition.
- [x] Mixed privilege start strategy (`run_as_admin`).
- [x] Tray runtime and hidden elevated launcher.
- [x] Verification scripts and report output.
- [x] Tray-only exe build pipeline.
- [x] Local control panel + runtime config load/save/apply.
- [x] Config wizard support for `start_policy` advanced field.
- [x] Manual correction mode with per-app start/stop and daily history.

## In progress

- [ ] Stabilize production-like daily run observation on `wen` for multiple days.

## Next

1. Add optional scheduler/task registration script for auto-start at login.
2. Extend `save_stop` with configurable automation adapters.
3. Add config wizard support for `run_as_admin` field editing.
4. Prepare profile templates for `sjjk` migration.

## Risks and rollback

- Risk: app vendor updates may change process names and stop behavior.
- Risk: insufficient privilege in non-elevated sessions.
- Rollback: run previous known-good config, disable unstable actions via `enabled=false`, or run manual `go run . -once` checks before enabling scheduled switch.
