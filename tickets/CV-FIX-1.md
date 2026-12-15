# CV-FIX-1 — Stop tests from writing to the real move journal

| Field | Value |
|---|---|
| **Key** | CV-FIX-1 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | move |
| **Labels** | tests, safety, journal |
| **Status** | Done |
| **Source** | Found by hand: the real `%LOCALAPPDATA%\cleanvibe\moves.json` held a stale `TestMove...` entry |
| **Depends on** | none |
| **Files** | `move_journal.go`, `journal_guard_test.go`, `e2e_helpers_test.go`, `main_test.go` |

## Problem

**As a** developer who runs `go test ./...` on a machine that also runs CleanVibe
**I want** the tests to never touch my real move journal
**Need to** `isolate-test-journal`

## Summary

`journalPath` points at `%LOCALAPPDATA%\cleanvibe\moves.json`. A test that did not call `isolate()` used this real file. It left a `done` record for a temp folder (`TestMove...`). Root cause: the isolation was opt-in per test, and `runCLI(t, false, ...)` ran the built binary with the real environment. Fix: `CLEANVIBE_HOME` (when set) replaces the journal folder, and `defaultJournalPath` holds the real default. `TestMain` now points the in-process journal at a temp folder for every test, and `runCLI` always sets `CLEANVIBE_HOME` to a temp folder. `TestMain` also compares the real journal (content and modification time) before and after the run, and fails the run on a change. Out of scope: other real app folders.

## Acceptance criteria

- [x] **AC1** Given `CLEANVIBE_HOME` is set, when the journal path is resolved, then it is `<CLEANVIBE_HOME>\moves.json`.
- [x] **AC2** Given `CLEANVIBE_HOME` is empty, when the journal path is resolved, then it is `%LOCALAPPDATA%\cleanvibe\moves.json`.
- [x] **AC3** (failure case) Given a test run, when any test resolves the journal path without its own override, then the path is a temp file and not the real journal. If the real file changes during the run, the run fails.
- [x] **AC-T** `TestJournalPathHome` (AC1, AC2), `TestJournalPathIsTempInTests` (AC3) and the `TestMain` guard cover AC1–AC3 (`go test ./...` passes).

## Out of scope

- Hand cleanup of the stale entry in the real file (done once, outside the repo).

## Implementation notes (fill in after the work)

- What changed: `defaultJournalPath` plus `CLEANVIBE_HOME`; `runGuardedJournal` in `journal_guard_test.go`, called from `TestMain`; `runCLI` sets `CLEANVIBE_HOME`.
- How it was verified: full test run; the real journal is unchanged after the run.
- Known limits: the e2e tests set `LOCALAPPDATA` for the binary and do not use `CLEANVIBE_HOME`.
