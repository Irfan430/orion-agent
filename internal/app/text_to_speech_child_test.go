package app

// M-C9b (P2-8b): text_to_speech execs a local synthesizer binary
// and writes a file, so it is a parent-turn tool only — excluded
// from the child registry even when configured, exactly like
// image_generate and the cron/computer-use tools.

import (
	"testing"

	"github.com/irfan/orion/internal/config"
)

func TestChildRegistryExcludesTextToSpeech(t *testing.T) {
	cfg := testSubagentConfig(5)
	cfg.TextToSpeech = &config.TextToSpeechConfig{Backend: "local"}
	childReg, err := newChildRegistry(cfg, nil)
	if err != nil {
		t.Fatalf("newChildRegistry: %v", err)
	}
	if _, ok := childReg.Get("text_to_speech"); ok {
		t.Fatal("child registry has text_to_speech, want it excluded (a subagent must never exec the synthesizer unseen)")
	}
	// The conversion helper: absent config is gated off.
	if deps := ttsDeps(testSubagentConfig(5)); deps.Enabled {
		t.Fatalf("ttsDeps without config = %+v, want disabled (off)", deps)
	}
}
