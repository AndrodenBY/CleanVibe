# Possible directions of improvement

State: `main` at `82c8eec`, 2026-12-28. Rows without a mark are **proposals**, not commitments. A row that starts with **Done**, **Partly done** or **Mitigated** names the ticket. Each item says where the idea comes from:

- **[ticket]** already planned in a ticket or the audit plan.
- **[report]** measured or reported by a session (see `05-known-problems.md`).
- **[review]** seen while writing this guide (code or docs read on 2026-12-17). Not yet tested.

Effort: S under a day, M 1 to 3 days, L more. Risk is the risk to user data.

## 1. Safety (highest value)

| # | Idea | Why | Effort | Source |
|---|---|---|---|---|
| S1 | **Done (CV-MOVE-22).** `move --dry-run` prints the checks and the planned steps and changes nothing. | `move` had no dry run. | S | [review] |
| S2 | **Done (CV-CLEAN-12, CV-CI-6).** The small-quota Recycle Bin check ran, and the real shell behaviour is recorded. | With a 1 MB quota the shell deleted a 5 MB file permanently. The guard skips such files. | S | [ticket] |
| S3 | **Done (CV-CI-6).** Two-volume test on a VHDX: `scripts/twovol.ps1`. It needs admin. | "Cross-drive" was only faked by the `sameVolume` hook. | M | [ticket] CV-CI-6 |
| S4 | **Done (CV-MOVE-24).** `move --verify-hash` compares the SHA-256 of every file after the copy (opt-in). | Verify compares names, sizes and mtimes. A silent bit error would pass. | M | [review] |
| S5 | **Atomic stale-lock handling** and a real `go test` run of the lock in the par full-suite gate. | Lock replacement is not atomic. | S | [report] P7 |
| S6 | **Done (CV-MOVE-17).** `doctor` reports a kept backup as the note `KEPT_BACKUP` and exits 0. | `doctor` exited 1 for a backup you kept on purpose. | S | [report] G6 |
| S7 | **Done (CV-MOVE-23).** `doctor --resolve <appdir> --keep-c\|--re-move` repairs `CLOBBERED_BY_UPDATER`. | The user had to fix it by hand. | M | [review] |
| S8 | Warn when the **target drive is removable or likely offline at boot** for services. | A service pointing through a junction fails if the drive is not ready. | S | [ticket] audit X3 |
| S9 | Make `corral` handle **a locked item without rolling back the whole run** (skip item, report, undo covers the rest). | One locked file rolls back everything. | M | [report] G7 |
| S10 | Guard against **orphans false positives** with an explicit "never touch" list from `keep.txt` shown in the dry run output. | Orphans are heuristics. | S | [review] |

## 2. Performance

| # | Idea | Evidence | Effort | Source |
|---|---|---|---|---|
| X1 | **Done (CV-CLEAN-17).** The protected-path list is built once per run. | `clDenied` read about 15 environment variables per file. | S | [report] G1 |
| X2 | **Size cache** for folder sizes shared by `scan`, `clean`, `orphans`. | About 10x faster in the spike. | M | [report] G2 |
| X3 | **Done (CV-SCAN-4, CV-SCAN-5).** A pool of 8 sizes many folders, and the dry walks split at every folder. The delete walk stays serial. | CV-SCAN-5 cut a real `scan` from 83.0 s to 30.5 s (median of three runs). | M | [report] G2, G3 |
| X4 | **Partly done (CV-SCAN-4).** Cold-cache bench scripts exist. The numbers are in `docs/scan-benchmark-evidence.md`. | Benchmarks varied up to 2x. | S | [report] G3 |
| X5 | Cut the **full test suite time** (about 250 s). Real-machine CLI subtests are 62% of it. | GO-10 parallelised them, but the 80 s goal is not proven (runs took 105 to 172 s). Options: a fixture machine, a smaller scan scope in tests, `-short` as the CI default for PRs. | M | [report] G5 |

## 3. Features (user value)

| # | Idea | Notes | Effort | Source |
|---|---|---|---|---|
| F1 | **Done (CV-CORRAL-3).** `corral --heal` changes shortcuts, `InstallLocation`, `UninstallString` and `DisplayIcon`, with journal and undo. | Opt-in. | L | [ticket] CORRAL-3 |
| F2 | **`corral` "move everything" mode** plus per-item skip. | Moves are rename-only today. | M | [report] G7 |
| F3 | **Interactive mode** (`cleanvibe wizard`): pick folders from a list, then confirm. | Today all choices are flags. | M | [review] |
| F4 | **Scheduled cleaning** (a Task Scheduler entry for safe rules, dry-run report by default). | Not planned. Needs care: unattended deletes. Start with unattended *reports*. | M | [review] |
| F5 | **Done (CV-APPS-17).** `cleanvibe report` prints free space, cleanable items, apps on C:, hidden giants, orphans and move health as one Markdown page. | Good for a first run. | M | [review] |
| F6 | **Partly done (CV-CLEAN-19, CV-APPS-16).** New rules: Go build cache, Go module cache, NuGet packages, Playwright browsers. `apps --on-c` gives guidance for WSL, `hiberfil.sys`, `Windows.old` and the Installer folder. Open: JetBrains, Teams, Spotify, Steam shader cache. | `rules.json` is data, cheap to extend. Verify each path on a real machine. | S each | [review] |
| F7 | **Per-app "move plan"** that combines `apps --on-c` tiers with the env-var hints and prints exact commands. | `giants` already finds hints. | M | [review] |
| F8 | **Restore point or `Recycle` for rules** (`clean --recycle-all`). | Rules always delete. Large items may exceed the bin quota (guard exists). | M | [review] |
| F9 | **Non-C: scope**: run `scan`/`apps` against another system drive or an offline Windows image. | Not planned. | L | [review] |
| F10 | **Localised and `--quiet` output**, stable exit codes table. | Scripts need a documented contract. | S | [review] |

