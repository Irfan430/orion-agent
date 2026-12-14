package sandbox

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestDefaultConfig proves the BARE sandbox default is OFF: the
// KA production default (on when bwrap is available) is resolved
// by internal/config at load, not here, so DefaultConfig never
// confines by itself. It still roots the sandbox at
// <dataDir>/sandbox, and a data-dir-less default is likewise off
// (Resolve fills the root in later).
func TestDefaultConfig(t *testing.T) {
	dir := t.TempDir()
	cfg := DefaultConfig(dir)
	if cfg.Enabled {
		t.Error("DefaultConfig must NOT enable the sandbox (bare default OFF; KA default is config load's)")
	}
	if cfg.Root != filepath.Join(dir, "sandbox") {
		t.Errorf("DefaultConfig root = %q, want %q", cfg.Root, filepath.Join(dir, "sandbox"))
	}
	if cfg.AllowWithoutSeccomp || cfg.AllowUnsandboxedFallback || cfg.DisableSeccomp {
		t.Errorf("DefaultConfig must not opt into any degradation: %+v", cfg)
	}

	bare := DefaultConfig("")
	if bare.Enabled {
		t.Error("DefaultConfig(\"\") must still leave the sandbox off")
	}
	if bare.Root != "" {
		t.Errorf("DefaultConfig(\"\") root = %q, want empty (Resolve fills it in)", bare.Root)
	}
	resolved := bare.Resolve(dir)
	if resolved.Enabled || resolved.Root != filepath.Join(dir, "sandbox") {
		t.Errorf("DefaultConfig(\"\").Resolve(%q) = %+v, want disabled with root under the data dir", dir, resolved)
	}
}

// TestOptInConfigRefusesWithoutLauncher proves the opt-in
// composes with the F-A3-1 fail-closed rule: an explicitly
// enabled config (no degradation opt-ins, no launcher
// discoverable anywhere) REFUSES in Prepare with
// ErrSeccompUnavailable — opting in never silently becomes an
// unfiltered run.
func TestOptInConfigRefusesWithoutLauncher(t *testing.T) {
	requireSandbox(t)
	hermeticLauncherEnv(t)
	cfg := DefaultConfig(t.TempDir())
	cfg.Enabled = true // explicit opt-in
	if got := cfg.findSeccompLauncher(); got != "" {
		t.Fatalf("findSeccompLauncher() = %q, want empty (no launcher discoverable)", got)
	}
	cmd := exec.Command("/bin/sh", "-c", "true")
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	err := cfg.Prepare(cmd, "true")
	if err == nil {
		t.Fatal("Prepare with an opted-in config and no launcher: want refusal, got nil error")
	}
	if !errors.Is(err, ErrSeccompUnavailable) {
		t.Fatalf("Prepare error %v: want it to wrap ErrSeccompUnavailable", err)
	}
	if !strings.Contains(err.Error(), "allow_without_seccomp") {
		t.Fatalf("refusal should name the opt-in, got: %v", err)
	}
}
