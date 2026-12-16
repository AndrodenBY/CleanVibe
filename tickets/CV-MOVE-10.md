# CV-MOVE-10 — Canonicalise paths and detect the volume for move

| Field | Value |
|---|---|
| **Key** | CV-MOVE-10 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | move |
| **Labels** | safety, windows |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | none |
| **Files** | new `move_path.go`, `move.go` (`pathRules`, `sameVolume`, `preflight`), `util.go` (add only), tests, `docs/move.md` |

## Problem

**As a** user who types any spelling of a path (short 8.3 name, `\\?\` prefix, junction in a parent, mount-point folder)
**I want** the system-path rules and the same-volume test to work on the real path
**Need to** `canonical-path-and-volume`

## Summary

`pathRules` (`move.go:41-66`) compares raw strings with `underOrEq` and `EqualFold`, so `C:\PROGRA~1`, `C:\WINDOW~1\...` and `\\?\C:\Windows\...` can pass (verify first with a failing test). `sameVolume` compares drive letters (`move.go:36-38`), so a target under a mount-point folder counts as the same volume. Add one helper that returns the final path (`GetFinalPathNameByHandle` with `FILE_FLAG_BACKUP_SEMANTICS`; for a path that does not exist, resolve the longest existing parent and append the rest; strip the `\\?\` prefix) and the volume serial or `GetVolumePathName`. Apply it to `src` and `dst` before `pathRules`, and compare env roots after the same canonicalisation. Reuse `clLong` (`clean_safe.go:254`) where it fits.

## Acceptance criteria

- [x] **AC1** Given `C:\PROGRA~1` (or the 8.3 form of `%WINDIR%`), when `move` runs, then it is refused as a system path.
- [x] **AC2** Given a source with a `\\?\` prefix that points into `%WINDIR%`, then it is refused.
- [x] **AC3** Given a target under a volume mount-point folder on another volume, then `move` takes the copy path and checks free space of that volume.
- [x] **AC4** (negative) Given a normal folder whose name contains `~` (for example `C:\Apps\My~App`), then it is allowed.
- [x] **AC5** (failure case) Given the final path cannot be resolved (access denied), then `move` refuses with a message. Nothing changes.
- [x] **AC-T** Unit tests for AC1-AC5. The mount-point case runs in CV-CI-6 (needs a real volume); until then a fake volume function covers it.

## Out of scope

- The clean deny list (CV-CLEAN-11). Changing the exact-match list of protected folders.

## Implementation notes (fill in after the work)

- What changed: new `move_path.go` (`finalPath`: longest existing parent resolved with `GetFinalPathNameByHandle`, rest appended, `\\?\` stripped; `volumeOf`: volume GUID of the mount root; `defaultSameVolume`). `pathRules` resolves src and dst, and the env roots, before the rules; it also checks the system paths as typed (WindowsApps gives access denied). `sameVolume` now compares volumes. `moveCtx` uses the resolved paths after preflight. `docs/move.md` updated. `util.go` not changed (not needed).
- How it was verified: `move_path_test.go` (`TestMove10_*`). The AC1 and AC2 tests failed before the change (pathRules returned nil for `C:\PROGRA~1` and `\\?\C:\WINDOWS`). AC3 uses fake volume ids (`volumeKey` hook), incl. a full `move` that stops at the space check. `go vet`, `go test -short`, full `go test ./...` pass.
- Known limits: a mount-point folder whose volume has no drive letter is kept as typed (its final path is a volume GUID path, which the drive-letter rule would refuse), so junctions above such a folder are not resolved. A path whose volume is unreadable counts as another volume (copy path). 8.3 tests skip where the volume has no short names. Real mount-point test is left to CV-CI-6.
