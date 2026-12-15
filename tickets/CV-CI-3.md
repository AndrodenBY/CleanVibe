# CV-CI-3 — Add build and release scripts

| Field | Value |
|---|---|
| **Key** | CV-CI-3 |
| **Type** | Task |
| **Priority** | Medium |
| **Component** | shared |
| **Labels** | ci, windows |
| **Status** | Done |
| **Source** | none |
| **Depends on** | CV-CI-1 |
| **Files** | `scripts/build.ps1`, `scripts/release.ps1` |

## Problem

**As a** maintainer
**I want** one command to build and one to package
**Need to** `build-and-release-scripts`

## Summary

`scripts/build.ps1` builds `cleanvibe.exe` with the version from `git describe --tags --always --dirty`. `scripts/release.ps1` builds amd64 and arm64, writes `dist\cleanvibe-<version>-windows-<arch>.zip` and a `SHA256SUMS.txt` file. Neither script pushes, tags or publishes.

## Acceptance criteria

- [x] **AC1** Given a git checkout, when `scripts\build.ps1` runs, then `cleanvibe.exe` exists and `cleanvibe.exe --version` prints the `git describe` value.
- [x] **AC2** Given `scripts\release.ps1`, when it runs, then `dist\` holds two zips and `SHA256SUMS.txt` with two lines.
- [x] **AC3** (negative) Given a failed `go build`, when a script runs, then it stops with a non-zero exit code and does not write a zip.
- [x] **AC4** Given the scripts, then they contain no `git push`, `git tag` or `gh release` command.

## Out of scope

- Code signing, uploading, tagging.

## Implementation notes (fill in after the work)

- What changed: the two scripts.
- How it was verified: see the commit report.
- Known limits: the output folder `dist\` is not in `.gitignore` (not a docs or CI file, left for the owner); the zip step uses `Compress-Archive`.
