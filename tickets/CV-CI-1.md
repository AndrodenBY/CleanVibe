# CV-CI-1 — Add a version flag

| Field | Value |
|---|---|
| **Key** | CV-CI-1 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | ci, cli |
| **Status** | Done |
| **Source** | none |
| **Depends on** | none |
| **Files** | `version.go`, `version_test.go`, `main.go` (one `case` line) |

## Problem

**As a** user who reports a bug
**I want** to see which version of CleanVibe I run
**Need to** `print-version-from-ldflags`

## Summary

`cleanvibe --version` and `cleanvibe version` print `cleanvibe <version>`. The version is the variable `main.version`. Its default is `dev`. A build sets it with `-ldflags "-X main.version=1.2.3"`. The usage text is not changed.

## Acceptance criteria

- [x] **AC1** Given a default build, when `cleanvibe --version` runs, then it prints `cleanvibe dev` and exits with code 0.
- [x] **AC2** Given a build with `-X main.version=1.2.3`, when `cleanvibe version` runs, then it prints `cleanvibe 1.2.3`.
- [x] **AC3** (negative) Given `cleanvibe version extra`, when it runs, then it prints the usage text and exits with code 2.
- [x] **AC-T** Tests build the binary with and without `-ldflags` and check AC1 to AC3 (`go test ./...` passes).

## Out of scope

- Commit hash and build date in the output.

## Implementation notes (fill in after the work)

- What changed: `version.go` (variable and `versionCmd`), one `case` line in `main.go`, `version_test.go`.
- How it was verified: tests, and a manual run.
- Known limits: none.
