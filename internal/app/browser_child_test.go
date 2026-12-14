package app

// M-C9c (P2-8c): browser execs a local Chromium and drives network
// + JS, so it is a parent-turn tool only — excluded from the child
// registry even when configured, exactly like image_generate and
// text_to_speech.

import (
	"testing"

	"github.com/irfan/orion/internal/config"
)

func TestChildRegistryExcludesBrowser(t *testing.T) {
	cfg := testSubagentConfig(5)
	cfg.Browser = &config.BrowserConfig{}
	childReg, err := newChildRegistry(cfg, nil)
	if err != nil {
		t.Fatalf("newChildRegistry: %v", err)
	}
	if _, ok := childReg.Get("browser"); ok {
		t.Fatal("child registry has browser, want it excluded (a subagent must never exec a browser unseen)")
	}
	if deps := browserDeps(testSubagentConfig(5)); deps.Enabled {
		t.Fatalf("browserDeps without config = %+v, want disabled (off)", deps)
	}
	// Session-only config: headless off, session on, deps carry both.
	off := false
	cfg2 := testSubagentConfig(5)
	cfg2.Browser = &config.BrowserConfig{Enabled: &off, Session: &config.BrowserSessionConfig{Enabled: true}}
	if deps := browserDeps(cfg2); deps.Enabled || !deps.SessionEnabled {
		t.Fatalf("session-only browserDeps = %+v, want headless off + session on", deps)
	}
}
