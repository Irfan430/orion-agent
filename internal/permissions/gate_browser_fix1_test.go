package permissions

// Fix1: browser approval summary must show the action without
// URL secrets (deleted type value never reaches the card), and
// an "always allow" earned by the
// headless extract action must never auto-approve logged-in
// session actions.

import (
	"context"
	"strings"
	"testing"
)

func TestGateBrowserSummaryHidesSecrets(t *testing.T) {
	typ := RequestSummary("browser", `{"value":"hunter2secret","action":"type","selector":"#q"}`)
	if strings.Contains(typ, "hunter2secret") || !strings.Contains(typ, "invalid") {
		t.Fatalf("deleted type summary must be invalid marker without value: %q", typ)
	}
	clk := RequestSummary("browser", `{"action":"click","selector":"#q","expect_origin":"https://example.com"}`)
	for _, want := range []string{"click", "#q", "https://example.com", "current Firefox tab"} {
		if !strings.Contains(clk, want) {
			t.Errorf("click summary %q missing %q", clk, want)
		}
	}
	nav := RequestSummary("browser", `{"action":"navigate","url":"https://user:pass@example.com/a?token=SECRETQUERY#x"}`)
	if strings.Contains(nav, "SECRETQUERY") || strings.Contains(nav, "pass") {
		t.Fatalf("navigate summary leaks URL secrets: %q", nav)
	}
	// Fix3: userinfo URLs are refused by the shared parser, so
	// the card shows the invalid marker (never a stripped host
	// the tool would then refuse differently).
	if !strings.Contains(nav, "invalid") {
		t.Errorf("userinfo navigate summary %q, want invalid marker", nav)
	}
	nav = RequestSummary("browser", `{"action":"navigate","url":"https://example.com/a?token=<redacted>"}`)
	if !strings.Contains(nav, "navigate") || !strings.Contains(nav, "example.com") ||
		strings.Contains(nav, "SECRETQUERY") {
		t.Errorf("navigate summary %q missing action/host or leaks query", nav)
	}
	shot := RequestSummary("browser", `{"action":"screenshot"}`)
	if !strings.Contains(shot, "invalid") {
		t.Errorf("deleted screenshot summary %q, want invalid marker", shot)
	}
	if got := persistedSummary("browser", `{"action":"type","selector":"#q","value":"hunter2secret"}`, nil); strings.Contains(got, "hunter2secret") {
		t.Fatalf("persisted summary leaks value: %q", got)
	}
}

func TestGateBrowserSessionNeverAlwaysAllowed(t *testing.T) {
	rules := NewRuleStore("")
	if err := rules.SetForChat(42, "browser", ActionAllow); err != nil {
		t.Fatal(err)
	}
	prompted := 0
	g := NewGate(rules, nil)
	allow := ActionAllow
	g.prompter = func(ctx context.Context, req ApprovalRequest) error {
		prompted++
		go g.Resolve(req.ID, true, &allow) // user taps Always allow
		return nil
	}
	// Extract honours the standing rule: no prompt.
	if ok, reason, _ := g.Check(ctxWithChat(t), "browser", `{"action":"extract","url":"https://example.com/"}`); !ok {
		t.Fatalf("extract with allow rule denied: %s", reason)
	}
	if prompted != 0 {
		t.Fatalf("extract prompted %d times despite allow rule", prompted)
	}
	// Session actions prompt every time, even after Always allow.
	for _, args := range []string{
		`{"action":"snapshot"}`,
		`{"action":" SNAPSHOT "}`,
		`{"action":"click","selector":"#x"}`,
		`{"action":"navigate","url":"https://example.com/"}`,
		`{"action":"type","selector":"#q","value":"v"}`, // deleted: prompts, tool refuses
		`{"action":"screenshot"}`,                       // deleted: prompts, tool refuses
	} {
		before := prompted
		if ok, reason, _ := g.Check(ctxWithChat(t), "browser", args); !ok {
			t.Fatalf("session %s denied: %s", args, reason)
		}
		if prompted != before+1 {
			t.Fatalf("session %s did not prompt (always-allow leaked from extract)", args)
		}
	}
}
