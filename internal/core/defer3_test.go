// Token-cut slice A: ask_user_question, glob and process_list are
// deferred — not offered by default, revealed by tool_search, and
// callable once revealed (the reveal persists for the session).
package core

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/model"
)

func TestDefer3RevealMakesCallable(t *testing.T) {
	a := deferralTestAgent(t)
	ctx := context.Background()
	names := []string{"ask_user_question", "glob", "process_list"}

	got := defNameSet(a.toolDefinitions())
	for _, name := range names {
		if got[name] {
			t.Fatalf("toolDefinitions() must not offer deferred tool %q before reveal", name)
		}
	}
	if len(got) != 11 {
		t.Fatalf("toolDefinitions() = %d tools, want 11 (core set after defer-3 + grep r212)", len(got))
	}

	for _, name := range names {
		res, denied := a.executeToolResult(ctx, model.ToolCall{Name: "tool_search", Arguments: `{"query":"` + name + `"}`})
		if denied {
			t.Fatalf("tool_search for %q must not be gate-denied", name)
		}
		if !strings.HasPrefix(res.Text, "REVEALED: "+name) {
			t.Fatalf("tool_search(%q) must reveal it first, got:\n%s", name, res.Text)
		}
		if got := defNameSet(a.toolDefinitions()); !got[name] {
			t.Fatalf("toolDefinitions() must offer %q after reveal", name)
		}
	}

	// Revealed tools execute through the normal path.
	res, denied := a.executeToolResult(ctx, model.ToolCall{Name: "glob", Arguments: `{"pattern":"*.go"}`})
	if denied || strings.Contains(res.Text, "unknown tool") || strings.HasPrefix(res.Text, "Error") {
		t.Fatalf("revealed glob must execute, denied=%v got:\n%s", denied, res.Text)
	}
	res, denied = a.executeToolResult(ctx, model.ToolCall{Name: "process_list", Arguments: `{}`})
	if denied || strings.Contains(res.Text, "unknown tool") || strings.HasPrefix(res.Text, "Error") || strings.TrimSpace(res.Text) == "" {
		t.Fatalf("revealed process_list must execute, denied=%v got:\n%s", denied, res.Text)
	}
	// ask_user_question needs a Telegram transport this test agent
	// has none of: callable means it reaches the tool and fails
	// with its own clear error, not unknown-tool or a gate denial.
	res, denied = a.executeToolResult(ctx, model.ToolCall{Name: "ask_user_question", Arguments: `{"question":"Pick?"}`})
	if denied || strings.Contains(res.Text, "unknown tool") {
		t.Fatalf("revealed ask_user_question must reach the tool, denied=%v got:\n%s", denied, res.Text)
	}
	if !strings.Contains(res.Text, "Telegram") {
		t.Fatalf("ask_user_question without transport must say so, got:\n%s", res.Text)
	}
}
