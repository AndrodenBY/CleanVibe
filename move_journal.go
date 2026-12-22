//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// Journal states. done, undone and rolledback are final. A retired record is stored as undone (record.Retired).
const (
	stCopying    = "copying" // before the first byte moves
	stCopied     = "copied"  // copy verified, source untouched
	stRenamed    = "renamed" // source renamed to .cleanvibe-old, no junction yet
	stLinked     = "linked"  // junction exists, cleanup pending
	stDone       = "done"
	stUndone     = "undone"
	stRolledBack = "rolledback"
)

type regChange struct {
	Hive  string // "HKLM" or "HKCU"
	Key   string
	Value string // InstallLocation before the move
}

type record struct {
	ID         string      `json:"id"`
	Src        string      `json:"src"`
	Dst        string      `json:"dst"`
	Old        string      `json:"old,omitempty"` // backup folder (cross-volume only)
	Same       bool        `json:"same,omitempty"`
	KeepBackup bool        `json:"keepBackup,omitempty"` // move --keep-backup: Old stays after done
	State      string      `json:"state"`
	PID        int         `json:"pid"`
	Time       string      `json:"time"`
	Reg        []regChange `json:"reg,omitempty"`
	// Retired (CV-MOVE-23) is the reason doctor --resolve retired a done record. The state is then
	// "undone", so a binary that predates "retired" also reads the record as final and leaves it alone.
	Retired string `json:"retired,omitempty"`
	// Undo (CV-MOVE-25) is the step of a running undo: undoUndoing or undoRestored. The state is then
	// "linked". A binary that predates this field relinks nothing and deletes nothing for such a record,
	// but it would delete Dst for an unknown state.
	Undo string `json:"undo,omitempty"`
}

// Steps of an undo. They tell which tree is the real copy.
const (
	undoUndoing  = "undoing"  // saved before the junction is removed: Dst is the real copy, Src may be partial
	undoRestored = "restored" // saved after the verified copy back (other drive only): Src is the real copy, Dst may be partial
)

// stRetired is the state shown for a record with Retired set. The journal stores it as undone.
const stRetired = "retired"

func (r *record) final() bool {
	return r.State == stDone || r.State == stUndone || r.State == stRolledBack
}

// status is the state to show: "retired" for a retired record, the undo step for a running undo, else State.
func (r *record) status() string {
	if r.Retired != "" {
		return stRetired
	}
	if r.Undo != "" {
		return r.Undo
	}
	return r.State
}

// retire marks a done record as replaced by doctor --resolve and saves it.
func (r *record) retire(reason string) {
	r.Retired = reason
	r.set(stUndone)
}

// journalPath is a var so tests can point it at a temp file.
var journalPath = defaultJournalPath

// defaultJournalPath is the real journal. CLEANVIBE_HOME, when set, replaces %LOCALAPPDATA%\cleanvibe.
func defaultJournalPath() string {
	if h := os.Getenv("CLEANVIBE_HOME"); h != "" {
		return filepath.Join(h, "moves.json")
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "cleanvibe", "moves.json")
}

// parseJournal reads one journal file.
func parseJournal(p string) ([]record, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var rs []record
	if err := json.Unmarshal(b, &rs); err != nil {
		return nil, &damagedError{err}
	}
	return rs, nil
}

type damagedError struct{ error }

func (e *damagedError) Unwrap() error { return e.error }

// loadJournal reads moves.json. When it is empty or invalid and a valid .bak exists, it loads the .bak
// and prints a warning. When both are invalid it returns an error and touches nothing.
func loadJournal() ([]record, error) {
	p := journalPath()
	rs, err := parseJournal(p)
	if err == nil {
		return rs, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	var de *damagedError
	if !errors.As(err, &de) {
		return nil, err // a read error, not a damaged file
	}
	if brs, berr := parseJournal(p + ".bak"); berr == nil {
		fmt.Printf("warning: journal %s is damaged (%v), using the backup %s.bak\n", p, de.error, p)
		return brs, nil
	}
	return nil, fmt.Errorf("journal %s is damaged and has no valid backup: %w", p, de.error)
}

// moveFileEx is a var so tests can inject transient failures.
var moveFileEx = windows.MoveFileEx

const replaceFlags = windows.MOVEFILE_REPLACE_EXISTING | windows.MOVEFILE_WRITE_THROUGH

// replaceRetry replaces dst with src. An antivirus scan may hold the file for a moment:
// 5 attempts about 35 ms apart (about 150 ms) on ACCESS_DENIED or SHARING_VIOLATION.
func replaceRetry(src, dst string) error {
	from, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	for i := 0; ; i++ {
		err = moveFileEx(from, to, replaceFlags)
		if err == nil || i == 4 || !(errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION)) {
			return err
		}
		time.Sleep(35 * time.Millisecond)
	}
}

