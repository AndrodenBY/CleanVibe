# How `move` works

```text
cleanvibe move [--dry-run] [--update-registry] [--force] [--keep-backup] [--verify-hash] [--json] [--] <appdir> <newdir>
cleanvibe undo [--json] [<appdir>]
```

Both commands act at once. They have no `--yes`. `move` has `--dry-run`. `undo` has no dry run.

`move` moves an app folder to a new place and leaves a **junction** (a folder link) at the old path. Programs that use the old path still work.

## Checks before anything changes

1. Repair unfinished moves from earlier runs (see "Recovery").
2. The source must be a plain folder. A junction, symlink or file is refused ("already moved?").
3. The target must not exist.
4. Path rules refuse: a drive root, `%WINDIR%`, `C:\Program Files\WindowsApps`, `Program Files`, `Program Files (x86)`, `ProgramData` or `C:\Users` themselves, a target inside the source, a source inside the target, a target that has no drive letter (for example a network path). CleanVibe first resolves both paths to their real form (8.3 short names and junctions in a parent folder), so `C:\PROGRA~1` is refused like `C:\Program Files`. A target must start with a drive letter as you type it, so a target with a `\\?\` prefix is refused. If a path cannot be resolved (access denied), the move is refused. A system path as typed is refused even when it cannot be resolved.
5. The target drive must be a local fixed drive. "Same drive" means the same volume: a target under a mount-point folder of another volume uses the copy path and its free-space check.
5a. The target volume must be NTFS (checked with `GetVolumeInformation` on the target volume root, case-insensitive). `exFAT`, `FAT32` and `ReFS` are refused with `NTFS required, got <name>`: robocopy `/COPY:DATS` needs NTFS security descriptors and the junction needs reparse points. If the query fails (unplugged drive), the move is refused with the Windows error. Nothing is copied, created or journaled. There is no extra rule for non-admin moves from `Program Files`: Windows ACLs decide.
6. Moveability blockers (CV-MOVE-13, read-only, also when nothing runs). The move is refused, and each reason is named, when the folder holds: a `.sys` file; `AppxManifest.xml` or `AppxBlockMap.xml`; a folder or `.exe` named like EasyAntiCheat, BattlEye or Vanguard; or when a service with `Start` 0-2 (boot, system, auto) has its `ImagePath` inside it, even if stopped. A manual-start (3) or disabled (4) service is no blocker. `move --force` prints each blocker as a warning and moves anyway, with one exception: a boot (0) or system (1) service with its `ImagePath` inside the folder always refuses, because early boot cannot follow a junction to another drive. The driver `ImagePath` forms `\SystemRoot\...`, `System32\drivers\...` (relative to the Windows folder), `\??\D:\...` and quoted paths map to the real path. Not checked: the "target parent writable by non-admin" warning of the ticket (dropped, see audit plan Q3).
7. No program may run from the source folder. CleanVibe checks running processes (exe and loaded modules) and running services whose `ImagePath` is inside it. It lists the blockers and stops.
8. Different drive only: `<appdir>.cleanvibe-old` must not exist. It is a backup of an earlier move. The message names it.

## Flags and dry run

The flags `--dry-run`, `--force`, `--update-registry`, `--keep-backup`, `--verify-hash` and `--json` can go before, between or after the two paths. `--` ends the flags: every argument after it is a path. Before `--`, an argument that starts with `-` and is no known flag stops the command with "unknown flag" (exit 2). A wrong number of paths prints the usage (exit 2).

`move --dry-run` runs the read-only checks and prints the plan. It does not take the lock, does not repair unfinished moves, does not probe the rename and writes no journal record. It copies, renames and links nothing. It:

1. Warns "unfinished move records exist, a real run would recover them first" when the journal holds a record that is not final.
2. Runs checks 2 to 8 above. A refusal prints the same message as a real run and exits 1.
3. Prints the Restart Manager lock holders of the source (read only), or "lock holders: none found".
4. Prints the mode: rename on the same drive, copy otherwise. For a copy it prints the hard-link extra and the space needed, and checks the free space.
5. Prints the four planned steps with the paths, then exits 0.

## Same drive

The journal gets a record first. Then:

1. Create the parent of the target.
2. Rename the source to the target. No data is copied.
3. Create a junction at the old path.
4. Record the registry entries (rewrite them only with `--update-registry`) and finish.

If the rename fails (a file is in use), the move is marked `rolledback`. If the junction fails, the folder is renamed back.

## Different drive

| Step | What happens | Journal state after |
|---|---|---|
| 1 | Check free space: size of the source plus 5 percent must fit on the target drive. | `copying` |
| 1b | Probe: rename the source to `<appdir>.cleanvibe-probe` and back at once. If the first rename fails (a file is in use), the move stops here with "app is in use", before any copy. | `copying` |
| 2 | Copy with `robocopy /E /COPYALL /DCOPY:DAT /R:1 /W:1 /XJ /NP /NFL /NDL`. Without admin rights `/COPY:DATS` is used and a note is printed. A progress line prints about every few seconds. Ctrl+C cancels. | `copying` |
| 2b | Verify: the relative paths, file sizes and file modification times (second resolution, folder times ignored) of source and target must be equal. The names and sizes of the alternate data streams must be equal too. A source that contains a link is refused before the copy, because `/XJ` would skip it. On a mismatch the partial target is removed. | `copying` |
| 2c | Only with `--verify-hash`: compare the SHA-256 of every file in source and target (see "Content check"). Ctrl+C cancels. | `copied` |
| 3 | Rename the source to `<appdir>.cleanvibe-old`. This fails if any file inside is in use. Ctrl+C is ignored from here. | `renamed` |
| 3b | Create a junction at the old path that points to the target. | `linked` |
| 4 | Registry: for each uninstall entry whose `InstallLocation` is the old path, save the entry and its old value in the journal. By default the value is not changed, the junction is the single source of truth. With `move --update-registry` the new path is written as well. Then delete the `.cleanvibe-old` backup. | `done` |

The backup of the original data stays until the last step. A failure before step 4 leaves the original folder in place or restores it.

Robocopy exit codes 0 to 3 count as success (nothing copied, files copied, extra files). Code 4 (mismatches) and 8 or higher are a failure.

## The journal

File: `%LOCALAPPDATA%\cleanvibe\moves.json`. If `CLEANVIBE_HOME` is set, the file is `%CLEANVIBE_HOME%\moves.json`. Each move is one record with source, target, backup path, state, process id, time and saved registry values. It is written by one shared helper, `WriteJSONAtomic` in `internal/safefs` (also used for `corrals.json`): a unique temp file in the same folder, `Sync`, then `MoveFileEx` with `REPLACE_EXISTING|WRITE_THROUGH`. If an antivirus scan holds the file, the replace is tried 5 times over about 150 ms (on access denied or sharing violation). On failure the old file stays and the temp file is removed. Before each replace, a valid current file is copied to `moves.json.bak`. If `moves.json` is empty or damaged and the `.bak` is valid, CleanVibe prints a warning and uses the `.bak`. If both are damaged, `move` and `undo` stop with a clear message and change neither file. Stale temp files (older than one minute) are removed at the next write and are never read as the journal. If CleanVibe cannot write the journal before the move, the move does not start.

States: `copying`, `copied`, `renamed`, `linked`, `done`, `undone`, `rolledback`. The last three are final. A record retired by `doctor --resolve` is stored as `undone` with a `retired` reason (see Doctor).

During an undo the stored state is `linked`, and the field `undo` holds the step:

| Step | Real copy | Meaning |
|---|---|---|
| `undoing` | The target | Saved before the junction is removed. The folder at the old path can be incomplete. |
| `restored` | The old path | Saved after the copy back is verified (different drive only). The rest of the target can be incomplete. |

`undo` and `doctor` show the step in place of `linked`. An older CleanVibe version sees only `linked`.

## Failures and recovery

| Event | Folders after the event | What to do |
|---|---|---|
| App or service is running | Nothing changed | Close the app, stop the service, run again. |
| Not enough space | Nothing changed | Free space on the target drive or choose another drive. |
| Source contains a junction or symlink | Nothing changed | Move the link target by hand, or remove the link. |
| Robocopy fails, or verify finds a difference | Partial target removed, source untouched, state `rolledback` | Read the printed robocopy lines and retry. |
| Ctrl+C during the copy | Target removed, source untouched | None. |
| Probe rename fails ("app is in use") | Nothing copied, source untouched, state `rolledback` | Close the program that holds a file open and retry. The message lists `[PID] name (service)` of holders when Windows Restart Manager can name them (checked only after the probe fails, up to 512 `.exe/.dll/.ocx/.cpl` files, never closes anything). A folder held as a working directory is not listed. |
| Rename fails ("app is in use") | Target removed, source untouched | Close the program that holds a file open and retry. |
| Junction fails | Source renamed back, target removed | Check the rights on the parent folder and retry. |
| Registry update fails (only with `--update-registry`) | Move is complete, a warning prints | Run as admin and use `undo` then `move --update-registry` again, or edit `InstallLocation` by hand. |
| Backup not fully removed | Move is complete, a warning prints | Delete `<appdir>.cleanvibe-old` by hand. |
| Crash or power loss | Depends on the state | Run `cleanvibe undo` with no argument (or any `move`). It repairs: state `linked` with a junction to a present target is finished. A move to another drive in state `linked` is never rolled back, because the backup may be partly deleted. When the target is offline or the junction is gone, the record stays unfinished and recovery prints what to do (reconnect the drive and run `undo` again). An earlier state is rolled back (a half probe is renamed back first). If it cannot, it prints what to fix by hand. |
| Undo: target missing, no junction, junction to another folder, app running, not enough space | Nothing changed | Fix the cause. `undo` refuses with a message. |
| Ctrl+C or a copy error during an undo | The partial copy is removed, the junction is created again, state `done` | Run the undo again. |
| Crash during an undo | Depends on the step | Run `cleanvibe undo`. Before the copy back is verified, recovery removes the partial copy, creates the junction again and sets the record to `done`. Then run the undo again. After it, recovery removes the rest of the target and sets `undone`. If a folder holds something that the other one lacks, or the drive is offline, recovery deletes nothing and prints what to do. |

## Undo

`cleanvibe undo <appdir>` works for a `done` record. It:

1. Checks that the old path is a junction to the recorded target, the target exists, nothing runs from the target and (different drive) the old drive has space. If the junction points to another folder, the recorded target can be an old copy, so `undo` refuses. Another spelling of the same folder is accepted.
2. Writes the step `undoing` to the journal. If that fails, nothing changes.
3. Removes the junction only (never the target).
4. Same drive: renames the target back. Different drive: copies back with the same verified copy, writes the step `restored`, then removes the target.
5. Restores the registry values, but only where the value still equals the target path. Records made without `--update-registry` have nothing to restore. Records made by older versions (value rewritten) still restore.

If the rename or the copy back fails after the junction was removed, CleanVibe creates the junction again.

`undo` with no argument repairs unfinished moves and lists the journal. `undo <appdir>` repairs unfinished moves first. It refuses when the newest record of `<appdir>` is still unfinished after that.

A backup kept with `move --keep-backup` is removed by undo after the copy back succeeded (the restored folder is newer). Undo prints that it did.

## What can break after a successful move

- **Services.** A service whose `ImagePath` points into the folder keeps the old path. The junction makes it work. If Windows starts the service before the drive is ready, it fails. `move` refuses while such a service runs. It does not edit service paths.
- **Hard links.** Robocopy copies a hard link as a normal file. Links between files are lost. `move` counts hard-linked files before the copy, prints the extra size, adds it to the space check and continues (it never refuses). Files it cannot open are counted as unknown.
- **Alternate data streams.** Robocopy copies them. Verify compares the stream names and sizes of each file, not their content (also with `--verify-hash`). Streams on folders are not compared.
- **ACLs and owner.** DACL, attributes and times are copied. Owner and audit entries are copied only when you run as admin.
- **Apps that check their own path.** Some apps read the real path (not the junction) and compare it with a stored value. Some licence checks and updaters do this. Use `undo` if the app complains.
- **Other registry keys.** By default no registry value is changed. With `--update-registry` only `InstallLocation` of uninstall entries is changed. Shortcuts, App Paths, file associations and `Run` keys keep the old path and rely on the junction.
- **Drive removed or offline.** If the target drive is missing, the junction is broken and the app does not start.
- **Installers and updaters.** An update can replace the junction with a real folder. Check the old path after a big update.
- **Backups and antivirus.** Some tools follow the junction and count the data twice.

## Do not

- Do not move a folder while the app runs.
- Do not delete the target folder. The old path depends on it.
- Do not move system folders. CleanVibe refuses the obvious ones, not all.

## Single-instance lock

`move`, `undo`, the crash recovery, `clean --yes`, `orphans --clean --yes`, `corral --cluster --yes`, `corral --heal`, `corral --undo`, `doctor --purge-old --yes` and `doctor --resolve --yes` take an exclusive `LockFileEx` lock on `cleanvibe.lock`, in the same folder as the journal. A second run stops at once with "another cleanvibe move or undo is running" and exit code 1. It does not read or write the journal. Windows frees the lock when the process ends, so a killed run never leaves it stuck. The next run gets the lock and recovers the record. The PID check in recovery stays as a second guard. `apps`, `scan`, `rules`, `inspect`, `report`, plain `doctor`, `corral --scan` and all dry runs (`move --dry-run`, and `clean`, `orphans`, `corral --cluster` and `doctor` without `--yes`) take no lock and never start a recovery.

A long move therefore makes `clean --yes` and `orphans --clean --yes` fail fast with the same message and exit code 1. They delete nothing in that case. Run them again after the move ends. A second `clean --yes` in another window fails the same way.

## Content check

`cleanvibe move --verify-hash <appdir> <newdir>` reads every file in the source and in the target after the copy, computes a SHA-256 hash of each and compares them. The source is renamed only when all are equal. The check is off by default, because it reads all the data twice. Without it, a copy with the same name, size and time but other bytes passes.

- All files are equal: `content verified: SHA-256 of <n> files is equal` prints and the move goes on.
- A file differs, or cannot be read in the source or in the target: the message names it, the target is removed, the source is untouched, the state is `rolledback`. After 5 problems no more files are read.
- Ctrl+C during the check has the same result as Ctrl+C during the copy.
- On the same drive nothing is copied. The move prints a note and computes no hash.
- With `--dry-run` the copy step in the plan names the content check. No file is hashed.

Limits: the content of alternate data streams is not hashed (their names and sizes are compared). Windows can serve the reads from its file cache, so the check proves what Windows returns after the copy, not what a failing disk holds later. `undo` copies back without the content check.

## Keeping the backup

By default the `.cleanvibe-old` backup is removed once the junction exists, because a move exists to free space. `cleanvibe move --keep-backup <appdir> <newdir>` keeps it, stores `keepBackup` in the record and prints its size. It only applies to a move to another drive (a same-drive move makes no backup). Remove the backup later with `cleanvibe doctor --purge-old --yes`, or run `undo`, which removes it too.

## Doctor

`cleanvibe doctor [--purge-old [--yes]] [--json]` checks every `done` move in `moves.json` against the disk, and every `done` corral in `corrals.json` (same folder). It reads only and takes no lock. It prints one line per record. It exits 1 when there is a problem, 0 otherwise.

| Finding | Meaning |
|---|---|
| `OK` | Junction points to the target and the target exists. |
| `TARGET_OFFLINE` | The drive of the target is not present (for example an unplugged disk). Checked first, so it is never reported as dangling. |
| `DANGLING_JUNCTION` | The target folder is gone and its drive is online. |
| `CLOBBERED_BY_UPDATER` | An updater replaced the junction with a real folder and the target copy still exists. Both sizes print. `undo` refuses to overwrite the newer folder. Fix it with `doctor --resolve` (below). |
| `JUNCTION_ELSEWHERE` | The source is a junction to another place. |
| `SOURCE_MISSING` | Nothing at the source path. |
| `LEFTOVER_OLD` | A `.cleanvibe-old` backup of a `done` move is still on disk. |
| `KEPT_BACKUP` | A backup kept on purpose with `move --keep-backup`. Its size prints. It is not a problem: doctor still prints `OK` for the record and exits 0. Remove it with `doctor --purge-old --yes`. |
| `UNFINISHED` | A record is not final. Run `cleanvibe undo`. |
| `CORRAL_ITEMS` | Items of a `done` corral are missing at the new path (or moved back). The item list prints. Nothing is changed. |

A damaged `moves.json` or `corrals.json` stops doctor with a message and exit 1. It does not use the `.bak` and changes nothing.

`--purge-old` lists leftover `.cleanvibe-old` folders. Without `--yes` it only prints "would remove". With `--yes` it takes the lock and removes them, but only for records in state `done` that have no other finding. When the record also has a finding such as `TARGET_OFFLINE` or `DANGLING_JUNCTION`, the backup may be the only good copy, so it is kept and the line says so. A backup of an unfinished record is kept. `clean --reclaim` is unchanged.

### Resolve CLOBBERED_BY_UPDATER

`cleanvibe doctor --resolve <appdir> --keep-c|--re-move [--force] [--yes] [--json]` acts on the newest `done` record of `<appdir>`, and only when its diagnosis is `CLOBBERED_BY_UPDATER`. Any other diagnosis refuses and prints it. Without `--yes` it prints the plan and changes nothing. With `--yes` it takes the lock.

First it lists the files that exist only in the target copy (relative paths, case ignored). Files under `cache`, `logs`, `temp` or `crashpad` folders and `*.log` files do not count. If others remain, it refuses, prints up to 20 of them and changes nothing. It also refuses when a file in the target looks better than the same file at `<appdir>`: another size and not older, newer, or the file at `<appdir>` is half-written. `--force` goes on and loses these files.

- `--keep-c`: removes the target copy. The record becomes `retired` (reason `clobbered-kept-c`). A kept `.cleanvibe-old` backup stays on disk and is no longer tracked.
- `--re-move`: renames the target to `<target>.cleanvibe-stale`, then runs a normal move of `<appdir>` to the target. On success it removes the stale folder and the old record becomes `retired` (reason `clobbered-re-moved`). The new move has its own record. On failure it renames the stale folder back and the old record stays `done`. It refuses when `<target>.cleanvibe-stale` or `<appdir>.cleanvibe-old` already exists.

Both modes first set `InstallLocation` back from the target to `<appdir>` (as `undo` does), because the app lives at `<appdir>` again.

A retired record is stored as state `undone` with a `retired` field, so a CleanVibe version without `retired` also reads it as final. `undo` lists it as `retired`. `doctor` skips it, like `undone`.

If a `--re-move` stops half way (crash, power loss), recovery rolls the new move back and `doctor` reports `DANGLING_JUNCTION` with the name of the `.cleanvibe-stale` folder to rename back.

## JSON output

`move`, `undo` and `doctor` take `--json`. Stdout then holds exactly one JSON value. The normal text goes to stderr. The exit code is the same as without `--json`. `--json` does not make a command read-only: `move --json` moves.

| Command | JSON value |
|---|---|
| `move`, `undo <appdir>`, `doctor --resolve` | One object: `source`, `target`, `state`, `dry_run`, `mode` (`rename` or `copy`), `size`, `needed`, `free`, `blockers`, `warnings`, `steps`, `error`. The fields `dry_run`, `blockers` and `warnings` are always present. The others are present when they are known. |
| `undo` without a path | An array of `{id, source, target, state, time, warnings}`. An empty journal gives `[]`. It still repairs unfinished moves first. On a failure it prints an object with `error`. |
| `doctor` | One object: `findings` (a list of `kind`, `source`, `target`, `message`), `would_remove`, `removed`, `warnings`, `error`. Healthy moves are not listed. When there is a problem, `error` is set and the exit code is 1. |

A dry run of a move:

```text
> cleanvibe move --dry-run --json C:\Apps\MyApp D:\Apps\MyApp
```
