//go:build windows

package safefs

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
)

// DefaultJournalPath is the real journal. CLEANVIBE_HOME, when set, replaces %LOCALAPPDATA%\cleanvibe.
func DefaultJournalPath() string {
	if h := os.Getenv("CLEANVIBE_HOME"); h != "" {
		return filepath.Join(h, "moves.json")
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "cleanvibe", "moves.json")
}

// ParseJournal reads one journal file with records of type T.
func ParseJournal[T any](p string) ([]T, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var rs []T
	if err := json.Unmarshal(b, &rs); err != nil {
		return nil, &DamagedError{err}
	}
	return rs, nil
}

// DamagedError: the journal file is there, but it is not valid JSON.
type DamagedError struct{ Err error }

func (e *DamagedError) Error() string { return e.Err.Error() }
func (e *DamagedError) Unwrap() error { return e.Err }

// LoadJournal reads the journal p. When it is empty or invalid and a valid .bak exists, it loads the .bak
// and prints a warning. When both are invalid it returns an error and touches nothing.
func LoadJournal[T any](p string) ([]T, error) {
	rs, err := ParseJournal[T](p)
	if err == nil {
		return rs, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	var de *DamagedError
	if !errors.As(err, &de) {
		return nil, err // a read error, not a damaged file
	}
	if brs, berr := ParseJournal[T](p + ".bak"); berr == nil {
		fmt.Printf("warning: journal %s is damaged (%v), using the backup %s.bak\n", p, de.Err, p)
		return brs, nil
	}
	return nil, fmt.Errorf("journal %s is damaged and has no valid backup: %w", p, de.Err)
}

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
		err = Opts.MoveFileEx(from, to, replaceFlags)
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
	old := path + ".tmp"
	if _, err := os.Lstat(old); err == nil { // name used before the unique-name change
		ms = append(ms, old)
	}
	for _, m := range ms {
		if fi, err := os.Stat(m); err == nil && time.Since(fi.ModTime()) > time.Minute {
			os.Remove(m)
		}
	}
}
