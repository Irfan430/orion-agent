package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestConfigShowPrintsBudgetFields (M-B3b, P1-3 follow-up):
// `orion config show` prints the per-chat daily token budget and
// the daily budget alert threshold on their own lines — the
// configured values when set, and honest `(unlimited)` /
// `(disabled)` when each is 0.
func TestConfigShowPrintsBudgetFields(t *testing.T) {
	writeConfig := func(t *testing.T, budgetFields string) {
		t.Helper()
		home := scratchHome(t)
		dataDir := filepath.Join(home, ".orion")
		if err := os.MkdirAll(dataDir, 0o700); err != nil {
			t.Fatal(err)
		}
		cfgJSON := `{
  "default_provider": "ollama",
  "providers": {
    "ollama": {"name": "ollama", "api_key": "", "base_url": "http://127.0.0.1:11434/v1", "model": "test-model"}
  },
  ` + budgetFields + `
  "telegram_token": "",
  "data_dir": "` + dataDir + `",
  "max_steps": 20,
  "timeout_seconds": 120,
  "sandbox": {"enabled": false}
}`
		if err := os.WriteFile(filepath.Join(dataDir, "config.json"), []byte(cfgJSON), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("configured values", func(t *testing.T) {
		writeConfig(t, `"per_chat_daily_token_budget": 120000,
  "daily_budget_alert_threshold_tokens": 80000,`)
		out, _, err := captureOutput(func() error { return cmdConfig([]string{"show"}) })
		if err != nil {
			t.Fatalf("config show: %v", err)
		}
		if !strings.Contains(out, "per_chat_daily_token_budget: 120000") {
			t.Errorf("config show does not print the configured daily budget, output:\n%s", out)
		}
		if !strings.Contains(out, "daily_budget_alert_threshold_tokens: 80000") {
			t.Errorf("config show does not print the configured alert threshold, output:\n%s", out)
		}
	})

	t.Run("zero values", func(t *testing.T) {
		writeConfig(t, `"per_chat_daily_token_budget": 0,
  "daily_budget_alert_threshold_tokens": 0,`)
		out, _, err := captureOutput(func() error { return cmdConfig([]string{"show"}) })
		if err != nil {
			t.Fatalf("config show: %v", err)
		}
		if !strings.Contains(out, "per_chat_daily_token_budget: (unlimited)") {
			t.Errorf("config show does not mark the unlimited daily budget honestly, output:\n%s", out)
		}
		if !strings.Contains(out, "daily_budget_alert_threshold_tokens: (disabled)") {
			t.Errorf("config show does not mark the disabled alert threshold honestly, output:\n%s", out)
		}
	})
}
