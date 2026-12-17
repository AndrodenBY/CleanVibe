# Possible directions of improvement

These are **proposals**, not commitments. Each item says where the idea comes from:

- **[ticket]** already planned in a ticket or the audit plan.
- **[report]** measured or reported by a session (see `05-known-problems.md`).
- **[review]** seen while writing this guide (code or docs read on 2026-12-17). Not yet tested.

Effort: S under a day, M 1 to 3 days, L more. Risk is the risk to user data.

## 1. Safety (highest value)

| # | Idea | Why | Effort | Source |
|---|---|---|---|---|
| S1 | **`move --dry-run`** that prints the full plan (preflight result, space, blockers, hard-link waste, steps) and changes nothing. | `clean`, `orphans --clean` and `corral` have a dry run. `move` has none: `rg dry move.go` finds nothing. `apps --details` shows part of it. | S | [review] |
| S2 | Finish the **manual small-quota Recycle Bin check** and record the real shell behaviour. | CV-CLEAN-12 AC-T is the last open item of the top-ranked data-loss risk. | S | [ticket] |
| S3 | **Two-volume integration test** on a real second volume (VHDX or runner D:). | "Cross-drive" is faked by `sameVolume` hook today. | M | [ticket] CV-CI-6 |
| S4 | **Hash or content check** for copied files (opt-in, for example `move --verify-hash`). | Verify compares names, sizes and mtimes. A silent bit error would pass. | M | [review] (README "Limits") |
| S5 | **Atomic stale-lock handling** and a real `go test` run of the lock in the par full-suite gate. | Lock replacement is not atomic. | S | [report] P7 |
| S6 | `doctor` exit code for a **kept backup** (`--keep-backup`) should be a note, not a failure. | Today `doctor` exits 1 for a backup you kept on purpose. | S | [report] G6 |
| S7 | A **"heal" for `CLOBBERED_BY_UPDATER`** (guided choice: keep newer folder, delete target). | `doctor` finds it, `undo` refuses, the user must fix by hand. | M | [review] |
| S8 | Warn when the **target drive is removable or likely offline at boot** for services. | A service pointing through a junction fails if the drive is not ready. | S | [ticket] audit X3 |
| S9 | Make `corral` handle **a locked item without rolling back the whole run** (skip item, report, undo covers the rest). | One locked file rolls back everything. | M | [report] G7 |
| S10 | Guard against **orphans false positives** with an explicit "never touch" list from `keep.txt` shown in the dry run output. | Orphans are heuristics. | S | [review] |

## 2. Performance

| # | Idea | Evidence | Effort | Source |
|---|---|---|---|---|
| X1 | **Build the protected-path list once per run**, not per file. | `clDenied` reads about 15 environment variables per file (27 µs, 89 allocations per call). `clDetectItems` takes 3.6 s against a 0.43 s bare walk. | S | [report] G1 |
| X2 | **Size cache** for folder sizes shared by `scan`, `clean`, `orphans`. | About 10x faster in the spike. | M | [report] G2 |
| X3 | **Worker pool** for walks over many folders. | About 2.5x in the spike. Profile first (`go test -cpuprofile`). | M | [report] G2, G3 |
| X4 | **Re-measure with cold cache and without Defender noise** before trusting numbers. | Benchmarks varied up to 2x. | S | [report] G3 |
| X5 | Cut the **full test suite time** (about 250 s). Real-machine CLI subtests are 62% of it. | GO-10 parallelised them, but the 80 s goal is not proven (runs took 105 to 172 s). Options: a fixture machine, a smaller scan scope in tests, `-short` as the CI default for PRs. | M | [report] G5 |

## 3. Features (user value)

| # | Idea | Notes | Effort | Source |
|---|---|---|---|---|
| F1 | **`corral --heal`** (shortcuts, `InstallLocation`, `UninstallString`, `DisplayIcon`) with journal and undo. | Opt-in. Needs D2. | L | [ticket] CORRAL-3 |
| F2 | **`corral` "move everything" mode** plus per-item skip. | Moves are rename-only today. | M | [report] G7 |
| F3 | **Interactive mode** (`cleanvibe wizard`): pick folders from a list, then confirm. | Today all choices are flags. | M | [review] |
| F4 | **Scheduled cleaning** (a Task Scheduler entry for safe rules, dry-run report by default). | Not planned. Needs care: unattended deletes. Start with unattended *reports*. | M | [review] |
| F5 | **Unified report**: `cleanvibe report` = scan + apps --on-c + orphans + doctor in one page (Markdown or HTML). | Parts exist. Good for a first run. | M | [review] |
| F6 | **More rules** from real use: Docker/WSL guidance, JetBrains, Teams, Spotify, Steam shader cache, Windows `Installer\$PatchCache$`. | `rules.json` is data, cheap to extend. Verify each path on a real machine. | S each | [review] |
| F7 | **Per-app "move plan"** that combines `apps --on-c` tiers with the env-var hints and prints exact commands. | `giants` already finds hints. | M | [review] |
| F8 | **Restore point or `Recycle` for rules** (`clean --recycle-all`). | Rules always delete. Large items may exceed the bin quota (guard exists). | M | [review] |
| F9 | **Non-C: scope**: run `scan`/`apps` against another system drive or an offline Windows image. | Not planned. | L | [review] |
| F10 | **Localised and `--quiet` output**, stable exit codes table. | Scripts need a documented contract. | S | [review] |

