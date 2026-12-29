# CV-CI-7 — Make the CI tests pass and compare 8.3 paths correctly

| Field | Value |
|---|---|
| **Key** | CV-CI-7 |
| **Type** | Bug |
| **Priority** | Highest |
| **Component** | shared |
| **Labels** | safety, windows, ci, tests |
| **Status** | Done |
| **Source** | CI run 52266612319 on `main` (`82c8eec`): 60 failed top-level tests. `docs/audit-2026-12-18.md` M10 and M11 |
| **Depends on** | CV-GO-8 |
| **Files** | `internal/safefs/deny.go`, `internal/safefs/deny_test.go`, `internal/safefs/path.go`, `move_journal.go`, `move_proc.go`, `move_reg.go`, `corral_heal.go`, `scripts/mutation/extra.go`, `short_path_test.go`, `clean_locked_test.go`, `clean_reboot_acl_test.go`, `clean_safe_test.go`, `corral_heal_test.go`, `corral_move_test.go`, `e2e_move_test.go`, `move_copy_test.go`, `move_journal_test.go`, `move_json_test.go`, `move_keepbackup_test.go`, `move_precheck_test.go`, `move_safety_test.go`, `move_same_test.go`, `move_test.go`, `move_undo_crash_test.go`, `orphans_json_test.go`, `tickets/CV-CI-7.md` |
| **Wave** | 9 |

## Problem

**As a** user whose folders have 8.3 short names
**I want** each command to know that the short and the long path name the same folder
**Need to** `compare-8.3-paths`

## Summary

The GitHub runner has `TEMP=C:\Users\RUNNER~1\AppData\Local\Temp`, an 8.3 path. The tests found real bugs there. `move` writes the long path into the journal, but several checks compared paths by text only. The worst one is a safety check: a program that was started by its short path was not seen as "running". `undo`, `doctor --resolve`, `move --update-registry` and `corral --heal` had the same gap. The fix is one comparable form in `internal/safefs`, used by all of them. Some tests only compared two spellings, and four tests depended on the PC. This ticket fixes those tests.

## Acceptance criteria

- [x] **AC1** Given a finished move, when the user types the 8.3 path of the source in `undo` or `doctor --resolve`, then the command finds the record. The 8.3 path of another folder or of the target finds no record.
- [x] **AC2** (safety) Given a program, a loaded module or a service that Windows reports with an 8.3 path below the source, when the user runs `move`, then the check lists it and `move` changes nothing.
- [x] **AC3** Given an uninstall entry whose `InstallLocation` is an 8.3 path, when the user runs `move --update-registry`, then the entry gets the new path, and `undo` restores the exact old value.
- [x] **AC4** Given a registry value or a shortcut with an 8.3 path to a moved item, when the user runs `corral --heal`, then the target, the working folder and the icon point to the new place. A path to another file stays unchanged.
- [x] **AC5** Given a test that compares a typed path with a printed or saved path, then it compares the long forms, and the typed path stays short.
- [x] **AC6** Given the four tests that fail for a reason other than paths, then each one has a named cause and tests the same rule as before. None has a new skip.
- [x] **AC7** (failure case) Given a shortcut value on a drive that is not present, when `corral --heal` runs, then the value stays unchanged and the command ends.
- **Check after the push (was AC8, not proven at commit time):** the CI run on `windows-latest` is green.
- [x] **AC-T** `short_path_test.go` covers AC1 to AC4 and AC7. The suite passes with a normal TEMP and with an 8.3 TEMP.

## Out of scope

- The compare in `internal/orphan` (`UnderOrEq` in `owner.go`). It is a separate function with the same gap.
- Paths that name the same folder through a junction in a service `ImagePath` or a loaded module.
- Changes in `main.go`, `README.md`, `docs/move.md`, `docs/corral.md`, `docs/rules.md` and `docs/guide` (CV-DOC-6).

## Implementation notes (fill in after the work)

- What changed: `safefs.UnderOrEq` compares the `Norm` form on both sides, so every caller handles 8.3 names, case and the `\\?\` prefix: the running-program, module and service checks (audit M11), `orphans --clean`, `apps`, and `corral --heal`. New `safefs.Long` is `Norm` without the lower case. `canonUnder` is gone, because `UnderOrEq` now does the same. `newestFor` compares `srcKey` (audit M10): it resolves the parent folder and expands the last part. It cannot use `finalPath` on the source, because the source is a junction after the move. `findInstallLocations`, `movedTo`, `repoint` and `setLnk` compare long forms. `setLnk` expands the longest folder that exists, because `GetFullPath` does not always expand a path that is gone. `runningUnder` takes the long form of the folder once: without that, a scan with a short folder took 66 to 75 s, now 1.2 to 1.5 s. Mutation M17 follows the new text of `Norm`.
- Causes of the 60 CI failures, some tests have two: (A) `undo` and `doctor --resolve` did not find a short path. (B) The running-program check missed a program that was started by a short path: `Corral_RunningAppRefuses`, `E2E_DryRunRefusals`, `E2E_MoveRefusals`, `E2E_UndoWhileRunning`, `JSON_RunningApp`, `T2_N4`, `T2_N5`, `T2_N6`. (C) Registry and shortcut values in short form: the `Corral_Heal*`, `Corral_JSON_Heal`, `Move_9_*`, `T4_P4`, `T4_P5`, `T5_P3` and `E2E_MoveUpdateRegistryFlag` tests. (D) Tests that compared two spellings. (E) Four tests that depended on the PC, below.
- (E) `Clean_RebootACLSystemFolders`: the GitHub image runs `icacls %SystemRoot%\Temp /grant Users:f` (`actions/runner-images`, `Configure-System.ps1`). The product is right to refuse that folder. The test now checks the default permissions as text, and on a PC with that grant it requires the refusal.
- (E) `Clean_RebootACLUnreadable`: likely cause, not proven here: the runner has the backup privilege enabled, so Windows reads each descriptor. The test now runs the check without the backup and restore privileges. On a failure it prints `icacls` and `whoami /priv`.
- (E) `Move_T3_P7_OwnerPreserved`: `powershell.exe` under pwsh 7 inherits `PSModulePath` and cannot load `Get-Acl`, so the owner was empty for both files. The test now reads the owner with the Windows API.
- (E) `Orphans_JSON_Home`: the runner has `gradle` on `PATH`, so the owner of `.gradle` was "gradle (on PATH)". The test now clears `PATH`.
- How it was verified: not elevated, one drive. Full suite with a normal TEMP and with an 8.3 TEMP: 631 tests, 626 pass, 5 skip (no admin rights or an opt-in test), 0 fail in each. 59 of the 60 CI tests pass, `Move_T3_P7_OwnerPreserved` skips without admin. On the old code with an 8.3 TEMP, 55 of 59 of these tests fail. Each new test in `short_path_test.go` fails on the old code. `go test ./internal/...`, `gofmt -l`, `go vet` (default, `crashtest`, `twovol`) and staticcheck are clean. `scan` takes the same time as before.
- Known limits: The CI run can be checked only after the push (see the check after the push). `Clean_RebootACLUnreadable`, the live part of `Clean_RebootACLSystemFolders` and `Move_T3_P7_OwnerPreserved` need an elevated run. The two-volume CI step has never run. An 8.3 last part of a path that no longer exists cannot be expanded. `doctor` still compares the target of a junction with the record by text.
