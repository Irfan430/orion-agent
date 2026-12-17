package permissions

import (
	"strings"
	"testing"
)

func TestGateBrowserSummaryTypeScroll(t *testing.T) {
	s := browserSummary(`{"action":"type","selector":"#q","value":"hello world","expect_origin":"https://example.com"}`)
	for _, want := range []string{"type", "https://example.com", "#q", "hello world"} {
		if !strings.Contains(s, want) {
			t.Errorf("type summary %q missing %q", s, want)
		}
	}
	if strings.Index(s, "https://example.com") > strings.Index(s, "hello world") {
		t.Errorf("origin must precede value on card: %q", s)
	}
	s = browserSummary(`{"action":"scroll","direction":"down","expect_origin":"https://example.com"}`)
	if !strings.Contains(s, "scroll") || !strings.Contains(s, "down") || !strings.Contains(s, "https://example.com") {
		t.Errorf("scroll summary = %q", s)
	}
	if !browserSessionAction("browser", `{"action":"type","selector":"#q","value":"x","expect_origin":"https://example.com"}`) {
		t.Error("type must be a session action (always-allow never covers)")
	}
	if !browserSessionAction("browser", `{"action":"scroll","direction":"up","expect_origin":"https://example.com"}`) {
		t.Error("scroll must be a session action")
	}
}
