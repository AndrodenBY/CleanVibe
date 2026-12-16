# CV-CLEAN-16 — Acquire exclusive instance lock in clean --yes and orphans --clean --yes

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-16 |
| **Type** | Bug |
| **Priority** | High |
| **Component** | clean, orphans |
| **Labels** | concurrency, lock, safety |
| **Status** | Done |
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

- [x] **AC1** Given Process A holds the exclusive lock (for example in `move` or `clean --yes`), when Process B runs `clean --yes` or `orphans --clean --yes`, then Process B exits non-zero immediately with a clear busy message and deletes nothing.
- [x] **AC2** Given Process A holds the exclusive lock, when Process B runs dry-run `clean` (no `--yes`), `scan`, or `orphans` (no `--yes`), then Process B runs normally without triggering startup move rollback on Process A's journal state.
- [x] **AC3** When `clean --yes` or `orphans --clean --yes` finishes or errors out, the lock handle is closed cleanly.
- [x] **AC-T** Multi-process or in-process second-handle `LockFileEx` contention tests covering `clean --yes`, `orphans --clean --yes`, and concurrent dry-run `scan`.

## Decision notes (user approved)

Q5 approved: both `clean --yes` and `orphans --clean --yes` must acquire the exclusive lock.

## Out of scope

- Locking across separate Windows user accounts.

## Implementation notes (fill in after the work)

- What changed: `lockIf(yes)` in `clean.go` calls `acquireLock` only for destructive runs. `cleanCmd` uses it for `--yes`; `orphansCmd` uses it for `--clean --yes` (after flag parsing, before any scan). The release is deferred, so every exit path frees the lock. Dry runs, `scan`, `apps`, `rules` take no lock and never call `recoverMoves`. `docs/move.md` states that a long move makes `clean --yes` fail fast. Files beyond the ticket list: `docs/move.md`, new `clean_lock_test.go`.
- How it was verified: `clean_lock_test.go`: second-handle contention (clean --yes, orphans --clean --yes busy, nothing recycled, tree unchanged; dry runs pass), release after success and after a parse error, and a child-process test with a `move` holder (`clean --yes`, `clean --all --yes`, `orphans --clean --yes` exit 1 with the busy message; `scan`, `clean`, `orphans`, `orphans --clean`, `apps`, `rules` pass and leave the journal unchanged). `go vet` (both tag sets), `go test -short ./...` and full `go test ./...` pass.
- Known limits: the busy message still says "move or undo". The child tests never run `clean --yes` with a free lock (it would touch real folders); the free-lock path is covered in-process with fakes. Locking across Windows user accounts is out of scope.
