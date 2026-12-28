//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"cleanvibe/internal/safefs"

	"golang.org/x/sys/windows"
)

// move copies an app folder, leaves a junction at the old path and records each step
// in the journal. Ctrl+C cancels the copy; once the copy is verified the commit phase
// ignores it.
func move(src, dst string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return moveCtx(ctx, src, dst)
}

// Hooks for tests (production values never change).
var (
	mkJunction  = makeJunction
	removeAllFn = os.RemoveAll
	driveType   = windows.GetDriveType
	fsNameOf    = volumeFSName
)

// volumeFSName returns the file system name (NTFS, exFAT, FAT32...) of the volume that holds p.
// The volume root is found with GetVolumePathName, so a mount-point folder reports its own volume.
func volumeFSName(p string) (string, error) {
	u, err := windows.UTF16PtrFromString(nearestExisting(p))
	if err != nil {
		return "", err
	}
	root := make([]uint16, 1024)
	if err := windows.GetVolumePathName(u, &root[0], uint32(len(root))); err != nil {
		return "", err
	}
	name := make([]uint16, windows.MAX_PATH+1)
	if err := windows.GetVolumeInformation(&root[0], nil, 0, nil, nil, nil, &name[0], uint32(len(name))); err != nil {
		return "", err
	}
	return windows.UTF16ToString(name), nil
}

// sameVolume compares volumes, not drive letters (see move_path.go).
// It is a var so tests can force the copy path (temp folders are all on one drive).
var sameVolume = defaultSameVolume

// pathRules holds the checks that need no disk access except resolving the paths.
// src and dst are made canonical (8.3 names, \\?\ prefix and junctions resolved) before any rule runs.
func pathRules(src, dst string) error {
	if v := filepath.VolumeName(dst); len(v) != 2 || v[1] != ':' { // raw check first: no disk access for UNC paths
		return fmt.Errorf("target must be on a local drive letter, not %q", dst)
	}
	if err := systemPath(src); err != nil { // as typed: also refuses what cannot be resolved (WindowsApps: access denied)
		return err
	}
	src, err := finalPath(src)
	if err != nil {
		return err
	}
	if dst, err = finalPath(dst); err != nil {
		return err
	}
	if filepath.Dir(src) == src {
		return fmt.Errorf("refusing to move a drive root")
	}
	if err := systemPath(src); err != nil {
		return err
	}
	for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"),
		os.Getenv("ProgramData"), os.Getenv("SystemDrive") + `\Users`} {
		if root != `\Users` && strings.EqualFold(src, canonOrRaw(root)) {
			return fmt.Errorf("refusing to move %s itself, move a folder inside it", src)
		}
	}
	if underOrEq(dst, src) {
		return fmt.Errorf("target %s is inside the source", dst)
	}
	if underOrEq(src, dst) {
		return fmt.Errorf("source %s is inside the target", src)
	}
	if v := filepath.VolumeName(dst); len(v) != 2 || v[1] != ':' {
		return fmt.Errorf("target must be on a local drive letter, not %q", dst)
	}
	return nil
}

