# Workflow

## Phase 0: Align

1. Read `docs/CODING_STANDARDS.md`.
2. Read this file (`docs/workflow.md`).
3. Confirm requirement, constraints, and acceptance criteria.
4. Identify affected files and rollback path.

## Phase 1: Pre-implementation gate (required)

Checklist:

- Coding standard reviewed.
- Workflow reviewed.
- Implementation plan linked to acceptance criteria.
- Validation plan defined (`go test`, scripts, or manual checks).
- Risk and rollback identified.

If any item is missing, stop and complete the gate first.

## Phase 2: Implement

1. Implement the minimal correct solution.
2. Keep diff focused and low-risk.
3. Update or add tests when behavior changes.

## Phase 3: Verify

1. Run `go test ./...` for Go changes.
2. Run relevant PowerShell checks for switch/start-stop behavior when process logic changes.
3. Confirm no blocking errors remain.

## Phase 4: Sync docs

After verification succeeds, update:

- `docs/dev_log.md`
- `docs/error_book.md` (if bug-fix/root-cause work was involved)
- `docs/project_status.md`
- `docs/features.md`
- `docs/dev_plan.md`
- `README.md` (if user-facing usage changed)

## Phase 5: Handoff

Handoff block must include:

1. Scope and result.
2. Changed files.
3. Validation performed.
4. Remaining risks.
5. Suggested next steps.
