# Plans

Where the project is, what is planned, and the order. State: `main` at `7958790`, 2026-12-17.
Sources: `tickets/*.md` (Status fields), `docs/audit-plan.md`, `docs/known-problems.md`, `git log`.

## 1. Ticket scoreboard

148 tickets in `tickets/`. 137 are **Done**. 11 are not:

| Ticket | Status | Meaning |
|---|---|---|
| CV-CLEAN-12 | In Progress | Recycle Bin quota guard. Code and unit tests done (AC1 to AC4). The manual small-quota check on a real bin (AC-T) is open and tied to CV-CI-6. |
| CV-CLEAN-T1 | In Review | Tests for deny list and delete walk. Likely stale: the tests exist (`clean_t1_test.go`). Close it after a look. |
| CV-MOVE-T3 | In Review | Tests for robocopy copy and verify. Same note (`move_copy_test.go` exists). |
| CV-CI-6 | To Do (High) | Two-volume integration test with a VHDX or second drive. Branch `claude/agitated-chatterjee-14e6a0`, commit `e3c95ac`, **not merged**. Needs your elevated run of `scripts/twovol.ps1` and one CI run. |
| CV-CORRAL-3 | To Do (Medium) | `corral --heal`: repoint shortcuts and registry, opt-in. Waits for decision D2. |
| CV-DOC-5 | To Do (Medium) | LICENSE and doc corrections. Waits for decision D1 (license). |
| CV-GO-7 | To Do (Low) | `internal/` step 1: vdf, snapshot, rules, orphan scoring. |
| CV-GO-8 | To Do (Low) | `internal/safefs`: deny list, path canon, journal. Depends on GO-7. |
| CV-GO-9 | To Do (Low, optional) | `internal/mover` over a `winapi.Backend`. Only if decision D6 says yes. |
| CV-PAR-6 | To Do (Low) | Pass `-SelfTest` through `par.ps1` to the command script. |
| CV-QA-6 | Won't do | Inject test environment and `t.Parallel`. Dropped (measure showed no go). |

## 2. What is built (done phases)

