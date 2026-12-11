package app

// M-C9a (P2-8a): image_generate spends provider balance, so it is
// a parent-turn tool only — excluded from the child registry even
// when image generation is configured, exactly like the cron and
// computer-use tools.

import (
	"testing"

	"github.com/irfan/orion/internal/config"
)

func TestChildRegistryExcludesImageGenerate(t *testing.T) {
	cfg := testSubagentConfig(5)
	cfg.ImageGeneration = &config.ImageGenerationConfig{Provider: "custom", Model: "fake-image-1"}
	childReg, err := newChildRegistry(cfg, nil)
	if err != nil {
		t.Fatalf("newChildRegistry: %v", err)
	}
	if _, ok := childReg.Get("image_generate"); ok {
		t.Fatal("child registry has image_generate, want it excluded (a subagent must never spend)")
	}
	// The conversion helper: absent config is gated off, present
	// config resolves through the named provider.
	if deps := imageGenDeps(testSubagentConfig(5)); deps.BaseURL != "" || deps.Model != "" {
		t.Fatalf("imageGenDeps without config = %+v, want zero (off)", deps)
	}
}
