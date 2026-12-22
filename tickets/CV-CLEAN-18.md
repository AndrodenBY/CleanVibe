# CV-CLEAN-18 — Do not delete through a folder that is swapped for a junction during the walk

| Field | Value |
|---|---|
| **Key** | CV-CLEAN-18 |
| **Type** | Bug |
| **Priority** | Highest |
| **Component** | clean |
| **Labels** | safety, windows, tests |
| **Status** | Done |
| **Source** | `docs/audit-2026-12-18.md` C1. Reproduced on 22 Dec 2026. |
| **Depends on** | |
| **Files** | clean_safe.go, clean.go, clean_locked.go, clean_swap_test.go, clean_safe_test.go, clean_locked_test.go, alloc_gate_test.go |
| **Wave** | 4 |

## Problem

**As a** user who runs `clean --yes`, maybe as admin
**I want** deletes to stay inside the cleaned folder, also when another process changes it
**Need to** `clean-no-junction-race`

## Summary

`clOpts.eat` checks that a folder is not a link, then opens it again by path. Another process can swap the folder for a junction between the two steps. The walk then deletes files behind the junction. The deny list does not help, because it sees the path as typed. The risk is highest for the admin rule on `C:\Windows\Temp`, where standard users can create folders.

In a real run, bind each step to the opened folder, not to its path. Go's `os.Root` (standard library) is the first candidate. It may still follow a link that stays inside the root, so check that the opened folder is the one that was listed (`os.SameFile`). The dry run deletes nothing and must keep its speed.

## Acceptance criteria

- [x] **AC1** Given a subfolder that is swapped for a junction after the link check and before its content is listed (`scanCountFn` runs at that point), when a real clean runs, then no file behind the junction is deleted, and the rest of the folder is cleaned.
- [x] **AC2** Given a parent folder that is swapped for a junction after its content is listed and before a file in it is deleted, when a real clean runs, then no file behind the junction is deleted.
- [x] **AC3** Given a rule root that is swapped after the deny check, when a real clean runs, then nothing behind it is deleted.
- [x] **AC4** Given `--recycle`, `--reclaim` or `--on-reboot` and a swapped parent folder, then no file behind the junction is recycled, emptied or queued. If a path-only Windows call leaves a small window, the notes say so.
- [x] **AC5** (negative) Given normal folders, links, read-only files, locked files, recent files, keep entries and paths over 260 characters, then the results and counters are the same as before.
- [x] **AC6** Given a dry run, then the walk count and the limits in `alloc_gate_test.go` do not change.
- [x] **AC-T** Tests cover AC1-AC6 with real junctions in temp folders. The AC1 test fails on the old code (`go test ./...` passes).

## Out of scope

- The owner check of `--on-reboot` (C2), the content of protected folders (C3).
- `orphans --clean` and `move`.

## Implementation notes (fill in after the work)

- What changed:
  - A real run opens the parent folder of each rule path (`os.OpenRoot`) before the deny check. The deny check also runs on the real path of that open folder (`clRootPath`). Windows refuses to rename that parent while it is open.
  - `eat` gets the opened parent folder. Each delete names one child of it (`Root.Remove`). `clOpenDir` opens a subfolder and compares its identity with `os.SameFile`. A dry run still works by path.
  - Both identities come from `Root.Lstat` and `Root.Stat`. `os.Lstat(path)` is not safe here: it loads the file ID later, by path.
  - `--reclaim` opens the file in the opened folder, checks its identity, then empties it.
  - `--on-reboot` refuses a path that no longer leads into the opened folder.
  - `--recycle` compares the folder of each file with the listed one just before the shell call.
  - A replaced folder counts as one error with a message. The rest is cleaned. `clRemove` is gone: `Root.Remove` deletes read-only files.
- How it was verified:
  - `clean_swap_test.go` uses real junctions in temp folders. On the old code the tests for AC1, AC2, AC3, `--recycle` and `--reclaim` fail. The AC5 and AC6 tests pass on the old and the new code with the same numbers.
  - The two direct tests of `locked` (`TestClean_SwapLockedReclaim`, `TestClean_SwapLockedReboot`) need the new signature, so they ran on the new code only.
  - `gofmt -l .`, `go vet ./...`, `go test -short ./...` and all `Clean|Scan|Alloc` tests without `-short` pass. Alloc counts are the same: 1, 2, 2, 4.
  - Real clean of 4000 files in 400 folders, three runs: old 1.3-6.9 s, new 1.1-2.9 s. The PC was busy, so this shows only that there is no large slowdown.
- Known limits:
  - `--recycle`: `SHFileOperation` takes paths only. A swap after the check and during the shell call (up to 300 files) is not seen. Only detected folders in the user's own AppData use this call.
  - `--on-reboot`: Windows stores a path. A swap after the check and before the restart is not seen. This is C2, out of scope.
  - Not tested: the swap for a relative symlink. This account cannot create symlinks, so `TestClean_SwapBeforeListRelativeSymlink` skips. `TestClean_SwapBeforeListRealFolder` tests the same identity check with a real folder.
  - `os.Root` refuses reserved device names. A file or folder named exactly `aux` now stays and counts as an error. The old code deleted such a file on Windows 11. `NUL` stayed before too, but now counts as an error, not as locked.
  - A real run needs read access to the parent folder of a rule path. Without it the path is counted as locked and skipped.
  - A folder that is moved during the clean is still cleaned at its new place, because it is the folder that was listed.
