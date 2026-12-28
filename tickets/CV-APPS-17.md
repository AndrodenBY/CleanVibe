# CV-APPS-17 — Add cleanvibe report: one read-only page of all findings

| Field | Value |
|---|---|
| **Key** | CV-APPS-17 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | cli, report-only |
| **Status** | Done |
| **Source** | `docs/guide/04-improvements.md` F5; feature review of 2026-12-22 |
| **Depends on** | CV-SCAN-7, CV-APPS-16, CV-ORPH-10, CV-MOVE-26 |
| **Files** | main.go, report.go, report_test.go |
| **Wave** | 7 |

## Problem

**As a** new user with a full C: drive
**I want** one page that shows where the space is and what to do next
**Need to** `one-page-report`

## Summary

A first look needs four commands today: `scan`, `apps --on-c`, `orphans` and `doctor`. Add `cleanvibe report`. It runs the same read-only checks and prints one Markdown page to stdout. The user can redirect it to a file. Call the existing functions. Do not compute anything a second way.

## Acceptance criteria

- [x] **AC1** Given a normal machine, when `cleanvibe report` runs, then the page has these parts in this order: free and total space of C:, cleanable items, apps on C:, hidden giants, orphans, move health.
- [x] **AC2** Given each part, when it is printed, then it shows at most the 10 largest rows, the number of rows left out, and the command that shows all of them.
- [x] **AC3** Given the same machine state, when `report` and the single commands run, then sizes and levels are equal.
- [x] **AC4** (failure case) Given one part that fails (for example a damaged journal), when the report runs, then that part shows the error, the other parts are complete and the exit code is 1.
- [x] **AC5** Given a name or path with `|` or a backtick, when it is printed, then the Markdown table stays valid.
- [x] **AC6** Given any run, when it ends, then no file, registry value or journal is changed and no lock is taken.
- [x] **AC-T** Tests cover AC1 to AC6 with fixtures (`go test ./...` passes).

## Out of scope

- HTML output, charts, history between runs and sending the report anywhere.
- Documentation other than the usage line of `report`: CV-DOC-6.

## Implementation notes (fill in after the work)

- What changed:
  - `report.go` (new): `reportCmd` runs six parts in order and prints one Markdown table for each. A part that fails prints `**Error:** <text>`, the other parts still run, and the command returns an error (exit code 1). An argument is refused.
  - Each part calls the function behind the single command: `clScanWith` in JSON mode (`scan`), `stowaways` and `giants` (`apps --on-c`), `orphansCmd --json` (`orphans`), `doctorJSON` (`doctor`). Free space comes from `freeBytes`. Only the total size of the drive is new (`GetDiskFreeSpaceEx`), because no function gave it.
  - `mdCell` escapes the Markdown characters in every cell, also `<` and `_`, and replaces control characters with spaces.
  - `main.go`: the dispatch and the usage line of `report`.
- How it was verified:
  - AC1, AC2, AC5, AC6: `TestShared_ReportPage`. AC3: `TestShared_ReportEqualsCommands`. AC4 and AC6: `TestShared_ReportFailedPart` (damaged `moves.json`, damaged `corrals.json`, free space not readable). AC5: `TestShared_ReportCell`.
  - AC6 compares files, the journal folder, an uninstall key (value and write time) and the lock file before and after the run. The fixture holds unfinished moves and a damaged journal, which `undo` would repair.
  - A write error gives exit code 1: `TestShared_ReportWriteError`. The real program: `TestCLI_Report`.
  - Real PC, read-only: `report` took 2 min 40 s with exit code 0. All 40 rows with a size are equal to the rows of the single commands (size, kind or level, name or path), and so are the row counts (349, 82, 12, 64). The journal folder did not change.
  - Full root suite, in parts: 628 top-level tests, 623 pass, 5 skip, 0 fail. `go test ./internal/...`, `gofmt`, `go vet ./...` and `go vet -tags crashtest ./...` pass.
- Known limits:
  - No command shows free space, so that part names none. It always has one row.
  - Orphans are sorted by size on the page (AC2). `cleanvibe orphans` sorts by score.
  - Move health has no sizes. It shows the first 10 findings, problems before kept backups. Healthy moves are not listed: `doctor` prints them as OK.
  - Problems that `doctor` finds do not change the exit code of `report`. Only a part that fails does.
  - The run takes about as long as the single commands together. Each part appears when it is ready.
  - Notes about a bad user rules file or skipped drives go to stderr, as in the single commands.
