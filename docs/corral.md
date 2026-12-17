# corral --scan (CV-CORRAL-1)

`cleanvibe corral --scan` reports loose items in app roots (for example `D:\Apps`) that belong together, and the app they probably belong to. It reads only. It creates, changes and removes nothing, and it writes no index file. 

Roots: the lines of `%APPDATA%\CleanVibe\roots.txt` (same guardrails as `apps --drives`), plus `Apps`, `Games`, `Programs` and `Portable` on every fixed drive that exist.

## What counts as a loose item

Direct children of the root: files with the extension `.exe`, `.dll`, `.pak` or `.asar`, and folders named `bin`, `lib`, `resources`, `locales`, `plugins` or `_internal`. Other files and folders are ignored. A cluster needs 2 or more items (one loose exe is a portable app).

## Grouping, strongest signal first

1. MSI component path of an installed product: the cluster takes the product name (+3).
2. A registry entry whose InstallLocation, uninstaller folder or icon folder is the root owns the root. When no subfolder is immune (Gate 0), the root is that app's own install folder (for example `C:\msys64`). The whole root is skipped: its launcher exes, `uninstall.exe` and one creation burst are not a spill. When at least one subfolder is immune, the root is a container (for example `D:\Apps`) and the installer spilled into it. The root is scanned, and every loose item without an MSI path joins one cluster named after the entry (+3, reason "registry entry <name> claims the root").
3. PE `ProductName` of `.exe` and `.dll` files: one cluster per name (+2). Missing or unreadable version resource: the item goes to the `(unknown)` cluster. The scan goes on.
4. `.pak`, `.asar` and generic folders have no version resource. They join the named cluster with the nearest NTFS creation time (within 5 minutes), else `(unknown)`.

Extra points: generic folders at the root (+1), a loose `unins*.exe` at the root (+1, not for `(unknown)`), all creation times inside 5 minutes (+1). `unins000.dat` is not parsed (D14).

## Sibling immunity (Gate 0)

A subfolder is never clustered when it has its own registry Uninstall hit (or MSI component), a `unins*.exe`, or an exe named like the folder (`X\X.exe`).

## Limits

Creation-time grouping is a heuristic. L9: a root owned by one registry entry is skipped whole only when no subfolder is immune. So an installer that spilled into an owned root with no app folder of its own is still not reported. In a scanned owned root, the owner claims every loose item without an MSI path. This includes the items of a second app that spilled there (its `ProductName` is not used).

# corral --yes and --undo (CV-CORRAL-2)

```
cleanvibe corral --cluster <Name> [--into <Name>] [--root <dir>]          dry run: prints the plan
cleanvibe corral --cluster <Name> [--into <Name>] [--root <dir>] --yes    moves
cleanvibe corral --undo [<id>]                                           moves the items back
```

`--cluster` is the name from `--scan` (`(unknown)` for the unnamed cluster, then `--into` is required). `--into` is the folder name inside the root (default: the cluster name). `--root` limits the work to one root. A cluster name found in more than one root needs `--root`.

**Order.** Checks first (nothing changes if one fails): the root and every item are outside `%WINDIR%` and WindowsApps, no item is a junction or link, no process runs from an item (same check as `move`), no destination exists. Then the lock `cleanvibe.lock` (shared with `move` and `undo`). Then the journal entry is written with every item. Then each item is renamed (same volume, atomic per item) into `<root>\<Name>\`. Then the entry is marked `done`. No junction is left in the root.

**Journal.** `%LOCALAPPDATA%\cleanvibe\corrals.json` (or `CLEANVIBE_HOME`), written with the same atomic writer as `moves.json` (temp file, sync, replace, retry, `.bak`). Each record holds root, name, state (`moving`, `done`, `undone`, `rolledback`) and `from`/`to` of every item, so undo, recovery and a later `--heal` need only the journal.

**Failure.** If one rename fails (for example a locked item), the moved items go back and the record ends `rolledback`. When Restart Manager sees a process that holds the failed item, the error names it as `[PID] name` (only the failed item is asked about, not the whole root). After a crash, the next `corral` or `undo` run finds the `moving` record of a dead process and rolls it back the same way.

**Same name (AC7).** If a spilled folder has the same name as `--into` (for example `plugins\` into `plugins`), the items first go to `<root>\.cleanvibe-corral-<id>\`, then into the new folder. The record stores the staging paths.

**Undo.** Refuses, before moving anything, if an old path exists again or an item is missing. Never overwrites. Removes the target folder only if it is empty and cleanvibe created it.

**MSI-managed apps** are moved too. Afterwards a warning says that the MSI paths still point to the old place in the root. Registry and shortcuts are not changed (CV-CORRAL-3).

Limits: a folder name check is by name only; items on a different volume than the root cannot occur (the target is inside the root).
