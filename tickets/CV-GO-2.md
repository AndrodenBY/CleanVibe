# CV-GO-2 — Run staticcheck and govulncheck in CI and the check script

| Field | Value |
|---|---|
| **Key** | CV-GO-2 |
| **Type** | Task |
| **Priority** | High |
| **Component** | shared |
| **Labels** | ci, lint, security |
| **Status** | Done |
| **Source** | Go best-practice review |
| **Depends on** | CV-GO-1 |
| **Files** | `.github/workflows/ci.yml`, `scripts/check.ps1`, `go.mod`, `go.sum`, `main.go`, `orphans_test.go`, `e2e_helpers_test.go` |

## Problem

**As a** maintainer
**I want** CI and the local check to run `staticcheck` and `govulncheck`
**Need to** `lint-and-vuln-scan`

## Summary

Both tools now run in `.github/workflows/ci.yml` (`go run <tool>@latest`) and in `scripts/check.ps1`. The script installs them into `.tools\` (ignored by git through `*.exe`), not on the global PATH. First run found three lint findings and one vulnerability. All are fixed. No finding is suppressed. Out of scope: pinning tool versions.

| Finding | Fix |
|---|---|
| U1000 `e2eEnv.extra` unused (`e2e_helpers_test.go`) | Removed the field. |
| U1000 type `target` unused (`main.go`) | Removed the type. |
| SA4000 `1 - 1 - 3 - 3` (`orphans_test.go`) | Replaced with the value `-6`. |
| GO-2026-7038 `encoding/json` in go1.27.0 (called from journal and scan code) | `go.mod` now says `go 1.27.5`. CI uses `go-version-file`, so it gets the fixed Go. |
| GO-2026-5024 `golang.org/x/sys` v0.40.0 | Updated to v0.51.0. |

## Acceptance criteria

- [x] **AC1** Given the tree, when `staticcheck ./...` runs, then it prints nothing and exits 0.
- [x] **AC2** Given the tree, when `govulncheck ./...` runs, then it prints "No vulnerabilities found."
- [x] **AC3** Given `ci.yml`, when it is parsed as YAML, then it is valid and has both steps before `go test`.
- [x] **AC4** (failure case) Given a lint or vulnerability finding, when `scripts/check.ps1` or CI runs, then the step fails and the run stops.
- [x] **AC-T** `go vet ./...` and `go test -count=1 ./...` pass after the fixes. The YAML was parsed with `yq`.

## Out of scope

- Pinning tool versions. `@latest` may add new findings later. That is the point of the check.

## Implementation notes (fill in after the work)

- What changed: see the table. Steps added to CI and `check.ps1`.
- How it was verified: both tools run clean locally. `check.ps1` parses. `ci.yml` parses with `yq` (8 steps).
- Known limits: the `check.ps1` install branch ran as a syntax check only. The tools were installed by hand into `.tools\`.
