package app

// Egress slice 5 (r202) S9: D9a child shell denied when
// allow_network=true, naming the flag; D9b spawn card shell=
// agrees with sandbox_network=on (contract r61).

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestEgressS5ChildShellAllowNetworkDenied(t *testing.T) {
	cfg := roleTestConfig(t)
	scope := t.TempDir()
	cfg.Sandbox.Enabled = true
	cfg.Sandbox.Root = filepath.Join(scope, "sb")
	cfg.Sandbox.AllowNetwork = true
	a := &App{Config: cfg}
	ok, reason := a.roleShellAllowed([]string{scope})
	if ok || !strings.Contains(reason, "allow_network") {
		t.Errorf("allow_network child shell = (%v,%q), want denied naming allow_network", ok, reason)
	}
	// Innocent pair: network off, in scope → allowed.
	cfg.Sandbox.AllowNetwork = false
	if ok, reason := a.roleShellAllowed([]string{scope}); !ok {
		t.Errorf("M1 child shell denied: %s", reason)
	}
	// Spawn card agreement (D9b).
	cfg.Sandbox.AllowNetwork = true
	a.ensureRoles()
	card, _ := a.spawnCard(`{"role":"engineer","budget_tokens":60000,"brief":"run tests"}`)
	if !strings.Contains(card, "sandbox_network=on") || !strings.Contains(card, "shell=denied(") ||
		!strings.Contains(card, "allow_network") {
		t.Errorf("spawn card = %q, want sandbox_network=on + shell=denied(...allow_network...)", card)
	}
}