## 4. Architecture and code quality

| # | Idea | Why | Effort | Source |
|---|---|---|---|---|
| A1 | **Done (CV-GO-7, CV-GO-8).** `internal/` has `vdf`, `snapshot`, `rules`, `orphan` and `safefs`. A guard test refuses new `os.Remove`, `os.RemoveAll` and `os.Rename` calls outside `safefs`. | Portable tests on Linux CI, one place for the deny list, path form and journal write. | M + L | [ticket] |
| A2 | **Partly done (CV-GO-8).** `safefs.Opts` holds four of the test seams. Open: the other global hooks. A `Backend` interface for the move logic is CV-GO-9 (optional, not started). | Globals swapped by `isolate()` block `t.Parallel`. | L | [ticket] |
| A3 | **Partly done (CV-MOVE-22).** `move` flags can stand at any position, and an unknown flag stops the command. Open: one parser. `apps`, `orphans`, `clean`, `corral` each have their own. | Inconsistent errors and exit codes (2 for `clean`, 1 for `apps`). | M | [review] |
| A4 | **`--help` per command** and a generated usage that matches the README. | Usage text lives in `main.go` only. It can drift from the README again. | S | [review] |
| A5 | **Done (CV-MOVE-26, CV-ORPH-10, CV-CORRAL-5).** `move`, `undo`, `doctor`, `orphans` and `corral` have `--json`. | Plain `apps`, `inspect` and `report` have none. | M | [review] |
| A6 | **Split the biggest files** (`clean.go` 632, `move.go` 596, `orphans.go` 493, `corral_move.go` 448). | Reading cost. Low urgency. | S | [review] |
| A7 | **Partly done (CV-GO-8).** The deny list is in `internal/safefs`. Open: `move` still has its own `pathRules`. | Two lists can drift. | M | [review] |
| A8 | **Version and build info**: show commit and Go version in `--version`. | Partly present via `git describe`. | S | [review] |

## 5. Quality and testing

| # | Idea | Why | Effort | Source |
|---|---|---|---|---|
| T1 | **Make CI pass on GitHub.** | `ci.yml` runs there since 2026-12-24. All 7 runs until 2026-12-28 failed (see C1 in `05-known-problems.md`). | S | [report] C2 |
| T2 | Add **race and the 5x flaky run** to CI (nightly job). | Local `check.ps1` has them, CI does not. | S | [review] |
| T3 | **Mitigated (CV-QA-9).** Root cause of the flaky `TestClean_E2ELockContention`. | Not reproduced in 90 runs. The test now shows the holder output. | M | [report] G4 |
| T4 | **Real-data runs for `corral --scan`** on a machine with a `D:\Apps` style root. | Never checked on real data. | S | [report] G8 |
| T5 | **Coverage threshold gate** in `check.ps1`. | `scripts/coverage.ps1` exists. | S | [review] |
| T6 | **Property tests for `clNorm` and `finalPathOf`** beyond the fuzz targets. | Path canon is the most attack-prone code. | M | [review] |
| T7 | **Done (CV-QA-4).** `check.ps1` runs `gofmt` only on files that git tracks. | It scanned `.claude\worktrees`. | S | [report] P10 |

## 6. Process and documentation

| # | Idea | Why | Source |
|---|---|---|---|
| W1 | **Done (CV-DOC-6).** README, usage text and guides describe all commands. | The README said "five jobs" and had no `corral` section. | [review] |
| W2 | **Update `tickets/README.md`**: the owner table names only MOVE, CLEAN/SCAN, APPS/ORPH. Areas CORRAL, GO, QA, CI, PAR, DOC, E2E exist. | Stale. | [review] |
| W3 | **Update `docs/testing.md`**: the Corral row covers only `corral --scan`. | Stale since CORRAL-2. | [review] |
| W4 | **Mark `docs/audit-plan.md` as historical** and link `docs/guide/`. | Cites commit `29385b7`, says "plan only". | [review] |
| W5 | **Done (CV-PAR-12, CV-PAR-20).** PowerShell 5.1 parse error, "git commit failed" message, writer guard. | Known problems P1, P2, P6. | [report] |
| W6 | **Done (CV-PAR-20).** Hooks block `git commit` and `git merge` in writer worktrees. | Eleven tickets broke the "writers never commit" rule. | [report] P6 |
| W7 | **Partly done.** `verify` has a self-test, and `par.ps1` finds `tick` by itself. Open: a self-test for `check`. | P8, P9. | [report] |
| W8 | **Partly done (CV-DOC-5).** The license is Apache 2.0. Open: a one-paragraph contribution guide. | Without a license nobody may reuse the code. | [ticket] DOC-5 |
| W9 | **A short "first run" tutorial** (scan, apps --on-c, orphans, clean dry run, doctor). | README is a reference, not a path. | [review] |

## 7. Suggested priority

1. T1 (make CI pass on GitHub).
2. S9 and F2 (corral with a locked item).
3. A7 (one deny list for `clean` and `move`), then A3 (one flag parser).
4. W2 to W4 and W9 (docs).
5. X5 (test time) and T2 (race and flaky run in CI).
6. Everything else by user demand.