// WriteJSONAtomic writes data to path: unique temp file in the same folder, fsync, then replace.
// Before the replace, a valid current file is copied to path.bak (the last good generation).
// On any failure the old file is untouched and the temp file is removed.
func WriteJSONAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	removeStaleTmp(path)
	f, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		if old, rerr := os.ReadFile(path); rerr == nil && json.Valid(old) {
			err = os.WriteFile(path+".bak", old, 0o644)
		}
	}
	if err == nil {
		err = replaceRetry(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// removeStaleTmp deletes temp files of a crashed write (older than a minute, so a live writer keeps its file).
func removeStaleTmp(path string) {
	ms, _ := filepath.Glob(path + ".*.tmp")
	if old := path + ".tmp"; exists(old) { // name used before the unique-name change
		ms = append(ms, old)
	}
	for _, m := range ms {
		if fi, err := os.Stat(m); err == nil && time.Since(fi.ModTime()) > time.Minute {
			os.Remove(m)
		}
	}
}

// save writes the record (insert or replace by ID) with WriteJSONAtomic.
func (r *record) save() error {
	rs, err := loadJournal()
	if err != nil {
		return err
	}
	found := false
	for i := range rs {
		if rs[i].ID == r.ID {
			rs[i], found = *r, true
		}
	}
	if !found {
		rs = append(rs, *r)
	}
	b, _ := json.MarshalIndent(rs, "", "  ") // ignored: plain structs, Marshal cannot fail
	return WriteJSONAtomic(journalPath(), b)
}

// set changes the state and saves. A failed save is a warning, not an error:
// the move itself must not stop half way.
func (r *record) set(state string) {
	crashAt("before-" + state) // test hook, see move_testhook.go
	r.State, r.Undo = state, ""
	if err := r.save(); err != nil {
		fmt.Println("warning: could not write journal:", err)
	}
	crashAt("after-" + state)
}

// setUndo saves an undo step. Unlike set it returns the error: undo must not delete anything
// that the journal does not cover.
func (r *record) setUndo(step string) error {
	crashAt("before-" + step)
	r.State, r.Undo, r.PID = stLinked, step, os.Getpid()
	err := r.save()
	crashAt("after-" + step)
	return err
}

// newestFor returns the record that undo and doctor --resolve act on: the newest one for src that is
// done. A newer unfinished record for src is an error, its folders are in an unknown state.
func newestFor(rs []record, src string) (*record, error) {
	var r *record
	for i := range rs {
		if strings.EqualFold(rs[i].Src, src) && (rs[i].State == stDone || !rs[i].final()) {
			r = &rs[i]
		}
	}
	if r == nil {
		return nil, fmt.Errorf("no finished move recorded for %s", src)
	}
	if r.State != stDone {
		return nil, fmt.Errorf("%s has an unfinished record (state %s); nothing was changed, run cleanvibe undo to repair it", r.Src, r.status())
	}
	return r, nil
}

func newRecord(src, dst string, same bool) *record {
	return &record{ID: time.Now().Format("20060102T150405.000"), Src: src, Dst: dst, Same: same,
		State: stCopying, PID: os.Getpid(), Time: time.Now().Format(time.RFC3339)}
}

func pidAlive(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	return windows.GetExitCodeProcess(h, &code) == nil && code == 259 // STILL_ACTIVE
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func isEmptyDir(p string) bool {
	es, err := os.ReadDir(p)
	return err == nil && len(es) == 0
}

// rollback puts the source back for a record that stopped before "done".
func rollback(r *record) error {
	// From "linked" on, finishMove may have started to delete the backup, and the verified copy at Dst is
	// the only complete one. Never restore the backup and delete Dst then (target offline, junction gone).
	if r.State == stLinked && !r.Same {
		return fmt.Errorf("%s is the complete copy and the backup %s may be partly deleted; reconnect %s if it is offline and run cleanvibe undo, else make %s a junction to %s",
			r.Dst, r.Old, r.Dst, r.Src, r.Dst)
	}
	if probe := r.Src + probeSuffix; !exists(r.Src) && exists(probe) { // crash between the two probe renames
		if err := os.Rename(probe, r.Src); err != nil {
			return err
		}
	}
	if (r.State == stRenamed || r.State == stLinked) && isEmptyDir(r.Src) && !isJunction(r.Src) {
		os.Remove(r.Src) // empty dir left by a crash during junction creation
	}
	from := r.Old
	if r.Same {
		from = r.Dst
	}
	if isJunction(r.Src) {
		// A junction left by a crash. Remove the link only (never RemoveAll) and only when the data can be restored.
		if from == "" || !exists(from) {
			return fmt.Errorf("cannot restore %s: %s is missing", r.Src, from)
		}
		if err := os.Remove(r.Src); err != nil {
			return fmt.Errorf("cannot remove junction %s: %w", r.Src, err)
		}
	}
	if !exists(r.Src) {
		if from == "" || !exists(from) {
			return fmt.Errorf("cannot restore %s: %s is missing", r.Src, from)
		}
		if err := os.Rename(from, r.Src); err != nil {
			return err
		}
	}
	if !r.Same {
		if err := os.RemoveAll(r.Dst); err != nil {
			return fmt.Errorf("could not remove %s: %w", r.Dst, err)
		}
	}
	return nil
}

// recoverUndo repairs an undo that stopped half way. A tree is deleted only when the other tree
// provably holds all of its content. When the disk does not match the step, it deletes nothing.
func recoverUndo(r *record) error {
	if !driveOnline(r.Dst) {
		return fmt.Errorf("the drive of %s is offline; reconnect it, then run cleanvibe undo", r.Dst)
	}
	src, dst := plainDir(r.Src), plainDir(r.Dst)
	switch {
	case src && !isEmptyDir(r.Src) && !exists(r.Dst) && (r.Undo == undoRestored || r.Same):
		// Same drive: the rename is done. Other drive: Dst was removed after the verified copy back.
	case r.Undo == undoRestored && src && dst:
		if err := holdsAll(r.Src, r.Dst, false); err != nil {
			return fmt.Errorf("%w; copy what you need from %s to %s, remove %s by hand, then run cleanvibe undo", err, r.Dst, r.Src, r.Dst)
		}
		removeUndone(r.Dst)
	case r.Undo == undoUndoing && dst && junctionTo(r.Src, r.Dst):
		r.set(stDone)
		return nil
	case r.Undo == undoUndoing && dst && (!exists(r.Src) || src && (!r.Same || isEmptyDir(r.Src))):
		if src {
			if err := holdsAll(r.Dst, r.Src, true); err != nil {
				return fmt.Errorf("%w; %s is the full copy and %s is a partial one that changed after the crash; save what you need from %s, remove it by hand, then run cleanvibe undo",
					err, r.Dst, r.Src, r.Src)
			}
			if err := os.RemoveAll(r.Src); err != nil {
				return fmt.Errorf("cannot remove the partial copy %s (%s is the full copy): %w", r.Src, r.Dst, err)
			}
		}
		if err := mkJunction(r.Src, r.Dst); err != nil {
			return fmt.Errorf("cannot restore the junction to the full copy %s: %w", r.Dst, err)
		}
		r.set(stDone)
		fmt.Printf("  %s is a junction to %s again, the undo did not finish; run it again\n", r.Src, r.Dst)
		return nil
	default:
		return fmt.Errorf("the folders do not match step %q: %s is %s, %s is %s; the full copy belongs at %s; fix the folders by hand, then run cleanvibe undo",
			r.Undo, r.Src, kindOf(r.Src), r.Dst, kindOf(r.Dst), map[bool]string{true: r.Src, false: r.Dst}[r.Undo == undoRestored])
	}
	if r.Old != "" && exists(r.Old) { // recovery cannot prove that Src covers the older backup
		fmt.Printf("  backup %s stays, remove it by hand if you do not need it\n", r.Old)
	}
	finishUndo(r)
	return nil
}

func plainDir(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.IsDir() && !isJunction(p)
}

func kindOf(p string) string {
	switch {
	case isJunction(p):
		return "a link"
	case !exists(p):
		return "missing"
	case isEmptyDir(p):
		return "an empty folder"
	}
	return "present"
}

// holdsAll returns nil when no content of tree b is lost if b is deleted and tree a stays.
// bPartial: b is an interrupted copy of a, so a file of b may be a half-written one.
// Otherwise a is the copy in use, so a file of a may differ when it is newer and not half-written.
func holdsAll(a, b string, bPartial bool) error {
	ta, err := listTree(a)
	if err != nil {
		return err
	}
	tb, err := listTree(b)
	if err != nil {
		return err
	}
	for rel, eb := range tb {
		ea, ok := ta[rel]
		pa, pb := filepath.Join(a, rel), filepath.Join(b, rel)
		if !ok || (ea.size < 0) != (eb.size < 0) {
			return fmt.Errorf("%s has no match in %s", pb, a)
		}
		if eb.size < 0 || bPartial && ea == eb {
			continue
		}
		part, whole := pa, pb
		if bPartial {
			part, whole = pb, pa
		}
		equal, partial, err := compareFile(part, whole)
		if err != nil {
			return err
		}
		if !equal && (bPartial && !partial || !bPartial && (partial || ea.mtime <= eb.mtime)) {
			return fmt.Errorf("%s differs from %s", pb, pa)
		}
	}
	return nil
}

// compareFile compares the content of two files. partial means that p can be an interrupted copy of
// whole: not longer, and each byte is equal or zero. Robocopy sets the full size first, so size and
// time do not show an interrupted file (measured: full size, current time, zeros in the rest).
func compareFile(p, whole string) (equal, partial bool, err error) {
	f, err := os.Open(p)
	if err != nil {
		return false, false, err
	}
	defer f.Close()
	g, err := os.Open(whole)
	if err != nil {
		return false, false, err
	}
	defer g.Close()
	equal = true
	x, y := make([]byte, 1<<20), make([]byte, 1<<20)
	for {
		n, ex := io.ReadFull(f, x)
		m, ey := io.ReadFull(g, y)
		for _, e := range []error{ex, ey} {
			if e != nil && e != io.EOF && e != io.ErrUnexpectedEOF {
				return false, false, e
			}
		}
		if n > m {
			return false, false, nil
		}
		if n != m || !bytes.Equal(x[:n], y[:m]) {
			equal = false
			for i, c := range x[:n] {
				if c != 0 && c != y[i] {
					return false, false, nil
				}
			}
		}
		if ex != nil { // end of p
			return equal, true, nil
		}
	}
}

// recoverMoves repairs records left unfinished by a crash. Records of a live process are skipped.
func recoverMoves() error {
	unlock, err := acquireLock()
	if err != nil {
		return err
	}
	defer unlock()
	rs, err := loadJournal()
	if err != nil {
		return err
	}
	for i := range rs {
		r := &rs[i]
		if r.final() || (r.PID != os.Getpid() && pidAlive(r.PID)) {
			continue
		}
		fmt.Printf("recovering unfinished move %s (%s)\n", r.Src, r.status())
		if r.Undo != "" {
			if err := recoverUndo(r); err != nil {
				fmt.Println("  could not recover:", err)
			}
			continue
		}
		// The junction may exist before "linked" was saved (crash in between). Finish when it points at a
		// complete target. The copy is verified from "renamed" on; a same-volume rename is whole at once.
		if isJunction(r.Src) && junctionTo(r.Src, r.Dst) && (r.State == stLinked || r.State == stRenamed || (r.Same && r.State == stCopying)) {
			finishMove(r)
			continue
		}
		if err := rollback(r); err != nil {
			fmt.Println("  could not recover, fix by hand:", err)
			continue
		}
		r.set(stRolledBack)
	}
	if err := recoverCorrals(); err != nil { // corrals share the lock and the recovery trigger
		fmt.Println("warning: corral recovery skipped:", err)
	}
	return nil
}

// undo with no argument repairs unfinished moves and lists the record; with a path it undoes a move.
func undo(args []string) error {
	unlock, err := acquireLock()
	if err != nil {
		return err
	}
	defer unlock()
	if err := recoverMoves(); err != nil {
		return err
	}
	if len(args) == 0 {
		rs, err := loadJournal()
		if err != nil {
			return err
		}
		for _, r := range rs {
			fmt.Printf("%-10s  %s -> %s\n", r.status(), r.Src, r.Dst)
		}
		return nil
	}
	if len(args) != 1 {
		return fmt.Errorf("usage: cleanvibe undo [<path>]")
	}
	return undoMove(args[0])
}
