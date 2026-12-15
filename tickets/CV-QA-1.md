# CV-QA-1 — Test command-line wiring with the real binary

| Field | Value |
|---|---|
| **Key** | CV-QA-1 |
| **Type** | Task |
| **Priority** | High |
| **Component** | shared |
| **Labels** | tests, cli, qa |
| **Status** | Done |
| **Source** | Task from the project lead: `main()` had no test |
| **Depends on** | none |
| **Files** | `main_test.go` (tests `TestCLI_`) |

## Problem

**As a** maintainer of CleanVibe
**I want** every command and every bad command line tested through the real `cleanvibe.exe`
**Need to** `test-cli-wiring-real-binary`

## Summary

The test builds the binary once into a temp folder. It runs each command as a child process. It checks the exit code and the text. The binary path can be set with `CV_TEST_BIN` (used by CV-QA-2 for a coverage build). `undo` runs with `APPDATA` and `LOCALAPPDATA` in a temp folder, so it cannot touch the real journal. `clean` runs only as a dry run. `clean --yes` and `move` never run on real folders.

## Acceptance criteria

- [x] **AC1** Given no arguments, when the binary runs, then exit code is 2 and the usage text lists all six commands.
- [x] **AC2** Given `--help`, `-h` or an unknown command, when the binary runs, then exit code is 2 and the usage text shows.
- [x] **AC3** Given `scan`, `clean`, `apps`, `orphans` on this machine, when each runs, then exit code is 0 and the output is not empty (`scan --json` is valid JSON).
- [x] **AC4** Given `undo` with a temp APPDATA, when it runs, then exit code is 0.
- [x] **AC5** (failure) Given `move` with 0, 1 or 3 arguments, when it runs, then exit code is 2 and the usage shows.
- [x] **AC6** (failure) Given an unknown flag for `scan`, `clean`, `apps`, `orphans`, or 2 arguments for `undo`, when it runs, then the exit code is not 0 and stderr shows `error:` or the usage.
- [x] **AC7** (failure) Given `move` with a missing source folder and temp APPDATA, when it runs, then exit code is 1 and nothing is created.
- [x] **AC-T** `go vet ./... && go test -count=1 ./...` passes.

## Out of scope

- Coverage of the child process (CV-QA-2).

## Implementation notes (fill in after the work)

- What changed: new `main_test.go`.
- How it was verified: `go test -run TestCLI_ -count=1 -v .`
- Known limits: output of `scan`, `apps`, `orphans` depends on the machine. Tests check only exit code and non-empty output.
