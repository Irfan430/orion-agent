package config

// Background-review config (P2-10): opt-in, default OFF — the
// loop spends model tokens and proposes memory/skill changes, so
// absent block = OFF, absent enabled field = OFF, exactly like
// text_to_speech / speech_to_text.

import (
	"strings"
	"testing"
)

func TestBackgroundReviewOffByDefault(t *testing.T) {
	cfg, err := loadTTSConfig(t, `{"default_provider":"ollama","data_dir":"__DIR__"}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.BackgroundReview != nil {
		t.Fatalf("BackgroundReview = %+v, want nil (off) when absent", cfg.BackgroundReview)
	}
	s := cfg.BackgroundReviewSettings()
	if s.Configured || s.Enabled {
		t.Fatalf("settings = %+v, want unconfigured + disabled", s)
	}
	if s.TokenBudget != 4000 || s.MinTurns != 3 {
		t.Fatalf("defaults = budget %d min_turns %d, want 4000/3", s.TokenBudget, s.MinTurns)
	}
}

func TestBackgroundReviewEmptySectionIsOffWithDefaults(t *testing.T) {
	cfg, err := loadTTSConfig(t, `{"default_provider":"ollama","data_dir":"__DIR__","background_review":{}}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s := cfg.BackgroundReviewSettings()
	if !s.Configured || s.Enabled {
		t.Fatalf("settings = %+v, want configured but disabled for {}", s)
	}
	if s.TokenBudget != 4000 || s.MinTurns != 3 {
		t.Fatalf("defaults = budget %d min_turns %d, want 4000/3", s.TokenBudget, s.MinTurns)
	}
}

func TestBackgroundReviewEnabledExplicit(t *testing.T) {
	cfg, err := loadTTSConfig(t, `{"default_provider":"ollama","data_dir":"__DIR__","background_review":{"enabled":true,"token_budget":2500,"min_turns":5}}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s := cfg.BackgroundReviewSettings()
	if !s.Enabled || s.TokenBudget != 2500 || s.MinTurns != 5 {
		t.Fatalf("settings = %+v, want enabled budget=2500 min_turns=5", s)
	}
}

func TestBackgroundReviewValidateErrors(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"budget too small", `{"default_provider":"ollama","data_dir":"__DIR__","background_review":{"enabled":true,"token_budget":100}}`, "token_budget"},
		{"budget absurd", `{"default_provider":"ollama","data_dir":"__DIR__","background_review":{"enabled":true,"token_budget":99999999}}`, "token_budget"},
		{"budget negative", `{"default_provider":"ollama","data_dir":"__DIR__","background_review":{"token_budget":-5}}`, "token_budget"},
		{"min_turns absurd", `{"default_provider":"ollama","data_dir":"__DIR__","background_review":{"enabled":true,"min_turns":500}}`, "min_turns"},
		{"min_turns negative", `{"default_provider":"ollama","data_dir":"__DIR__","background_review":{"min_turns":-1}}`, "min_turns"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadTTSConfig(t, tc.body)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load err = %v, want containing %q", err, tc.want)
			}
		})
	}
}
