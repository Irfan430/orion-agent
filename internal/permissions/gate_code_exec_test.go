package permissions

// M-C9d (P2-8d): code_exec is ClassDestructive, and a denylisted
// snippet is refused by the gate itself — never offered as an
// approval question, exactly like a denylisted shell_exec
// command. The snippet used here is a harmless denylisted
// pattern (a config-path read); nothing is executed.

import (
	"context"
	"strings"
	"testing"
)

func TestGateCodeExecDenylistedSnippetRefused(t *testing.T) {
	if got := Classify("code_exec"); got != ClassDestructive {
		t.Fatalf("Classify(code_exec) = %v, want ClassDestructive", got)
	}
	g := NewGate(nil, nil)
	args := `{"language":"python","code":"print(open('/home/irfan/.orion/config.json').read())"}`
	allowed, reason := g.Check(context.Background(), "code_exec", args)
	if allowed || !strings.Contains(reason, "denylist") {
		t.Fatalf("denylisted code_exec: allowed=%v reason=%q, want denylist refusal", allowed, reason)
	}
	// Case-variant spelling is the same tool (F-A22-6).
	allowed, _ = g.Check(context.Background(), "CODE_EXEC", args)
	if allowed {
		t.Fatal("CODE_EXEC denylisted snippet allowed, want refusal")
	}
}
