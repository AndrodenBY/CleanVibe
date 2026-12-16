# CV-MOVE-12 — Detect hard links before a move

| Field | Value |
|---|---|
| **Key** | CV-MOVE-12 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | move |
| **Labels** | windows, space |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | none |
| **Files** | new `move_links.go`, `move.go`, `move_space.go`, tests, `docs/move.md` |

## Problem

**As a** user who moves a Steam library, a pnpm store or a Git checkout
**I want** to see before the copy that hard links will become full copies, and how much space that costs
**Need to** `detect-hardlinks`

## Summary

Robocopy writes a full copy for each hard link, so space is wasted and the link is lost (`docs/move.md:81`). Walk the source once (merge with `findLink`, `move_copy.go:172`), call `GetFileInformationByHandle` and count files with `NumberOfLinks > 1`. Print the count and the extra bytes. Add the extra bytes to the space check. Default: warn and continue (decision D4).

## Acceptance criteria

- [ ] **AC1** Given a folder with a hard-linked file pair, when `move` runs, then a warning shows the number of linked files and the extra size.
- [ ] **AC2** Given no hard links, then no warning and no extra output.
- [ ] **AC3** (failure case) Given the handle cannot be opened for one file, then the walk continues and counts it as unknown. The check itself does not block the move.
- [ ] **AC-T** Test with `os.Link` in a temp folder (positive AC1, negative AC2).

## Out of scope

- Preserving the links on the target.

## Implementation notes (fill in after the work)

- What changed: new `move_links.go` (`hardLinks`: one walk, `GetFileInformationByHandle`, groups by volume+file index). `move.go` prints the warning and adds the extra bytes to the space check. `docs/move.md` hard-link line updated. Separate walk, not merged with `findLink` (that one stops at the first hit).
- How it was verified: `move_links_test.go` with `os.Link` in temp folders: AC1 (count, extra size, warning), AC2 (no output), AC3 (faked handle failure, counted unknown, move still reaches `[1/4]`), space check includes extra. `go vet`, `go test -short`, full `go test` pass.
- Known limits: `dirSize` already counts every link name, so adding the extra (D4) double-counts and makes the check more pessimistic. Only links inside the moved tree are counted. Source links to files outside the tree are not.
