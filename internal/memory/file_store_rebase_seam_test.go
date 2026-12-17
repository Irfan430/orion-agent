package memory

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/irfan/orion/internal/model"
)

// Locks slice 5 seam pairs (contract §5 S1 ambiguous-landed).
// These reference the memorySyncDir seam, which does not exist on
// the pre-slice base, so this file was held aside during the base
// red run; the behavioural pairs in file_store_rebase_test.go
// carry the red evidence.

// Post-rename dir-fsync error = landed: AddFact returns nil, the
// fact is in memory and on disk, nothing is pending, and
// Save/Close are no-op successes (no retry, no rollback).
func TestFileStoreRebaseAmbiguousLandedReturnsNil(t *testing.T) {
	dir := t.TempDir()
	s := mustStore(t, dir)
	orig := memorySyncDir
	memorySyncDir = func(string) error { return errors.New("injected dir fsync failure") }
	defer func() { memorySyncDir = orig }()
	if err := s.AddFact("k", "v"); err != nil {
		t.Fatalf("landed AddFact returned error: %v", err)
	}
	if f, ok, err := s.GetFact("k"); err != nil || !ok || f.Value != "v" {
		t.Fatalf("landed fact not in memory: %+v ok=%v err=%v", f, ok, err)
	}
	if diskFacts(t, dir)["k"].Value != "v" {
		t.Fatal("landed fact not on disk")
	}
	if len(s.pending) != 0 {
		t.Fatalf("landed op left pending: %v", s.pending)
	}
	if err := s.Save(); err != nil {
		t.Fatalf("Save after landed op: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close after landed op: %v", err)
	}
}

// A not-landed AddMessage stays pending and lands exactly once on
// Save after healing; a second Save does not duplicate it.
func TestFileStoreRebasePendingAddMessageExactlyOnce(t *testing.T) {
	dir := t.TempDir()
	s := mustStore(t, dir)
	if err := s.AddMessage(model.Message{Role: "user", Content: "seed"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, memoryFileName)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := s.AddMessage(model.Message{Role: "user", Content: "pending"}); err == nil {
		t.Fatal("AddMessage with unwritable target: want error, got nil")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); err != nil {
		t.Fatalf("Save after heal: %v", err)
	}
	if err := s.Save(); err != nil {
		t.Fatalf("second Save: %v", err)
	}
	msgs := diskMessages(t, dir)
	count := 0
	for _, m := range msgs {
		if m.Content == "pending" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("pending message landed %d times, want exactly once: %v", count, msgs)
	}
}
