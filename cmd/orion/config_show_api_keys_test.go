package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestConfigShowPrintsAPIKeyCount (M-C3, P2-4): `orion config
// show` reports how many keys a provider has configured — count
// only, never a value — and a pool-only entry (api_keys without
// api_key) shows as set, not "(not set)".
func TestConfigShowPrintsAPIKeyCount(t *testing.T) {
	home := scratchHome(t)
	dataDir := filepath.Join(home, ".orion")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	cfgJSON := `{
  "default_provider": "deepseek",
  "providers": {
    "deepseek": {"name": "deepseek", "api_keys": ["fake-key-one-not-real", "fake-key-two-not-real"], "base_url": "https://api.deepseek.com/v1", "model": "deepseek-flash"},
    "ollama": {"name": "ollama", "base_url": "http://127.0.0.1:11434", "model": "test-model"}
  },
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
	if !strings.Contains(out, "provider api_key: **** (2 keys configured)") {
		t.Errorf("config show does not report the active provider's key count, output:\n%s", out)
	}
	if !strings.Contains(out, "api_keys=2") {
		t.Errorf("config show per-provider line has no api_keys count, output:\n%s", out)
	}
	if !strings.Contains(out, "api_keys=0") {
		t.Errorf("config show does not report the keyless provider's zero count, output:\n%s", out)
	}
	for _, fake := range []string{"fake-key-one-not-real", "fake-key-two-not-real"} {
		if strings.Contains(out, fake) {
			t.Errorf("config show leaked a key value (%s), output:\n%s", fake, out)
		}
	}
}
