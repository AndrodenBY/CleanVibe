# corral --scan (CV-CORRAL-1)

`cleanvibe corral --scan` reports loose items in app roots (for example `D:\Apps`) that belong together, and the app they probably belong to. It reads only. It creates, changes and removes nothing, and it writes no index file. There is no other mode yet (moving is CV-CORRAL-2).

Roots: the lines of `%APPDATA%\CleanVibe\roots.txt` (same guardrails as `apps --drives`), plus `Apps`, `Games`, `Programs` and `Portable` on every fixed drive that exist.

## What counts as a loose item

Direct children of the root: files with the extension `.exe`, `.dll`, `.pak` or `.asar`, and folders named `bin`, `lib`, `resources`, `locales`, `plugins` or `_internal`. Other files and folders are ignored. A cluster needs 2 or more items (one loose exe is a portable app).

## Grouping, strongest signal first

1. MSI component path of an installed product: the cluster takes the product name (+3).
2. (no longer a grouping signal) A registry entry whose InstallLocation, uninstaller folder or icon folder is the root means the root is that app's own install folder (for example `C:\msys64`). The whole root is skipped: its launcher exes, `uninstall.exe` and one creation burst are not a spill.
3. PE `ProductName` of `.exe` and `.dll` files: one cluster per name (+2). Missing or unreadable version resource: the item goes to the `(unknown)` cluster. The scan goes on.
4. `.pak`, `.asar` and generic folders have no version resource. They join the named cluster with the nearest NTFS creation time (within 5 minutes), else `(unknown)`.

Extra points: generic folders at the root (+1), a loose `unins*.exe` at the root of a root that no registry entry owns (+1), all creation times inside 5 minutes (+1). `unins000.dat` is not parsed (D14).

## Sibling immunity (Gate 0)

A subfolder is never clustered when it has its own registry Uninstall hit (or MSI component), a `unins*.exe`, or an exe named like the folder (`X\X.exe`).

## Limits

Creation-time grouping is a heuristic. A root owned by one registry entry is skipped whole, so a real spill into such a root (an installer that wrote into the app's own folder) is not reported.
