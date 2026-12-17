package messaging

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Locks slice 7b seam pair (contract §5 S3 ambiguous-landed): a
// dir-fsync error after a successful rename means the write
// landed — the setter returns nil and the value takes effect (it
// did persist). Held aside during the base red run because the
// sessionsSyncDir seam does not exist on base.
func TestSessionStoreRebaseAmbiguousLandedReturnsNil(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sessions.json")
	s := NewSessionStore(path, true)
	orig := sessionsSyncDir
	sessionsSyncDir = func(string) error { return errors.New("injected dir fsync failure") }
	defer func() { sessionsSyncDir = orig }()
	if err := s.SetTitle(42, "landed"); err != nil {
		t.Fatalf("landed write returned error: %v", err)
	}
	if sess := s.Get(42); sess.Title != "landed" {
		t.Fatalf("landed title not in memory: %+v", sess)
	}
	if got := diskSessions(t, path)[42]; got == nil || got.Title != "landed" {
		t.Fatalf("landed title not on disk: %+v", got)
	}
	if _, err := os.Stat(path + ".lock"); err != nil {
		t.Fatalf("lock file missing: %v", err)
	}
}
