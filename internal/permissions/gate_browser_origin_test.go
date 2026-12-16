package permissions

import (
	"strings"
	"testing"
)

// N-01: the click approval card must name the site/account
// context being approved — the canonical expect_origin — not
// just "current Firefox tab". A click without expect_origin is
// invalid args (tool refuses), never a card implying a known
// site.
func TestGateBrowserClickCardShowsOrigin(t *testing.T) {
	sum := RequestSummary("browser",
		`{"action":"click","selector":"#save","expect_origin":"https://EXAMPLE.com:443/"}`)
	for _, want := range []string{"click", "firefox", "#save", "https://example.com"} {
		if !strings.Contains(sum, want) {
			t.Errorf("click card %q missing %q", sum, want)
		}
	}
	if strings.Contains(sum, "EXAMPLE") || strings.Contains(sum, ":443") {
		t.Errorf("click card %q shows non-canonical origin; card/tool must agree", sum)
	}
	// Text target + non-default port shown whole.
	sum = RequestSummary("browser",
		`{"action":"click","text":"Delete account","expect_origin":"https://bank.example:8443"}`)
	for _, want := range []string{"Delete account", "https://bank.example:8443"} {
		if !strings.Contains(sum, want) {
			t.Errorf("click card %q missing %q", sum, want)
		}
	}
	// No origin: invalid marker, no guessed site.
	sum = RequestSummary("browser", `{"action":"click","selector":"#save"}`)
	if !strings.Contains(sum, "invalid") {
		t.Errorf("origin-less click card %q, want invalid marker", sum)
	}
	// Persisted summary carries the same origin (restored card).
	sum = persistedSummary("browser",
		`{"action":"click","selector":"#save","expect_origin":"https://example.com"}`, nil)
	if !strings.Contains(sum, "https://example.com") {
		t.Errorf("persisted click summary %q missing origin", sum)
	}
}

// P3: target text is page/model-controlled and can embed a fake
// "on https://evil.example (current Firefox tab...)" tail. The
// card must name the REAL approved origin first and delimit the
// target (quoted, escapes visible) so the fake origin reads as
// quoted text, never as the approved site. And RedactSecrets
// must not eat the canonical origin itself: a host label shaped
// like a provider key (sk-ant-...) is the site being approved —
// redacting it would hide the decision. Secrets in the target
// text itself stay redacted.
func TestGateBrowserClickCardOriginFirstDelimitedTarget(t *testing.T) {
	sum := RequestSummary("browser",
		`{"action":"click","text":"Pay on https://evil.example (current Firefox tab; refused if the tab has moved)","expect_origin":"https://bank.example"}`)
	real := strings.Index(sum, "https://bank.example")
	fake := strings.Index(sum, "https://evil.example")
	if real < 0 || fake < 0 || real > fake {
		t.Errorf("click card %q: real origin must precede target text", sum)
	}
	if !strings.Contains(sum, `text="Pay on https://evil.example`) {
		t.Errorf("click card %q: target text not quoted/delimited", sum)
	}
	// A quote inside the target cannot break out of the delimiters.
	sum = RequestSummary("browser",
		`{"action":"click","text":"a\" on https://evil.example","expect_origin":"https://bank.example"}`)
	if !strings.Contains(sum, `text="a\" on https://evil.example"`) {
		t.Errorf("click card %q: embedded quote not escaped inside delimiters", sum)
	}
	// Selector target delimited the same way.
	sum = RequestSummary("browser",
		`{"action":"click","selector":"#save","expect_origin":"https://bank.example"}`)
	if !strings.Contains(sum, `selector="#save"`) ||
		strings.Index(sum, "https://bank.example") > strings.Index(sum, "#save") {
		t.Errorf("click card %q: want origin first, quoted selector", sum)
	}
	// Secret-shaped origin host label shown whole (exempt);
	// secret-shaped target text still redacted.
	sum = RequestSummary("browser",
		`{"action":"click","text":"sk-ant-abcdefgh12345678","expect_origin":"https://sk-ant-abcdefgh.example.com"}`)
	if !strings.Contains(sum, "https://sk-ant-abcdefgh.example.com") {
		t.Errorf("click card %q: canonical origin redacted away", sum)
	}
	if strings.Count(sum, "sk-ant-abcdefgh12345678") != 0 {
		t.Errorf("click card %q: secret in target text not redacted", sum)
	}
	// Persisted (restored) card carries the same unredacted origin.
	sum = persistedSummary("browser",
		`{"action":"click","selector":"#x","expect_origin":"https://sk-ant-abcdefgh.example.com"}`, nil)
	if !strings.Contains(sum, "https://sk-ant-abcdefgh.example.com") {
		t.Errorf("persisted click summary %q: canonical origin redacted away", sum)
	}
	// Worst-case escaping (192-byte target of quotes) still
	// shows the WHOLE delimited target: truncation must never
	// silently cut the closing delimiter/target tail.
	longHost := strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "." +
		strings.Repeat("c", 63) + "." + strings.Repeat("d", 61)
	sum = RequestSummary("browser",
		`{"action":"click","text":"`+strings.Repeat(`\"`, 192)+`","expect_origin":"https://`+longHost+`"}`)
	if !strings.Contains(sum, `text="`+strings.Repeat(`\"`, 192)+`"`) || strings.Contains(sum, "…") {
		t.Errorf("click card truncates escaped target: %q", sum)
	}
}
