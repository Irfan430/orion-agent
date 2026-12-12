package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestConfigShowPrintsControlUIState (M-E6): `orion config show`
// prints the control UI state — enabled with the effective port,
// or an honest `(disabled)` (the default).
func TestConfigShowPrintsControlUIState(t *testing.T) {
	writeConfig := func(t *testing.T, fields string) {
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
  ` + fields + `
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
	t.Run("enabled with default port", func(t *testing.T) {
		writeConfig(t, `"control_ui": {"enabled": true, "port": 0},`)
		out, _, err := captureOutput(func() error { return cmdConfig([]string{"show"}) })
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "control_ui: enabled (port 8787, 127.0.0.1 only)") {
			t.Errorf("config show missing enabled control_ui line:\n%s", out)
		}
	})
	t.Run("disabled by default", func(t *testing.T) {
		writeConfig(t, ``)
		out, _, err := captureOutput(func() error { return cmdConfig([]string{"show"}) })
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "control_ui: (disabled)") {
			t.Errorf("config show missing disabled control_ui line:\n%s", out)
		}
	})
}
