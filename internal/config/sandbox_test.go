package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sandboxTestHome pins HOME to a fresh temp dir so these tests
// never depend on the ambient HOME: under a root HOME (/root) the
// HOME-derived default sandbox root falls inside the "/root"
// system tree, which must fail validation only when the sandbox
// is enabled — tests that enable it (or stat the data dir as a
// non-root runner) would otherwise break on the runner's HOME,
// not on the behavior under test. The root-HOME startup case
// itself is covered explicitly by TestSandboxRootHomeLoadDisabled.
func sandboxTestHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
}

func TestSandboxDefaults(t *testing.T) {
	sandboxTestHome(t)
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
	sandboxTestHome(t)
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
	sandboxTestHome(t)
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
	sandboxTestHome(t)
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
	sandboxTestHome(t)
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
	sandboxTestHome(t)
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
	sandboxTestHome(t)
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
	sandboxTestHome(t)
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

// TestSandboxRootHomeLoadDisabled (external audit step 1): startup
// as root (HOME=/root) with the sandbox OFF — the default — must
// load. The default sandbox root is HOME-derived
// (/root/.orion/sandbox), which sits inside the "/root" system
// tree the sandbox root must never occupy when the sandbox is
// actually used; validating that placement while the sandbox is
// disabled made every root startup fail. data_dir is pinned to a
// temp dir so the test is independent of the runner's uid/HOME:
// only the sandbox root still comes from HOME=/root.
func TestSandboxRootHomeLoadDisabled(t *testing.T) {
	t.Setenv("HOME", "/root")
	t.Setenv("ORION_SANDBOX", "")
	t.Setenv("ORION_SANDBOX_ROOT", "")
	t.Setenv("ORION_DATA_DIR", "")
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"data_dir": "`+dir+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load with HOME=/root and sandbox disabled: %v", err)
	}
	if cfg.Sandbox.Enabled {
		t.Error("sandbox must stay disabled by default")
	}
	if want := "/root/.orion/sandbox"; cfg.Sandbox.Root != want {
		t.Errorf("default sandbox root = %q, want %q", cfg.Sandbox.Root, want)
	}
}

// TestSandboxRootHomeLoadEnabledBadRootFails: the same root HOME
// with the sandbox explicitly enabled must still fail at load —
// deferring placement validation while disabled must not weaken
// it when the sandbox will actually run.
func TestSandboxRootHomeLoadEnabledBadRootFails(t *testing.T) {
	t.Setenv("HOME", "/root")
	t.Setenv("ORION_SANDBOX", "")
	t.Setenv("ORION_SANDBOX_ROOT", "")
	t.Setenv("ORION_DATA_DIR", "")
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"data_dir": "`+dir+`", "sandbox": {"enabled": true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Error("Load with HOME=/root and sandbox enabled: want error (default root inside /root system tree), got nil")
	} else if !strings.Contains(err.Error(), "sandbox") {
		t.Errorf("Load error = %v, want it to name the sandbox root", err)
	}
}

// TestSandboxDisabledRootCheapSanityOnly: while disabled, an
// explicitly set root gets only cheap, HOME-independent form
// sanity — a relative root is malformed under any HOME and fails
// at load; placement (system trees) is deferred until the sandbox
// is enabled, when Validate and sandbox Prepare both enforce it.
func TestSandboxDisabledRootCheapSanityOnly(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ORION_SANDBOX", "")
	t.Setenv("ORION_SANDBOX_ROOT", "")
	t.Setenv("ORION_DATA_DIR", "")
	dir := t.TempDir()

	relative := filepath.Join(dir, "relative.json")
	if err := os.WriteFile(relative, []byte(`{"data_dir": "`+dir+`", "sandbox": {"enabled": false, "root": "relative/path"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(relative); err == nil {
		t.Error("Load with disabled sandbox and relative root: want error, got nil")
	}

	systemTree := filepath.Join(dir, "system-tree.json")
	if err := os.WriteFile(systemTree, []byte(`{"data_dir": "`+dir+`", "sandbox": {"enabled": false, "root": "/etc/x"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(systemTree)
	if err != nil {
		t.Fatalf("Load with disabled sandbox and system-tree root: %v (placement is enforced when enabled, not while off)", err)
	}
	if cfg.Sandbox.Enabled {
		t.Error("sandbox must stay disabled")
	}
	// Enabling that same root must fail validation.
	cfg.Sandbox.Enabled = true
	if err := cfg.Validate(); err == nil {
		t.Error("Validate with sandbox enabled and root /etc/x: want error, got nil")
	}
}

func TestSandboxSaveLoadRoundTrip(t *testing.T) {
	sandboxTestHome(t)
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
