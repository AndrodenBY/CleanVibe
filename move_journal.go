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

// Journal states. done, undone and rolledback are final.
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
	ID    string      `json:"id"`
	Src   string      `json:"src"`
	Dst   string      `json:"dst"`
	Old   string      `json:"old,omitempty"` // backup folder (cross-volume only)
	Same  bool        `json:"same,omitempty"`
	State string      `json:"state"`
	PID   int         `json:"pid"`
	Time  string      `json:"time"`
	Reg   []regChange `json:"reg,omitempty"`
}

func (r *record) final() bool {
	return r.State == stDone || r.State == stUndone || r.State == stRolledBack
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

func loadJournal() ([]record, error) {
	b, err := os.ReadFile(journalPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rs []record
	if err := json.Unmarshal(b, &rs); err != nil {
		return nil, fmt.Errorf("journal %s is damaged: %w", journalPath(), err)
	}
	return rs, nil
}

// save writes the record (insert or replace by ID): temp file, fsync, rename.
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
	p := journalPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.Create(p + ".tmp")
	if err != nil {
		return err
	}
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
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
			fmt.Printf("%-10s  %s -> %s\n", r.State, r.Src, r.Dst)
		}
		return nil
	}
	if len(args) != 1 {
		return fmt.Errorf("usage: cleanvibe undo [<path>]")
	}
	return undoMove(args[0])
}
