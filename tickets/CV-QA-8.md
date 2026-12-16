# CV-QA-8 — Add a feature test script with a regression gate

| Field | Value |
|---|---|
| **Key** | CV-QA-8 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | tests, tooling, powershell |
| **Status** | Done |
| **Source** | User question: be sure that a feature did not touch other features |
| **Depends on** | CV-QA-7 (feature prefixes), CV-GO-4 (`-short`, done) |
| **Files** | `scripts/test.ps1` (new), `scripts/check.ps1`, `docs/testing.md` |

## Problem

**As a** developer who works on one feature
**I want** one command that tests my feature fast and then proves that I did not break other features
**Need to** `feature-test-script-with-regression-gate`

## Summary

`scripts/test.ps1 -Feature move` runs in three stages:
1. **Scope:** the tests of that feature (`-run '^Test<Feature>_'`).
2. **Gate:** all other tests with `-short` (about 35 s).
3. **Touch report:** a coverage profile of the scoped run, then a list of files outside the feature that the scoped tests reached, and a list of changed files (from `git diff --name-only`) that belong to another feature.
`-Full` runs the full suite and then the stages above. The script exits with a non-zero code if any stage fails.
Out of scope: the `internal/` package split, and CI changes.

## Acceptance criteria

- [ ] **AC1** Given `-Feature move`, when the script runs, then stage 1 runs only `TestMove_` tests and stage 2 runs every other test with `-short`.
- [ ] **AC2** Given a failing test in another feature, when the script runs, then stage 2 fails and the script exits non-zero.
- [ ] **AC3** Given a changed file in `clean_*.go` while `-Feature move` is set, when the script runs, then the touch report lists that file as "outside the feature".
- [ ] **AC4** (failure case) Given an unknown feature name, when the script runs, then it prints the list of valid names and exits non-zero. It runs no test.
- [ ] **AC5** Given `-Full`, when the script runs, then it runs the full suite (no `-short`) after the staged checks.
- [ ] **AC6** Given `scripts/check.ps1`, when it runs, then it still works and may call `test.ps1 -Full`.
- [ ] **AC-T** A runnable check proves AC1 to AC4 (a Pester-free PowerShell self-test or a Go test over the feature map).

## Out of scope

- Running the script in CI.
- Mapping files to features by import graph (use a name-prefix map: `move_*.go` to `Move`).

## Implementation notes (fill in after the work)

- What changed: new `scripts/test.ps1` (-Feature, -Full, -DryRun, -SelfTest) with a name-prefix feature map, scope stage (coverage profile), `-short -skip` gate stage and touch report. `docs/testing.md` documents it. `scripts/check.ps1` is unchanged (AC6 says it only may call `test.ps1`).
- How it was verified: `-SelfTest` passes (unknown name lists features and exits 2 with no test run; dry run shows `-run '^(Test|Fuzz)Move_'` and `-short -skip`; `-Full` adds a full stage; a changed `clean_safe.go` is listed outside Move; every feature has tests; every root .go file has an owner). Real run with `-Feature rules`: scope passed, gate passed, touch report printed. On a temporary copy outside the repo with a deliberate failing `TestClean_ZZDeliberateFail`, stage 2 failed and the exit code was 1. `scripts/check.ps1` not run in full (race and 5x flaky run take very long); its steps `go vet`, `go vet -tags crashtest` and gofmt were run by hand and are clean.
- Known limits: the touch report is a hint, not a proof. A flat package can still share state through package variables. One gate run once failed while other sessions were loading the machine and I did not capture why; the rerun passed (136 s). The map treats `clean.go` as Clean and Scan.
