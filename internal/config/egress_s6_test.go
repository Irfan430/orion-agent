package config

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestEgressS6SandboxWarningNamesEgressScript (contract M3/D10):
// the sandbox-off startup warning and its one-line form name
// egress/script and carry the heuristic label — detection is
// friction + disclosure, never containment — not only the
// denylist bypass classes.
func TestEgressS6SandboxWarningNamesEgressScript(t *testing.T) {
	sandboxKAEnv(t)
	stubBwrapAvailable(t, false)
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	w := cfg.SandboxDisabledWarning()
	for _, want := range []string{"egress/script", "heuristic", "not containment"} {
		if !strings.Contains(w, want) {
			t.Errorf("SandboxDisabledWarning does not mention %q", want)
		}
	}
	line := cfg.SandboxWarningLine()
	for _, want := range []string{"egress/script", "heuristic", "not containment"} {
		if !strings.Contains(line, want) {
			t.Errorf("SandboxWarningLine does not mention %q: %q", want, line)
		}
	}
}