| Area | Delivered |
|---|---|
| **MOVE** | Space check, running-app refusal, robocopy copy and verify, journal + undo + recovery, same-volume rename, API junction, progress and Ctrl+C, hardened preflight, `InstallLocation` not rewritten by default, canonical paths and volume detection, strict robocopy and mtime verify, hard-link detection, moveability blockers, single-instance lock, hardened journal I/O, `doctor`, `--keep-backup`, rename probe, NTFS-only target, Restart Manager attribution |
| **CLEAN / SCAN** | Deny list, junction-safe delete, keep list, embedded `rules.json`, skip running apps, locked-file counting, per-item output and `--json`, age filter, 31 rules, Recycle Bin option, `--reclaim` and `--on-reboot`, `rules` command, 8.3 and `\\?\` normalisation, Recycle quota guard, universal Chromium cache rule (+ hardening), lock in `clean --yes`, owner in scan |
| **APPS / ORPH** | Install-folder fallbacks, owner map, unregistered apps, related paths, Steam, snapshot, moveability in `apps`, off-C: apps in owner index (stops false orphans), roots file and multi-drive, `--recent`, `--on-c` tiers, `inspect`, hidden giants, orphan evidence and class tiers, home audit, `%PATH%` owners, more userdata markers |
| **CORRAL** | `--scan` (CORRAL-1) and `--yes` / `--undo` with its own journal (CORRAL-2, merged in `7958790`) |
| **QA / GO** | E2E tests with the real binary, crash tests, fuzz, mutation spot-check, coverage from child processes, feature-prefixed test names, feature test script with regression gate, `-short` mode, staticcheck and govulncheck, test hooks excluded from release, parallel CLI subtests (GO-10) |
| **CI / DOC** | Version flag, GitHub Actions workflow, build and release scripts, README, `docs/move.md`, `docs/rules.md`, new-command docs |
| **PAR** | The parallel-agent system: rules, plan, merge, clean, status, sessions, naming, auto-commit `done`, `next`, ledger SHA, standing approval, serialised full-suite gate, `tick`, `resume`, hand-back rule |

## 3. Plan by phase (from `docs/audit-plan.md`, updated)

| Phase | Goal | Items | State |
|---|---|---|---|
| 0 | Doc corrections, LICENSE | CV-DOC-5 | Waits for D1 |
| 1 | Correctness hazards | CLEAN-12, MOVE-10, MOVE-9, MOVE-11, MOVE-12, CLEAN-11, MOVE-13, MOVE-19, CLEAN-16, APPS-8 | Done except the manual quota check in CLEAN-12 |
| 2 | Journal, lock, recovery tools | MOVE-14, MOVE-15, MOVE-18, MOVE-16, MOVE-17 | Done |
| 3 | Test infrastructure | GO-6, CI-6, GO-10 | GO-6 and GO-10 done; **CI-6 open** |
| 4 | Features | APPS-9, APPS-7, APPS-10, APPS-11, APPS-12, APPS-13, CLEAN-14, CLEAN-15, ORPH-5 to ORPH-8, CLEAN-13 | Done |
| 5 | `internal/` split | GO-7, GO-8, GO-9 (optional) | **Not started** |
| 6 | Corral | CORRAL-1, CORRAL-2, CORRAL-3 | 1 and 2 done; **3 not started** |
| Last | Low priority | MOVE-21 (Restart Manager PID attribution) | Done |

So the remaining product plan is short: **CI-6 → (D2) → CORRAL-3 → (D6) → GO-7 → GO-8 → GO-9**, plus **DOC-5** after D1.

## 4. Open decisions (yours)

| # | Question | Recommended default (from the audit) | Blocks |
|---|---|---|---|
| D1 | Which license? (repo has none, so nobody may reuse it) | MIT or Apache-2.0. Not a legal opinion. | CV-DOC-5 |
| D2 | Stop rewriting `InstallLocation` by default? | Yes, opt-in. Already done for `move`. Decision still needed for `corral --heal` registry edits. | CV-CORRAL-3 |
| D3 | Keep `.cleanvibe-old`? | Delete by default, `--keep-backup` option. Implemented. | – |
| D4 | Hard links: warn or refuse? | Warn and show wasted size. Implemented as warn. | – |
| D5 | Anti-cheat and AppX: refuse or warn? | Refuse, `--force` overrides. Implemented. | – |
| D6 | Do the full `winapi.Backend` / `mover` split (GO-9)? | Do GO-7 and GO-8, then decide. Skip GO-9 unless a second OS or heavy mocking is needed. | CV-GO-9 |
| D7 | CI: use the runner's second drive or always build a VHDX? | Check the runner first, VHDX for local runs. | CV-CI-6 |
| D8 | Recycle quota: skip or ask? | Skip and report. Implemented. | – |
| D9 | Ticket areas for CI, GO, QA | Reuse existing areas. | – |
| D10 to D14 | Roots file, corral defaults, CORRAL area, Chromium rule, no `unins000.dat` parsing | **Decided** (audit plan 7.5). | – |

`docs/known-problems.md` says "D1 and D3 to D9" are still open for CV-DOC-5. The audit plan shows D3, D4, D5, D8 were implemented with the recommended default. Treat D1, D2, D6, D7 as the real open ones. Confirm D3 to D9 with the owner.

## 5. Next steps (proposed order)

1. **Verify main.** No full suite ran on `main` after merge `7958790`. Run `scripts/check.ps1` (or `go test -count=1 ./...`). This is the first action.
2. **Decide D1** and write `LICENSE` (CV-DOC-5).
3. **Close stale tickets**: CV-CLEAN-T1, CV-MOVE-T3 (In Review), and set the status text of CV-CLEAN-12 after the manual quota check.
4. **Finish CV-CI-6**: merge branch `claude/agitated-chatterjee-14e6a0` after your elevated `scripts/twovol.ps1` run and one real GitHub CI run. This also closes CV-CLEAN-12 AC-T and the "ci.yml never ran" problem.
5. **Decide D2**, then build CV-CORRAL-3 (`--heal`). Run `corral --scan` on real data first (needs a real `D:\Apps` style root).
6. **Decide D6**. Do CV-GO-7, then CV-GO-8. Skip CV-GO-9 unless needed.
7. **Process tickets still to write** (from known problems): PowerShell 5.1 parse error in `done.ps1` (P1), spurious "git commit failed" (P2), writer-merge guard (P6). Do CV-PAR-6.
8. **Scan speed** (draft CV-SCAN-4 on branch `claude/spike-cv-scan-1-04fb1b`): profile first, then size cache and worker pool. See `04-improvements.md`.

## 6. How work is run (the process plan)

- One ticket = one worktree = one session = one commit `[CV-KEY-n]: title`.
- Waves of at most 4 writers. Tickets in a wave must not share `Files` and must not depend on each other.
- Writers never commit. `par done <ticket> -Approved` commits when every gate passes and you approved the wave in chat ("I approve `par done` auto-commit for wave N").
- A merge into `main` is always your decision.
- Coordinator loop: `par tick` (one read-only action list), `par resume` (state page for a new coordinator).
- Failed gate: back to the writer, 2 rounds, then ASK.
- Your global rules: no commit without your approval in the current turn, no push to origin, no Co-Authored-By line in commits or PRs.

## 7. Housekeeping plan

- Main checkout has uncommitted changes from other sessions: `tickets/CV-MOVE-3.md` (modified), `full11.txt` (empty, untracked), `docs/known-problems.md` and `docs/guide/` (untracked, new).
- Stray files in the root: `full.out`, `full2.out`, `short.out`, `full11.txt` (test output). Check `.gitignore` before deleting.
- Eight leftover worktrees in `.claude/worktrees`, eight `claude/*` branches. Use `par status` then `par clean` (plan first, `--yes` only with approval).
- The audit plan header still says "plan only" and cites commit `29385b7`. It is a historical record. Add a pointer to this guide rather than editing it.
