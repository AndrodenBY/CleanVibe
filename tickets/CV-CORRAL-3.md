# CV-CORRAL-3 — corral --heal: repoint shortcuts and registry (opt-in)

| Field | Value |
|---|---|
| **Key** | CV-CORRAL-3 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | orphans |
| **Labels** | windows, registry, shortcuts |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (second audit, section 7: product vision) |
| **Depends on** | CV-CORRAL-2, decision D2 |
| **Files** | new `corral_heal.go`, new `corral_heal_test.go`, `docs/corral.md`, `corral_scan.go`, `corral_move.go`, `move_doctor.go`, `main.go` |
| **Wave** | 2 |

## Problem

**As a** user whose shortcuts broke after a corral
**I want** Start Menu and Desktop shortcuts and the app's registry paths to point to the new folder
**Need to** `corral-heal`

## Summary

Opt-in (`--heal`). Scan `.lnk` files in the Desktop and Start Menu (`parseLnk`, `apps_related.go:35`) whose target was a moved item and rewrite the target; update `InstallLocation`, `UninstallString` and `DisplayIcon` for the matched entry. Save every old value in the journal so `corral --undo` restores it. Print what could not be fixed (App Paths, services, file associations, scheduled tasks).

## Acceptance criteria

- [x] **AC1** Given a shortcut to a moved exe, then it points to the new path and the old target is in the journal.
- [x] **AC2** Given `corral --undo`, then shortcuts and registry values return to the old values.
- [x] **AC3** (negative) Given a shortcut to another app, then it is untouched.
- [x] **AC4** (failure case) Given a read-only HKLM entry, then a warning prints and the rest continues.
- [x] **AC-T** Tests for AC1-AC4.

## Decision notes (user approved)

D11 approved: heal is a separate flag and reads the item list from the corral journal entry written by CV-CORRAL-2, never from a new scan.

## Out of scope

- Services, file associations, scheduled tasks.

## Additional acceptance criteria (doc recheck, user approved)

- [x] **AC5** Given an `UninstallString` or `DisplayIcon` with surrounding quotes, CLI arguments (`/SILENT`) or a `,iconIndex` suffix, then the rewrite keeps the quotes, the arguments and the suffix, and only the path changes.
- [x] **AC6** Given a heal run, then the pre-heal values are stored in `corrals.json` so `--undo` restores them exactly.

## Implementation notes (fill in after the work)

- What changed: new `corral_heal.go` with `corral --heal [<id>]`. It reads the items from the corral record (D11). It repoints Desktop and Start Menu `.lnk` files (Windows Script Host through `powershell.exe`) and the InstallLocation, UninstallString and DisplayIcon values of uninstall entries. Only the path changes (`repoint`). The planned changes go into the new `heal` list of the record in `corrals.json` before anything changes. `corral --undo` calls `unheal` before the items move back. Hooks: `--heal` dispatch in `corral_scan.go`, `Heal` field in `move_doctor.go`, `unheal` call and usage in `corral_move.go`, help line in `main.go`.
- How it was verified: `TestCorral_HealRepoint` (AC5), `TestCorral_HealAC1toAC6` (temp shortcut folder and temp HKCU uninstall key, injected read-only entry for AC4, undo for AC2), `TestCorral_HealNoRecord`. go vet, staticcheck and the full go test suite pass.
- Known limits: one `powershell.exe` process per shortcut. A registry path matches only at the start of the value, after a quote or after a space. Paths with `/` or `%VAR%` are not matched. App Paths and services are only listed. File associations and scheduled tasks are not checked.
