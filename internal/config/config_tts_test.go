package config

// M-C9b (P2-8b): text_to_speech config — absent means the
// text_to_speech tool is OFF; present means a local synthesizer
// (default: ffmpeg's flite filter) is enabled explicitly.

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
	if _, _, _, enabled := cfg.TextToSpeechSettings(); enabled {
		t.Fatal("TextToSpeechSettings enabled with no text_to_speech config")
	}
}

func TestTextToSpeechLocalDefaults(t *testing.T) {
	// The minimal opt-in: an empty section enables the local
	// backend with the default voice and no custom command (the
	// tool builds the ffmpeg flite argv).
	cfg, err := loadTTSConfig(t, `{
  "default_provider": "ollama",
  "data_dir": "__DIR__",
  "text_to_speech": {}
}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	voice, command, outputDir, enabled := cfg.TextToSpeechSettings()
	if !enabled || voice != "kal" || len(command) != 0 || outputDir != "" {
		t.Fatalf("settings = voice %q command %v out %q enabled %v, want kal/none/default/true",
			voice, command, outputDir, enabled)
	}
}

func TestTextToSpeechCustomCommand(t *testing.T) {
	cfg, err := loadTTSConfig(t, `{
  "default_provider": "ollama",
  "data_dir": "__DIR__",
  "text_to_speech": {
    "backend": "local",
    "voice": "en",
    "command": ["espeak-ng", "-v", "{voice}", "-f", "{textfile}", "-w", "{output}"],
    "output_dir": "~/Music/tts"
  }
}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	voice, command, outputDir, enabled := cfg.TextToSpeechSettings()
	if !enabled || voice != "en" || outputDir != "~/Music/tts" {
		t.Fatalf("settings = voice %q out %q enabled %v, want en/~/Music/tts/true", voice, outputDir, enabled)
	}
	if len(command) != 7 || command[0] != "espeak-ng" {
		t.Fatalf("command = %v, want the configured argv", command)
	}
}

func TestTextToSpeechValidateErrors(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"unknown backend", `{"default_provider":"ollama","data_dir":"__DIR__","text_to_speech":{"backend":"provider"}}`, "backend"},
		{"bad voice", `{"default_provider":"ollama","data_dir":"__DIR__","text_to_speech":{"voice":"a b:c"}}`, "voice"},
		{"command without output placeholder", `{"default_provider":"ollama","data_dir":"__DIR__","text_to_speech":{"command":["espeak-ng","-f","{textfile}"]}}`, "{output}"},
		{"command unknown placeholder", `{"default_provider":"ollama","data_dir":"__DIR__","text_to_speech":{"command":["espeak-ng","{text}","-w","{output}"]}}`, "placeholder"},
		{"command empty element", `{"default_provider":"ollama","data_dir":"__DIR__","text_to_speech":{"command":["","{output}"]}}`, "command"},
		{"relative output_dir", `{"default_provider":"ollama","data_dir":"__DIR__","text_to_speech":{"output_dir":"relative/dir"}}`, "output_dir"},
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
