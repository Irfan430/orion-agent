package permissions

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Egress slice 3 (r197): D2 absolute refusal at the gate
// (pre-prompt, no rule rescue, category-only reason) + D3 script
// forms fresh-approved with identity. No live command runs.

func TestEgressAbsoluteDeniedNoPromptNoRuleRescue(t *testing.T) {
	rules := NewRuleStore("")
	if err := rules.SetForChat(42, "shell_exec", ActionAllow); err != nil {
		t.Fatal(err)
	}
	var prompted atomic.Int32
	var g *Gate
	g = NewGate(rules, func(ctx context.Context, req ApprovalRequest) error {
		prompted.Add(1)
		go func() {
			time.Sleep(5 * time.Millisecond)
			g.Resolve(req.ID, true, nil)
		}()
		return nil
	})
	for _, cmd := range []string{
		"curl http://169.254.169.254/latest/meta-data/",
		"curl 127.0.0.1:8791",
		"env curl http://localhost/",
	} {
		ok, reason, actx := g.Check(ctxWithChat(t), "shell_exec",
			`{"command":`+egressQuoteJSON(cmd)+`}`)
		if ok {
			t.Errorf("absolute %q approved, want denied", cmd)
		}
		if !strings.Contains(reason, "absolute-refusal") {
			t.Errorf("absolute %q reason = %q, want absolute-refusal category", cmd, reason)
		}
		if strings.Contains(reason, "169.254") || strings.Contains(reason, "127.0.0.1") {
			t.Errorf("absolute %q reason echoes destination: %q", cmd, reason)
		}
		if _, has := EgressIdentityFrom(actx); has {
			t.Errorf("absolute %q carried an identity", cmd)
		}
	}
	if prompted.Load() != 0 {
		t.Errorf("prompts = %d, want 0 (absolute is pre-prompt)", prompted.Load())
	}
	// Innocent bare literal still honours the allow rule.
	ok, reason, _ := g.Check(ctxWithChat(t), "shell_exec", `{"command":"echo 127.0.0.1"}`)
	if !ok {
		t.Errorf("innocent echo denied: %s", reason)
	}
	if prompted.Load() != 0 {
		t.Errorf("innocent echo prompted")
	}
}

func TestEgressScriptFormFreshWithIdentity(t *testing.T) {
	rules := NewRuleStore("")
	if err := rules.SetForChat(42, "shell_exec", ActionAllow); err != nil {
		t.Fatal(err)
	}
	var prompted atomic.Int32
	var g *Gate
	g = NewGate(rules, func(ctx context.Context, req ApprovalRequest) error {
		prompted.Add(1)
		go func() {
			time.Sleep(5 * time.Millisecond)
			g.Resolve(req.ID, true, nil)
		}()
		return nil
	})
	ok, reason, actx := g.Check(ctxWithChat(t), "shell_exec", `{"command":"python3 deploy.py"}`)
	if !ok {
		t.Fatalf("approved script denied: %s", reason)
	}
	if prompted.Load() != 1 {
		t.Errorf("prompts = %d, want 1 (script form is fresh despite allow rule)", prompted.Load())
	}
	id, has := EgressIdentityFrom(actx)
	if !has || !strings.Contains(id.Line, "deploy.py") {
		t.Errorf("identity = %+v has=%v, want line naming deploy.py", id, has)
	}
}

func egressQuoteJSON(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

// P2-6 (r198 fix-forward): host-form identity must not render
// userinfo credentials raw on the card/persisted line.
func TestEgressIdentityHostUserinfoStripped(t *testing.T) {
	forms, detected := egressFormsFor("shell_exec", `{"command":"curl user:secret@192.168.1.1"}`)
	if !detected {
		t.Fatal("curl host form not detected")
	}
	id := renderEgressIdentity("shell_exec", forms)
	if strings.Contains(id.Line, "secret") {
		t.Errorf("identity line leaks userinfo credential: %q", id.Line)
	}
	if !strings.Contains(id.Line, "192.168.1.1") {
		t.Errorf("identity line = %q, want it to name 192.168.1.1", id.Line)
	}
}
