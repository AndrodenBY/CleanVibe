//go:build windows

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var errCancelled = errors.New("cancelled")

// progressEvery is the delay between progress lines (a var so tests can shorten it).
var progressEvery = time.Second

// robocopyOK: only 0-3 are success (bit 1 copied files, bit 2 extra files).
// Bit 4 means mismatches, bit 8 and above mean failures.
func robocopyOK(code int) bool { return code >= 0 && code <= 3 }

func elevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

// robocopyArgs builds the argument list. /COPYALL needs admin (audit info);
// without it, copy data, attributes, times and the DACL (/COPY:DATS).
func robocopyArgs(src, dst string, admin bool) []string {
	cp := "/COPYALL"
	if !admin {
		cp = "/COPY:DATS"
	}
	return []string{src, dst, "/E", cp, "/DCOPY:DAT", "/R:1", "/W:1", "/XJ", "/NP", "/NFL", "/NDL"}
}

// copyTree copies src to dst with robocopy and prints a progress line every progressEvery.
// total is the expected size in bytes. On cancel it kills robocopy and returns errCancelled.
func copyTree(ctx context.Context, src, dst string, total int64) error {
	admin := elevated()
	if !admin {
		fmt.Println("note: not running as admin, owner and audit info are not copied (ACLs are)")
	}
	cmd := exec.CommandContext(ctx, "robocopy", robocopyArgs(src, dst, admin)...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		if ctx.Err() != nil {
			return errCancelled
		}
		return fmt.Errorf("robocopy: %w", err)
	}
	if startHook != nil {
		startHook()
	}
	done := make(chan struct{})
	t := time.NewTicker(progressEvery)
	defer t.Stop()
	go reportProgress(done, t.C, dst, total, func(s string) { fmt.Println(s) })
	err := cmd.Wait()
	close(done)
	if ctx.Err() != nil {
		return errCancelled
	}
	var ee *exec.ExitError
	if err != nil && (!errors.As(err, &ee) || !robocopyOK(ee.ExitCode())) {
		return fmt.Errorf("robocopy failed (%v):\n%s", err, tail(out.String(), 15))
	}
	return nil
}

// startHook runs right after robocopy started (tests use it to cancel at a known point).
var startHook func()

// verifyFn is a var so tests can inject a verification failure.
var verifyFn = verifyCopy

// copyTreeFn is a var so tests can replace robocopy with a copy that damages a file.
var copyTreeFn = copyTree

// verifyHash is set by `move --verify-hash`: compare the content of every file after the copy.
var verifyHash bool

// progressLine formats one progress line; the percent never passes 100.
func progressLine(n, total int64) string {
	pct := 100
	if total > 0 {
		pct = int(min(100, n*100/total))
	}
	return fmt.Sprintf("  copied %s of %s (%d%%)", human(n), human(total), pct)
}

// reportProgress writes a line per tick until done is closed.
func reportProgress(done <-chan struct{}, tick <-chan time.Time, dst string, total int64, out func(string)) {
	for {
		select {
		case <-done:
			return
		case <-tick:
			out(progressLine(dirSize(dst), total))
		}
	}
}

