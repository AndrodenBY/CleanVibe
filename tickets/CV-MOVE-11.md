# CV-MOVE-11 — Strict robocopy result and modification-time verify

| Field | Value |
|---|---|
| **Key** | CV-MOVE-11 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | move |
| **Labels** | safety, windows |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | none |
| **Files** | `move_copy.go`, `move_copy_test.go`, `docs/move.md` |

## Problem

**As a** user who moves a large app
**I want** a copy with any mismatched file to fail, and the verify step to compare file times
**Need to** `strict-robocopy-verify`

## Summary

`robocopyOK` accepts exit codes 0-7, including bit 4 (mismatches) (`move_copy.go:27`). Change to: accept 0, 1, 2, 3 only (bits 1 and 2 are copied files and extra files); reject any value with bit 4 or bit 8 or higher. Extend `listTree` to record the modification time (second resolution) and compare it in `diffTrees`; robocopy keeps times (`/COPY:DAT`, `/DCOPY:DAT`). The file count is already compared (path set).

## Acceptance criteria

- [x] **AC1** Given exit codes 0-3, then `robocopyOK` is true.
- [x] **AC2** Given exit codes 4, 5, 6, 7 and 8+, then it is false.
- [x] **AC3** (failure case) Given a copy whose file time differs, then verify fails, the target is removed and the source is untouched.
- [x] **AC4** (negative) Given a normal copy, then verify passes (no false alarm from folder times; compare files only).
- [x] **AC-T** Table test for the exit codes. Verify test with `os.Chtimes` on one copied file.

## Out of scope

- Content hashing. Preserving hard links.

## Implementation notes (fill in after the work)

- What changed: `robocopyOK` accepts 0-3 only. `listTree` returns `map[string]treeEntry{size, mtime}` (mtime in unix seconds, files only; folders keep size -1 and mtime 0). `diffTrees` reports "time differs". `docs/move.md` robocopy exit-code line and verify step updated. Test helper `mkApp` (in `move_test.go`, not in the ticket file list) now sets fixed file times, so two fixtures never straddle a second boundary.
- How it was verified: exit-code table (0-3 true; 4-9, 16, -1 false). Chtimes on one copied file makes `verifyCopy` fail; `copyVerified` then removes the target and keeps the source. A real robocopy copy passes verify, also with a changed folder time. `go vet`, `go test -short ./...` and the full `go test ./...` pass.
- Known limits: second resolution only. No content hash. Hard links not handled (MOVE-12). A copy where robocopy cannot set file times (rare) now fails verify.
