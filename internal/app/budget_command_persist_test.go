// Owner order 2026-12-11 22:52 SGT (/budget command): setting the
// limit from Telegram must persist to config.json (0600) without
// dropping other sections — notably browser (live-enabled) and
// speech_to_text — and must take effect in enforcement at once.
package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/irfan/orion/internal/budget"
	"github.com/irfan/orion/internal/config"
)

func TestSetDailyBudgetPreservesBrowserAndSTTSections(t *testing.T) {
	a := testApp(t)
	defer a.Close()
	a.Budget = budget.New(0) // live posture: unlimited
	a.Config.Browser = &config.BrowserConfig{Binary: "chromium", NoSandbox: true}
	a.Config.SpeechToText = &config.SpeechToTextConfig{
		Enabled:  true,
		APIKey:   "test-stt-key",
		Model:    "whisper-large-v3",
		Language: "bn",
	}
	a.Config.DailyBudgetAlertThresholdTokens = 500000

	if err := a.SetDailyBudget(200000); err != nil {
		t.Fatalf("SetDailyBudget(200000): %v", err)
	}
	cfgPath := filepath.Join(a.Config.DataDir, "config.json")
	info, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatalf("stat config: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("config.json perm = %o, want 600", perm)
	}
	reloaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if reloaded.PerChatDailyTokenBudget != 200000 {
		t.Errorf("persisted budget = %d, want 200000", reloaded.PerChatDailyTokenBudget)
	}
	if reloaded.DailyBudgetAlertThresholdTokens != 500000 {
		t.Errorf("alert threshold = %d, want 500000 preserved", reloaded.DailyBudgetAlertThresholdTokens)
	}
	if reloaded.Browser == nil || reloaded.Browser.Binary != "chromium" || !reloaded.Browser.NoSandbox {
		t.Errorf("browser section not preserved: %+v", reloaded.Browser)
	}
	if reloaded.SpeechToText == nil || !reloaded.SpeechToText.Enabled ||
		reloaded.SpeechToText.Model != "whisper-large-v3" || reloaded.SpeechToText.Language != "bn" {
		t.Errorf("speech_to_text section not preserved: %+v", reloaded.SpeechToText)
	}

	// Enforcement reads the same shared Budget: the new limit
	// refuses an over-limit projection immediately, no restart.
	if err := a.Budget.Check(7, 200001); err == nil {
		t.Error("Budget.Check(200001) after set to 200000: want refusal, got nil")
	}
	// /budget off (0) lifts enforcement at once and persists.
	if err := a.SetDailyBudget(0); err != nil {
		t.Fatalf("SetDailyBudget(0): %v", err)
	}
	if err := a.Budget.Check(7, 10000000); err != nil {
		t.Errorf("Budget.Check after off: want unlimited, got %v", err)
	}
	reloaded, err = config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load after off: %v", err)
	}
	if reloaded.PerChatDailyTokenBudget != 0 {
		t.Errorf("persisted budget after off = %d, want 0", reloaded.PerChatDailyTokenBudget)
	}
	if reloaded.Browser == nil || reloaded.SpeechToText == nil {
		t.Error("browser/speech_to_text sections lost after off")
	}
}
