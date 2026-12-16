# CV-ORPH-5 — Evidence and data-class tiers for orphans

| Field | Value |
|---|---|
| **Key** | CV-ORPH-5 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | orphans |
| **Labels** | safety, ux |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | none |
| **Files** | `orphans.go`, `orphans_clean.go`, tests, `docs/`, `README.md` |

## Problem

**As a** user who wants to clean leftovers without losing saves or settings
**I want** each orphan to show how sure the match is and what kind of data it holds, and to protect user data by default
**Need to** `orphan-evidence-dataclass`

## Summary

The score already sums reasons (`orphans.go:86-135`) and `--clean` takes only level good or above (`orphans_clean.go:66-85`). Add two labels per folder, derived from existing facts: Evidence = `matched` (an uninstalled snapshot entry matches) or `unmatched`. Data class = `cache/logs` (`OnlyCache`), `config` (settings files, Roaming) or `userdata` (database over the size limit, folders named save, saves, profile, documents). Print both. `orphans --clean --yes` skips `userdata` unless `--include-userdata`. Recycling stays in the Bin (CV-CLEAN-12 applies).

## Acceptance criteria

- [x] **AC1** Given a folder of caches matched to an uninstalled app, then it shows `matched / cache` and `--clean --yes` recycles it.
- [x] **AC2** Given a folder with saves, then it shows `userdata` and `--clean --yes` skips it with the reason.
- [x] **AC3** Given `--include-userdata`, then it is recycled (still to the Bin).
- [x] **AC4** (failure case) Given a folder whose class cannot be decided, then it is treated as `userdata`.
- [x] **AC-T** Table tests for classification. Clean tests for AC2 and AC3.

## Out of scope

- A new scoring formula. Permanent delete.

## Implementation notes (fill in after the work)

- What changed: `orphans.go` has two new labels per folder: Evidence (`matched` or `unmatched`, from the "belonged to" reason) and Class (`classify`: `cache`, `config`, `userdata`; no decision or a truncated walk gives `userdata`). New facts in `gatherFacts`: HasConfig, HasSaves, Truncated. `orphans_clean.go` has the `--include-userdata` flag. `--clean --yes` skips `userdata` with the reason. Report and clean output print both labels. README updated. `docs/` has no orphans page, so it is unchanged. Tests: `setupTree` GoodOne file is now `notes.json` so it is class `config`; 3 existing calls got the new argument.
- How it was verified: `TestClassify` (11-row table), `TestGatherFactsClassFlags`, `TestOrphansCleanUserdata` (AC1 to AC4, empty class, flag without `--clean`) with the faked `clRecycleFn`. `go vet` and `go test -short ./...` pass. Full `go test ./...` passes (251 s).
- Known limits: save names match exact folder names only (save, saves, profile, documents). A folder with no settings file and not Roaming counts as `userdata`, so many plain Local folders need `--include-userdata`.