func preflight(src, dst string) error {
	if st, err := os.Lstat(src); err != nil || !st.IsDir() || st.Mode()&fs.ModeSymlink != 0 || isJunction(src) {
		return fmt.Errorf("%s: not a plain directory (already moved?)", src)
	}
	if exists(dst) {
		return fmt.Errorf("%s already exists", dst)
	}
	if err := pathRules(src, dst); err != nil {
		return err
	}
	p, _ := windows.UTF16PtrFromString(filepath.VolumeName(dst) + `\`) // ignored: path has no NUL, so this cannot fail
	if driveType(p) != windows.DRIVE_FIXED {
		return fmt.Errorf("target drive %s is not a local fixed drive", filepath.VolumeName(dst))
	}
	real, err := finalPath(src)
	if err != nil {
		return err
	}
	// Junctions and robocopy /COPY:DATS need NTFS on the target. Checked before anything is created or journaled.
	fsName, err := fsNameOf(dst)
	if err != nil {
		return fmt.Errorf("cannot read the file system of target %s: %w", filepath.VolumeName(dst), err)
	}
	if !strings.EqualFold(fsName, "NTFS") {
		return fmt.Errorf("target drive %s: NTFS required, got %s", filepath.VolumeName(dst), fsName)
	}
	if jsonMove != nil { // also with --force: then they are warnings too
		jsonMove.block(moveBlockers(real)...)
	}
	return checkMoveable(real)
}

func moveCtx(ctx context.Context, src, dst string) error {
	src, dst = filepath.Clean(src), filepath.Clean(dst)
	unlock, err := acquireLock()
	if err != nil {
		return err
	}
	defer unlock()
	if err := recoverForMove(); err != nil {
		return err
	}
	if err := preflight(src, dst); err != nil {
		return err
	}
	// From here on use the real paths. preflight proved src is a plain folder, so this is not a junction.
	if src, err = finalPath(src); err != nil {
		return err
	}
	if dst, err = finalPath(dst); err != nil {
		return err
	}
	if err := checkNotRunning(src); err != nil {
		return err
	}
	rec := newRecord(src, dst, sameVolume(src, dst))
	rec.KeepBackup = keepBackup
	jsonMove.record(rec)
	if rec.Same {
		fmt.Println("same drive: renaming (no copy)")
		noteNoHash()
		if err := rec.save(); err != nil { // journal first: no record, no move
			return fmt.Errorf("cannot write journal: %w", err)
		}
		return moveSame(rec)
	}
	if err := noLeftover(src); err != nil {
		return err
	}
	size := dirSize(src)
	jsonMove.size(size)
	if linked, extra, unknown := hardLinks(src); linked > 0 || unknown > 0 {
		if linked > 0 {
			fmt.Printf("warning: %d hard-linked files will be copied as full files (+%s extra, links are lost)\n", linked, human(extra))
		}
		if unknown > 0 {
			fmt.Printf("warning: could not check %d files for hard links\n", unknown)
		}
		size += extra
	}
	fmt.Printf("[1/4] checking space: %s needed\n", human(needBytes(size)))
	if err := checkSpace(dst, size); err != nil {
		return err
	}
	rec.Old = src + ".cleanvibe-old"
	if err := rec.save(); err != nil {
		return fmt.Errorf("cannot write journal: %w", err)
	}
	if err := probeRename(src); err != nil { // in-use is found now, not after a long copy
		rec.set(stRolledBack)
		return fmt.Errorf("app is in use, close it and retry: %w%s", err, lockHolders(src)) // CV-MOVE-21
	}
	fmt.Println("[2/4] copying (Ctrl+C cancels)")
	if err := copyVerified(ctx, src, dst); err != nil {
		rec.set(stRolledBack)
		if errors.Is(err, errCancelled) {
			return fmt.Errorf("cancelled, target removed, %s is unchanged", src)
		}
		return err
	}
	rec.set(stCopied)
	fmt.Println("[3/4] switching folders (Ctrl+C ignored from here)")
	if err := os.Rename(src, rec.Old); err != nil { // fails if any file inside is in use
		os.RemoveAll(dst) // ignored: best-effort removal of our own copy, src is untouched
		rec.set(stRolledBack)
		return fmt.Errorf("app is in use, close it and retry: %w", err)
	}
	rec.set(stRenamed)
	if err := mkJunction(src, dst); err != nil {
		if rerr := rollback(rec); rerr != nil { // restores the old folder first, removes the copy only after that
			return fmt.Errorf("junction failed: %v; rollback failed, nothing was deleted (data is in %s and %s): %w", err, rec.Old, dst, rerr)
		}
		rec.set(stRolledBack)
		return fmt.Errorf("junction failed: %w", err)
	}
	rec.set(stLinked)
	fmt.Println("[4/4] cleaning up")
	finishMove(rec)
	fmt.Printf("moved. %s is now a junction to %s\n", src, dst)
	return nil
}

// moveArgs holds the parsed `move` command line.
type moveArgs struct {
	dryRun, force, keepBackup, updateRegistry, verifyHash bool
	pos                                                   []string
}

// parseMoveArgs accepts the move flags in any position. "--" ends the flags; after it every
// argument is a path. Before it, an argument that starts with "-" and is no known flag is an error.
// The caller checks the number of paths.
func parseMoveArgs(a []string) (m moveArgs, err error) {
	for i, s := range a {
		switch {
		case s == "--":
			m.pos = append(m.pos, a[i+1:]...)
			return m, nil
		case s == "--dry-run":
			m.dryRun = true
		case s == "--force":
			m.force = true
		case s == "--keep-backup":
			m.keepBackup = true
		case s == "--update-registry":
			m.updateRegistry = true
		case s == "--verify-hash":
			m.verifyHash = true
		case strings.HasPrefix(s, "-"):
			return m, fmt.Errorf("unknown flag %q for move (put \"--\" before a path that starts with -)", s)
		default:
			m.pos = append(m.pos, s)
		}
	}
	return m, nil
}

// moveDryRun runs the read-only checks of moveCtx and prints the planned steps. It takes no
// lock, does not recover, does not probe, writes no journal record and changes no folder.
func moveDryRun(src, dst string) error {
	src, dst = filepath.Clean(src), filepath.Clean(dst)
	fmt.Println("dry run: nothing is changed")
	rs, err := loadJournal()
	if err != nil {
		return err
	}
	for _, r := range rs {
		if !r.final() {
			fmt.Println("warning: unfinished move records exist, a real run would recover them first")
			break
		}
	}
	if err := preflight(src, dst); err != nil {
		return err
	}
	if src, err = finalPath(src); err != nil {
		return err
	}
	if dst, err = finalPath(dst); err != nil {
		return err
	}
	if err := checkNotRunning(src); err != nil {
		return err
	}
	same := sameVolume(src, dst)
	if jsonMove != nil {
		jsonMove.paths(src, dst)
		jsonMove.Mode = modeName(same)
		jsonMove.size(dirSize(src)) // the text output does not measure a same-drive move
	}
	if !forceMove {
		fmt.Println("blockers: none")
	}
	if h := lockHolders(src); h != "" {
		fmt.Printf("warning: files are in use, a real run would stop:%s\n", h)
	} else {
		fmt.Println("lock holders: none found")
	}
	reg := "record InstallLocation entries (value kept)"
	if updateRegistry {
		reg = "rewrite InstallLocation to " + dst
	}
	if same {
		fmt.Println("mode: rename (same drive, no copy, no extra space)")
		noteNoHash()
		printSteps("  %d. %s\n", "journal record",
			fmt.Sprintf("rename %s -> %s", src, dst), fmt.Sprintf("junction %s -> %s", src, dst), reg)
		return nil
	}
	if err := noLeftover(src); err != nil {
		return err
	}
	size := dirSize(src)
	linked, extra, unknown := hardLinks(src)
	fmt.Printf("hard-link extra: %s (%d hard-linked files", human(extra), linked)
	if unknown > 0 {
		fmt.Printf(", %d not checked", unknown)
	}
	fmt.Println(")")
	size += extra
	fmt.Printf("space needed: %s\n", human(needBytes(size)))
	if err := checkSpace(dst, size); err != nil {
		return err
	}
	old := src + ".cleanvibe-old"
	cleanup := "remove " + old
	if keepBackup {
		cleanup = "keep " + old
	}
	verify := "verify"
	if verifyHash {
		verify = "verify, also the content of every file (SHA-256)"
	}
	fmt.Println("mode: copy (different drive)")
	printSteps("  [%d/4] %s\n", "journal record, rename probe of "+src, fmt.Sprintf("copy %s -> %s and %s", src, dst, verify),
		fmt.Sprintf("rename %s -> %s, junction %s -> %s", src, old, src, dst), reg+", "+cleanup)
	return nil
}

// noLeftover refuses a copy move when the name of its backup folder is taken (CV-MOVE-27).
// The rename after the copy would fail and look like "app is in use".
func noLeftover(src string) error {
	if old := src + ".cleanvibe-old"; exists(old) {
		return fmt.Errorf("%s already exists (a backup of an earlier move?); check it, then rename or remove it and retry; nothing was changed", old)
	}
	return nil
}

// noteNoHash says that --verify-hash has no effect on a same-drive move.
func noteNoHash() {
	if verifyHash {
		fmt.Println("note: --verify-hash: same drive, nothing is copied and no hash is computed")
	}
}

func printSteps(format string, steps ...string) {
	fmt.Println("planned steps:")
	for i, s := range steps {
		fmt.Printf(format, i+1, s)
	}
	if jsonMove != nil {
		jsonMove.Steps = steps
	}
}

// probeSuffix names the folder during the probe. Recovery renames it back (see rollback).
const probeSuffix = ".cleanvibe-probe"

// probeRename renames src away and back at once. A file held open without share-delete
// makes the first rename fail, so the move stops before the copy.
func probeRename(src string) error {
	probe := src + probeSuffix
	if err := os.Rename(src, probe); err != nil {
		return err
	}
	crashAt("probe-renamed") // test hook: crash between the two renames
	if err := os.Rename(probe, src); err != nil {
		return fmt.Errorf("probe rename back failed, the folder is now %s: %w", probe, err)
	}
	return nil
}

// moveSame renames src to dst on one volume and links back.
func moveSame(rec *record) error {
	if err := os.MkdirAll(filepath.Dir(rec.Dst), 0o755); err != nil { // robocopy creates parents; a rename does not
		rec.set(stRolledBack)
		return err
	}
	if err := os.Rename(rec.Src, rec.Dst); err != nil {
		rec.set(stRolledBack)
		return fmt.Errorf("app is in use, close it and retry: %w%s", err, lockHolders(rec.Src))
	}
	if err := mkJunction(rec.Src, rec.Dst); err != nil {
		if rerr := rollback(rec); rerr != nil {
			return fmt.Errorf("junction failed: %v; rollback failed, nothing was deleted (data is in %s): %w", err, rec.Dst, rerr)
		}
		rec.set(stRolledBack)
		return fmt.Errorf("junction failed: %w", err)
	}
	rec.set(stLinked)
	finishMove(rec)
	fmt.Printf("moved. %s is now a junction to %s\n", rec.Src, rec.Dst)
	return nil
}

// updateRegistry is set by `move --update-registry`. Default false: InstallLocation keeps the
// old path and the junction is the single source of truth (recovery of a crashed move does
// not rewrite it either).
var updateRegistry bool

// keepBackup is set by `move --keep-backup`: the .cleanvibe-old folder stays after the move
// (cross-volume only, a same-drive move has no backup). The record stores it, so recovery agrees.
var keepBackup bool

// finishMove records matching registry entries, rewrites them only with updateRegistry,
// removes the backup and marks the record done. It is safe to run twice (used by recovery).
func finishMove(r *record) {
	if found := findInstallLocations(r.Src); len(found) > 0 {
		r.Reg = found
		r.set(r.State) // save old values before any change
		if updateRegistry {
			for _, c := range found {
				if err := setInstallLocation(c, r.Dst); err != nil {
					fmt.Println("warning: could not update registry (run as admin):", err)
				}
			}
		}
	}
	if r.Old != "" && r.KeepBackup {
		fmt.Printf("backup kept: %s (%s). Remove it with: cleanvibe doctor --purge-old --yes (or undo)\n", r.Old, human(dirSize(r.Old)))
	} else if r.Old != "" {
		if err := removeAllFn(r.Old); err != nil {
			fmt.Printf("warning: move done, but the backup %s was not fully removed: %v\n", r.Old, err)
		}
	}
	r.set(stDone)
}

// undoMove puts a finished move back: remove junction, restore folder, restore registry.
func undoMove(path string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return undoMoveCtx(ctx, path)
}

func undoMoveCtx(ctx context.Context, path string) error {
	unlock, err := acquireLock()
	if err != nil {
		return err
	}
	defer unlock()
	src, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	jsonMove.paths(src, "")
	rs, err := loadJournal()
	if err != nil {
		return err
	}
	r, err := newestFor(rs, src)
	if err != nil {
		return err
	}
	jsonMove.record(r)
	if !isJunction(r.Src) {
		if exists(r.Src) && exists(r.Dst) {
			return fmt.Errorf("%s is not a junction (an updater replaced it with a real folder): refusing to overwrite it with the older copy at %s; run cleanvibe doctor", r.Src, r.Dst)
		}
		return fmt.Errorf("%s is not a junction, nothing to undo", r.Src)
	}
	if !exists(r.Dst) {
		return fmt.Errorf("target %s is missing, cannot undo", r.Dst)
	}
	if err := checkJunction(r); err != nil {
		return err
	}
	if err := checkNotRunning(r.Dst); err != nil {
		return err
	}
	if !r.Same { // r.Src is still a junction to the target drive: measure its parent
		if err := checkSpace(filepath.Dir(r.Src), dirSize(r.Dst)); err != nil {
			return err
		}
	}
	if !r.Same {
		if err := killChildrenOnExit(); err != nil {
			return fmt.Errorf("cannot tie robocopy to this process, nothing was changed: %w", err)
		}
	}
	if err := r.setUndo(undoUndoing); err != nil { // journal first: no record, no undo
		return fmt.Errorf("cannot write journal, nothing was changed: %w", err)
	}
	if err := os.Remove(r.Src); err != nil { // junction only, never RemoveAll
		r.set(stDone)
		return fmt.Errorf("cannot remove junction: %w", err)
	}
	crashAt("undo-unlinked")
	relink := func(cause error) error {
		if e := mkJunction(r.Src, r.Dst); e != nil { // the record stays "undoing", so recovery tries again
			return fmt.Errorf("%w (and could not restore the junction: %v; the full copy is %s, run cleanvibe undo to repair)", cause, e, r.Dst)
		}
		r.set(stDone)
		return cause
	}
	if r.Same {
		if err := os.Rename(r.Dst, r.Src); err != nil {
			return relink(err)
		}
	} else {
		fmt.Println("copying back (Ctrl+C cancels)")
		if err := copyVerified(ctx, r.Dst, r.Src); err != nil {
			return relink(err)
		}
		crashAt("undo-copied")
		if err := r.setUndo(undoRestored); err != nil { // never delete Dst while the journal calls it the real copy
			os.RemoveAll(r.Src) // ignored: our own copy, Dst is complete; relink reports a leftover
			return relink(fmt.Errorf("cannot write journal, %s was not removed: %w", r.Dst, err))
		}
		removeUndone(r.Dst)
	}
	crashAt("undo-moved")
	if r.Old != "" && r.KeepBackup && exists(r.Old) { // the target copy was just restored, the older backup is stale
		if err := os.RemoveAll(r.Old); err != nil {
			fmt.Printf("warning: backup %s was not fully removed: %v\n", r.Old, err)
		} else {
			fmt.Printf("removed the kept backup %s (the restored folder is newer)\n", r.Old)
		}
	}
	finishUndo(r)
	return nil
}

// checkJunction refuses an undo when the junction does not lead to the recorded target: the copy there
// may be stale (CV-MOVE-27). Another spelling of the same folder is accepted.
func checkJunction(r *record) error {
	if junctionTo(r.Src, r.Dst) {
		return nil
	}
	t, ok := readJunction(r.Src)
	if !ok {
		return fmt.Errorf("cannot read where the link %s points (recorded target: %s); nothing was changed", r.Src, r.Dst)
	}
	got, gerr := safefs.Opts.FinalPath(`\\?\` + t) // the prefix also opens a target without a drive letter (Volume{...})
	want, werr := safefs.Opts.FinalPath(r.Dst)
	if err := errors.Join(gerr, werr); err != nil {
		return fmt.Errorf("%s points to %s, cannot compare that with the recorded target %s; nothing was changed: %w", r.Src, t, r.Dst, err)
	}
	if !strings.EqualFold(got, want) {
		return fmt.Errorf("%s points to %s, not to the recorded target %s: refusing to restore a copy that may be old; nothing was changed, run cleanvibe doctor", r.Src, t, r.Dst)
	}
	return nil
}

func removeUndone(dst string) {
	if err := os.RemoveAll(dst); err != nil {
		fmt.Printf("warning: %s was not fully removed: %v\n", dst, err)
	}
}

// finishUndo restores the registry and marks the record undone. It is safe to run twice (used by recovery).
func finishUndo(r *record) {
	for _, w := range regRestore(r) {
		fmt.Println("warning: could not restore registry (run as admin):", w)
	}
	r.set(stUndone)
	fmt.Printf("undone. %s is a normal folder again\n", r.Src)
}

var jobLimits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION // package level: its address goes through a uintptr

// killChildrenOnExit puts this process in a job that Windows closes when the process ends, also after
// a kill. Else robocopy goes on alone and writes to the folder that recovery repairs. The job handle
// stays open on purpose: closing it ends this process.
var killChildrenOnExit = sync.OnceValue(func() error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	info := &jobLimits
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(info)), uint32(unsafe.Sizeof(*info))); err != nil {
		return err
	}
	return windows.AssignProcessToJobObject(job, windows.CurrentProcess())
})

// systemPath refuses p when it is under %WINDIR% or WindowsApps (roots resolved the same way).
func systemPath(p string) error {
	for _, bad := range []string{os.Getenv("WINDIR"), `C:\Program Files\WindowsApps`} {
		if bad != "" && underOrEq(p, canonOrRaw(bad)) {
			return fmt.Errorf("refusing to move system path %s", p)
		}
	}
	return nil
}
