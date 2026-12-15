# CV-E2E-2 — Test a real end-to-end undo with the built binary

| Field | Value |
|---|---|
| **Key** | CV-E2E-2 |
| **Type** | Task |
| **Priority** | Highest |
| **Component** | move |
| **Labels** | tests, safety, windows, e2e |
| **Status** | Done |
| **Source** | Lead brief |
| **Depends on** | CV-E2E-1 |
| **Files** | `e2e_undo_test.go` |

## Problem

**As a** user who moved an app
**I want** `cleanvibe undo <path>` to give me my original folder back
**Need to** `e2e-undo-with-real-binary`

## Summary

After a real move (CV-E2E-1 setup) the test runs `cleanvibe undo <old path>` as a child process.
It checks the folder, the content, the registry and the journal. It also runs the failure cases.

## Acceptance criteria

- [x] **AC1** Given a finished move, when `undo <path>` runs, then the exit code is 0, the path is a real folder and no junction remains.
- [x] **AC2** Given AC1, then the tree hash equals the hash before the move, the target folder is gone and the fake app prints its data.
- [x] **AC3** Given AC1, then InstallLocation is the old path again and the journal state is `undone`.
- [x] **AC4** (failure case) Given an undone move, when `undo` runs again, then it fails with "no finished move" and changes nothing.
- [x] **AC5** (failure case) Given no journal, when `undo <path>` runs, then it fails with "no finished move" and the folder is unchanged.
- [x] **AC6** (failure case) Given the app runs from the new place, when `undo <path>` runs, then it fails with "running", the junction and the target stay unchanged.
- [x] **AC-T** `go test ./...` covers AC1–AC6.

## Out of scope

- Crash during undo.

## Implementation notes (fill in after the work)

- What changed: `e2e_undo_test.go`.
- How verified: `go vet ./... && go test -count=1 ./...`.
- Known limits: copy path only (one drive on the test box).
