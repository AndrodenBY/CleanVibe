# CV-GO-7 — internal/ step 1: vdf, snapshot, rules, orphan scoring

| Field | Value |
|---|---|
| **Key** | CV-GO-7 |
| **Type** | Task |
| **Priority** | Low |
| **Component** | shared |
| **Labels** | architecture, tests, portability |
| **Status** | To Do |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | none |
| **Files** | new `internal/vdf`, `internal/snapshot`, `internal/rules`, `internal/orphan`, matching test files, one Linux CI job |

## Problem

**As a** developer on a machine without Windows
**I want** the pure logic to build and test on any OS
**Need to** `internal-pure-packages`

## Summary

Follow `tickets/CV-GO-5.md` steps 1-3: `vdf` and `snapshot` first, then `rules` with an injected `getenv` (`rules.json` stays embedded in main and is passed in), then orphan scoring (`scoreFolder`, `folderFacts`, `appInfo`). Move tests first, keep every case. One commit per package. Add `go test ./internal/...` on `ubuntu-latest` to `ci.yml`.

The dependency on CV-QA-6 is removed: CV-QA-6 is "Won't do" (CV-GO-6 measured no gain), and this ticket injects `getenv` itself.

## Acceptance criteria

- [ ] **AC1** Given each moved package, then `go test ./...` on Windows and `go test ./internal/...` on Linux pass.
- [ ] **AC2** Given the move, then coverage does not drop and no behaviour changes (E2E tests unchanged).
- [ ] **AC3** (failure case) Given a moved test that fails in the new place, then the move is not committed.
- [ ] **AC-T** Existing tests are moved, not rewritten.

## Out of scope

- Deny list and journal (CV-GO-8). The `winapi.Backend` interface (CV-GO-9).

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
