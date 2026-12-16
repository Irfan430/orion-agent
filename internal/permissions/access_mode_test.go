package permissions

import (
	"context"
	"testing"

	"github.com/irfan/orion/internal/accessmode"
)

// Access-mode slice 1: in full mode a sensitive shell read reaches
// the approval prompt (critical still asks) instead of the
// denylist pre-deny; destructive stays denylist-denied, no prompt.
func TestGateAccessModeSensitiveShellAsksInFull(t *testing.T) {
	args := `{"command":"cat ~/.ssh/id_rsa"}`
	prompted := 0
	g := NewGate(nil, func(ctx context.Context, req ApprovalRequest) error {
		prompted++
		return nil
	})
	if ok, _, _ := g.Check(context.Background(), "shell_exec", args); ok || prompted != 0 {
		t.Errorf("default gate: ok=%v prompted=%d, want denylist deny, no prompt", ok, prompted)
	}
	g.SetAccessMode(accessmode.Full)
	// Approving prompter shape: resolve like a user tap.
	g.prompter = approvingPrompter(g, nil)
	if ok, reason, _ := g.Check(context.Background(), "shell_exec", args); !ok {
		t.Errorf("full gate sensitive shell: ok=false reason=%q, want prompt-then-allow", reason)
	}
	if ok, _, _ := g.Check(context.Background(), "shell_exec", `{"command":"rm -rf /"}`); ok {
		t.Error("full gate: destructive must stay denylist-denied")
	}
}
