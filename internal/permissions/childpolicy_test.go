package permissions

// S6a child-gate policy tests: allowlist ∩ (ClassSafe + in-scope
// file_write/file_edit + scope-bounded shell_exec); never prompts,
// never honours a rule, destructive/network tools denied even when
// the role names them.

import (
	"context"
	"strings"
	"testing"
)

func childGateWith(p *ChildPolicy) *Gate {
	g := NewChildGate()
	g.SetChildPolicy(p)
	return g
}

func TestChildPolicyAllowlistAndClasses(t *testing.T) {
	p := &ChildPolicy{
		AllowTools: map[string]bool{
			"file_read": true, "calculator": true, "file_write": true,
			"shell_exec": true, "web_fetch": true, "subagent_spawn": true,
		},
		WriteCheck: func(tool, args string) (bool, string) {
			if strings.Contains(args, "/allowed/") {
				return true, ""
			}
			return false, "denied: file_write target is outside this child role's write scope"
		},
		ShellCheck: func() (bool, string) { return false, "denied: sandbox work dir is outside the scopes" },
	}
	g := childGateWith(p)
	ctx := context.Background()

	// Safe tool in the allowlist → allowed.
	if ok, reason, _ := g.Check(ctx, "file_read", `{}`); !ok {
		t.Errorf("file_read denied: %q", reason)
	}
	// Safe tool NOT in the allowlist → denied (allowlist is authoritative).
	if ok, reason, _ := g.Check(ctx, "datetime", `{}`); ok || !strings.Contains(reason, "allowlist") {
		t.Errorf("datetime = %v, %q; want denied by allowlist", ok, reason)
	}
	// file_write: in-scope allowed, out-of-scope denied.
	if ok, reason, _ := g.Check(ctx, "file_write", `{"path":"/allowed/x.txt"}`); !ok {
		t.Errorf("in-scope file_write denied: %q", reason)
	}
	if ok, reason, _ := g.Check(ctx, "file_write", `{"path":"/etc/passwd"}`); ok || !strings.Contains(reason, "scope") {
		t.Errorf("out-of-scope file_write = %v, %q; want denied by scope", ok, reason)
	}
	// shell_exec: ShellCheck says no → denied with its reason.
	if ok, reason, _ := g.Check(ctx, "shell_exec", `{"command":"ls"}`); ok || !strings.Contains(reason, "sandbox") {
		t.Errorf("shell_exec = %v, %q; want denied (shell policy)", ok, reason)
	}
	// Destructive / network tools in the allowlist are still denied.
	if ok, reason, _ := g.Check(ctx, "web_fetch", `{}`); ok || !strings.Contains(reason, "not allowed in a child role") {
		t.Errorf("web_fetch = %v, %q; want denied by class", ok, reason)
	}
	if ok, reason, _ := g.Check(ctx, "subagent_spawn", `{}`); ok {
		t.Errorf("subagent_spawn allowed in a child gate (%q) — depth must stay 1", reason)
	}
	// shell_exec denylist stays absolute even if the shell policy allows.
	p.ShellCheck = func() (bool, string) { return true, "" }
	if ok, _, _ := g.Check(ctx, "shell_exec", `{"command":"ls"}`); !ok {
		t.Error("shell_exec with allowing policy denied")
	}
}

// A child gate never prompts and never honours a persisted allow rule.
func TestChildPolicyNeverPromptsOrUsesRules(t *testing.T) {
	g := NewChildGate()
	// A nil prompter (as on every child gate) plus a permissive-looking
	// policy: nothing may bypass the policy check.
	g.SetChildPolicy(&ChildPolicy{
		AllowTools: map[string]bool{"file_write": true},
		WriteCheck: func(tool, args string) (bool, string) { return false, "denied: outside scope" },
	})
	ctx := WithApprovalContext(context.Background(), 77, 1)
	if ok, _, _ := g.Check(ctx, "file_write", `{"path":"/x"}`); ok {
		t.Error("child gate honoured an allow rule / bypassed the policy")
	}
}
