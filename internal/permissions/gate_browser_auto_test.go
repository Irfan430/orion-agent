package permissions

// browser auto action (owner order 2026-12-14): the ladder is a
// session-class call — it prompts every time, an "always allow"
// earned by extract never covers it — and the card shows the URL
// without its query/fragment.

import (
	"context"
	"strings"
	"testing"
)

func TestGateBrowserAutoIsSessionAction(t *testing.T) {
	rules := NewRuleStore("")
	if err := rules.SetForChat(42, "browser", ActionAllow); err != nil {
		t.Fatal(err)
	}
	prompted := 0
	g := NewGate(rules, nil)
	allow := ActionAllow
	g.prompter = func(ctx context.Context, req ApprovalRequest) error {
		prompted++
		go g.Resolve(req.ID, true, &allow)
		return nil
	}
	ok, reason, _ := g.Check(ctxWithChat(t), "browser", `{"action":"auto","url":"https://example.com/"}`)
	if !ok {
		t.Fatalf("auto with allow rule denied: %s", reason)
	}
	if prompted != 1 {
		t.Fatalf("auto prompted %d times, want 1 (never auto-approved by an extract always-allow)", prompted)
	}
}

func TestGateBrowserAutoSummary(t *testing.T) {
	sum := RequestSummary("browser", `{"action":"auto","url":"https://example.com/a?token=SECRETQUERY#frag"}`)
	for _, want := range []string{"auto", "example.com", "tries headless"} {
		if !strings.Contains(sum, want) {
			t.Errorf("auto summary %q missing %q", sum, want)
		}
	}
	if strings.Contains(sum, "SECRETQUERY") || strings.Contains(sum, "#frag") || strings.Contains(sum, "via firefox") {
		t.Errorf("auto summary leaks secrets or mislabels the mode: %q", sum)
	}
}
