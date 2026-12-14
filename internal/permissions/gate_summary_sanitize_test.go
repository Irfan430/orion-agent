package permissions

import (
	"strings"
	"testing"
	"unicode"
)

// TestRequestSummaryStripsTerminalControls (CLI gate review P2-3):
// the summary is printed to a terminal (CLI prompt, --yes log) and
// shown on approval cards, and its detail is model-controlled. Raw
// C0/C1 controls (ESC sequences can clear/rewrite the prompt, a
// newline can fake a second "Approve? [y/N]") and bidi controls
// (visual spoofing of the command) must never reach the surface.
func TestRequestSummaryStripsTerminalControls(t *testing.T) {
	// JSON escapes decode to: ESC[2J ESC[31m, BEL, CSI (U+009B),
	// RLO (U+202E), LRI (U+2066), a newline faking a prompt, tab.
	args := `{"command":"echo \u001b[2J\u001b[31mred\u0007\u009b31m \u202egnp.exe\u2066\nApprove? [y/N] y\trm x"}`
	got := RequestSummary("shell_exec", args)
	for _, r := range got {
		if unicode.IsControl(r) {
			t.Errorf("summary contains control rune %U: %q", r, got)
		}
		switch r {
		case '\u202a', '\u202b', '\u202c', '\u202d', '\u202e',
			'\u2066', '\u2067', '\u2068', '\u2069',
			'\u200e', '\u200f', '\u061c':
			t.Errorf("summary contains bidi control %U: %q", r, got)
		}
	}
	if strings.Contains(got, "\n") {
		t.Errorf("summary spans lines (fake-prompt spoof): %q", got)
	}
	// The readable command survives sanitisation.
	for _, want := range []string{"shell_exec (destructive):", "echo", "red", "gnp.exe", "rm x"} {
		if !strings.Contains(got, want) {
			t.Errorf("summary %q lost %q", got, want)
		}
	}
}

// TestApprovalRequestSummarySanitisesStoredSummary: a summary
// restored from the pending-card store is printed the same way, so
// it gets the same treatment even if it was persisted before
// sanitisation existed.
func TestApprovalRequestSummarySanitisesStoredSummary(t *testing.T) {
	req := ApprovalRequest{Tool: "shell_exec", StoredSummary: "shell_exec (destructive): echo \x1b[2Jhi\u202ethere"}
	got := req.Summary()
	for _, r := range got {
		if unicode.IsControl(r) || r == '\u202e' {
			t.Errorf("stored summary contains %U: %q", r, got)
		}
	}
	if !strings.Contains(got, "echo") || !strings.Contains(got, "here") {
		t.Errorf("stored summary %q lost its readable text", got)
	}
}
