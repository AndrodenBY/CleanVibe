# CV-GO-1 — Test hooks must not ship

| Field | Value |
|---|---|
| **Key** | CV-GO-1 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | shared |
| **Labels** | safety, tests, build |
| **Status** | Done |
| **Source** | Go best-practice review |
| **Depends on** | none |
| **Files** | `move_testhook.go`, `move_testhook_off.go`, `e2e_helpers_test.go`, `e2e_hook_test.go`, `scripts/check.ps1`, `.github/workflows/ci.yml` |

## Problem

**As a** user who runs the released `cleanvibe.exe`
**I want** the binary to ignore test-only environment variables
**Need to** `build-tag-test-hooks`

## Summary

`move_testhook.go` read `CLEANVIBE_CRASH_AT`, `CLEANVIBE_FORCE_COPY` and `CLEANVIBE_FAKE_FREE` in the release binary. A stray variable could kill a move (exit 3) or fake free space. The real hooks now build only with `-tags crashtest`. The file `move_testhook_off.go` (`windows && !crashtest`) holds an empty `crashAt`. The e2e tests build their binary with `-tags crashtest`. A second, untagged binary proves the release build ignores the variables. `check.ps1` and CI also run `go vet -tags crashtest`. Out of scope: `CLEANVIBE_HOME` (see notes).

## Acceptance criteria

- [x] **AC1** Given the untagged binary and `CLEANVIBE_CRASH_AT=before-done` plus `CLEANVIBE_FAKE_FREE=1`, when `move` runs on temp folders, then it exits 0 and moves the app.
- [x] **AC2** Given the `-tags crashtest` binary and `CLEANVIBE_FORCE_COPY=1` plus `CLEANVIBE_CRASH_AT=before-done`, when `move` runs, then it exits with code 3.
- [x] **AC3** (failure case) Given the existing crash and refuse e2e tests, when they run on the tagged binary, then they still pass. The untagged build has no `os.Getenv("CLEANVIBE_...")` for these three names.
- [x] **AC4** Given `go vet ./...` and `go vet -tags crashtest ./...`, when they run, then both pass (both build variants compile).
- [x] **AC-T** `TestE2E_HooksOffInReleaseBinary` (AC1), `TestE2E_HooksOnInCrashtestBinary` (AC2), and the existing `e2e_crash_test.go`/`e2e_refuse_test.go` (AC3) cover this (`go test ./...` passes).

## Out of scope

- `CLEANVIBE_HOME` in `move_journal.go`. It moves the journal folder. Many tests use it with the plain binary. It cannot crash or fake a result. Left as is.
- System variables (`APPDATA`, `WINDIR` and so on). They are real inputs.

## Implementation notes (fill in after the work)

- What changed: tagged hook file, no-op file, `e2ePlainBinary` and `runBin` helpers, new test file, vet step with the tag in `check.ps1` and CI. `coverage.ps1` needs no change: its `TestCLI_` tests use no hook. No doc names these variables.
- How it was verified: targeted e2e run, then full `go vet` and `go test`.
- Known limits: `FORCE_COPY` and `FAKE_FREE` are covered only through the tagged binary.
