package budget

// Ambiguous-landed pair (contract §2 P2-1): dir-fsync error after
// rename = landed, nil + log, nothing pending, never re-applied.
// Held aside during the base red run: budgetSyncDir seam does not
// exist on base (stated in root-cause note).

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRebaseAmbiguousLandedNilOnceNothingPending(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	b := rebaseBudget(t, path, 0)
	orig := budgetSyncDir
	budgetSyncDir = func(string) error { return errors.New("injected dir fsync") }
	defer func() { budgetSyncDir = orig }()
	if err := b.Record(1, 100); err != nil {
		t.Fatalf("Record landed-ambiguous = %v, want nil", err)
	}
	if err := b.MarkAlerted(1); err != nil {
		t.Fatalf("MarkAlerted landed-ambiguous = %v, want nil", err)
	}
	budgetSyncDir = orig
	if f := readBudgetDay(t, path); f.Chats["1"].Used != 100 || !f.Chats["1"].AlertedToday {
		t.Errorf("file = %+v, want used100 alerted", f.Chats["1"])
	}
	before, _ := os.ReadFile(path)
	if err := b.Save(); err != nil {
		t.Fatalf("Save after landed = %v, want nil no-op", err)
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Error("Save rewrote file after landed op, want nothing pending no-op")
	}
	if got := b.Usage(1); got != 100 {
		t.Errorf("Usage = %d, want 100 counted once", got)
	}
}
