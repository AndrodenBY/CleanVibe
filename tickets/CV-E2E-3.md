# CV-E2E-3 — Test that the real move refuses unsafe cases

| Field | Value |
|---|---|
| **Key** | CV-E2E-3 |
| **Type** | Task |
| **Priority** | Highest |
| **Component** | move |
| **Labels** | tests, safety, windows, e2e |
| **Status** | Done |
| **Source** | Lead brief |
| **Depends on** | CV-E2E-1 |
| **Files** | `e2e_refuse_test.go` |

## Problem

**As a** user who runs `cleanvibe move` on a real app
**I want** the tool to refuse unsafe moves and leave my folder untouched
**Need to** `e2e-move-refusals`

## Summary

The test runs the real binary in cases that must fail. After each case it hashes the source tree and compares it with the hash before.
It also checks that no backup folder remains and that the journal has no record, or only `rolledback` records.
The "no free space" case uses `CLEANVIBE_FAKE_FREE` (hook in `move_testhook.go`).
Protected paths (`%WINDIR%`, `%WINDIR%\Fonts`, `C:\`) are only passed as the source. The tool refuses before it touches anything.

## Acceptance criteria

- [x] **AC1** Given the app runs from the source folder, when `move` runs, then it fails with "running". The source is identical and no target exists.
- [x] **AC2** Given the target folder exists, when `move` runs, then it fails with "already exists". The source and the existing target files are unchanged.
- [x] **AC3** Given a target inside the source, when `move` runs, then it fails with "inside the source".
- [x] **AC4** Given the target is the parent of the source, when `move` runs, then it fails ("already exists"). The source is unchanged.
- [x] **AC5** Given too little free space (hook), when `move` runs, then it fails with "not enough space" and creates no target.
- [x] **AC6** Given a UNC target, when `move` runs, then it fails with "local drive".
- [x] **AC7** (protected) Given a Windows folder or a drive root as the source, when `move` runs, then it fails with "refusing", creates no target and writes no journal record.
- [x] **AC8** In AC1–AC6 the source tree hash equals the hash before, no `.cleanvibe-old` exists and journal records, if any, are `rolledback`.
- [x] **AC-T** `go test ./...` covers AC1–AC8.

## Out of scope

- Moves of system folders for real. The tests never move them.

## Implementation notes (fill in after the work)

- What changed: `e2e_refuse_test.go`.
- How verified: `go vet ./... && go test -count=1 ./...`.
- Known limits: none known.
