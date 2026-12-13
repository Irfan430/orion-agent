package app

import (
	"testing"

	"github.com/irfan/orion/internal/config"
)

func TestAuxVisionDiscovery(t *testing.T) {
	// Merged defaults without keys: no route (presence != configured).
	cfg := &config.Config{Providers: map[string]config.ProviderConfig{
		"deepseek":  {Name: "deepseek", Model: "deepseek-flash"},
		"openai":    {Name: "openai", Model: "gpt-4o-mini"},
		"anthropic": {Name: "anthropic", Model: "claude-sonnet-4-5"},
		"ollama":    {Name: "ollama", Model: "llama3.1"},
		"or-free":   {Name: "or-free", Model: "or-free"},
	}}
	if d := auxVisionDeps(cfg); d.Describe != nil {
		t.Errorf("keyless defaults gave route %s/%s, want none", d.Provider, d.Model)
	}
	// Keyed deepseek-flash entry: discovered.
	e := cfg.Providers["deepseek"]
	e.APIKey = "test-fake-key"
	cfg.Providers["deepseek"] = e
	if d := auxVisionDeps(cfg); d.Provider != "deepseek" || d.Model != "deepseek-flash" || d.Describe == nil {
		t.Errorf("discovered = %s/%s describe=%v", d.Provider, d.Model, d.Describe != nil)
	}
	// Explicit aux_vision wins over discovery.
	cfg.AuxVision = &config.AuxVisionConfig{Provider: "ollama", Model: "llava"}
	cfg.Providers["ollama"] = config.ProviderConfig{Name: "ollama", Model: "llama3.1", BaseURL: "http://localhost:11434"}
	if d := auxVisionDeps(cfg); d.Provider != "ollama" || d.Model != "llava" {
		t.Errorf("explicit = %s/%s, want ollama/llava", d.Provider, d.Model)
	}
	// Free-pool openrouter beats keyed deepseek in discovery.
	cfg.AuxVision = nil
	cfg.Providers["openrouter"] = config.ProviderConfig{Name: "openrouter", Model: "x/y:free", APIKey: "k", FreePool: &config.FreePoolConfig{Enabled: true}}
	if d := auxVisionDeps(cfg); d.Provider != "openrouter" || d.Model != "free-pool" {
		t.Errorf("pool discovery = %s/%s, want openrouter/free-pool", d.Provider, d.Model)
	}
}
