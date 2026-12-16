package memory

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/irfan/orion/internal/model"
)

// Locks P0 slice 1 (contract §2.5, §5 S1/S5): Save/Close with no
// pending op are no-ops. A read-only open (or a refused second
// instance that only Built and then exits) must never rewrite
// memory.json from its stale snapshot.

// Negative: read-only open + Save + Close leaves the file
// byte-identical. The seed file is valid but non-canonical
// (version 0, compact, extra spacing), so any snapshot rewrite
// changes the bytes and fails the pair.
func TestLocksS1ReadOnlyOpenSaveCloseByteIdentical(t *testing.T) {
	dir := t.TempDir()
	seed := []byte("{ \"version\": 0, \"facts\": [{\"key\":\"k\",\"value\":\"v\",\"created_at\":\"2026-01-01T00:00:00Z\",\"updated_at\":\"2026-01-01T00:00:00Z\"}], \"messages\": [] }\n")
	path := filepath.Join(dir, memoryFileName)
	if err := os.WriteFile(path, seed, 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}
	s := mustStore(t, dir)
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if string(got) != string(seed) {
		t.Fatalf("read-only Save/Close rewrote memory.json:\n got %q\nwant %q", got, seed)
	}
}

// Negative (S5(i) refused instance at the store seam): B opens
// (Builds) before A writes a fact; B then exits via Save+Close
// without any op of its own. A's fact must survive and the file
// must be byte-identical to its post-A state.
func TestLocksS1RefusedInstanceCloseKeepsLiveFact(t *testing.T) {
	dir := t.TempDir()
	a := mustStore(t, dir)
	b := mustStore(t, dir) // second instance, snapshot taken now
	if err := a.AddFact("live", "yes"); err != nil {
		t.Fatalf("A AddFact: %v", err)
	}
	path := filepath.Join(dir, memoryFileName)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read before: %v", err)
	}
	// Refused instance shutdown path: Agent.Shutdown Save+Close.
	if err := b.Save(); err != nil {
		t.Fatalf("B Save: %v", err)
	}
	if err := b.Close(); err != nil {
		t.Fatalf("B Close: %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read after: %v", err)
	}
	if string(after) != string(before) {
		t.Fatalf("refused instance overwrote live memory.json:\n got %q\nwant %q", after, before)
	}
	if err := a.Close(); err != nil {
		t.Fatalf("A Close: %v", err)
	}
}

// Innocent: a real op still persists (missing file is created by
// the first op), and Save/Close after it succeed; reopening sees
// the fact and message.
func TestLocksS1InnocentOpPersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	s := mustStore(t, dir)
	if err := s.AddFact("k", "v"); err != nil {
		t.Fatalf("AddFact: %v", err)
	}
	if err := s.AddMessage(model.Message{Role: "user", Content: "hi"}); err != nil {
		t.Fatalf("AddMessage: %v", err)
	}
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	s2 := mustStore(t, dir)
	defer func() { _ = s2.Close() }()
	f, ok, err := s2.GetFact("k")
	if err != nil || !ok || f.Value != "v" {
		t.Fatalf("reopened GetFact: f=%+v ok=%v err=%v", f, ok, err)
	}
	msgs, err := s2.RecentMessages(0)
	if err != nil || len(msgs) != 1 || msgs[0].Content != "hi" {
		t.Fatalf("reopened messages: %v err=%v", msgs, err)
	}
}
