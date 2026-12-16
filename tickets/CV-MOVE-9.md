# CV-MOVE-9 — Do not rewrite InstallLocation by default

| Field | Value |
|---|---|
| **Key** | CV-MOVE-9 |
| **Type** | Story |
| **Priority** | High |
| **Component** | move |
| **Labels** | safety, windows, registry |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | none |
| **Files** | `move.go` (`finishMove`), `move_reg.go`, `main.go` (flag), tests, `docs/move.md` |

## Problem

**As a** user who moved an app and wants it to stay consistent for its uninstaller and updater
**I want** the registry to keep the original C: path, with the junction as the single source of truth
**Need to** `move-keep-install-location`

## Summary

`finishMove` rewrites `InstallLocation` to the D: path (`move.go:168-177`). `UninstallString`, `DisplayIcon`, MSI tables, COM keys and shortcuts keep C:. The result is a mixed state. New default: do not write the registry. Record the matching entries in the journal anyway (read only), so `doctor` and `undo` know them. Add `move --update-registry` for the old behaviour. `undo` keeps restoring values only where the value still equals the target (`regRestore`, `move_reg.go:65`), so records made by older versions still undo. Needs decision D2.

## Acceptance criteria

- [ ] **AC1** Given an app with a matching `InstallLocation`, when `move` runs without flags, then the registry value is unchanged and the journal lists the entry.
- [ ] **AC2** Given `--update-registry`, then the value is the target path and the old value is in the journal (as today).
- [ ] **AC3** (failure case) Given a read-only HKLM entry and `--update-registry`, then the move still completes and prints a warning (as today).
- [ ] **AC4** Given a record made by the old version with saved values, when `undo` runs, then the values are restored.
- [ ] **AC-T** Tests for AC1-AC4 in `move_test.go` with the temp HKCU key. Update `e2e_move_test.go` if it asserts the old behaviour.

## Out of scope

- Editing `UninstallString`, shortcuts or service paths.

## Implementation notes (fill in after the work)

- What changed: `finishMove` (move.go) always journals matching uninstall entries, but writes `InstallLocation` only when the package var `updateRegistry` is true. `move --update-registry <appdir> <newdir>` (main.go) sets it. `setInstallLocation` (move_reg.go) is now a var so tests can simulate a read-only key. `undo` is unchanged and still restores only where the value equals the target, so old records undo. `docs/move.md` updated. Crash recovery does not rewrite the registry (the flag is not stored in the journal).
- How it was verified: new tests `TestMove9_*` in move_test.go (AC1-AC4 plus negatives); new `TestE2EMoveUpdateRegistryFlag`; e2e_move_test.go and e2e_crash_test.go now expect the registry unchanged by default. `isolate()` sets updateRegistry=true so legacy unit tests keep covering the opt-in path. go vet and go test -short pass; full `go test ./...` also passes (287 s).
- Known limits: the flag is not persisted, so a move that crashes after `linked` and is finished by recovery will not rewrite the registry even if started with the flag. README.md (lines ~43 and ~190) still describes the old behaviour; not in the ticket's file list.
