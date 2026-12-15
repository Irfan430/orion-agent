package roles

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var testTools = map[string]bool{
	"file_read": true, "file_write": true, "file_edit": true, "grep": true,
	"glob": true, "web_fetch": true, "calculator": true, "shell_exec": true,
	"task_create": true,
}

func writeRole(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, "roles", name+".md")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPresetsLoadAndAreValid(t *testing.T) {
	dataDir := t.TempDir()
	created, err := EnsurePresets(dataDir)
	if err != nil {
		t.Fatalf("EnsurePresets: %v", err)
	}
	if len(created) != len(Presets) {
		t.Errorf("created %d presets, want %d", len(created), len(Presets))
	}
	// Second call creates nothing (never overwrites an owner edit).
	again, err := EnsurePresets(dataDir)
	if err != nil || len(again) != 0 {
		t.Errorf("EnsurePresets again = %v, %v; want none", again, err)
	}
	all, err := LoadDir(dataDir, testTools)
	if err != nil {
		t.Fatalf("LoadDir(presets): %v", err)
	}
	for name := range Presets {
		r, ok := all[name]
		if !ok {
			t.Fatalf("preset %q did not load", name)
		}
		if r.Prompt == "" || len(r.Tools) == 0 {
			t.Errorf("preset %q: prompt %q tools %v — want both", name, r.Prompt, r.Tools)
		}
		if r.BudgetTokens < DefaultBudgetTokens || r.BudgetTokens > HardCapBudgetTokens {
			t.Errorf("preset %q budget %d out of range", name, r.BudgetTokens)
		}
	}
}

// Unknown / non-child tool names fail the load loudly (never dropped).
func TestLoadRejectsUnknownTool(t *testing.T) {
	dataDir := t.TempDir()
	p := writeRole(t, dataDir, "bad", "---\ntools: [file_read, browser]\n---\nbody\n")
	_, err := LoadFile(p, dataDir, testTools)
	if err == nil || !strings.Contains(err.Error(), "browser") {
		t.Fatalf("LoadFile(browser role) err = %v, want a loud error naming browser", err)
	}
}

// Condition 2: a write scope overlapping the data dir (roles/config)
// is rejected at load — either inside it or an ancestor of it.
func TestLoadRejectsDataDirScope(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dataDir, "roles"), 0o700); err != nil {
		t.Fatal(err)
	}
	cases := []string{
		dataDir,
		filepath.Join(dataDir, "roles"),
		filepath.Join(dataDir, "roles", "x"),
		filepath.Dir(dataDir), // an ancestor of the data dir
	}
	for _, scope := range cases {
		p := writeRole(t, dataDir, "self", "---\ntools: [file_write]\nwrite_scopes: ["+scope+"]\n---\nbody\n")
		_, err := LoadFile(p, dataDir, testTools)
		if err == nil {
			t.Errorf("write_scopes [%s]: loaded, want refusal (overlaps data dir %s)", scope, dataDir)
		}
	}
	// A scope elsewhere is accepted and canonicalised.
	other := t.TempDir()
	p := writeRole(t, dataDir, "ok", "---\ntools: [file_write]\nwrite_scopes: ["+other+"]\n---\nbody\n")
	r, err := LoadFile(p, dataDir, testTools)
	if err != nil {
		t.Fatalf("LoadFile(ok scope): %v", err)
	}
	if len(r.WriteScopes) != 1 || r.WriteScopes[0] != other {
		t.Errorf("WriteScopes = %v, want [%s]", r.WriteScopes, other)
	}
}

// Relative or root write scopes are rejected.
func TestLoadRejectsRelativeAndRootScopes(t *testing.T) {
	dataDir := t.TempDir()
	for _, scope := range []string{"relative/dir", "/", "~/x"} {
		p := writeRole(t, dataDir, "bad", "---\ntools: [file_write]\nwrite_scopes: ["+scope+"]\n---\nbody\n")
		if _, err := LoadFile(p, dataDir, testTools); err == nil {
			t.Errorf("write_scopes [%s]: loaded, want refusal", scope)
		}
	}
}

