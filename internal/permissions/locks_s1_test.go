package permissions

import (
	"os"
	"path/filepath"
	"testing"
)

// Locks P0 slice 1 (contract §2.2, §5 S4): a corrupt or
// unsupported-version permissions.json at open makes every later
// save refuse (sticky loadErr), leaves the file byte-identical,
// and never lets a refused allow rule take effect in-process —
// the gate keeps prompting (fail-closed).

func TestLocksS1PermissionsCorruptRefusesSave(t *testing.T) {
	for _, seed := range []string{"{not json", `{"version":99,"rules":{}}`} {
		dir := t.TempDir()
		path := filepath.Join(dir, "permissions.json")
		if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
			t.Fatalf("seed: %v", err)
		}
		s := NewRuleStore(path)
		if s.LoadError() == nil {
			t.Fatalf("seed %q: LoadError nil, want error", seed)
		}
		if err := s.SetForChat(1, "web_fetch", ActionAllow); err == nil {
			t.Fatalf("seed %q: SetForChat on corrupt store: nil error, want refuse", seed)
		}
		if a, ok := s.LookupForChat(1, "web_fetch"); ok {
			t.Fatalf("seed %q: refused allow took effect in-process: %q", seed, a)
		}
		if err := s.DeleteForChat(1, "web_fetch"); err == nil {
			t.Fatalf("seed %q: DeleteForChat on corrupt store: nil error, want refuse", seed)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read back: %v", err)
		}
		if string(got) != seed {
			t.Fatalf("corrupt permissions.json overwritten:\n got %q\nwant %q", got, seed)
		}
	}
}

// Innocent: a legacy global (version 1) rule still loads and
// applies, and a healthy Set persists across reopen.
func TestLocksS1PermissionsInnocentLegacyAndSetPersist(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "permissions.json")
	seed := `{"version":1,"rules":{"web_fetch":"allow"}}`
	if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}
	s := NewRuleStore(path)
	if err := s.LoadError(); err != nil {
		t.Fatalf("LoadError: %v", err)
	}
	if a, ok := s.LookupForChat(9, "web_fetch"); !ok || a != ActionAllow {
		t.Fatalf("legacy global rule: %q/%v, want allow/true", a, ok)
	}
	if err := s.SetForChat(9, "shell_exec", ActionDeny); err != nil {
		t.Fatalf("SetForChat: %v", err)
	}
	s2 := NewRuleStore(path)
	if a, ok := s2.LookupForChat(9, "shell_exec"); !ok || a != ActionDeny {
		t.Fatalf("reopened per-chat rule: %q/%v, want deny/true", a, ok)
	}
	if a, ok := s2.LookupForChat(9, "web_fetch"); !ok || a != ActionAllow {
		t.Fatalf("reopened legacy rule: %q/%v, want allow/true", a, ok)
	}
}
