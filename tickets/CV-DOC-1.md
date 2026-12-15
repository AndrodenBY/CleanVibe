# CV-DOC-1 — Write the README

| Field | Value |
|---|---|
| **Key** | CV-DOC-1 |
| **Type** | Task |
| **Priority** | High |
| **Component** | shared |
| **Labels** | docs |
| **Status** | Done |
| **Source** | `main.go` usage text, `tickets/README.md`, the code of each command |
| **Depends on** | none |
| **Files** | `README.md` |

## Problem

**As a** new user who found the repository
**I want** one page that says what CleanVibe does, how to build it and how to use each command safely
**Need to** `readme-with-safety-model-and-real-examples`

## Summary

The project has no README. The README explains what CleanVibe is, the safety model (dry run, deny list, junctions, undo, `--yes`), how to build it, every command with its flags and real output, how the rules file works, the known limits, and how tickets and commits are organised. It links to `docs/move.md` and `docs/rules.md`. Out of scope: the deep detail of `move` and of the rules format (CV-DOC-2, CV-DOC-3).

## Acceptance criteria

- [x] **AC1** Given a reader with no context, when they read the README, then they learn what the tool does, which commands exist and which one deletes data.
- [x] **AC2** Given the safety section, when a reader looks for the delete guard, then it says that `clean` deletes nothing without `--yes` and that `scan`, `apps` and `orphans` never delete.
- [x] **AC3** Given each command in the README, when its flags are compared with `main.go` and the flag parsers, then every flag is listed and no flag is invented.
- [x] **AC4** Given each example output, when the command is run on this machine, then the output has the same format. Only dry runs were used. Personal names in paths are replaced with `<you>`.
- [x] **AC5** (negative) Given the README text, when searched, then it does not promise features the code lacks (no `--version` before CV-CI-1, no restore from the Recycle Bin by CleanVibe).
- [x] **AC-T** Verification step: the build command in the README was run, and every command example was run as a dry run (`go vet ./... && go test -count=1 ./...` passes).

## Out of scope

- A license section. No license is chosen yet (open question for the owner).
- Screenshots and badges.

## Implementation notes (fill in after the work)

- What changed: new `README.md`.
- How it was verified: `go build`, then `scan`, `clean`, `apps`, `apps --details`, `orphans`, `undo` and a bad `move` call were run. No `clean --yes` and no real `move`.
- Known limits: example numbers come from one machine and differ elsewhere.
