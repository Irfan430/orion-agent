package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/irfan/orion/internal/config"
	"github.com/irfan/orion/internal/permissions"
)

// TestNewCLIPermissionGatePromptsDespiteStandingRules (audit
// F-03): the CLI gate is installed on the app, carries no rule
// store and no pending-card store, and prompts for a destructive
// call even when a legacy global "always allow" rule for it sits
// in permissions.json — a Telegram standing decision must never
// silently auto-approve a local CLI call, and a CLI run must
// never restore/expire Telegram approval cards. Safe tools pass
// without prompting.
func TestNewCLIPermissionGatePromptsDespiteStandingRules(t *testing.T) {
	dataDir := t.TempDir()
	// Legacy v1 global allow rule for shell_exec.
	if err := os.WriteFile(filepath.Join(dataDir, "permissions.json"),
		[]byte(`{"version":1,"rules":{"shell_exec":"allow"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a := &App{Config: &config.Config{DataDir: dataDir}}
	prompted := make(chan permissions.ApprovalRequest, 1)
	var gate *permissions.Gate
	prompter := func(_ context.Context, req permissions.ApprovalRequest) error {
		prompted <- req
		go gate.Resolve(req.ID, true, nil)
		return nil
	}
	var err error
	gate, err = a.NewCLIPermissionGate(prompter)
	if err != nil {
		t.Fatalf("NewCLIPermissionGate: %v", err)
	}
	if gate == nil || a.PermissionGate() != gate {
		t.Fatal("CLI gate not installed on the app")
	}
	if gate.Rules() != nil {
		t.Error("CLI gate carries a rule store, want nil (prompt every gated call)")
	}
	if gate.PendingCardStore() != nil {
		t.Error("CLI gate carries a pending-card store, want nil (Telegram cards untouched)")
	}
	if _, err := os.Stat(filepath.Join(dataDir, "pending-cards.json")); !os.IsNotExist(err) {
		t.Errorf("pending-cards.json stat err = %v, want not-exist (CLI gate must not create it)", err)
	}
	ok, reason, _ := gate.Check(context.Background(), "shell_exec", `{"command":"echo proof-hi"}`)
	if !ok {
		t.Fatalf("approved shell_exec denied: %q", reason)
	}
	select {
	case req := <-prompted:
		if req.Tool != "shell_exec" {
			t.Errorf("prompted tool = %q, want shell_exec", req.Tool)
		}
	default:
		t.Error("destructive call was not prompted (standing allow rule leaked into CLI)")
	}
	// Safe class: no prompt.
	ok, reason, _ = gate.Check(context.Background(), "calculator", `{"expression":"1+1"}`)
	if !ok {
		t.Errorf("safe tool denied: %q", reason)
	}
	select {
	case req := <-prompted:
		t.Errorf("safe tool prompted for %q, want no prompt", req.Tool)
	default:
	}
}
