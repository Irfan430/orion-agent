package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/accessmode"
	"github.com/irfan/orion/internal/tools"
)

// P0-6 (r214): children inherit the parent's AccessMode. Owner
// criterion: full = main user, so a full parent's subagent/role
// child tools run full; a default parent's child stays default,
// unchanged. Dummy sensitive canary only, never a real secret
// (same fixture shape as tools/access_mode_test.go).

func sensitiveDummy(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	dummy := filepath.Join(home, ".orion-keys", "dummy.txt")
	if err := os.MkdirAll(filepath.Dir(dummy), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dummy, []byte("DUMMY_CANARY\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dummy
}

func childFileRead(t *testing.T, reg *tools.Registry, path string) (string, error) {
	t.Helper()
	args, _ := json.Marshal(map[string]string{"path": path})
	return reg.Execute(context.Background(), "file_read", args)
}

func TestChildRegistryInheritsFullAccessMode(t *testing.T) {
	dummy := sensitiveDummy(t)
	cfg := testSubagentConfig(5)
	cfg.AccessMode = accessmode.Full
	reg, err := newChildRegistry(cfg, nil)
	if err != nil {
		t.Fatalf("newChildRegistry: %v", err)
	}
	out, err := childFileRead(t, reg, dummy)
	if err != nil || !strings.Contains(out, "DUMMY_CANARY") {
		t.Errorf("full parent child file_read sensitive = %q, %v; want dummy canary (mode inherited)", out, err)
	}
	// Tool set unchanged by mode: the 14 excluded tools stay out
	// even in full (mode inheritance only, this slice).
	for _, name := range ChildExcludedToolNames() {
		if _, ok := reg.Get(name); ok {
			t.Errorf("full child registry must still exclude %q", name)
		}
	}
}

func TestChildRegistryDefaultParentStaysDefault(t *testing.T) {
	dummy := sensitiveDummy(t)
	for _, mode := range []accessmode.Mode{"", accessmode.Default} {
		cfg := testSubagentConfig(5)
		cfg.AccessMode = mode
		reg, err := newChildRegistry(cfg, nil)
		if err != nil {
			t.Fatalf("newChildRegistry(mode=%q): %v", mode, err)
		}
		if _, err := childFileRead(t, reg, dummy); err == nil ||
			!strings.Contains(err.Error(), "full access") {
			t.Errorf("default parent (mode=%q) child file_read sensitive err = %v, want plain full-access fallback", mode, err)
		}
	}
}

// Role children build through newChildRegistryRooted with the
// role's write scopes (roles.go newRoleExecutor); the mode must
// inherit on that path too.
func TestRoleChildRegistryInheritsFullAccessMode(t *testing.T) {
	dummy := sensitiveDummy(t)
	cfg := testSubagentConfig(5)
	cfg.AccessMode = accessmode.Full
	scope := t.TempDir()
	reg, err := newChildRegistryRooted(cfg, nil, nil, []string{scope})
	if err != nil {
		t.Fatalf("newChildRegistryRooted: %v", err)
	}
	out, err := childFileRead(t, reg, dummy)
	if err != nil || !strings.Contains(out, "DUMMY_CANARY") {
		t.Errorf("full parent role child file_read sensitive = %q, %v; want dummy canary (mode inherited)", out, err)
	}
}
