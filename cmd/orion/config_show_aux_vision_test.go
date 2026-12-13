package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestConfigShowPrintsResolvedAuxVisionRoute: `orion config show`
// prints the RESOLVED aux-vision route — explicit or auto-discovered
// provider/model, or none with the reason — never a secret. Before
// this, an auto-discovered route printed only "auto-discovery (not
// configured)", which read as "no route" (night2 vision root cause).
func TestConfigShowPrintsResolvedAuxVisionRoute(t *testing.T) {
	write := func(t *testing.T, extra string) string {
		t.Helper()
		home := scratchHome(t)
		dataDir := filepath.Join(home, ".orion")
		if err := os.MkdirAll(dataDir, 0o700); err != nil {
			t.Fatal(err)
		}
		cfgJSON := `{
  "default_provider": "ollama",
  "providers": {
    "ollama": {"name": "ollama", "base_url": "http://127.0.0.1:11434/v1", "model": "llama3.1"},
    "deepseek": {"name": "deepseek", "api_key": "fake-aux-key-not-real", "base_url": "https://api.deepseek.com/v1", "model": "deepseek-flash"}
  },` + extra + `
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
		if strings.Contains(out, "fake-aux-key-not-real") {
			t.Errorf("config show leaked the aux provider key, output:\n%s", out)
		}
		return out
	}

	t.Run("auto-discovered", func(t *testing.T) {
		out := write(t, "")
		if !strings.Contains(out, "aux_vision: deepseek/deepseek-flash (auto-discovered)") {
			t.Errorf("config show does not print the auto-discovered route, output:\n%s", out)
		}
	})

	t.Run("explicit", func(t *testing.T) {
		// Empty model resolves to the entry's configured model.
		out := write(t, `
  "aux_vision": {"provider": "deepseek"},`)
		if !strings.Contains(out, "aux_vision: deepseek/deepseek-flash (explicit)") {
			t.Errorf("config show does not print the resolved explicit route, output:\n%s", out)
		}
	})

	t.Run("none with reason", func(t *testing.T) {
		scratchHome(t) // merged defaults only: vision entries are keyless
		out, _, err := captureOutput(func() error { return cmdConfig([]string{"show"}) })
		if err != nil {
			t.Fatalf("config show: %v", err)
		}
		if !strings.Contains(out, "aux_vision: none (") || !strings.Contains(out, "no keyed vision-capable provider") {
			t.Errorf("config show does not print none with reason, output:\n%s", out)
		}
	})
}
