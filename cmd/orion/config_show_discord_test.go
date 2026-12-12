package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `orion config show` prints the discord toggle state with
// allowlist sizes (M-E1) — and never the token.
func TestConfigShowPrintsDiscordState(t *testing.T) {
	writeConfig := func(t *testing.T, discordFields string) {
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
  ` + discordFields + `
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

	t.Run("absent is disabled", func(t *testing.T) {
		writeConfig(t, ``)
		out, _, err := captureOutput(func() error { return cmdConfig([]string{"show"}) })
		if err != nil {
			t.Fatalf("config show: %v", err)
		}
		if !strings.Contains(out, "discord: disabled (not configured)") {
			t.Errorf("config show does not mark absent discord disabled, output:\n%s", out)
		}
	})

	t.Run("enabled shows allowlist sizes, never the token", func(t *testing.T) {
		writeConfig(t, `"discord": {"enabled": true, "token": "fake-discord-token-for-tests-only-0123456789", "allowed_user_ids": ["222222222222222222"], "allowed_channel_ids": ["444444444444444444", "555555555555555555"]},`)
		out, _, err := captureOutput(func() error { return cmdConfig([]string{"show"}) })
		if err != nil {
			t.Fatalf("config show: %v", err)
		}
		want := "discord: enabled allowed_users=1 allowed_channels=2 token=****"
		if !strings.Contains(out, want) {
			t.Errorf("config show missing %q, output:\n%s", want, out)
		}
		if strings.Contains(out, "fake-discord-token") {
			t.Errorf("config show leaked the discord token:\n%s", out)
		}
	})
}
