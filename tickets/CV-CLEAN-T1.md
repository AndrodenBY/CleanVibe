# CV-CLEAN-T1 — Unit tests for deny list, whitelist, links and delete walk

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-T1 |
| **Type** | Task |
| **Priority** | High |
| **Component** | clean |
| **Labels** | tests |
| **Status** | In Review |
| **Source** | Task from the project lead: full unit-test coverage of CV-CLEAN-1 |
| **Depends on** | CV-CLEAN-1 |
| **Files** | `clean_t*_test.go` (test `TestCleanT1_`) |

## Problem

**As a** maintainer of CleanVibe
**I want** every case of CV-CLEAN-1 to have a unit test that fails when the behaviour breaks
**Need to** `deny-list-whitelist-links-tests`

## Summary

Cases for the deny list (drive roots, profile, Windows, Program Files, case variants, trailing slash, forward slash, `\\?\`, 8.3 names, relative and empty paths), whitelist (match, non-match, case, slashes, %VAR%, comments), junctions and symlinks as root and as child, read-only and hidden files, empty folders, unicode and spaces. Tests use `t.TempDir()` or injected facts (running processes, elevation, Recycle Bin function). Nothing touches real user folders and no test needs admin rights. Subtests are named `pos/<case> => <result>` and `neg/<case> => <result>`.

## Acceptance criteria

- [x] **AC1** POSITIVE cases (valid input, expected result): 40 of 42 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | Windows\\Temp | not denied | pass |
| 2 | Windows\\TEMP file, upper case | not denied | pass |
| 3 | SoftwareDistribution\\Download | not denied | pass |
| 4 | Minidump | not denied | pass |
| 5 | Logs\\CBS | not denied | pass |
| 6 | memory.dmp | not denied | pass |
| 7 | LiveKernelReports | not denied | pass |
| 8 | AppData\\Local\\Temp | not denied | pass |
| 9 | AppData\\Local\\TEMP upper case | not denied | pass |
| 10 | Roaming\\Code\\Cache | not denied | pass |
| 11 | child of Downloads (only the folder itself is protected) | not denied | pass |
| 12 | t.TempDir() | not denied | pass |
| 13 | path with spaces and unicode | not denied | pass |
| 14 | \\\\?\\ prefix on an allowed path | not denied | pass |
| 15 | allowed path with forward slashes | not denied | pass |
| 16 | keep one file | listed files stay, others deleted | pass |
| 17 | keep a folder keeps its subtree | listed files stay, others deleted | pass |
| 18 | match is case-insensitive | listed files stay, others deleted | pass |
| 19 | trailing slash on folder | listed files stay, others deleted | pass |
| 20 | forward slashes | listed files stay, others deleted | pass |
| 21 | unicode folder name | listed files stay, others deleted | pass |
| 22 | folder name with space | listed files stay, others deleted | pass |
| 23 | %VAR% in keep line | listed files stay, others deleted | pass |
| 24 | comments, blank lines and trailing spaces ignored | listed files stay, others deleted | pass |
| 25 | keep the whole target | listed files stay, others deleted | pass |
| 26 | keep entry written as 8.3 short name still protects the long name | ok | pass |
| 27 | junction as child | link removed, target intact | pass |
| 28 | junction nested 3 levels deep | link removed, target intact | pass |
| 29 | dangling junction (target deleted) as child | link removed | pass |
| 30 | glob rule match that is a junction | link removed, target intact | pass |
| 31 | dir symlink as child | link removed, target intact | SKIP (needs privilege or opt-in) |
| 32 | file symlink as child | link removed, target file intact | SKIP (needs privilege or opt-in) |
| 33 | read-only file | deleted | pass |
| 34 | read-only file in nested folder | file and folder deleted | pass |
| 35 | hidden and system file | deleted | pass |
| 36 | dir rule | contents deleted, top folder stays | pass |
| 37 | empty folder | no files, no error, folder stays | pass |
| 38 | empty sub folders are removed in dir mode | ok | pass |
| 39 | unicode and space in names | deleted and counted | pass |
| 40 | path 40 levels deep | deleted | pass |
| 41 | walk rule | files deleted, folders stay | pass |
| 42 | glob rule | matched file and matched folder tree deleted | pass |

- [x] **AC2** NEGATIVE cases (bad input, refusal, nothing deleted): 62 of 63 pass.

| # | Case (input) | Expected result | Run result |
|---|---|---|---|
| 1 | drive root C:\\ | denied | pass |
| 2 | drive root lower case | denied | pass |
| 3 | drive without slash | denied | pass |
| 4 | drive with forward slash | denied | pass |
| 5 | other drive D:\\ | denied | pass |
| 6 | profile root | denied | pass |
| 7 | profile root upper case | denied | pass |
| 8 | profile root lower case | denied | pass |
| 9 | profile root trailing slash | denied | pass |
| 10 | profile root trailing dot | denied | pass |
| 11 | Users folder (parent of profile) | denied | pass |
| 12 | Documents | denied | pass |
| 13 | Desktop | denied | pass |
| 14 | Downloads | denied | pass |
| 15 | Pictures | denied | pass |
| 16 | Videos | denied | pass |
| 17 | Music | denied | pass |
| 18 | OneDrive | denied | pass |
| 19 | AppData | denied | pass |
| 20 | AppData\\Local | denied | pass |
| 21 | AppData\\Roaming | denied | pass |
| 22 | ProgramData | denied | pass |
| 23 | Public | denied | pass |
| 24 | Windows | denied | pass |
| 25 | Windows lower case | denied | pass |
| 26 | Windows upper case | denied | pass |
| 27 | Windows trailing slash | denied | pass |
| 28 | System32 | denied | pass |
| 29 | System32 forward slashes | denied | pass |
| 30 | System32 deep file | denied | pass |
| 31 | System32 reached through Temp\\.. | denied | pass |
| 32 | \\\\?\\ prefix on Windows | denied | pass |
| 33 | \\\\?\\ prefix lower case | denied | pass |
| 34 | Program Files | denied | pass |
| 35 | Program Files child | denied | pass |
| 36 | Program Files (x86) | denied | pass |
| 37 | Program Files upper case | denied | pass |
| 38 | relative path | denied | pass |
| 39 | dot | denied | pass |
| 40 | empty string | denied | pass |
| 41 | Program Files as 8.3 name | denied | pass |
| 42 | Program Files child under 8.3 name | denied | pass |
| 43 | dir rule on C:\\ | denied, 0 files | pass |
| 44 | dir rule on C:\\Users\\User | denied, 0 files | pass |
| 45 | dir rule on C:\\WINDOWS | denied, 0 files | pass |
| 46 | dir rule on C:\\Program Files | denied, 0 files | pass |
| 47 | dir rule on C:\\Users\\User\\AppData\\Local | denied, 0 files | pass |
| 48 | name that only shares a prefix (keep 'kee' vs keeper.txt, keepdir) | nothing kept, all deleted | pass |
| 49 | keep line for a path that does not exist | nothing kept, all deleted | pass |
| 50 | keep line for a sibling folder | nothing kept, all deleted | pass |
| 51 | keep line with an unset variable is dropped | nothing kept, all deleted | pass |
| 52 | empty keep file | nothing kept, all deleted | pass |
| 53 | keep file does not exist | no whitelist, all deleted | pass |
| 54 | dir rule whose root is a junction | skipped, nothing touched | pass |
| 55 | walk rule whose root is a junction | skipped, nothing touched | pass |
| 56 | dir rule whose root is a dir symlink | skipped, nothing touched | SKIP (needs privilege or opt-in) |
| 57 | dry run with junction child | nothing removed | pass |
| 58 | scan size does not count junction target | ok | pass |
| 59 | dry run | nothing deleted, sizes counted | pass |
| 60 | root path does not exist | no error, no stats, no walk | pass |
| 61 | dir rule whose root is a file | file untouched (CV-CLEAN-B2) | pass |
| 62 | walk rule whose root is a file | file untouched (CV-CLEAN-B2) | pass |
| 63 | Program Files as dir root, dry run | denied, nothing counted | pass |

- [x] **AC-T** `go vet ./... && go test -count=1 ./...` and `go test -count=3 -run 'Clean|Scan|Rule|Junction' ./...` pass for the clean files.

## Out of scope

- Tests that need admin rights, a real Recycle Bin, or real user folders.

## Implementation notes (fill in after the work)

- What changed: tests in `clean_t1_test.go`, `clean_t2_test.go`, `clean_t3_test.go`; helpers in `clean_safe_test.go`.
- How it was verified: 105 cases (42 positive, 63 negative), 3 skipped. Statement coverage of the clean files (clean.go, clean_safe.go, clean_rules.go, clean_recycle.go): 91.3%.
- Known limits: 3 symlink cases skip unless Windows developer mode or admin rights allow `os.Symlink`; the junction cases cover the same code path. The coverage gap is `clEnvNow`/`clElevated` real values, `clRecycle` (real Recycle Bin, opt-in) and the real `cleanCmd`/`scanCmd` bodies (run in a child process, not counted).
