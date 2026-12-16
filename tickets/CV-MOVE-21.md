# CV-MOVE-21 — Restart Manager locking-PID attribution when rename probe fails

| Field | Value |
|---|---|
| **Key** | CV-MOVE-21 |
| **Type** | Story |
| **Priority** | Low |
| **Component** | move |
| **Labels** | move, preflight, restart-manager, ux |
| **Status** | Done |
| **Source** | `docs/audit-plan.md` (section 8) and `doc-recheck.md` (section 7, Q6: run Restart Manager only after CV-MOVE-18 probe fails) |
| **Depends on** | CV-MOVE-18 |
| **Files** | `move_proc.go`, new `move_rstrtmgr.go`, tests, `docs/move.md` |

## Problem

**As a** user whose `cleanvibe move` preflight fails the `CV-MOVE-18` directory rename probe even though the app window is closed
**I want** CleanVibe to tell me which background process or Explorer shell extension holds an open handle inside the folder
**Need to** `rm-pid-attribution`

## Summary

The user then knows what to close (for example `explorer.exe`, a tray helper, or a service) without guessing. Keep `CV-MOVE-18`'s rename probe as the authoritative preflight gate and keep happy-path preflight fast by never calling `rstrtmgr.dll` when the probe succeeds. Only when the rename probe fails (and image-path process scan found nothing), query Windows Restart Manager (`RmStartSession`, `RmRegisterResources`, `RmGetList` in `rstrtmgr.dll`) against `.exe`, `.dll`, `.ocx`, and `.cpl` files inside the source folder (capped at 512 binaries, top-level and `bin\` first). Append any discovered `[PID] AppName (ServiceShortName)` holders to the lock failure error. If Restart Manager returns zero holders (for example, a `cmd.exe` working-directory handle, which Restart Manager does not track), still fail preflight with the rename-probe lock error.

## Acceptance criteria

- [x] **AC1** Given the `CV-MOVE-18` rename probe succeeds, then `rstrtmgr.dll` is never called.
- [x] **AC2** Given the rename probe fails because an external process holds a `.dll` open inside the source folder, then the failure message includes the holder's PID and process name.
- [x] **AC3** (failure case) Given the rename probe fails due to an open directory handle that Restart Manager cannot attribute (0 holders returned or `RmStartSession` error), then preflight still fails safely with the rename-probe message.
- [x] **AC4** (performance) Given a folder with 5,000 files, then resource registration caps binary paths at 512 and always calls `RmEndSession` via `defer`.
- [x] **AC-T** Unit tests for cap/fallback behavior + integration test with a helper child process locking a temp `.dll` file.

## Decision notes (user approved)

Q6 approved: `CV-MOVE-18` rename probe remains the primary gate. Restart Manager is low-priority diagnostic enrichment invoked strictly on probe failure.

## Out of scope

- Killing or restarting processes automatically (`RmShutdown` must never be called).

## Implementation notes (fill in after the work)

- What changed: new `move_rstrtmgr.go` (Restart Manager call behind the `rmHolders` hook, 512-file cap, top level and `bin\` first, `RmEndSession` deferred, no `RmShutdown`). `move.go` appends holders to the probe-failure error. `docs/move.md` row updated. Only the copy-path probe is enriched; the same-drive rename failure is unchanged.
- How it was verified: `move_rstrtmgr_test.go` (hook tests for AC1-3, cap test AC4, real RM call on a free file, real helper process holding a .dll). vet, vet crashtest, full test run.
- Known limits: directory handles (cwd) are not seen by Restart Manager, so no PIDs are listed then. The helper test skips if RM does not list the helper.
