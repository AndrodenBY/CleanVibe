# CV-DOC-4 — Document the new commands and flags

| Field | Value |
|---|---|
| **Key** | CV-DOC-4 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | docs |
| **Status** | Done |
| **Source** | `CV-CLEAN-9`, `CV-CLEAN-10`, `CV-ORPH-3`, `CV-SCAN-3`, `CV-FIX-1` |
| **Depends on** | CV-DOC-1, CV-DOC-2, CV-DOC-3 |
| **Files** | `README.md`, `docs/move.md`, `docs/rules.md` |

## Problem

**As a** user who reads the README
**I want** every command and flag of the current build to be documented
**Need to** `document-new-commands-and-flags`

## Summary

The README and docs miss `clean --reclaim`, `clean --on-reboot`, `orphans --clean`, the `rules` command, the owner in `scan` and the `CLEANVIBE_HOME` variable. This ticket adds them. Examples come from dry runs on this machine, with the user name replaced by `you`.

## Acceptance criteria

- [x] **AC1** Given the README, when its flags are compared with the usage text in `main.go`, then every flag of `clean`, `orphans` and `rules` is listed.
- [x] **AC2** Given `--on-reboot`, then the README says it needs admin and prints a message, and queues nothing, in a normal terminal.
- [x] **AC3** Given `orphans --clean`, then the README says: dry run unless `--yes`, level `good` or higher, Recycle Bin.
- [x] **AC4** Given `scan`, then the README shows `owner:` in the text output and the `owner` field in `--json`.
- [x] **AC5** (negative) Given the docs, then no example runs `clean --yes`, `orphans --clean --yes` or `move`, and no real user name appears.
- [x] **AC6** Given `docs/rules.md` changed, when `go test -run TestDocRules` runs, then it still passes.
- [x] **AC-T** `go vet ./... && go test -count=1 ./...` passes.

## Out of scope

- JSON field lists for `clean --json` (`reclaimed`, `queued`).

## Implementation notes (fill in after the work)

- What changed: README sections for scan, clean, orphans, rules, undo (journal path), limits. `docs/move.md` and `docs/rules.md` got short additions.
- How it was verified: `scan`, `clean --reclaim`, `clean --on-reboot`, `orphans --clean` (no `--yes`), `rules`, `rules --check` were run as dry runs.
- Known limits: the elevated path of `--on-reboot` was not run.
