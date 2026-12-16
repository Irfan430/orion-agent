package permissions

// Fix2: gate and tool must decode browser args through ONE strict
// parser. Go's encoding/json struct decoding is case-insensitive
// and last-duplicate-wins while a map lookup is exact-key, so
// {"action":"extract","Action":"click"} showed "extract" in the
// approval card and executed click in the logged-in session.

import (
	"context"
	"strings"
	"testing"
)

func TestGateBrowserParserMismatchFailsClosed(t *testing.T) {
	mismatch := []string{
		`{"action":"extract","Action":"click","selector":"#x"}`, // case-variant duplicate
		`{"ACTION":"click","selector":"#x"}`,                    // case-variant key
		`{"action":"extract","action":"click","selector":"#x"}`, // exact duplicate
		`{"action":123,"Action":"click","selector":"#x"}`,       // type error + variant
		`{"action":"navigate","url":"https://example.com/","Url":"https://evil.example/"}`,
		`{"action":"click","selector":"#safe","Selector":"#evil"}`,
		`{"action":"click","selector":"#x","unknown_field":"y"}`,            // unknown field
		`{"action":"click","selector":"#x","value":"hidden"}`,               // field irrelevant to action
		`{"action":"extract","url":"https://example.com/","selector":"#x"}`, // hidden session-ish field
		`{"action":"snapshot","max_chars":"8000"}`,                          // wrong type
		`{"action":"snapshot","max_chars":1e3}`,                             // non-integer literal
		`{"action":"snapshot","wait_ms":null}`,                              // explicit null
		`{"action":"snapshot"} {"action":"extract"}`,                        // trailing value
		`{"action":"eval"}`, // unknown action
		`{"action":"navigate","url":"https://exam ple.com/"}`,               // browser-canonicalised URL
		`{"action":"navigate","url":"https://example.com\\@evil.example/"}`, // backslash URL
		`[]`, `"click"`, `null`, ``,
	}
	for _, args := range mismatch {
		if !browserSessionAction("browser", args) {
			t.Errorf("browserSessionAction(%s) = false; unparseable/mismatched args must prompt every time, never ride an extract always-allow", args)
		}
		sum := RequestSummary("browser", args)
		if !strings.Contains(sum, "invalid") {
			t.Errorf("RequestSummary(%s) = %q, want invalid-arguments marker (never a benign-looking action)", args, sum)
		}
		if strings.Contains(sum, "evil") || strings.Contains(sum, "#safe") {
			t.Errorf("RequestSummary(%s) = %q leaks a non-canonical target", args, sum)
		}
		if got := persistedSummary("browser", args, nil); !strings.Contains(got, "invalid") {
			t.Errorf("persistedSummary(%s) = %q, want invalid marker", args, got)
		}
	}
	// A valid extract is the ONLY non-session browser call.
	if browserSessionAction("browser", `{"url":"https://example.com/"}`) {
		t.Error("valid extract classified as session action")
	}
	if browserSessionAction("browser", `{"action":" EXTRACT ","url":"https://example.com/"}`) {
		t.Error("normalised extract classified as session action")
	}
}

func TestGateBrowserSummaryCanonical(t *testing.T) {
	// Firefox-only, first tab only: engine/context_id args are
	// deleted surface (invalid), and the card names the origin
	// being approved plus the current Firefox tab (N-01).
	sum := RequestSummary("browser", `{"action":"click","selector":"#go","expect_origin":"https://example.com"}`)
	for _, want := range []string{"click", "firefox", "#go", "https://example.com", "current Firefox tab"} {
		if !strings.Contains(sum, want) {
			t.Errorf("summary %q missing %q", sum, want)
		}
	}
	// Long selector must not be silently truncated away in the
	// card: either shown whole or rejected by the shared parser.
	long := strings.Repeat("a", 300)
	sum = RequestSummary("browser", `{"action":"click","selector":"#`+long+`","expect_origin":"https://example.com"}`)
	if !strings.Contains(sum, long) && !strings.Contains(sum, "invalid") {
		t.Errorf("long selector summary truncates the target: %q", sum)
	}
	// Long host must be shown whole (registrable domain is the
	// approval decision).
	host := strings.Repeat("a", 60) + ".example.com"
	sum = RequestSummary("browser", `{"action":"navigate","url":"https://`+host+`/path"}`)
	if !strings.Contains(sum, host) {
		t.Errorf("navigate summary truncates host: %q", sum)
	}
}

func TestGateBrowserMismatchNeverAlwaysAllowed(t *testing.T) {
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
	if ok, reason, _ := g.Check(ctxWithChat(t), "browser",
		`{"action":"extract","Action":"click","selector":"#x"}`); !ok {
		t.Fatalf("mismatched call denied outright (want prompt): %s", reason)
	}
	if prompted != 1 {
		t.Fatalf("mismatched call prompted %d times, want 1 (always-allow leaked)", prompted)
	}
}
