# CV-CLEAN-3 — Skip a rule when its app is running

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-3 |
| **Type** | Story |
| **Priority** | High |
| **Component** | clean |
| **Labels** | safety, windows, tests |
| **Status** | Done |
| **Source** | `reports/bleachbit.md` section 4.2 |
| **Depends on** | CV-CLEAN-2 |
| **Files** | `clean_safe.go`, `clean.go`, `clean_safe_test.go` |

## Problem

**As a** user with Chrome or VS Code open
**I want** the cleaner to skip that app's cache and tell me why
**Need to** `skip-rule-when-app-running`

## Summary

Each rule lists `exes`. Before a run, `clean` takes one snapshot of running processes (Toolhelp32 API through `golang.org/x/sys/windows`, no `tasklist` call). If a listed exe runs, the rule is skipped with the text "chrome.exe is running, close it and try again". The check runs in dry run too, so the preview matches the real run. The tool does not kill processes.

## Acceptance criteria

- [x] **AC1** Given a rule with exe `foo.exe` and a running process list that has `FOO.EXE`, when rules are checked, then the rule is skipped and the reason names `foo.exe`.
- [x] **AC2** Given a rule whose exes are not running, when rules are checked, then the rule runs.
- [x] **AC3** (failure case) Given the process snapshot fails, when `clean --yes` runs, then rules that have `exes` are skipped with the reason "cannot list processes". Rules without `exes` still run. No file of a possibly running app is deleted.
- [x] **AC4** Given the real process list, when the test asks for the current test process exe name, then the function reports it as running.
- [x] **AC-T** Tests cover AC1–AC4 (`go test ./...` passes).

## Out of scope

- `--kill` option. Lock-file checks (`SingletonLock`).

## Implementation notes (fill in after the work)

- What changed: clProcesses (Toolhelp32 snapshot) + plan(): skip with "X is running, close it and try again"; snapshot failure skips rules with exes. Runs in dry run too.
- How it was verified: TestPlanRunningAndAdmin, TestProcessesSeesSelf.
- Known limits: Explorer thumbnails rule has no exes (explorer.exe always runs), so locked thumbcache files are counted as locked. Detected folders have no running check.
