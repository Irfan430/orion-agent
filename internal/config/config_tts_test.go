package config

// Text-to-speech config: an explicit enabled toggle (owner
// order 2026-12-11). Absent block = OFF; absent enabled field
// = OFF (this replaces M-C9b's "{} = enabled" — the live config
// was the only consumer and the owner wants it OFF).
// {"enabled": true} turns on the configured backend, Indic
// Tiny TTS Bengali (local ONNX) by default; flite remains the
// emergency fallback backend.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadTTSConfig(t *testing.T, body string) (*Config, error) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	full := strings.Replace(body, "__DIR__", dir, 1)
	if err := os.WriteFile(path, []byte(full), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func TestTextToSpeechOffByDefault(t *testing.T) {
	cfg, err := loadTTSConfig(t, `{"default_provider":"ollama","data_dir":"__DIR__"}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.TextToSpeech != nil {
		t.Fatalf("TextToSpeech = %+v, want nil (off) when absent", cfg.TextToSpeech)
	}
	s := cfg.TextToSpeechSettings()
	if s.Configured || s.Enabled {
		t.Fatalf("settings = %+v, want unconfigured + disabled with no text_to_speech config", s)
	}
}

func TestTextToSpeechEmptySectionIsOff(t *testing.T) {
	// The toggle: a present-but-empty section no longer enables
	// anything — enabled must be explicit.
	cfg, err := loadTTSConfig(t, `{
  "default_provider": "ollama",
  "data_dir": "__DIR__",
  "text_to_speech": {}
}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s := cfg.TextToSpeechSettings()
	if !s.Configured || s.Enabled {
		t.Fatalf("settings = %+v, want configured but disabled for {}", s)
	}
	if s.Backend != "indic" || s.Voice != "female" {
		t.Fatalf("backend/voice = %q/%q, want indic/female defaults", s.Backend, s.Voice)
	}
	if !strings.HasSuffix(s.ModelDir, filepath.Join(".orion", "models", "indic-tiny-tts-bengali")) {
		t.Fatalf("model dir = %q, want ~/.orion/models/indic-tiny-tts-bengali default", s.ModelDir)
	}
	if !strings.HasSuffix(s.Python, filepath.Join(".orion", "tts-venv", "bin", "python")) {
		t.Fatalf("python = %q, want ~/.orion/tts-venv/bin/python default", s.Python)
	}
}

func TestTextToSpeechExplicitOffKeepsBackend(t *testing.T) {
	cfg, err := loadTTSConfig(t, `{
  "default_provider": "ollama",
  "data_dir": "__DIR__",
  "text_to_speech": {
    "enabled": false,
    "backend": "indic",
    "voice": "male",
    "model_dir": "~/models/indic-tiny-tts-bengali",
    "python": "~/.orion/tts-venv/bin/python"
  }
}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s := cfg.TextToSpeechSettings()
	if s.Enabled || s.Backend != "indic" || s.Voice != "male" {
		t.Fatalf("settings = %+v, want disabled indic male", s)
	}
	if strings.HasPrefix(s.ModelDir, "~") || !strings.HasSuffix(s.ModelDir, filepath.Join("models", "indic-tiny-tts-bengali")) {
		t.Fatalf("model dir = %q, want ~ expanded", s.ModelDir)
	}
	if strings.HasPrefix(s.Python, "~") {
		t.Fatalf("python = %q, want ~ expanded", s.Python)
	}
}

func TestTextToSpeechEnabledIndicDefaults(t *testing.T) {
	cfg, err := loadTTSConfig(t, `{
  "default_provider": "ollama",
  "data_dir": "__DIR__",
  "text_to_speech": {"enabled": true}
}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s := cfg.TextToSpeechSettings()
	if !s.Enabled || s.Backend != "indic" || s.Voice != "female" || len(s.Command) != 0 || s.OutputDir != "" {
		t.Fatalf("settings = %+v, want enabled indic female, no command, default output", s)
	}
}

func TestTextToSpeechEnabledFliteFallback(t *testing.T) {
	cfg, err := loadTTSConfig(t, `{
  "default_provider": "ollama",
  "data_dir": "__DIR__",
  "text_to_speech": {"enabled": true, "backend": "flite"}
}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s := cfg.TextToSpeechSettings()
	if !s.Enabled || s.Backend != "flite" || s.Voice != "kal" {
		t.Fatalf("settings = %+v, want enabled flite kal", s)
	}
}

func TestTextToSpeechCustomCommand(t *testing.T) {
	cfg, err := loadTTSConfig(t, `{
  "default_provider": "ollama",
  "data_dir": "__DIR__",
  "text_to_speech": {
    "enabled": true,
    "backend": "local",
    "voice": "en",
    "command": ["espeak-ng", "-v", "{voice}", "-f", "{textfile}", "-w", "{output}"],
    "output_dir": "~/Music/tts"
  }
}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s := cfg.TextToSpeechSettings()
	if !s.Enabled || s.Backend != "local" || s.Voice != "en" || s.OutputDir != "~/Music/tts" {
		t.Fatalf("settings = %+v, want enabled local en ~/Music/tts", s)
	}
	if len(s.Command) != 7 || s.Command[0] != "espeak-ng" {
		t.Fatalf("command = %v, want the configured argv", s.Command)
	}
}

func TestTextToSpeechValidateErrors(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"unknown backend", `{"default_provider":"ollama","data_dir":"__DIR__","text_to_speech":{"enabled":true,"backend":"provider"}}`, "backend"},
		{"bad voice", `{"default_provider":"ollama","data_dir":"__DIR__","text_to_speech":{"voice":"a b:c"}}`, "voice"},
		{"command without output placeholder", `{"default_provider":"ollama","data_dir":"__DIR__","text_to_speech":{"command":["espeak-ng","-f","{textfile}"]}}`, "{output}"},
		{"command unknown placeholder", `{"default_provider":"ollama","data_dir":"__DIR__","text_to_speech":{"command":["espeak-ng","{text}","-w","{output}"]}}`, "placeholder"},
		{"command empty element", `{"default_provider":"ollama","data_dir":"__DIR__","text_to_speech":{"command":["","{output}"]}}`, "command"},
		{"command placeholder binary", `{"default_provider":"ollama","data_dir":"__DIR__","text_to_speech":{"command":["{voice}","{output}"]}}`, "command"},
		{"relative output_dir", `{"default_provider":"ollama","data_dir":"__DIR__","text_to_speech":{"output_dir":"relative/dir"}}`, "output_dir"},
		{"relative model_dir", `{"default_provider":"ollama","data_dir":"__DIR__","text_to_speech":{"model_dir":"relative/model"}}`, "model_dir"},
		{"relative python path", `{"default_provider":"ollama","data_dir":"__DIR__","text_to_speech":{"python":"venv/bin/python"}}`, "python"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadTTSConfig(t, tc.body)
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.want)) {
				t.Fatalf("Load err = %v, want containing %q", err, tc.want)
			}
		})
	}
}
