# Steam Mover study: how to improve CleanVibe

## 1. What I studied and why

**Steam Mover (Gabriel Zuber) is closed source.** I found no public repo from that author.
`gh search repos "steam mover"` returns only unrelated re-implementations.
So I studied the best open substitutes. I read the code only. I ran nothing from the clones.

| Project | Why | Value |
|---|---|---|
| `robinsiebler/SteamMover` (Python, 3 stars) | Real move + symlink + free-space check | Medium. Small and simple. |
| `0xFEEDC0DE64/SteamMover` (C#) | Steam library discovery | Low. `buttonMove_Click` throws `NotImplementedException`. Only discovery works. |
| Windows `robocopy /?` and `mklink` | Native tools for copy and link | High. This is the standard way to copy with ACLs. |

**Skipped on purpose:** `ChamberBlade/Game-Folder-Symlink-Mover` (62 stars).
It has no source code. The README sells a "free 7 days key" and a download button.
`metadata/` holds a fake "build manifest" log. It looks like a malware lure.
Do not download it. `SymMover` (bhaibhaibhi777) is a 0-star repo with no source.

Clones live in the scratchpad `clones/` folder. They are untrusted. They can be deleted.

## 2. How they work

### robinsiebler/SteamMover
- **Find games.** `games.py:193-208` lists sub-folders of `steamapps\common`.
  A real folder is "local". A symlink is "moved". It does not read Steam manifests.
- **Find Steam.** `util.py:50-65` reads `HKCU\Software\Valve\Steam\SteamPath`.
- **Copy.** `shutil.move(curr, dest)` (`games.py:158`, `main.pyw:337`).
  `shutil.move` on another drive copies, then deletes. It has no verify step.
  It does not keep ACLs. It does not handle long paths.
- **Link.** `os.symlink(dest, curr, True)` (`games.py:163`). This is a directory *symlink*, not a junction.
  It needs admin rights or Developer Mode.
- **Symlink test.** `games.py:138-145` creates `c:\foo_123` to test the right first. Smart idea.
- **Free space.** `main.pyw:188-192` checks free MB on the target. It keeps a 10 MB margin.
  `util.py:35` uses `GetDiskFreeSpace`.
- **Running processes.** None. A locked file makes `shutil.move` fail in the middle.
  The result is a half-moved game.
- **Undo.** `move_to_steam` removes the symlink (`games.py:135-136`) and moves back.
  There is no manifest. It finds "moved" games by checking for a symlink in the Steam folder.
- **UI.** The move runs in a worker thread (`threads.py`). The UI stays alive.

### 0xFEEDC0DE64/SteamMover
- `Form1.cs:33-57` reads `libraryfolders.vdf`. For each library it reads `appmanifest_*.acf`.
- It reads `appid`, `name` and `installdir`. This gives exact names and exact paths.
  Folder-name guessing is not needed.
- A small VDF parser is in `Form1.cs:59-107`. It does not handle `\"` in strings.
- No move, no link, no undo.

### Windows tools (docs, `robocopy /?` on this machine)
- `/E` copies sub-folders, empty ones too. `/COPYALL` is `/COPY:DATSOU` (data, attributes, times, ACL, owner, audit).
- `/DCOPY:DAT` keeps folder times. `/SL` copies symlinks as links. `/XJ` skips junctions.
- `/R:n /W:n` set retry count and wait. The default is 1 million retries at 30 s. Always set them.
- `/MT:n` copies in parallel. `/J` is good for big files. `/B` or `/ZB` copies locked or protected files.
- `/LOG:file` writes a log. `/NP /NFL` cut noise.
- `/MOVE` deletes the source after copy. Avoid it. CleanVibe wants to verify first.
- Exit codes: 0-7 are success (bit flags). 8 or more means a failure.
- `mklink /J` makes a junction. It needs no admin right. It works on local volumes only.

## 3. How to find all install paths of an app

Use these sources together. One source is not enough.
1. **Uninstall keys** (HKLM, WOW6432Node, HKCU). CleanVibe does this.
   `InstallLocation` is often empty. Fall back to the folder of `DisplayIcon`, or `UninstallString`.
2. **App Paths.** `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\<exe>`.
   The default value is the exe path. The `Path` value is the folder.
3. **Start Menu shortcuts.** Read `.lnk` files in `%ProgramData%\Microsoft\Windows\Start Menu\Programs` and the user copy.
   Resolve the target with the `IShellLink` COM object.
4. **Services.** `HKLM\SYSTEM\CurrentControlSet\Services\*\ImagePath`.
   Show a warning if the app has a service. Stop the service before the move.
5. **Launcher manifests.** Steam: `libraryfolders.vdf` plus `appmanifest_*.acf` (see FEEDC0DE).
   Other launchers (Epic `Manifests\*.item`, GOG) store the path in a file or a key too.
6. **Related data folders.** `%LOCALAPPDATA%` and `%APPDATA%` folders with the app name. Offer them as a second move.

## 4. What CleanVibe already does well

`cleanvibe/main.go:228-273`, `move()`:
- Verifies the copy by size before it touches the original (`:249`).
- Renames the old folder first, and rolls back if the junction fails (`:253-262`).
  This is safer than both Python tools.
- Uses a *junction*, so it needs no admin right (`:258`).
- Refuses system paths and drive roots (`:236-243`).
- Updates `InstallLocation` (`:263-269`).

## 5. What CleanVibe can copy

- The symlink-right pre-test idea. For junctions, the better test is "can I write to the target?".
- The free-space check before the move (`robinsiebler main.pyw:188`).
- Reading the Steam registry key and the VDF manifests (FEEDC0DE `Form1.cs:33-57`).
- The "moved" marker: a reparse point in the old place means "already moved".
  CleanVibe already rejects it at `:230`. Use the same test to list moved apps in `apps`.
- The move-back action from `games.py:135`. Make it a real `restore` command.

## 6. Ranked improvements for `apps` and `move`

1. **Free-space check on the target.** Call `GetDiskFreeSpaceEx` on the target drive.
   Need free space >= app size + 5%. Today a full disk fails late, after a long copy.
   *Small change.*
2. **Use `robocopy` instead of `copyTree`.**
   `robocopy src dst /E /COPYALL /DCOPY:DAT /R:1 /W:1 /XJ /NP /NFL /LOG:...`. Treat exit code >= 8 as failure.
   Fixes: lost ACLs, lost timestamps, lost owner (`copyTree` at `:275-303` loses all three).
   Also gives long-path support and locked-file retries. Keep the size check after it.
   `copyTree` also fails on any symlink or junction inside the app (`:285`). `/SL` or `/XJ` handles that.
3. **Detect running processes before the move.** List processes whose exe path is under `src`.
   Use `QueryFullProcessImageName` or `golang.org/x/sys/windows` snapshots.
   Print the names and stop. Today the only signal is a failed rename at `:254`, after the full copy.
   Also check services whose `ImagePath` is under `src`.
4. **Move manifest and `restore` command.** Write `%LOCALAPPDATA%\cleanvibe\moves.json`.
   Store: src, dst, size, time, registry key and the old `InstallLocation`.
   `cleanvibe restore <src>`: remove the junction, robocopy back, restore the registry value.
   `cleanvibe moves` lists them. This also stops the double move of an already-moved app.
5. **Do not delete the old copy at once.** `os.RemoveAll(old)` at `:270` is final.
   Keep `.cleanvibe-old` until the user runs `cleanvibe commit`, or print a note and delete it on the next run.
   This is the cheap safety net before the manifest exists. Costs disk space, so make it a flag.
6. **Better `apps` discovery.** Add App Paths, `DisplayIcon`/`UninstallString` fallback, and Start Menu targets (section 3).
   Show `InstallLocation` empty entries too. Skip entries that are already junctions. Mark them "moved".
   Add Steam libraries via `libraryfolders.vdf` and show game names.
7. **Per-user and shared-path safety.** Warn if the path is `C:\Program Files\Common Files`, the user profile, or holds a service.
   Warn if another app shares the folder. Block paths under `WindowsApps` (already done) and `ProgramData` Windows folders.
8. **Verify with a count and a hash sample, not size alone.**
   Compare file count plus total size. Hash the 20 largest files with SHA-256. Cheap, catches many silent copy errors.
9. **Update more registry data after the move.** Also fix `DisplayIcon`, `UninstallString`, and App Paths if they hold `src`.
   The junction keeps them working. A later junction loss would break them, so the registry should be honest.
10. **Admin and target checks.** Check the target is a local fixed NTFS drive (junctions fail on network and FAT).
    Print a clear error instead of the raw `mklink` text at `:261`.
11. **Dry run.** `move --dry-run` prints size, free space, running processes and the planned steps. No write.
    Matches the `clean` dry-run habit.

Quick win order: 1, 3, 2, 4. These four remove most data-loss risk.

## 7. Caveats

- Steam Mover itself was not read. Its behavior is unknown. Do not claim it works like the clones.
- The Python tools target a 2013 Steam layout. Today Steam can move games itself.
- Junctions cannot link across a network share. Symlinks can, but need admin or Developer Mode.
- I did not run `robocopy` against real data. Flag meanings come from `robocopy /?` only.
