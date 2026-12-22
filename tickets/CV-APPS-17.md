# CV-APPS-17 — Add cleanvibe report: one read-only page of all findings

| Field | Value |
|---|---|
| **Key** | CV-APPS-17 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | cli, report-only |
| **Status** | To Do |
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

- [ ] **AC1** Given a normal machine, when `cleanvibe report` runs, then the page has these parts in this order: free and total space of C:, cleanable items, apps on C:, hidden giants, orphans, move health.
- [ ] **AC2** Given each part, when it is printed, then it shows at most the 10 largest rows, the number of rows left out, and the command that shows all of them.
- [ ] **AC3** Given the same machine state, when `report` and the single commands run, then sizes and levels are equal.
- [ ] **AC4** (failure case) Given one part that fails (for example a damaged journal), when the report runs, then that part shows the error, the other parts are complete and the exit code is 1.
- [ ] **AC5** Given a name or path with `|` or a backtick, when it is printed, then the Markdown table stays valid.
- [ ] **AC6** Given any run, when it ends, then no file, registry value or journal is changed and no lock is taken.
- [ ] **AC-T** Tests cover AC1 to AC6 with fixtures (`go test ./...` passes).

## Out of scope

- HTML output, charts, history between runs and sending the report anywhere.
- Documentation other than the usage line of `report`: CV-DOC-6.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
