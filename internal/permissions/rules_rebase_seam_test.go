package permissions

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Locks slice 7 seam pair (contract §5 S4 ambiguous-landed): a
// dir-fsync error after a successful rename means the write
// landed — Set returns nil and the allow takes effect (it did
// persist). Held aside during the base red run because the
// permissionsSyncDir seam does not exist on base.
func TestRuleStoreRebaseAmbiguousLandedReturnsNil(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "permissions.json")
	s := NewRuleStore(path)
	orig := permissionsSyncDir
	permissionsSyncDir = func(string) error { return errors.New("injected dir fsync failure") }
	defer func() { permissionsSyncDir = orig }()
	if err := s.SetForChat(1, "web_fetch", ActionAllow); err != nil {
		t.Fatalf("landed write returned error: %v", err)
	}
	if a, ok := s.LookupForChat(1, "web_fetch"); !ok || a != ActionAllow {
		t.Fatalf("landed allow not in memory: %q/%v", a, ok)
	}
	if got := diskRules(t, path); got["1:web_fetch"] != ActionAllow {
		t.Fatalf("landed allow not on disk: %v", got)
	}
	if _, err := os.Stat(path + ".lock"); err != nil {
		t.Fatalf("lock file missing: %v", err)
	}
}
