package messaging

import (
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/core"
)

// M-G5: the footer trust segment — sandbox + redaction state on
// the same one line, only when the app stamped it (config
// footer_trust_state, nil = on). Unstamped stats render exactly
// as before.
func TestFormatFooterTrustSegment(t *testing.T) {
	base := core.TurnStats{Provider: "deepseek", Model: "deepseek-chat", Tokens: 1240, Steps: 3, Duration: 4200 * time.Millisecond}

	stats := base
	if got, want := FormatFooter(&stats), "— deepseek-chat · 1,240 tokens · 3 steps · 4.2s"; got != want {
		t.Errorf("unstamped: got %q, want %q", got, want)
	}

	stats = base
	stats.TrustState, stats.SandboxOn, stats.RedactionOn = true, true, true
	if got, want := FormatFooter(&stats), "— deepseek-chat · 1,240 tokens · 3 steps · 4.2s · sandbox on · redaction on"; got != want {
		t.Errorf("sandbox on: got %q, want %q", got, want)
	}

	// Enabled but host-unavailable must not claim "on" (P3).
	stats.SandboxUnavailable = true
	if got, want := FormatFooter(&stats), "— deepseek-chat · 1,240 tokens · 3 steps · 4.2s · sandbox unavailable · redaction on"; got != want {
		t.Errorf("sandbox unavailable: got %q, want %q", got, want)
	}
	stats.SandboxUnavailable = false

	stats.SandboxOn = false
	stats.MemoriesUsed = 2
	got := FormatFooter(&stats)
	if want := "— deepseek-chat · 1,240 tokens · 3 steps · 4.2s · sandbox off · redaction on · 2 memories"; got != want {
		t.Errorf("sandbox off + memories: got %q, want %q", got, want)
	}
	if strings.Contains(got, "\n") {
		t.Errorf("footer must stay one line: %q", got)
	}
}
