//go:build windows

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

var errCancelled = errors.New("cancelled")

// progressEvery is the delay between progress lines (a var so tests can shorten it).
var progressEvery = time.Second

// robocopyOK: exit codes 0-7 are bit flags for success, 8 and above are failures.
func robocopyOK(code int) bool { return code >= 0 && code < 8 }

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

// listTree maps relative path -> size (-1 for folders).
func listTree(root string) (map[string]int64, error) {
	m := map[string]int64{}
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
			m[key] = -1
		} else if i, e := d.Info(); e == nil {
			m[key] = i.Size()
		}
		return nil
	})
	return m, err
}

// diffTrees returns up to 5 differences between two listings.
func diffTrees(a, b map[string]int64) []string {
	var d []string
	for k, v := range a {
		if w, ok := b[k]; !ok {
			d = append(d, "missing in copy: "+k)
		} else if v != w {
			d = append(d, fmt.Sprintf("size differs: %s (%d vs %d)", k, v, w))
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

// verifyCopy compares the file lists and sizes of src and dst.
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
	if err := copyTree(ctx, src, dst, dirSize(src)); err != nil {
		os.RemoveAll(dst) // ignored: best-effort cleanup, the copy error is returned
		return err
	}
	if err := verifyFn(src, dst); err != nil {
		os.RemoveAll(dst) // ignored: best-effort cleanup, the verify error is returned
		return err
	}
	return nil
}
