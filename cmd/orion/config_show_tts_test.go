package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `orion config show` prints the text_to_speech toggle state
// with its configured backend and model/voice (owner order
// 2026-12-11: explicit on/off, live OFF). A custom command is
// reported as such, never echoed.
func TestConfigShowPrintsTTSState(t *testing.T) {
	writeConfig := func(t *testing.T, ttsFields string) {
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
  ` + ttsFields + `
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
		if !strings.Contains(out, "text_to_speech: disabled (not configured)") {
			t.Errorf("config show does not mark absent text_to_speech disabled, output:\n%s", out)
		}
	})

	t.Run("explicit off shows backend and model", func(t *testing.T) {
		writeConfig(t, `"text_to_speech": {"enabled": false, "backend": "indic", "voice": "female", "model_dir": "/home/test/models/indic-tiny-tts-bengali"},`)
		out, _, err := captureOutput(func() error { return cmdConfig([]string{"show"}) })
		if err != nil {
			t.Fatalf("config show: %v", err)
		}
		want := "text_to_speech: disabled backend=indic model=/home/test/models/indic-tiny-tts-bengali voice=female"
		if !strings.Contains(out, want) {
			t.Errorf("config show missing %q, output:\n%s", want, out)
		}
	})

	t.Run("empty section is off with indic defaults", func(t *testing.T) {
		writeConfig(t, `"text_to_speech": {},`)
		out, _, err := captureOutput(func() error { return cmdConfig([]string{"show"}) })
		if err != nil {
			t.Fatalf("config show: %v", err)
		}
		if !strings.Contains(out, "text_to_speech: disabled backend=indic") ||
			!strings.Contains(out, "indic-tiny-tts-bengali") ||
			!strings.Contains(out, "voice=female") {
			t.Errorf("config show does not show {} as disabled indic, output:\n%s", out)
		}
	})

	t.Run("enabled flite fallback", func(t *testing.T) {
		writeConfig(t, `"text_to_speech": {"enabled": true, "backend": "flite"},`)
		out, _, err := captureOutput(func() error { return cmdConfig([]string{"show"}) })
		if err != nil {
			t.Fatalf("config show: %v", err)
		}
		want := "text_to_speech: enabled backend=flite voice=kal synthesizer=ffmpeg-flite"
		if !strings.Contains(out, want) {
			t.Errorf("config show missing %q, output:\n%s", want, out)
		}
	})
}
