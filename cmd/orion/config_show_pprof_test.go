package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestConfigShowPrintsPprofState (M-B4b, P2-22 follow-up):
// `orion config show` prints the debug pprof state on its own
// line — enabled with the effective port (config port 0 means
// the 6060 default) when debug.pprof_enabled is true, and an
// honest `(disabled)` when it is false.
func TestConfigShowPrintsPprofState(t *testing.T) {
	writeConfig := func(t *testing.T, debugFields string) {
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
  ` + debugFields + `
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

	t.Run("enabled with configured port", func(t *testing.T) {
		writeConfig(t, `"debug": {"pprof_enabled": true, "pprof_port": 16060},`)
		out, _, err := captureOutput(func() error { return cmdConfig([]string{"show"}) })
		if err != nil {
			t.Fatalf("config show: %v", err)
		}
		if !strings.Contains(out, "debug_pprof: enabled (port 16060)") {
			t.Errorf("config show does not print the enabled pprof state with its port, output:\n%s", out)
		}
	})

	t.Run("enabled with default port", func(t *testing.T) {
		writeConfig(t, `"debug": {"pprof_enabled": true, "pprof_port": 0},`)
		out, _, err := captureOutput(func() error { return cmdConfig([]string{"show"}) })
		if err != nil {
			t.Fatalf("config show: %v", err)
		}
		if !strings.Contains(out, "debug_pprof: enabled (port 6060)") {
			t.Errorf("config show does not print the effective default pprof port 6060 for port 0, output:\n%s", out)
		}
	})

	t.Run("disabled", func(t *testing.T) {
		writeConfig(t, `"debug": {"pprof_enabled": false, "pprof_port": 0},`)
		out, _, err := captureOutput(func() error { return cmdConfig([]string{"show"}) })
		if err != nil {
			t.Fatalf("config show: %v", err)
		}
		if !strings.Contains(out, "debug_pprof: (disabled)") {
			t.Errorf("config show does not mark the disabled pprof endpoint honestly, output:\n%s", out)
		}
	})
}
