package app

// Locks slice 6 exit wiring (contract r58 S2): App.Close calls
// Budget.Save() (retry-pending only) after agent shutdown, before
// MCP/errLog close.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/budget"
)

func TestAppClosePersistsPendingBudgetDelta(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	b := budget.New(0)
	if _, err := b.SetFile(path); err != nil {
		t.Fatal(err)
	}
	// Break disk pre-rename, record (pending), heal, Close must retry.
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := b.Record(1, 100); err != nil {
		t.Fatalf("Record = %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	a := &App{Budget: b}
	if err := a.Close(); err != nil {
		t.Fatalf("Close = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("budget file after Close: %v (pending delta not persisted)", err)
	}
	if got := string(data); !strings.Contains(got, `"used": 100`) {
		t.Errorf("budget file = %s, want used 100", got)
	}
}

func TestAppCloseNothingPendingByteIdentical(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	b := budget.New(0)
	if _, err := b.SetFile(path); err != nil {
		t.Fatal(err)
	}
	if err := b.Record(1, 10); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{Budget: b}
	if err := a.Close(); err != nil {
		t.Fatalf("Close = %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Error("Close with nothing pending rewrote budget.json, want byte-identical")
	}
	// Nil Budget Close stays safe.
	if err := (&App{}).Close(); err != nil {
		t.Errorf("Close nil Budget = %v", err)
	}
}
