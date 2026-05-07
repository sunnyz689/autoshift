# Structure

## Root

- `main.go`: entry point, flag parsing, config resolution, runner bootstrap.
- `tray_windows.go`: Windows tray app lifecycle and menu behavior.
- `tray_other.go`: non-Windows fallback entry.
- `config.json`: sample/default local config.
- `README.md`: usage guide.

## Internal modules

- `internal/config/`: config model, parsing, validation tests.
- `internal/engine/`: scheduler and transition orchestration.
- `internal/controlpanel/`: localhost API for runtime state and live config read/write/apply.
- `internal/process/`: process start/stop management and privilege handling.
- `internal/interaction/`: prompt and activity detection abstractions.

## Tools

- `tools/config.json`: active runtime config for local machine.
- `tools/config-wizard.html`: visual config editor and helper guide.
- `tools/run-agent-admin.ps1`: hidden elevated launcher.
- `tools/run-switch-tests.ps1`: start/settle/stop validation script.
- `tools/run-switch-tests-admin.ps1`: elevated wrapper for switch tests.
- `tools/build-tray-exe.ps1`: build tray-only Windows executable.
- `tools/verify-*.ps1`: focused verification scripts.
- `tools/reports/`: generated switch-test reports.

## Release output

- `release/AutoShift.exe`: windowsgui build for double-click tray-only launch.
