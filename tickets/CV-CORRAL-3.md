# CV-CORRAL-3 — corral --heal: repoint shortcuts and registry (opt-in)

| Field | Value |
|---|---|
| **Key** | CV-CORRAL-3 |
| **Type** | Story |
| **Priority** | Medium |
| **Component** | orphans |
| **Labels** | windows, registry, shortcuts |
| **Status** | To Do |
| **Source** | `docs/audit-plan.md` (second audit, section 7: product vision) |
| **Depends on** | CV-CORRAL-2, decision D2 |
| **Files** | new `corral_heal.go`, tests, `docs/corral.md` |

## Problem

**As a** user whose shortcuts broke after a corral
**I want** Start Menu and Desktop shortcuts and the app's registry paths to point to the new folder
**Need to** `corral-heal`

## Summary

Opt-in (`--heal`). Scan `.lnk` files in the Desktop and Start Menu (`parseLnk`, `apps_related.go:35`) whose target was a moved item and rewrite the target; update `InstallLocation`, `UninstallString` and `DisplayIcon` for the matched entry. Save every old value in the journal so `corral --undo` restores it. Print what could not be fixed (App Paths, services, file associations, scheduled tasks).

## Acceptance criteria

- [ ] **AC1** Given a shortcut to a moved exe, then it points to the new path and the old target is in the journal.
- [ ] **AC2** Given `corral --undo`, then shortcuts and registry values return to the old values.
- [ ] **AC3** (negative) Given a shortcut to another app, then it is untouched.
- [ ] **AC4** (failure case) Given a read-only HKLM entry, then a warning prints and the rest continues.
- [ ] **AC-T** Tests for AC1-AC4.

## Decision notes (user approved)

D11 approved: heal is a separate flag and reads the item list from the corral journal entry written by CV-CORRAL-2, never from a new scan.

## Out of scope

- Services, file associations, scheduled tasks.

## Additional acceptance criteria (doc recheck, user approved)

- [ ] **AC5** Given an `UninstallString` or `DisplayIcon` with surrounding quotes, CLI arguments (`/SILENT`) or a `,iconIndex` suffix, then the rewrite keeps the quotes, the arguments and the suffix, and only the path changes.
- [ ] **AC6** Given a heal run, then the pre-heal values are stored in `corrals.json` so `--undo` restores them exactly.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
