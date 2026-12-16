package messaging

import (
	"os"
	"path/filepath"
	"testing"
)

// Locks P0 slice 1 (contract §2.2, §5 S3): a corrupt or
// unsupported-version sessions.json at open makes every later
// save refuse (sticky loadErr) and leaves the file byte-identical,
// instead of starting empty and overwriting the only copy on the
// first setter.

func TestLocksS1SessionsCorruptRefusesSave(t *testing.T) {
	for _, seed := range []string{"{not json", `{"version":99,"sessions":{}}`} {
		dir := t.TempDir()
		path := filepath.Join(dir, "sessions.json")
		if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
			t.Fatalf("seed: %v", err)
		}
		s := NewSessionStore(path, true)
		if s.LoadError() == nil {
			t.Fatalf("seed %q: LoadError nil, want error", seed)
		}
		if err := s.SetTitle(1, "x"); err == nil {
			t.Fatalf("seed %q: SetTitle on corrupt store: nil error, want refuse", seed)
		}
		if err := s.Save(); err == nil {
			t.Fatalf("seed %q: Save on corrupt store: nil error, want refuse", seed)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read back: %v", err)
		}
		if string(got) != seed {
			t.Fatalf("corrupt sessions.json overwritten:\n got %q\nwant %q", got, seed)
		}
	}
}

// Innocent: single-process setters on a healthy (or missing) file
// persist exactly as before.
func TestLocksS1SessionsInnocentSetterPersists(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sessions.json")
	s := NewSessionStore(path, true)
	if err := s.SetTitle(7, "hello"); err != nil {
		t.Fatalf("SetTitle: %v", err)
	}
	if err := s.AddUsage(7, 42); err != nil {
		t.Fatalf("AddUsage: %v", err)
	}
	s2 := NewSessionStore(path, true)
	if err := s2.LoadError(); err != nil {
		t.Fatalf("reopen LoadError: %v", err)
	}
	sess := s2.Get(7)
	if sess.Title != "hello" || sess.TotalTokens != 42 || sess.Turns != 1 {
		t.Fatalf("reopened session: %+v", sess)
	}
}