func TestLoadBudgetAndStepsBounds(t *testing.T) {
	dataDir := t.TempDir()
	p := writeRole(t, dataDir, "r", "---\ntools: [file_read]\nbudget_tokens: 200000\n---\nbody\n")
	if _, err := LoadFile(p, dataDir, testTools); err == nil {
		t.Error("budget 200000 loaded, want hard-cap refusal")
	}
	p = writeRole(t, dataDir, "r2", "---\ntools: [file_read]\nmax_steps: 99\n---\nbody\n")
	if _, err := LoadFile(p, dataDir, testTools); err == nil {
		t.Error("max_steps 99 loaded, want range refusal")
	}
	p = writeRole(t, dataDir, "r3", "---\ntools: [file_read]\n---\nbody\n")
	r, err := LoadFile(p, dataDir, testTools)
	if err != nil {
		t.Fatalf("LoadFile(defaults): %v", err)
	}
	if r.BudgetTokens != DefaultBudgetTokens || r.MaxSteps != DefaultMaxSteps {
		t.Errorf("defaults = %d tok / %d steps, want %d / %d", r.BudgetTokens, r.MaxSteps, DefaultBudgetTokens, DefaultMaxSteps)
	}
}

// Condition 1: a symlink inside a scope that points outside resolves to
// the outside target — InsideScope says no.
func TestSymlinkEscapeDenied(t *testing.T) {
	base := t.TempDir()
	scope := filepath.Join(base, "scope")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(scope, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secret, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(scope, "escape")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	canonScope, err := Canonical(scope, "")
	if err != nil {
		t.Fatal(err)
	}
	target, err := Canonical(filepath.Join(link, "secret.txt"), "")
	if err != nil {
		t.Fatal(err)
	}
	if InsideScope(target, canonScope) {
		t.Errorf("symlink escape allowed: target %q inside scope %q", target, canonScope)
	}
	// A real file inside stays inside.
	okTarget, err := Canonical(filepath.Join(scope, "fine.txt"), "")
	if err != nil {
		t.Fatal(err)
	}
	if !InsideScope(okTarget, canonScope) {
		t.Errorf("in-scope file denied: %q not inside %q", okTarget, canonScope)
	}
	// Non-existing file under a symlinked dir resolves through the link.
	deep, err := Canonical(filepath.Join(link, "newdir", "new.txt"), "")
	if err != nil {
		t.Fatal(err)
	}
	if InsideScope(deep, canonScope) {
		t.Errorf("symlink escape (non-existing tail) allowed: %q", deep)
	}
}

// Segment-aware: /tmp/work2 is not inside /tmp/work.
func TestInsideScopeIsSegmentAware(t *testing.T) {
	if InsideScope("/tmp/work2/x", "/tmp/work") {
		t.Error("/tmp/work2/x reported inside /tmp/work (prefix compare, not segments)")
	}
	if !InsideScope("/tmp/work/x", "/tmp/work") {
		t.Error("/tmp/work/x not inside /tmp/work")
	}
	if !InsideScope("/tmp/work", "/tmp/work") {
		t.Error("scope is not inside itself")
	}
}

// Condition 4: subset is canonical + segment-aware — narrowing ok,
// widening refused, lookalike prefix refused.
func TestSubsetNarrowOnly(t *testing.T) {
	base := t.TempDir()
	outerDir := filepath.Join(base, "outer")
	narrow := filepath.Join(outerDir, "sub")
	if err := os.MkdirAll(narrow, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outerDir, 0o700); err != nil {
		t.Fatal(err)
	}
	outer, err := CanonicalScopes([]string{outerDir}, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := Subset(outer, outer); err != nil {
		t.Errorf("subset(outer, outer) = %v, want nil", err)
	}
	in, _ := CanonicalScopes([]string{narrow}, "")
	if err := Subset(in, outer); err != nil {
		t.Errorf("subset(narrow, outer) = %v, want nil", err)
	}
	wide, _ := CanonicalScopes([]string{base}, "")
	if err := Subset(wide, outer); err == nil {
		t.Error("subset(base, outer) = nil, want widening refused")
	}
	// lookalike: outer+"2" is not inside outer
	look := outerDir + "2"
	if err := os.MkdirAll(look, 0o700); err != nil {
		t.Fatal(err)
	}
	lk, _ := CanonicalScopes([]string{look}, "")
	if err := Subset(lk, outer); err == nil {
		t.Error("subset(outer2, outer) = nil, want segment-aware refusal")
	}
}
