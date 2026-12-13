package app

import (
	"testing"

	"github.com/irfan/orion/internal/config"
	"github.com/irfan/orion/internal/core"
	"github.com/irfan/orion/internal/sandbox"
)

// M-G5: stampTrustState defaults the footer trust segment ON
// (footer_trust_state nil, mirroring telegram_footer), honours the
// explicit opt-out, and reports the effective sandbox state
// (sandbox on here only because the test enables it; the
// production default is off).
func TestStampTrustState(t *testing.T) {
	off := false

	a := &App{Config: &config.Config{Sandbox: sandbox.Config{Enabled: true}}}
	stats := &core.TurnStats{}
	a.stampTrustState(stats)
	if !stats.TrustState || !stats.SandboxOn || !stats.RedactionOn {
		t.Fatalf("enabled stamp = %+v, want trust/sandbox/redaction on", stats)
	}
	// Enabled-but-unavailable is stamped from the cached host
	// probe (P3), whatever this host's probe result is.
	if want := !sandbox.Available(); stats.SandboxUnavailable != want {
		t.Fatalf("SandboxUnavailable = %v, want %v (host probe)", stats.SandboxUnavailable, want)
	}

	a = &App{Config: &config.Config{Sandbox: sandbox.Config{Enabled: false}, FooterTrustState: &off}}
	stats = &core.TurnStats{}
	a.stampTrustState(stats)
	if stats.TrustState || stats.SandboxOn || !stats.RedactionOn {
		t.Fatalf("off stamp = %+v, want trust off, sandbox off, redaction on", stats)
	}

	// Nil safety: hand-built apps render the pre-M-G5 footer.
	(&App{}).stampTrustState(&core.TurnStats{})
	a.stampTrustState(nil)
}
