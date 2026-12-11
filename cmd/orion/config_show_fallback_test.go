package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestConfigShowPrintsFallbackProviders (M-B1b, P1-1 follow-up):
// `orion config show` prints the configured fallback provider chain
// on a `fallback_providers:` line — the configured names in order —
// and an honest `(none)` when the chain is empty/unset.
func TestConfigShowPrintsFallbackProviders(t *testing.T) {
	t.Run("configured chain", func(t *testing.T) {
		home := scratchHome(t)
		dataDir := filepath.Join(home, ".orion")
		if err := os.MkdirAll(dataDir, 0o700); err != nil {
			t.Fatal(err)
		}
		cfgJSON := `{
  "default_provider": "ollama",
  "providers": {
    "ollama": {"name": "ollama", "api_key": "", "base_url": "http://127.0.0.1:11434/v1", "model": "test-model"},
    "deepseek": {"name": "deepseek", "api_key": "test-placeholder-key", "base_url": "https://api.deepseek.com/v1", "model": "deepseek-chat"},
    "openrouter": {"name": "openrouter", "api_key": "test-placeholder-key", "base_url": "https://openrouter.ai/api/v1", "model": "test-model"}
  },
  "fallback_providers": ["deepseek", "openrouter"],
  "telegram_token": "",
  "data_dir": "` + dataDir + `",
  "max_steps": 20,
  "timeout_seconds": 120,
  "sandbox": {"enabled": false}
}`
		if err := os.WriteFile(filepath.Join(dataDir, "config.json"), []byte(cfgJSON), 0o600); err != nil {
			t.Fatal(err)
		}
		out, _, err := captureOutput(func() error { return cmdConfig([]string{"show"}) })
		if err != nil {
			t.Fatalf("config show: %v", err)
		}
		if !strings.Contains(out, "fallback_providers: [deepseek, openrouter]") {
			t.Errorf("config show does not print the configured chain, output:\n%s", out)
		}
	})

	t.Run("empty chain", func(t *testing.T) {
		scratchHome(t)
		out, _, err := captureOutput(func() error { return cmdConfig([]string{"show"}) })
		if err != nil {
			t.Fatalf("config show: %v", err)
		}
		if !strings.Contains(out, "fallback_providers:") {
			t.Errorf("config show has no fallback_providers line, output:\n%s", out)
		}
		if !strings.Contains(out, "fallback_providers: (none)") {
			t.Errorf("config show does not mark the empty chain honestly, output:\n%s", out)
		}
	})
}
