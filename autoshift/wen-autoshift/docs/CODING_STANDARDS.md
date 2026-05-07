# Coding Standards

## Scope

This standard applies to all files in `wen-autoshift/`.

## General rules

1. Keep changes focused on the current requirement; avoid unrelated refactors.
2. Prefer configuration-driven behavior over hard-coded business rules.
3. Keep function and variable names clear and domain-oriented.
4. Preserve existing public behavior unless a requirement explicitly changes it.
5. Add short comments only when logic is non-obvious.

## Go rules

1. Run `go test ./...` before declaring a task complete.
2. Keep platform-specific logic in `*_windows.go` / `*_other.go` files.
3. Return wrapped errors with context for cross-module troubleshooting.
4. Avoid global mutable state in runtime modules.
5. Keep orchestration in `internal/engine`, OS operations in `internal/process`, and user interaction in `internal/interaction`.

## Config rules

1. Keep `tools/config.json` as the runtime source for local operations.
2. New app rules must include stable `name`, `kind`, and `process_name` fields.
3. For elevated/non-elevated start behavior, use explicit `run_as_admin`.
4. Prefer additive config evolution; do not remove fields without migration notes.

## Script and tooling rules

1. Keep scripts idempotent when possible.
2. Write reports to `tools/reports/` for traceability.
3. Root wrapper scripts should forward to `wen-autoshift/tools/` scripts.

## Documentation rules

1. Update `docs/dev_log.md` for meaningful implementation or validation actions.
2. Update `docs/error_book.md` when a defect root cause is identified.
3. Update `docs/features.md` and `docs/project_status.md` when behavior changes.
