package config

import "testing"

// M-E5: ResolveProviderModel is the config half of cron override
// validation — provider must be known AND configured, a provider-only
// override resolves the entry's model, an explicit model (including a
// slash model id) is preserved, and a keyless paid provider is
// rejected at schedule time, not at fire time.
func TestResolveProviderModel(t *testing.T) {
	cfg := Default()
	cfg.Providers["openai"] = ProviderConfig{Name: "openai", APIKey: "test-fake-key", Model: "gpt-4o-mini"}
	delete(cfg.Providers, "anthropic")

	if p, m, err := cfg.ResolveProviderModel("OpenAI", ""); err != nil || p != "openai" || m != "gpt-4o-mini" {
		t.Errorf("provider-only = %q/%q err=%v, want openai/gpt-4o-mini", p, m, err)
	}
	if p, m, err := cfg.ResolveProviderModel("openai", "vendor/model-x"); err != nil || p != "openai" || m != "vendor/model-x" {
		t.Errorf("slash model = %q/%q err=%v, want preserved", p, m, err)
	}
	if _, _, err := cfg.ResolveProviderModel("nope", "m"); err == nil {
		t.Error("unknown provider: want error")
	}
	if _, _, err := cfg.ResolveProviderModel("anthropic", "claude-x"); err == nil {
		t.Error("known but unconfigured provider: want error")
	}
	// deepseek is configured in defaults but has no key: a cron job
	// pinned to it could never run, so it fails here.
	if _, _, err := cfg.ResolveProviderModel("deepseek", "deepseek-flash"); err == nil {
		t.Error("keyless paid provider: want error")
	}
	// ollama needs no key.
	if p, m, err := cfg.ResolveProviderModel("ollama", ""); err != nil || p != "ollama" || m != "llama3.1" {
		t.Errorf("ollama = %q/%q err=%v, want ollama/llama3.1", p, m, err)
	}
}