func tail(s string, n int) string {
	l := strings.Split(strings.TrimSpace(s), "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, "\n")
}

// treeEntry is one listed item. Folders have size -1 and mtime 0 (folder times are not compared).
// streams lists a file's alternate data streams as "name:size" (robocopy copies them).
type treeEntry struct {
	size, mtime int64
	streams     string
}

var (
	procFindFirstStream = windows.NewLazySystemDLL("kernel32.dll").NewProc("FindFirstStreamW")
	procFindNextStream  = windows.NewLazySystemDLL("kernel32.dll").NewProc("FindNextStreamW")
)

// fileStreams returns the alternate data streams of file p, sorted, as "name:size" joined by ";".
// ponytail: files only; streams on folders are not compared.
func fileStreams(p string) (string, error) {
	if len(p) >= 260 && !strings.HasPrefix(p, `\\`) { // ponytail: drive paths only; long UNC paths are not prefixed
		p = `\\?\` + p
	}
	u, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return "", err
	}
	var d struct {
		size int64
		name [windows.MAX_PATH + 36]uint16
	}
	h, _, e := procFindFirstStream.Call(uintptr(unsafe.Pointer(u)), 0, uintptr(unsafe.Pointer(&d)), 0)
	if windows.Handle(h) == windows.InvalidHandle {
		if e == windows.ERROR_HANDLE_EOF {
			return "", nil
		}
		return "", fmt.Errorf("streams of %s: %w", p, e)
	}
	defer windows.FindClose(windows.Handle(h))
	var s []string
	for {
		if n := windows.UTF16ToString(d.name[:]); n != "::$DATA" {
			s = append(s, fmt.Sprintf("%s%d", strings.TrimSuffix(n, "$DATA"), d.size))
		}
		if r, _, e := procFindNextStream.Call(h, uintptr(unsafe.Pointer(&d))); r == 0 {
			if e != windows.ERROR_HANDLE_EOF {
				return "", fmt.Errorf("streams of %s: %w", p, e)
			}
			break
		}
	}
	sort.Strings(s)
	return strings.Join(s, ";"), nil
}

// listTree maps relative path -> size and modification time (unix seconds, files only).
func listTree(root string) (map[string]treeEntry, error) {
	m := map[string]treeEntry{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p) // ignored: p comes from walking root, so Rel cannot fail
		if rel == "." {
			return nil
		}
		key := strings.ToLower(rel)
		if d.IsDir() {
			m[key] = treeEntry{size: -1}
		} else if i, e := d.Info(); e == nil {
			s, err := fileStreams(p)
			if err != nil {
				return err
			}
			m[key] = treeEntry{i.Size(), i.ModTime().Unix(), s}
		}
		return nil
	})
	return m, err
}

// diffTrees returns up to 5 differences between two listings.
func diffTrees(a, b map[string]treeEntry) []string {
	var d []string
	for k, v := range a {
		if w, ok := b[k]; !ok {
			d = append(d, "missing in copy: "+k)
		} else if v.size != w.size {
			d = append(d, fmt.Sprintf("size differs: %s (%d vs %d)", k, v.size, w.size))
		} else if v.mtime != w.mtime {
			d = append(d, fmt.Sprintf("time differs: %s (%d vs %d)", k, v.mtime, w.mtime))
		} else if v.streams != w.streams {
			d = append(d, fmt.Sprintf("data streams differ: %s (%q vs %q)", k, v.streams, w.streams))
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			d = append(d, "extra in copy: "+k)
		}
	}
	sort.Strings(d)
	if len(d) > 5 {
		d = d[:5]
	}
	return d
}

// verifyCopy compares the file lists, sizes and file times of src and dst.
func verifyCopy(src, dst string) error {
	a, err := listTree(src)
	if err != nil {
		return err
	}
	b, err := listTree(dst)
	if err != nil {
		return err
	}
	if d := diffTrees(a, b); len(d) > 0 {
		return fmt.Errorf("verification failed:\n  %s", strings.Join(d, "\n  "))
	}
	return nil
}

// ctxReader stops a long read when ctx is cancelled.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(b []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(b)
}

func hashFile(ctx context.Context, p string) (sum [sha256.Size]byte, err error) {
	f, err := os.Open(p)
	if err != nil {
		return sum, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, ctxReader{ctx, f}); err != nil {
		return sum, fmt.Errorf("%s: %w", p, err)
	}
	h.Sum(sum[:0])
	return sum, nil
}

// verifyHashes compares the SHA-256 of every file under src with the same file under dst. A file that
// cannot be read is a failure. It runs after verifyFn, which already found missing and extra files.
// It starts no more files after 5 problems, and returns errCancelled when ctx is cancelled.
// ponytail: main content only; of alternate data streams only names and sizes are compared (listTree).
func verifyHashes(ctx context.Context, src, dst string) error {
	fmt.Println("verifying content with SHA-256 (Ctrl+C cancels)")
	var files []string
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, p)
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("content verification failed: %w", err)
	}
	var mu sync.Mutex
	var bad []string
	pool(len(files), func(i int) {
		mu.Lock()
		stop := len(bad) >= 5 || ctx.Err() != nil
		mu.Unlock()
		if stop {
			return
		}
		rel, _ := filepath.Rel(src, files[i]) // ignored: the path comes from walking src, so Rel cannot fail
		a, err := hashFile(ctx, files[i])
		b, berr := hashFile(ctx, filepath.Join(dst, rel))
		msg := ""
		if err = errors.Join(err, berr); err != nil {
			msg = fmt.Sprintf("cannot read %s: %v", rel, err)
		} else if a != b {
			msg = "content differs: " + rel
		}
		if msg != "" {
			mu.Lock()
			bad = append(bad, msg)
			mu.Unlock()
		}
	})
	if ctx.Err() != nil {
		return errCancelled
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		return fmt.Errorf("content verification failed:\n  %s", strings.Join(bad, "\n  "))
	}
	fmt.Printf("content verified: SHA-256 of %d files is equal\n", len(files))
	return nil
}

// findLink returns the first link or special file under root (robocopy /XJ would skip it).
func findLink(root string) string {
	var hit string
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && hit == "" && !d.IsDir() && !d.Type().IsRegular() {
			hit = p
		}
		if hit != "" {
			return fs.SkipAll
		}
		return nil
	})
	return hit
}

// copyVerified copies src to dst, verifies it and removes dst on any failure.
func copyVerified(ctx context.Context, src, dst string) error {
	if l := findLink(src); l != "" {
		return fmt.Errorf("%s is a link or special file, not supported", l)
	}
	if err := copyTreeFn(ctx, src, dst, dirSize(src)); err != nil {
		os.RemoveAll(dst) // ignored: best-effort cleanup, the copy error is returned
		return err
	}
	if err := verifyFn(src, dst); err != nil {
		os.RemoveAll(dst) // ignored: best-effort cleanup, the verify error is returned
		return err
	}
	if verifyHash {
		if err := verifyHashes(ctx, src, dst); err != nil {
			os.RemoveAll(dst) // ignored: best-effort cleanup, the verify error is returned
			return err
		}
	}
	return nil
}
