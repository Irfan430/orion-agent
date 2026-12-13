package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSandboxDefaults(t *testing.T) {
	cfg := Default()
	if cfg.Sandbox.Enabled {
		t.Error("sandbox must be OFF by default (owner order 2026-12-14; opt-in via sandbox.enabled=true)")
	}
	want := filepath.Join(cfg.DataDir, "sandbox")
	if cfg.Sandbox.Root != want {
		t.Errorf("default sandbox root = %q, want %q", cfg.Sandbox.Root, want)
	}
}

// TestSandboxExplicitOptInPreserved proves the opt-in is explicit
// and only explicit: a config file that sets sandbox.enabled=true
// loads enabled, while a file whose sandbox block omits "enabled"
// entirely loads DISABLED — omission is not an opt-in, because Load
// unmarshals over the disabled-by-default value.
func TestSandboxExplicitOptInPreserved(t *testing.T) {
	dir := t.TempDir()

	on := filepath.Join(dir, "on.json")
	if err := os.WriteFile(on, []byte(`{"sandbox": {"enabled": true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(on)
	if err != nil {
		t.Fatalf("Load explicit-on config: %v", err)
	}
	if !cfg.Sandbox.Enabled {
		t.Error("sandbox.enabled=true in the file must load enabled (explicit opt-in)")
	}

	omitted := filepath.Join(dir, "omitted.json")
	root := filepath.Join(dir, "sbx")
	if err := os.WriteFile(omitted, []byte(`{"sandbox": {"root": "`+root+`"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(omitted)
	if err != nil {
		t.Fatalf("Load omitted-enabled config: %v", err)
	}
	if cfg.Sandbox.Enabled {
		t.Error("a sandbox block that omits \"enabled\" must load DISABLED (omission is not an opt-in)")
	}
	if cfg.Sandbox.Root != root {
		t.Errorf("sandbox root = %q, want %q", cfg.Sandbox.Root, root)
	}
}

// TestSandboxOptInRoundTrip proves an explicit opt-in survives
// Save + Load: enabling the sandbox is a durable operator choice,
// not something a re-save silently disables.
func TestSandboxOptInRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	cfg.Sandbox.Enabled = true
	path := filepath.Join(dir, "config.json")
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !loaded.Sandbox.Enabled {
		t.Error("explicit sandbox opt-in did not survive the Save/Load round trip")
	}
}

func TestSandboxEnvOverrides(t *testing.T) {
	t.Setenv("ORION_SANDBOX", "on")
	t.Setenv("ORION_SANDBOX_ROOT", "/tmp/orion-sandbox-test")
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.Sandbox.Enabled {
		t.Error("ORION_SANDBOX=on did not enable the sandbox")
	}
	if cfg.Sandbox.Root != "/tmp/orion-sandbox-test" {
		t.Errorf("ORION_SANDBOX_ROOT override failed: %q", cfg.Sandbox.Root)
	}
}

func TestSandboxEnvOff(t *testing.T) {
	t.Setenv("ORION_SANDBOX", "off")
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Sandbox.Enabled {
		t.Error("ORION_SANDBOX=off must leave the sandbox disabled")
	}
}

// TestSandboxDisabledWarning (F-A23W2-16): the warning is LOUD
// when the sandbox is off (including by default) and empty when
// it is on — naming all three
// documented denylist bypass classes that are uncontained without
// the sandbox, the sensitive paths they expose, and the fix. The
// warning is a warning, not a Validate error: running with the
// sandbox off is the default, so Validate must still pass it.
func TestSandboxDisabledWarning(t *testing.T) {
	cfg := Default()
	w := cfg.SandboxDisabledWarning()
	if w == "" {
		t.Error("SandboxDisabledWarning with the default (sandbox off) = empty, want the LOUD warning")
	}
	cfg.Sandbox.Enabled = true
	if w := cfg.SandboxDisabledWarning(); w != "" {
		t.Errorf("SandboxDisabledWarning with sandbox on = %q, want empty", w)
	}
	cfg.Sandbox.Enabled = false
	w = cfg.SandboxDisabledWarning()
	for _, want := range []string{
		"WARNING",
		"off by default",
		"ORION_SANDBOX=on",
		// The three bypass classes (security.go "Deliberate limits").
		"variable cannot be resolved",
		"symlink",
		"string concatenation",
		"file descriptor",
		// What they expose, and the fix.
		".orion/config.json",
		".ssh",
		".gnupg",
		"sandbox.enabled=true",
		"README.md",
		"SECURITY.md",
	} {
		if !strings.Contains(w, want) {
			t.Errorf("sandbox-disabled warning %q does not mention %q", w, want)
		}
	}
	if err := cfg.Validate(); err != nil {
		t.Errorf("Validate with sandbox off = %v, want nil (off warns, it does not fail startup)", err)
	}
}

// TestSandboxDisabledWarningFromEnvOff: an ORION_SANDBOX=off load
// produces the warning — explicit off warns the same as default off.
func TestSandboxDisabledWarningFromEnvOff(t *testing.T) {
	t.Setenv("ORION_SANDBOX", "off")
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if w := cfg.SandboxDisabledWarning(); w == "" {
		t.Error("SandboxDisabledWarning with ORION_SANDBOX=off = empty, want the LOUD sandbox-off warning")
	}
}

func TestSandboxValidateRejectsBadRoot(t *testing.T) {
	cfg := Default()
	cfg.Sandbox.Enabled = true
	cfg.Sandbox.Root = "/"
	if err := cfg.Validate(); err == nil {
		t.Error("Validate with sandbox root /: want error, got nil")
	}
	cfg.Sandbox.Root = "/etc/x"
	if err := cfg.Validate(); err == nil {
		t.Error("Validate with sandbox root /etc/x: want error, got nil")
	}
	cfg.Sandbox.Root = "relative/path"
	if err := cfg.Validate(); err == nil {
		t.Error("Validate with relative sandbox root: want error, got nil")
	}
}

func TestSandboxSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	cfg.Sandbox.Enabled = true
	cfg.Sandbox.Root = filepath.Join(dir, "sbx")
	cfg.Sandbox.AllowWithoutSeccomp = true
	path := filepath.Join(dir, "config.json")
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !loaded.Sandbox.Enabled || loaded.Sandbox.Root != filepath.Join(dir, "sbx") {
		t.Errorf("sandbox round trip mismatch: %+v", loaded.Sandbox)
	}
	if !loaded.Sandbox.AllowWithoutSeccomp {
		t.Errorf("sandbox.allow_without_seccomp did not survive the round trip: %+v", loaded.Sandbox)
	}
}
