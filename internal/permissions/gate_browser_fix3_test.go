package permissions

import (
	"strings"
	"testing"
)

// Fix3 gate: a hidden query/fragment is marked, never silent;
// an over-long host (card-truncation attack) is invalid, not
// shown truncated with the real domain cut off.
func TestGateBrowserFix3Summary(t *testing.T) {
	s := RequestSummary("browser", `{"action":"navigate","url":"https://example.com/transfer?amount=9#x"}`)
	if !strings.Contains(s, "example.com/transfer") || !strings.Contains(s, "query/fragment hidden") {
		t.Errorf("summary = %q, want host/path plus query-hidden marker", s)
	}
	if strings.Contains(s, "amount=9") {
		t.Errorf("summary leaks query: %q", s)
	}
	longHost := "https://" + strings.Repeat("good.", 60) + "evil.example/"
	s = RequestSummary("browser", `{"action":"navigate","url":"`+longHost+`"}`)
	if !strings.Contains(s, "invalid") {
		t.Errorf("long-host summary = %q, want invalid marker", s)
	}
}
