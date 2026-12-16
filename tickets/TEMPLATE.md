# CV-<AREA>-<N> — <Short title in imperative form>

| Field | Value |
|---|---|
| **Key** | CV-<AREA>-<N> (AREA = MOVE, CLEAN, SCAN, APPS, ORPH; N starts at 1 per area) |
| **Type** | Story / Bug / Task / Spike |
| **Priority** | Highest / High / Medium / Low |
| **Component** | move / clean / scan / apps / orphans / shared |
| **Labels** | e.g. safety, windows, cli, tests |
| **Status** | To Do → In Progress → In Review → Done |
| **Source** | Report and section that suggested it, e.g. `reports/freemove.md` |
| **Depends on** | Other ticket keys, or `none` |
| **Files** | Paths only, repo-relative, one per line or comma-separated. No prose. The scripts read this field |
| **Wave** | A number. The wave plan sets it. Empty until then |

## Problem

**As a** <role, e.g. user with a full C: drive>
**I want** <the outcome, in one sentence>
**Need to** `<short coded name of the feature, e.g. check-free-space-before-copy>`

## Summary

<2–5 short sentences. What the feature does. Why it matters. How it works at a high level.
Name the commands, flags and files that change. State what is out of scope.>

## Acceptance criteria

Each criterion can be tested. Use Given / When / Then. Number them.

- [ ] **AC1** Given <state>, when <action>, then <observable result>.
- [ ] **AC2** Given <state>, when <action>, then <observable result>.
- [ ] **AC3** (failure case) Given <bad state>, when <action>, then <safe result and message>. Nothing is lost or changed.
- [ ] **AC-T** A test or runnable check covers AC1–AC3 (`go test ./...` passes).

## Out of scope

- <thing that looks related but is not in this ticket>

## Implementation notes (fill in after the work)

- What changed:
- How it was verified:
- Known limits:
