//go:build windows

package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// CV-QA-7: was TestT7_P1_ProgressLineFormat.
func TestMove_T7_P1_ProgressLineFormat(t *testing.T) {
	contains(t, progressLine(512, 1024), "512 B", "1.0 KB", "(50%)")
}

// CV-QA-7: was TestT7_P2_ReportProgressOnTick.
func TestMove_T7_P2_ReportProgressOnTick(t *testing.T) {
	dst := t.TempDir()
	mkApp(t, dst)
	tick, done, lines := make(chan time.Time), make(chan struct{}), make(chan string, 10)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); reportProgress(done, tick, dst, 5005, func(s string) { lines <- s }) }()
	tick <- time.Time{}
	line := <-lines
	close(done)
	wg.Wait()
	contains(t, line, "copied", "of", "(100%)")
	if len(lines) != 0 {
		t.Fatal("more than one line")
	}
}

// CV-QA-7: was TestT7_P3_CancelMidCopyRollsBack.
func TestMove_T7_P3_CancelMidCopyRollsBack(t *testing.T) {
	isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	ctx, cancel := context.WithCancel(context.Background())
	startHook = cancel // cancel right after robocopy started
	err := moveCtx(ctx, src, dst)
	if err == nil {
		t.Fatal("expected error")
	}
	contains(t, err.Error(), "cancelled")
	if exists(dst) || !intact(src) || exists(src+".cleanvibe-old") || lastState(t) != stRolledBack {
		t.Fatal("not rolled back")
	}
}

// CV-QA-7: was TestT7_P4_PreCancelledRollsBack.
func TestMove_T7_P4_PreCancelledRollsBack(t *testing.T) {
	isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := moveCtx(ctx, src, dst)
	if err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Fatalf("got %v", err)
	}
	if exists(dst) || !intact(src) || lastState(t) != stRolledBack {
		t.Fatal("not rolled back")
	}
}

// CV-QA-7: was TestT7_P5_CancelDuringCommitIgnored.
func TestMove_T7_P5_CancelDuringCommitIgnored(t *testing.T) {
	isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	ctx, cancel := context.WithCancel(context.Background())
	verifyFn = func(a, b string) error { cancel(); return verifyCopy(a, b) } // cancel after the copy
	if err := moveCtx(ctx, src, dst); err != nil {
		t.Fatalf("commit phase must finish: %v", err)
	}
	if !isJunction(src) || !intact(dst) || lastState(t) != stDone || exists(src+".cleanvibe-old") {
		t.Fatal("move not completed")
	}
}

// CV-QA-7: was TestT7_P6_UndoCancelRelinks.
func TestMove_T7_P6_UndoCancelRelinks(t *testing.T) {
	isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	if err := move(src, dst); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := undoMoveCtx(ctx, src); err == nil {
		t.Fatal("expected error")
	}
	if !isJunction(src) || !intact(dst) || lastState(t) != stDone {
		t.Fatal("junction not restored")
	}
}

// CV-QA-7: was TestT7_N1_PercentCapped.
func TestMove_T7_N1_PercentCapped(t *testing.T) {
	contains(t, progressLine(2000, 1000), "(100%)")
}

// CV-QA-7: was TestT7_N2_ZeroTotalIs100.
func TestMove_T7_N2_ZeroTotalIs100(t *testing.T) {
	contains(t, progressLine(0, 0), "(100%)")
}

// CV-QA-7: was TestT7_N3_NoStuckRecordAfterCancel.
func TestMove_T7_N3_NoStuckRecordAfterCancel(t *testing.T) {
	isolate(t)
	crossVol(t)
	_, src, dst := plan(t)
	ctx, cancel := context.WithCancel(context.Background())
	startHook = cancel
	moveCtx(ctx, src, dst)
	for _, r := range readJournal(t) {
		if !r.final() {
			t.Fatalf("record stuck in %s", r.State)
		}
	}
}

// CV-QA-7: was TestT7_N4_CancelErrorIsSentinel.
func TestMove_T7_N4_CancelErrorIsSentinel(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := copyTree(ctx, filepath.Join(root, "a"), filepath.Join(root, "b"), 1)
	if !errors.Is(err, errCancelled) {
		t.Fatalf("got %v", err)
	}
}

// CV-QA-7: was TestT7_N5_ReportProgressStopsOnDone.
func TestMove_T7_N5_ReportProgressStopsOnDone(t *testing.T) {
	done := make(chan struct{})
	close(done)
	called := false
	reportProgress(done, make(chan time.Time), t.TempDir(), 1, func(string) { called = true })
	if called {
		t.Fatal("wrote after done")
	}
}
