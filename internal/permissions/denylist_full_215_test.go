package permissions

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/accessmode"
)

// P0-5 (r215): a denylist hit lifted by full mode is critical-
// approval-gated — fresh owner tap every time, an always-allow
// rule never covers it and tapping always-allow never persists.
// Catastrophic stays denylist-denied with no prompt; default and
// child gates (no approver, mode never set) stay hard-blocked.
func denylistFullGate(t *testing.T, prompted *int, persist *Action) *Gate {
	t.Helper()
	rules := NewRuleStore("")
	if err := rules.SetForChat(42, "shell_exec", ActionAllow); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var g *Gate
	g = NewGate(rules, func(ctx context.Context, req ApprovalRequest) error {
		mu.Lock()
		*prompted++
		mu.Unlock()
		go func() {
			time.Sleep(5 * time.Millisecond)
			g.Resolve(req.ID, true, persist)
		}()
		return nil
	})
	g.SetAccessMode(accessmode.Full)
	return g
}

func TestGateDenylistFullAsksFresh(t *testing.T) {
	prompted := 0
	allow := ActionAllow
	g := denylistFullGate(t, &prompted, &allow)
	// Innocent shell still honours the always-allow rule.
	if ok, reason, _ := g.Check(ctxWithChat(t), "shell_exec", `{"command":"ls"}`); !ok {
		t.Fatalf("innocent ls denied under allow rule: %s", reason)
	}
	if prompted != 0 {
		t.Fatalf("innocent ls prompted %d times, want rule allow", prompted)
	}
	// Lifted denylist hits prompt fresh twice: the always-allow
	// tap on the first must not persist or cover the second.
	for i := 0; i < 2; i++ {
		if ok, reason, _ := g.Check(ctxWithChat(t), "shell_exec",
			`{"command":"systemctl restart orion"}`); !ok {
			t.Fatalf("approved systemctl denied: %s", reason)
		}
	}
	// Previously lifted sensitive read is likewise fresh-gated:
	// a standing shell allow must not silently cover it.
	if ok, reason, _ := g.Check(ctxWithChat(t), "shell_exec",
		`{"command":"cat ~/.ssh/id_rsa"}`); !ok {
		t.Fatalf("approved sensitive cat denied: %s", reason)
	}
	if prompted != 3 {
		t.Errorf("prompts = %d, want 3 (fresh every time)", prompted)
	}
	// Catastrophic: denylist deny, no prompt, rule cannot rescue.
	if ok, _, _ := g.Check(ctxWithChat(t), "shell_exec", `{"command":"rm -rf /"}`); ok {
		t.Error("full gate: rm -rf / must stay denylist-denied")
	}
	if prompted != 3 {
		t.Errorf("catastrophic prompted, prompts = %d, want 3", prompted)
	}
	// Unattended: nobody to tap, denied promptly, no prompt.
	if ok, _, _ := g.Check(WithUnattendedContext(ctxWithChat(t)), "shell_exec",
		`{"command":"systemctl restart orion"}`); ok {
		t.Error("unattended full gate: lifted hit must deny (no approver present)")
	}
	if prompted != 3 {
		t.Errorf("unattended prompted, prompts = %d, want 3", prompted)
	}
}

func TestGateDenylistDefaultAndChildStayBlocked(t *testing.T) {
	prompted := 0
	g := denylistFullGate(t, &prompted, nil)
	g.SetAccessMode(accessmode.Default)
	if ok, _, _ := g.Check(ctxWithChat(t), "shell_exec",
		`{"command":"systemctl restart orion"}`); ok {
		t.Error("default gate: systemctl must stay denylist-denied")
	}
	// Child gate: mode never set, no approver — no lift.
	child := NewChildGate()
	if ok, _, _ := child.Check(ctxWithChat(t), "shell_exec",
		`{"command":"systemctl restart orion"}`); ok {
		t.Error("child gate: systemctl must stay denied (no approval surface)")
	}
	if prompted != 0 {
		t.Errorf("prompts = %d, want 0", prompted)
	}
}
