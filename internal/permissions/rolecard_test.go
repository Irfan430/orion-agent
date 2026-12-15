package permissions

import (
	"testing"
)

// TestSpawnCardFreshBlocksAlwaysAllow: a role spawn whose role can do
// destructive work is a fresh-approval call (never honours/persists
// an "always allow"), while a safe role keeps the normal behaviour.
func TestSpawnCardFreshBlocksAlwaysAllow(t *testing.T) {
	g := NewGate(nil, nil)
	args := `{"role":"engineer","brief":"run tests"}`
	var fresh bool
	g.SetSpawnCarder(func(a string) (string, bool) {
		if fresh {
			return "subagent_spawn role=engineer tools=[shell_exec] shell=denied(sandbox is off)", true
		}
		return "subagent_spawn role=research tools=[file_read]", false
	})
	fresh = true
	if !g.callNeedsFreshApproval("subagent_spawn", args) {
		t.Fatal("destructive role spawn must need fresh approval (no always-allow)")
	}
	fresh = false
	if g.callNeedsFreshApproval("subagent_spawn", args) {
		t.Fatal("safe role spawn must not be forced fresh")
	}
	// other tools are unaffected by the spawn hook
	if g.callNeedsFreshApproval("file_read", args) {
		t.Fatal("safe non-spawn tool must not be forced fresh by the spawn carder")
	}
}

// TestSpawnCardIsTheApprovalSummary: the role-aware card replaces the
// brief-only summary on the approval request (and its persisted copy
// prefers the card).
func TestSpawnCardIsTheApprovalSummary(t *testing.T) {
	card := "subagent_spawn role=research tools=[file_read] scopes=[/tmp/x] budget=30000 shell=denied(sandbox is off)"
	r := ApprovalRequest{Tool: "subagent_spawn", Arguments: `{"role":"research","brief":"hi"}`, Card: card}
	if got := r.Summary(); got != card {
		t.Fatalf("Summary() = %q, want the role card %q", got, card)
	}
	r2 := ApprovalRequest{Tool: "subagent_spawn", Arguments: `{"brief":"hi"}`}
	if got := r2.Summary(); got == card || got == "" {
		t.Fatalf("no-card summary = %q, want the regular brief summary", got)
	}
}
