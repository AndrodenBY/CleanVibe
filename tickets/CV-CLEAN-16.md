# CV-CLEAN-16 — Acquire exclusive instance lock in clean --yes and orphans --clean --yes

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-16 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | clean, orphans |
| **Labels** | concurrency, lock, safety |
| **Status** | To Do |
| **Source** | `docs/audit-plan.md` (section 8) and `doc-recheck.md` (section 7, Q5) |
| **Depends on** | CV-MOVE-14 |
| **Files** | `clean.go`, `orphans.go`, `main.go`, tests |

## Problem

**As a** user with two terminal windows open
**I want** `clean --yes` and `orphans --clean --yes` to acquire the same exclusive OS lock used by `move` and `undo`
**Need to** `clean-instance-lock`

## Summary

Destructive cleanup must never race against an active app move, corral, or second cleanup run, while dry runs stay instant. A long-running move makes `clean --yes` fail fast by design, and the docs must say so. `CV-MOVE-14` added single-instance `LockFileEx` locking for move operations, but `clean --yes` and `orphans --clean --yes` currently mutate the filesystem without taking the lock. Acquire the exclusive lock before executing `clean --yes` or `orphans --clean --yes` (failing fast with the standard lock-busy error if another mutating command holds it). Ensure read-only invocations (`scan`, `clean` without `--yes`, `apps`, `orphans` without `--clean --yes`, `rules`) do not block and do not run startup journal rollback when an exclusive lock is actively held by another process.

## Acceptance criteria

- [ ] **AC1** Given Process A holds the exclusive lock (for example in `move` or `clean --yes`), when Process B runs `clean --yes` or `orphans --clean --yes`, then Process B exits non-zero immediately with a clear busy message and deletes nothing.
- [ ] **AC2** Given Process A holds the exclusive lock, when Process B runs dry-run `clean` (no `--yes`), `scan`, or `orphans` (no `--yes`), then Process B runs normally without triggering startup move rollback on Process A's journal state.
- [ ] **AC3** When `clean --yes` or `orphans --clean --yes` finishes or errors out, the lock handle is closed cleanly.
- [ ] **AC-T** Multi-process or in-process second-handle `LockFileEx` contention tests covering `clean --yes`, `orphans --clean --yes`, and concurrent dry-run `scan`.

## Decision notes (user approved)

Q5 approved: both `clean --yes` and `orphans --clean --yes` must acquire the exclusive lock.

## Out of scope

- Locking across separate Windows user accounts.

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
