# CV-MOVE-21 — Restart Manager locking-PID attribution when rename probe fails

| Field | Value |
|---|---|
| **Key** | CV-MOVE-21 |
| **Type** | Story |
| **Priority** | Low |
| **Component** | move |
| **Labels** | move, preflight, restart-manager, ux |
| **Status** | To Do |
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

- [ ] **AC1** Given the `CV-MOVE-18` rename probe succeeds, then `rstrtmgr.dll` is never called.
- [ ] **AC2** Given the rename probe fails because an external process holds a `.dll` open inside the source folder, then the failure message includes the holder's PID and process name.
- [ ] **AC3** (failure case) Given the rename probe fails due to an open directory handle that Restart Manager cannot attribute (0 holders returned or `RmStartSession` error), then preflight still fails safely with the rename-probe message.
- [ ] **AC4** (performance) Given a folder with 5,000 files, then resource registration caps binary paths at 512 and always calls `RmEndSession` via `defer`.
- [ ] **AC-T** Unit tests for cap/fallback behavior + integration test with a helper child process locking a temp `.dll` file.

## Decision notes (user approved)

Q6 approved: `CV-MOVE-18` rename probe remains the primary gate. Restart Manager is low-priority diagnostic enrichment invoked strictly on probe failure.

## Out of scope

- Killing or restarting processes automatically (`RmShutdown` must never be called).

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
