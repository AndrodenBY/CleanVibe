# CV-CLEAN-11 — Normalise env roots and resolve ancestors in the deny list

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-11 |
| **Type** | Bug |
| **Priority** | Medium |
| **Component** | clean |
| **Labels** | safety, windows |
| **Status** | In Review |
| **Source** | `docs/audit-plan.md` (external audit, verdict table) |
| **Depends on** | CV-MOVE-10 |
| **Files** | `clean_safe.go` (`clDenied`, `clNorm`), `clean_safe_test.go`, `fuzz_clean_test.go` |

## Problem

**As a** user who runs `clean --yes` as admin or with unusual env vars
**I want** the deny list to compare real, normalised paths on both sides
**Need to** `deny-list-canonical`

## Summary

`clDenied` normalises `p` with `clNorm` but not the env-derived roots (`clean_safe.go:213-226`). If `USERPROFILE` or `TEMP` holds an 8.3 name, the exact-folder test can miss (verify with a test). A reparse point in an ancestor of a rule path is not resolved, so the lexical path can differ from the real one. Normalise every root with `clNorm`. Before a walk, resolve the rule root to its final path (helper from CV-MOVE-10) and run `clDenied` on both the lexical and the final path. Links inside the walk stay removed as links and never entered (`clean_safe.go:127`).

## Acceptance criteria

- [ ] **AC1** Given `USERPROFILE` set to its 8.3 form, then the profile folder and its protected subfolders are still denied.
- [ ] **AC2** Given a rule root that is a junction into `%WINDIR%\System32`, then the walk deletes nothing (denied by the final path).
- [ ] **AC3** (negative) Given normal temp folders, then they are still cleaned.
- [ ] **AC4** (failure case) Given the final path cannot be resolved, then the root is skipped and counted, not deleted.
- [ ] **AC-T** Unit tests for AC1-AC4. Add the 8.3 and junction cases to the fuzz seed corpus.

## Out of scope

- Changing the allow list in `clWinAllow`.

## Additional acceptance criteria (doc recheck, user approved)

- [ ] **AC5** Given an existing path, then it is canonicalised with `GetFinalPathNameByHandle` (opened with `FILE_FLAG_OPEN_REPARSE_POINT | FILE_FLAG_BACKUP_SEMANTICS`) so DOS 8.3 aliases (`PROGRA~1`, `WINDOW~1`) resolve against the hard deny list without following a leaf junction.
- [ ] **AC6** Given a volume mount point (`\??\Volume{GUID}\`) and a directory junction (`\??\X:\...`), then the code tells them apart.
- [ ] **AC-F** A new fuzz test `FuzzClean_CanonicalUnderOrEq` covers the canonical comparison.

## Implementation notes (fill in after the work)

- What changed: `clDenied` now normalises every env root with `clNorm` (8.3 expanded). New `clCanonUnder` (also used by `clKept`) and `clDeniedReal` (`clean_safe.go`). `clItem.run` (`clean.go`, not in the ticket file list: the walk start is there) runs `clDeniedReal` once per rule root: lexical path and `finalPath` both go through `clDenied`; denied is counted in `Denied`, an unresolvable root is counted in `Errors` and skipped. Test helper `clJunction` had a doubled backslash in the `\??\` target, so test junctions were dangling; fixed.
- How it was verified: new tests `TestClean_DeniedEnvRoot83` (AC1, skips when 8.3 is off), `TestClean_RootViaAncestorJunctionDenied` (AC2/AC3, fake WINDIR in a temp folder), `TestClean_RootUnresolvableSkipped` (AC4), `TestClean_CanonJunctionVsPlainPath` (AC5/AC6 junction part), `FuzzClean_CanonicalUnderOrEq` (AC-F, 8.3 seed, 20 s fuzz run clean). vet, vet crashtest, short and full test runs green.
- Known limits: `finalPathOf` (`move_path.go`) opens without `FILE_FLAG_OPEN_REPARSE_POINT`, so a leaf junction is followed (stricter for the deny check; a leaf link root is still skipped as link when its target is allowed). Not changed because move_path.go is outside the ticket files and move code relies on it. A volume mount point is returned as typed (existing `\\?\Volume{` branch), a junction resolves to its drive path; no test for a real mount point (cannot create one safely). Per-file checks in the walk stay lexical (links are never entered). In Review: AC5 and AC6 are only partly covered (leaf junction handling, a real volume mount point is not tested).
