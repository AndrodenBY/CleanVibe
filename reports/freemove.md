# FreeMove study: how to improve `cleanvibe move`

Source: github.com/imDema/FreeMove (C#, WinForms, GPLv3), shallow clone, read only.
Paths below are inside `FreeMove/FreeMove/`. Do not copy its code (GPL). Copy ideas only.

## 1. How FreeMove works

Flow: `Form1.cs` `Begin()` (line ~101).
1. `PreliminaryCheck` calls `IOHelper.CheckDirectories` (`IO/IOHelper.cs`).
2. `BeginMove` runs `MoveOperation` (`IO/MoveOperation.cs`).
3. `Symlink(destination, source)` creates the link at the old path.
4. Optional: hide the old folder.

Move step (`MoveOperation.Run`):
- Same drive: one `Directory.Move`. This is a rename. It is fast and atomic.
- Different drive: `CopyOperation` (`IO/CopyOperation.cs`), then `Directory.Delete(source, true)`.
- Copy is plain `File.Copy` per file, recursive. It skips files that already exist at the target.
- Progress: it counts files first, then reports "n of N files". The dialog has a Cancel button.

Link step: `IOHelper.MakeLink` calls `CreateSymbolicLink(..., Directory)` from kernel32.
- It is a symlink, not a junction, even though the README says "junction".
- Symlinks need admin or Developer Mode. Junctions need neither.

Checks before the move (`IOHelper.CheckDirectories`):
- Path format regex (`X:\`).
- Blacklist: `C:\Windows`, `System32`, `Config`, `ProgramData`. Exact match only.
- "Safe mode": blocks `Program Files` and `Program Files (x86)` themselves.
- Source exists. Destination does not exist.
- Write test: creates a `deleteme0` file next to the source.
- Symlink test: creates a test symlink to prove the right is there.
- Free space on the target drive versus total source size.
- Optional lock test: opens every file (or only `*.exe`/`*.dll`) with `FileShare.None`. Settings: None / Fast / Full.

Admin: `app.manifest` line 19 sets `requireAdministrator`. UAC always prompts at start.

Errors and undo (`Form1.cs` lines ~121-180):
- Copy failed: ask "undo?". Yes deletes the partial destination.
- Delete of old folder failed: ask "undo?". Yes moves the folder back.
- Cancelled: ask "undo?". Yes deletes the destination.
- Undo is manual and per run. There is no saved record of past moves.

## 2. Known issues and limits (README and GitHub issues)

- #4, #5, #2: moving `Program Files`, `C:\Users`, `ProgramData` breaks Windows. The fix was a blacklist and a warning.
- #13: write-protected or locked files stop the delete step. The author says nothing can be done.
- #11, #1: undo is manual. README: delete the link, move the folder back. Uninstalling leaves an empty folder and a dangling link.
- #16: Chrome update failed after the move. Updaters can replace or check paths.
- #24: the "To" path is the parent folder. Users get this wrong.
- #30: users ask for "link only, no move". Out of scope there.
- #14: no way to merge into an existing folder.
- Not mentioned anywhere but visible in the code: see section 3.

## 3. FreeMove weak points (CleanVibe should not copy these)

- `Form1.cs:111` ignores the result of `Symlink()`. If the link fails, the app is moved and nothing is at the old path.
- Cross-drive copy and delete is not verified. It deletes the source right after the copy.
- `File.Copy` keeps timestamps and attributes but not the ACL of the folder tree. Folder ACLs and timestamps are not copied.
- Delete of the old folder can half-succeed. Then the data is split in two places.
- Admin is required even when a junction would work.
- The blacklist is an exact match. `C:\Windows\Fonts` passes.

## 4. CleanVibe `move` versus FreeMove

Where CleanVibe is safer (`main.go:228-273`):
- It verifies after the copy (`dirSize` compare) before touching the source.
- It renames the source to `.cleanvibe-old` first. This fails fast if a file is in use, and it keeps a full backup until the junction exists.
- It restores the old name if `mklink` fails. FreeMove does not.
- It uses a junction. No admin needed for the link.
- It refuses a source that is already a link, and a prefix match on `WINDIR` and `WindowsApps`.
- It updates `InstallLocation` in the registry.

Where CleanVibe is less safe or less complete:
- No free-space check. Copy can fill the target disk, then it cleans up.
- Verification is only the total size. It does not compare file count, names or hashes.
- `copyTree` uses `os.Create` and `io.Copy`. This loses timestamps, attributes (hidden, read-only), ACLs and owner, and alternate data streams.
- `copyTree` fails on any symlink, junction or special file. It does not skip or recreate them. It also drops hard links by writing two copies.
- It passes paths longer than 260 characters unchanged. Go needs the `\\?\` prefix for them.
- No progress output beyond "copying...". No cancel handling (Ctrl+C leaves a partial `dst`).
- No undo. A crash between rename and junction leaves `src.cleanvibe-old` and no record.
- `mklink` runs through `cmd /c`. Paths with `&` or `%` can be parsed again by cmd.
- The `os.RemoveAll(old)` result is ignored. A locked file there leaves a stale folder silently.
- No same-drive shortcut. A same-volume move should be one `os.Rename`.
- No check that `dst` is not inside `src`.

## 5. Failure cases CleanVibe does not handle yet

| Case | What happens now | Better |
|---|---|---|
| ACLs / owner (Program Files is TrustedInstaller or admin owned) | Copy gets the default ACL of the target parent. Services or the installer may lose access. | Copy the security descriptor (`icacls /save` and `/restore`, or `robocopy /COPYALL`). |
| Timestamps, attributes | Reset to "now". Updaters and caches can think files changed. | Set mtime and attributes after each copy. |
| Hard links | Written twice. Size grows. | Detect link count > 1, recreate with `CreateHardLink`. |
| Alternate data streams | Lost. Downloaded-file "Zone.Identifier" is harmless, others are not. | Use `robocopy` or `BackupRead` APIs. Or warn. |
| Long paths | Error on deep trees (node_modules). | Use `\\?\` paths. |
| Locked files | Rename fails with a generic message. Good, but it does not name the process. | Run Restart Manager (`RmGetList`) to list the blocking apps. |
| Running services | Same rename failure, but the service may restart and lock again. | Detect services whose `ImagePath` is under `src`. Stop and restart them, or refuse. |
| Start Menu shortcuts (.lnk) | They point to `src`, so the junction handles them. Fine. | No change. Optional: rewrite to `dst`. |
| Registry paths other than `InstallLocation` (`DisplayIcon`, `UninstallString`, `App Paths`, service `ImagePath`, file associations) | They keep `src`. They work through the junction, but break if the junction is removed. | Leave them. Print them in a report. |
| Apps that reject reparse points (some installers, UWP, anti-cheat, games with DRM) | Not detected. | Warn. Keep a deny list and the undo command. |
| Cross-volume junction and `InstallLocation` change | `InstallLocation` is changed to `dst`, but `UninstallString` still uses `src`. Mixed state. | Update only if all paths still work, or do not touch the registry. See ranking. |
| Crash or power loss mid-move | Orphan `.cleanvibe-old` and maybe partial `dst`. | Journal file (below). |

## 6. Ranked improvements

1. **Free-space check** before the copy. Cheap. Use `GetDiskFreeSpaceEx`. Compare to `dirSize(src)` plus 5 percent.
2. **Journal and `undo`** (see section 7). The biggest gain over FreeMove.
3. **Better verification**: compare file count, each relative path and size. Optional `--hash` for SHA-256.
4. **Keep metadata**: set mtime and attributes on copy. Copy ACLs with `icacls /save` and `/restore`. Or shell out to `robocopy /E /COPYALL /DCOPY:DAT /R:1 /W:1` and check its exit code (< 8 is success). Robocopy also handles long paths, junctions (`/SL`, `/XJ`) and ADS-free copy. Simplest big win.
5. **Same-volume fast path**: `os.Rename(src, dst)`, then the junction. No copy at all.
6. **Handle Ctrl+C**: catch the signal, remove the partial `dst`, put things back.
7. **Name the blockers**: on rename failure, call Restart Manager and print the process names.
8. **Services check**: read `HKLM\SYSTEM\CurrentControlSet\Services\*\ImagePath` and refuse or warn if any is under `src`.
9. **Progress**: count files first, then print `n/N` and bytes. Print every second, not per file.
10. **Long paths**: prefix `\\?\` in `copyTree`.
11. **Create the junction without `cmd`**: use `DeviceIoControl` with `FSCTL_SET_REPARSE_POINT`, or at least validate paths for `&`, `%`, `"`.
12. **Hard link and reparse handling** in `copyTree`: skip and report instead of failing late.
13. **Do not touch `InstallLocation`** by default. The junction already makes it work. Make `--update-registry` opt-in. Then `undo` is simpler and the state is consistent.
14. **Safety**: also refuse `Program Files` and `Program Files (x86)` themselves, `ProgramData`, `Users`. Use the same `underOrEq` helper.

## 7. `undo` command idea

Goal: `cleanvibe undo <path>` puts an app back. No memory of the user needed.

Journal: `%LOCALAPPDATA%\cleanvibe\moves.json`, one record per move, written step by step:
```
{ "id": "...", "src": "C:\\Program Files\\X", "dst": "D:\\Apps\\X",
  "state": "copied|renamed|linked|done", "regOld": [{"key":"...","name":"InstallLocation","value":"..."}],
  "time": "..." }
```
Steps:
1. Write the record with state `copying` before the first byte is copied.
2. Update the state after each step (`copied`, `renamed`, `linked`, `done`). Flush to disk each time.
3. Delete `.cleanvibe-old` only at the very end. Optional `--keep-backup`.

`undo <src>`:
1. Find the record. Refuse if the process still holds files in `dst` (Restart Manager).
2. Check free space on the source drive.
3. Remove the junction. Use `os.Remove(src)`. Never `RemoveAll`, it follows the link.
4. Copy `dst` back to `src` (same copy code, same verify).
5. Restore saved registry values.
6. Remove `dst`. Mark the record `undone`.

`cleanvibe recover` (or run at the start of every `move`/`undo`): look for records not in `done` or `undone`.
- `copying`: delete `dst`.
- `renamed` and no junction: rename `.cleanvibe-old` back to `src`.
- `linked` and old folder still there: finish the cleanup.

Also add `cleanvibe moves` to list records and show if the junction is still valid. A broken junction (dst missing) is easy to flag.

## 8. Test ideas (small)

- Table test for `underOrEq` and the refuse list.
- Temp dirs: move, check junction, undo, compare trees.
- Kill after each journal state, then run `recover`.
- File with ACL, hidden attribute and old mtime: check they survive.
