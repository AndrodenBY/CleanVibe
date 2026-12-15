# CV-CI-2 — Add a GitHub Actions workflow

| Field | Value |
|---|---|
| **Key** | CV-CI-2 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | ci |
| **Status** | Done |
| **Source** | none |
| **Depends on** | none |
| **Files** | `.github/workflows/ci.yml` |

## Problem

**As a** maintainer
**I want** every push and pull request to be checked on Windows
**Need to** `github-actions-ci-on-windows`

## Summary

`ci.yml` runs on `windows-latest` for pushes to `main` and for pull requests. Steps: checkout, setup-go with the version from `go.mod`, a `gofmt -l` check, `go vet ./...`, `go test -count=1 ./...`. Actions are pinned by major tag. The token has read-only rights. No secrets are used and nothing is uploaded.

## Acceptance criteria

- [x] **AC1** Given the file, when it is parsed as YAML, then it is valid and has `runs-on: windows-latest`.
- [x] **AC2** Given the steps, then they run `gofmt`, `go vet` and `go test -count=1 ./...` in this order after checkout and setup-go.
- [x] **AC3** (negative) Given the file, then it contains no `secrets.` reference, no upload step and no write permission.
- [x] **AC4** Given an unformatted Go file, when the gofmt step runs, then it prints the file name and fails.
- [ ] **AC-T** The workflow was run on GitHub. Not done: it cannot be run here. Only the local YAML parse was checked.

## Out of scope

- Release jobs, caching, a build matrix.

## Implementation notes (fill in after the work)

- What changed: new `.github/workflows/ci.yml`.
- How it was verified: parsed with `yq`. The gofmt command was run locally.
- Known limits: `gofmt -l` currently lists `clean.go`, so the first CI run fails until that file is formatted (file owned by the CLEAN session).
