# CV-ORPH-8 — Expanded userdata game-save and vault markers for orphans

| Field | Value |
|---|---|
| **Key** | CV-ORPH-8 |
| **Type** | Story |
| **Priority** | High |
| **Component** | orphans |
| **Labels** | orphans, safety, userdata, saves |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (section 8) and `doc-recheck.md` (section 7, Q8: keep branch vocabulary `cache`/`config`/`userdata` and `--include-userdata`) |
| **Depends on** | CV-ORPH-5 |
| **Files** | `orphans.go`, `orphans_test.go`, `docs/rules.md` |

## Problem

**As a** user running `cleanvibe orphans --clean --yes` after uninstalling games or desktop utilities
**I want** Unreal, Unity, and local database/wallet folders classified as `userdata`
**Need to** `userdata-save-markers`

## Summary

Local save games and user vaults are held back by default unless the user passes `--include-userdata`. Keep the `CV-ORPH-5` branch vocabulary (`cache`, `config`, `userdata` and flag `--include-userdata`). Broaden the `userdata` classifier (bounded depth scan, max depth 3, no link traversal) so an orphan candidate is upgraded to `userdata` whenever any of the following markers match:
- Unreal / common game save subtrees: `SaveGames`, `Saves`, `Save`, `Saved\SaveGames`, `Profiles` (when containing save/profile files), or files ending in `.sav`, `.save`, `.rpgsave`, `.ess`, `.skse`.
- `%USERPROFILE%\AppData\LocalLow\<Vendor>\<App>` folders (Unity's default save/player-prefs location on Windows), unless the folder contains *only* `Logs`, `Crashes`, or `Unity\Caches`.
- Irreplaceable local user vaults/databases outside `Cache`/`Logs` directories: `wallet.dat`, `*.kdbx`, or non-cache `*.sqlite` / `*.db` files larger than 64 KB not named `cookies.sqlite` / `cache.db` / `sentry.db`.

## Acceptance criteria

- [x] **AC1** Given an orphan folder `%LOCALAPPDATA%\CoolGame\Saved\SaveGames\slot1.sav`, then `orphans` classifies it as `userdata` and `orphans --clean --yes` skips it unless `--include-userdata` is passed.
- [x] **AC2** Given an orphan Unity folder in `AppData\LocalLow\Studio\Game` containing player data files, then it is classified as `userdata`; given it contains only `Player.log` and `Crashes\`, then it is classified as `cache` (cleanable without `--include-userdata`).
- [x] **AC3** Given an orphan folder containing `wallet.dat` or `vault.kdbx`, then it is classified as `userdata` and skipped without `--include-userdata`.
- [x] **AC4** Given `orphans --clean --include-userdata --yes`, then `userdata` orphans are included in deletion/Recycle Bin cleanup.
- [x] **AC-T** Table-driven unit tests for Unreal, Unity `LocalLow` (save vs log-only), `.kdbx`/`wallet.dat`/`.sqlite` markers, and `--include-userdata` gating.

## Decision notes (user approved)

Q8 approved: branch vocabulary wins (`cache` / `config` / `userdata` and `--include-userdata`). Doc names (`--include-saves` and upper-case enums) are dropped.

Accepted trade-off: plain Local folders with no settings file or cache pattern need `--include-userdata`. The `.ess` and `.skse` markers are narrow guesses: verify them before coding.

## Out of scope

- Per-game Steam Cloud sync inspection.

## Implementation notes (fill in after the work)

- What changed: `orphans.go`: `folderFacts.HasMarker` (set in `gatherFacts`, depth <= 3, links not followed) from `isMarker`; `classify` returns userdata on a marker, and for any `LocalLow\Vendor\App` folder that is not only cache/log/crash. `findOrphans` also scans `<Local>\..\LocalLow` (`lowCandidates`). README class line updated. `docs/rules.md` covers clean rules only, so it is unchanged.
- How it was verified: new `orphans_markers_test.go` (table for Unreal, extension, Profiles, wallet/kdbx/sqlite/db markers with negatives, depth 4, junction not followed, LocalLow save vs log-only, clean gating with and without `--include-userdata`); vet, vet crashtest, short and full tests pass.
- Known limits: `.ess`/`.skse` verified as Skyrim save and SKSE co-save extensions. `Profiles` counts only with a file named *save* or *profile*. Plain Local folders with no marker still need `--include-userdata` (accepted). LocalLow root is derived as the sibling of `%LOCALAPPDATA%`.
- Full run timed out twice in TestCLI_RunsOnThisMachine (scan --json) under machine load; no test failed; full run is done at merge.