## 4. Architecture and code quality

| # | Idea | Why | Effort | Source |
|---|---|---|---|---|
| A1 | **`internal/` split**: `vdf`, `snapshot`, `rules`, `orphan` first (GO-7), then `safefs` (GO-8). | Portable tests on Linux CI, one place for every delete, rename and journal write, a guard test that forbids `os.RemoveAll` outside `safefs`. | M + L | [ticket] |
| A2 | **Replace global test hooks** with an options struct (part of GO-8) or a `Backend` interface (GO-9, optional). | 9 globals swapped by `isolate()`. Blocks `t.Parallel`. | L | [ticket] |
| A3 | **One flag parser.** `main.go` parses `move` flags by hand (flags must come before the two paths). `apps`, `orphans`, `clean`, `corral` each have their own parser. No `flag` package is used. | Inconsistent errors and help. Risk of a flag after the paths being read as a path. | M | [review] |
| A4 | **`--help` per command** and a generated usage that matches the README. | Usage text lives in `main.go` only. README lacks `corral` (section 5 of known problems). | S | [review] |
| A5 | **Structured output everywhere** (`--json` for `move`, `undo`, `doctor`, `orphans --clean`, `corral`). | Only `scan`, `clean`, `rules`, `apps --on-c` have JSON. | M | [review] |
| A6 | **Split the biggest files** (`orphans.go` 475, `clean.go` 447, `corral_move.go` 391). | Reading cost. Low urgency. | S | [review] |
| A7 | **Single source of truth for the deny list** shared by `clean` and `move` (`pathRules` + `clDenied` overlap). | Two lists can drift. This is the core of GO-8. | M | [review] |
| A8 | **Version and build info**: show commit and Go version in `--version`. | Partly present via `git describe`. | S | [review] |

## 5. Quality and testing

| # | Idea | Why | Effort | Source |
|---|---|---|---|---|
| T1 | **Make CI run on GitHub** once and fix what breaks. | `ci.yml` never ran there. | S | [report] C2 |
| T2 | Add **race and the 5x flaky run** to CI (nightly job). | Local `check.ps1` has them, CI does not. | S | [review] |
| T3 | **Find the root cause of the flaky `TestClean_E2ELockContention`.** | Cause not confirmed. | M | [report] G4 |
| T4 | **Real-data runs for `corral --scan`** on a machine with a `D:\Apps` style root. | Never checked on real data. | S | [report] G8 |
| T5 | **Coverage threshold gate** in `check.ps1`. | `scripts/coverage.ps1` exists. | S | [review] |
| T6 | **Property tests for `clNorm` and `finalPathOf`** beyond the fuzz targets. | Path canon is the most attack-prone code. | M | [review] |
| T7 | **Fix test hygiene**: `check.ps1` runs `gofmt -l .` and scans `.claude\worktrees`. Exclude it. | Wrong results in a repo with worktrees. | S | [report] P10 |

## 6. Process and documentation

| # | Idea | Why | Source |
|---|---|---|---|
| W1 | **Update README**: it says "five jobs" but lists nine commands, and `corral` has no section (it appears only in the `doctor` line). | Wrong first impression. | [review] |
| W2 | **Update `tickets/README.md`**: the owner table names only MOVE, CLEAN/SCAN, APPS/ORPH. Areas CORRAL, GO, QA, CI, PAR, DOC, E2E exist. | Stale. | [review] |
| W3 | **Update `docs/testing.md`**: the Corral row covers only `corral --scan`. | Stale since CORRAL-2. | [review] |
| W4 | **Mark `docs/audit-plan.md` as historical** and link `docs/guide/`. | Cites commit `29385b7`, says "plan only". | [review] |
| W5 | **Write the three missing tickets**: PowerShell 5.1 parse error in `done.ps1`, spurious "git commit failed", writer-merge guard (hook or `par check`). | Known problems P1, P2, P6. | [report] |
| W6 | **Guard writers from merging into `main`**: a hook that blocks `git commit` and `git merge` in writer worktrees. | Eleven tickets broke the "writers never commit" rule. | [report] P6 |
| W7 | **`par` self-tests for `check` and `verify`**, and a `tick` entry in `par.ps1`. | P8, P9. | [report] |
| W8 | **License file** and a one-paragraph contribution guide. | No license means nobody may reuse the code. | [ticket] DOC-5 |
| W9 | **A short "first run" tutorial** (scan, apps --on-c, orphans, clean dry run, doctor). | README is a reference, not a path. | [review] |

## 7. Suggested priority

1. T1 + S3 + S2 (CI proves the claims the tool makes).
2. X1 (tiny change, big speed win) then X4.
3. S1 (`move --dry-run`), S6 (`doctor` kept-backup).
4. W1 to W4 (docs) and W8 (license).
5. F1 and F2 (corral), then A1 (`internal/` split).
6. Everything else by user demand.
