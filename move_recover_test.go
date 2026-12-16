//go:build windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// CV-FIX-2: a junction exists but the journal never reached "linked".

// CV-QA-7: was TestFix2_P1_SameJunctionBeforeLinkedFinishes.
func TestMove_Fix2_P1_SameJunctionBeforeLinkedFinishes(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	os.MkdirAll(filepath.Dir(dst), 0o755)
	os.Rename(src, dst)
	if err := makeJunction(src, dst); err != nil {
		t.Fatal(err)
	}
	rec(src, dst, stCopying, true).save()
	if err := recoverMoves(); err != nil {
		t.Fatal(err)
	}
	if !isJunction(src) || !intact(dst) || lastState(t) != stDone {
		t.Fatal("not finished")
	}
}

// CV-QA-7: was TestFix2_P2_CopyJunctionBeforeLinkedFinishes.
func TestMove_Fix2_P2_CopyJunctionBeforeLinkedFinishes(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	old := src + ".cleanvibe-old"
	os.Rename(src, old)
	mkApp(t, dst)
	if err := makeJunction(src, dst); err != nil {
		t.Fatal(err)
	}
	rec(src, dst, stRenamed, false).save()
	if err := recoverMoves(); err != nil {
		t.Fatal(err)
	}
	if exists(old) || !isJunction(src) || !intact(dst) || lastState(t) != stDone {
		t.Fatal("not finished")
	}
}

// CV-QA-7: was TestFix2_N1_WrongJunctionRollsBack.
func TestMove_Fix2_N1_WrongJunctionRollsBack(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	other := filepath.Join(filepath.Dir(src), "other")
	mkApp(t, other)
	os.MkdirAll(filepath.Dir(dst), 0o755)
	os.Rename(src, dst)
	if err := makeJunction(src, other); err != nil {
		t.Fatal(err)
	}
	rec(src, dst, stCopying, true).save()
	if err := recoverMoves(); err != nil {
		t.Fatal(err)
	}
	if isJunction(src) || !intact(src) || exists(dst) || !intact(other) || lastState(t) != stRolledBack {
		t.Fatal("not rolled back safely")
	}
}

// CV-QA-7: was TestFix2_N2_CopyJunctionTargetMissingRollsBack.
func TestMove_Fix2_N2_CopyJunctionTargetMissingRollsBack(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	old := src + ".cleanvibe-old"
	mkApp(t, dst)
	os.Rename(src, old)
	if err := makeJunction(src, dst); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(dst) // target lost
	rec(src, dst, stRenamed, false).save()
	if err := recoverMoves(); err != nil {
		t.Fatal(err)
	}
	if isJunction(src) || !intact(src) || lastState(t) != stRolledBack {
		t.Fatal("not restored from backup")
	}
}

// CV-QA-7: was TestFix2_N3_SameJunctionTargetMissingKeepsState.
func TestMove_Fix2_N3_SameJunctionTargetMissingKeepsState(t *testing.T) {
	isolate(t)
	_, src, dst := plan(t)
	os.MkdirAll(filepath.Dir(dst), 0o755)
	os.Mkdir(dst, 0o755)
	if err := makeJunction(src, dst); err != nil { // src does not exist yet: dir created by makeJunction
		t.Skip(err)
	}
	os.Remove(dst)
	rec(src, dst, stCopying, true).save()
	recoverMoves()
	if !exists(src) || lastState(t) != stCopying {
		t.Fatal("nothing to restore from: the record must stay open and src untouched")
	}
}
