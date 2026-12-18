# CV-GO-7 — internal/ step 1: vdf, snapshot, rules, orphan scoring

| Field | Value |
|---|---|
| **Key** | CV-GO-7 |
| **Type** | Task |
| **Priority** | Low |
| **Component** | shared |
| **Labels** | architecture, tests, portability |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | none |
| **Files** | `internal/`, `.github/workflows/ci.yml`, `apps.go`, `apps_inspect.go`, `apps_install.go`, `apps_offdrive_test.go`, `apps_owner.go`, `apps_owner_cases_test.go`, `apps_owner_test.go`, `apps_path.go`, `apps_related.go`, `apps_related_cases_test.go`, `apps_related_test.go`, `apps_snapshot.go`, `apps_snapshot_cases_test.go`, `apps_steam.go`, `clean.go`, `clean_chromium.go`, `clean_chromium_test.go`, `clean_owner.go`, `clean_rules.go`, `clean_rules_test.go`, `clean_t2_test.go`, `fuzz_clean_test.go`, `fuzz_parsers_test.go`, `orphans.go`, `orphans_clean_test.go`, `orphans_home.go`, `orphans_test.go`, `scripts/mutation/extra.go` |
| **Wave** | 3 |

## Problem

**As a** developer on a machine without Windows
**I want** the pure logic to build and test on any OS
**Need to** `internal-pure-packages`

## Summary

Follow `tickets/CV-GO-5.md` steps 1-3: `vdf` and `snapshot` first, then `rules` with an injected `getenv` (`rules.json` stays embedded in main and is passed in), then orphan scoring (`scoreFolder`, `folderFacts`, `appInfo`). Move tests first, keep every case. One commit per package. Add `go test ./internal/...` on `ubuntu-latest` to `ci.yml`.

The dependency on CV-QA-6 is removed: CV-QA-6 is "Won't do" (CV-GO-6 measured no gain), and this ticket injects `getenv` itself.

## Acceptance criteria

- [x] **AC1** Given each moved package, then `go test ./...` on Windows and `go test ./internal/...` on Linux pass.
- [x] **AC2** Given the move, then coverage does not drop and no behaviour changes (E2E tests unchanged).
- [x] **AC3** (failure case) Given a moved test that fails in the new place, then the move is not committed.
- [x] **AC-T** Existing tests are moved, not rewritten.

## Out of scope

- Deny list and journal (CV-GO-8). The `winapi.Backend` interface (CV-GO-9).

## Implementation notes (fill in after the work)

- What changed:
  - `internal/vdf`: `Parse`, `Tree`, `Str` (from `apps_steam.go`). Steam library and game parsing stay in main.
  - `internal/snapshot`: `Entry`, `Write`, `Load`, `UninstalledSince` (from `apps_snapshot.go`). `toSnap` and `writeSnapshot([]appInfo)` stay in main as thin wrappers.
  - `internal/rules`: `Rule`, `Parse`, `Merge`, `Expand(s, getenv)`. `rules.json` stays embedded in main. `clExpand` passes `os.Getenv`. `clLoadRules` stays in main.
  - `internal/orphan`: `AppInfo`, `Related`, `NormName`, `NotOwned`, `OwnerIndex` (`Match`, `OwnerOf`, `AddPathOwners`), `Rec`, `Facts`, `Ctx`, `ScoreFolder`, `LevelOf`, `SumRecs`. `gatherFacts`, `classify`, `candidates`, `findOrphans` and the CLI stay in main.
  - Main keeps its old names as type aliases and function variables (`appInfo`, `clRule`, `snapEntry`, `ownerIndex`, `normName`, ...). `scoreCtx` embeds `*orphan.Ctx`. Methods on moved types are exported, so their callers changed: `units()` and `clChromiumApps()` became functions (`clUnits(r)`, `clChromiumApps(r)`), `warnings()` -> `Warnings()`, `ownerOf` method -> `OwnerOf`, `match` -> `Match`, `scoreFolder` -> `ScoreFolder`.
  - Tests of the moved code moved to the new packages and keep their names (`TestRules_`, `TestApps_`, `TestOrphans_`, `TestClean_T2_`). Merge-only and parse-only halves of mixed tests moved; the halves that need main (user rules file, `ownerOf("")`) stayed.
  - Linux CI job `internal-linux` (`go vet` + `go test ./internal/...` on `ubuntu-latest`). Mutations M22 and M23 point at `internal/rules/rules.go`.
  - One commit for all four packages, not one per package (coordinator decision: `par done` makes one commit).
- How it was verified:
  - Windows: `go vet ./...`, `go vet -tags crashtest ./...`, staticcheck clean, `go test -count=1 ./...` pass.
  - Linux: `GOOS=linux go vet ./internal/...` clean. The four test binaries, built with `GOOS=linux`, pass in WSL Ubuntu (vdf, snapshot, rules, orphan).
  - Coverage (`-short`, merged over `-coverpkg=./...`): 91.1% after, 91.0% on main before. No moved function lost coverage.
  - No E2E test file changed.
- Known limits:
  - `internal/orphan` has its own `UnderOrEq` (same code as main `underOrEq`) and a small Windows-path helper for non-Windows builds (`path_other.go`). On Windows it uses `filepath`, so behaviour is unchanged. CV-GO-8 can move `underOrEq` to one shared place.
  - `docs/guide/01-architecture.md` still names `units()`. Not in this ticket's files.
  - AC3 is a process rule: `par done` runs the tests and commits nothing when one fails.
  - `scripts/test.ps1` runs only the root package (`.`), so `-Feature` does not run the tests under `internal/`. Its `-SelfTest` already fails on main ("every .go file has a feature"), and `par done` gate 4 runs it for a changed `.ps1`, so this ticket leaves the script alone. `go test ./...` and CI run the internal tests.
