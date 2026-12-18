# CV-PAR-6 — Pass -SelfTest through par.ps1 to the command script

| Field | Value |
|---|---|
| **Key** | CV-PAR-6 |
| **Type** | Bug |
| **Priority** | Low |
| **Component** | shared |
| **Labels** | process, powershell, tooling |
| **Status** | Done |
| **Source** | CV-PAR-2 report: `par.ps1 plan -SelfTest` runs the dispatcher self-test, not the plan self-test |
| **Depends on** | CV-PAR-1 (dispatcher), CV-PAR-2 (`plan.ps1` has `-SelfTest`) |
| **Files** | `scripts/par.ps1`, `docs/parallel-work.md` |
| **Wave** | 2 |

## Problem

**As a** developer who runs the par self-tests
**I want** `scripts/par.ps1 <command> -SelfTest` to run the self-test of that command
**Need to** `par-selftest-passthrough`

## Summary

`par.ps1` has its own `-SelfTest` switch. It binds the switch before it reads the command name. So `par.ps1 plan -SelfTest` runs the dispatcher self-test and ignores `plan`. The command scripts (`plan.ps1` and later ones) each have their own `-SelfTest`, and a person must call them by file path.
Change `par.ps1` so that `-SelfTest` with a command name runs `scripts/par/<command>.ps1 -SelfTest`. `par.ps1 -SelfTest` with no command keeps its current meaning (dispatcher self-test). Add a line to `docs/parallel-work.md`.
Out of scope: new self-tests for the other command scripts, and a "run all self-tests" command.

## Acceptance criteria

- [x] **AC1** Given `par.ps1 -SelfTest` with no command, when it runs, then it runs the dispatcher self-test as before.
- [x] **AC2** Given a command script that has `-SelfTest`, when `par.ps1 <command> -SelfTest` runs, then that script's self-test runs and its exit code is the exit code of `par.ps1`.
- [x] **AC3** (failure case) Given an unknown command name, when `par.ps1 <name> -SelfTest` runs, then it prints the "Unknown command" message and exits non-zero. No self-test runs.
- [x] **AC4** Given a command script without a `-SelfTest` parameter, when `par.ps1 <command> -SelfTest` runs, then the script exits non-zero with a clear message. It does not run the command for real.
- [x] **AC-T** The dispatcher self-test covers AC1 to AC4 with fixture scripts in a temporary folder. The real repo and the real `.par/` stay untouched.

## Out of scope

- A "run all self-tests" command.
- Changes to `common.ps1` or the command scripts.

## Implementation notes (fill in after the work)

- What changed: `par.ps1` already passed `-SelfTest` on to the command script. New `Test-HasSelfTest` parses the target's `param` block (no run). `par.ps1 <cmd> -SelfTest` on a script without `-SelfTest` prints "has no -SelfTest parameter. Nothing was run." and exits 2. The dispatcher self-test runs a copy of `par.ps1` with fixture commands in a temp folder for AC2 to AC4. One line in `docs/parallel-work.md`.
- How it was verified: `scripts/par.ps1 -SelfTest` passes (34 checks, AC1 is that run itself). `par.ps1 status -SelfTest` and `par.ps1 name -SelfTest` pass through the dispatcher with exit 0.
- Known limits: AC4 needs a check that the target script declares `-SelfTest` (for example, read its `param` block), because `-File` with an unknown switch can run the script body.
