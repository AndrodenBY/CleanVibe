//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
}

// stRetired is the state shown for a record with Retired set. The journal stores it as undone.
const stRetired = "retired"

func (r *record) final() bool {
	return r.State == stDone || r.State == stUndone || r.State == stRolledBack
}

// status is the state to show: "retired" for a retired record, else State.
func (r *record) status() string {
	if r.Retired != "" {
		return stRetired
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
	r.State = state
	if err := r.save(); err != nil {
		fmt.Println("warning: could not write journal:", err)
	}
	crashAt("after-" + state)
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
		fmt.Printf("recovering unfinished move %s (%s)\n", r.Src, r.State)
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
