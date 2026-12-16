package app

import (
	"testing"

	"github.com/irfan/orion/internal/config"
)

// Token P5/P6 slice 1: aux vision fallback chain. Primary keeps the
// existing resolution (explicit wins, else discovery order);
// fallbacks are the remaining discovered routes, deduped.
func TestAuxVisionFallbackChain(t *testing.T) {
	cfg := &config.Config{Providers: map[string]config.ProviderConfig{
		"deepseek":   {Name: "deepseek", Model: "deepseek-flash", APIKey: "k1"},
		"openai":     {Name: "openai", Model: "gpt-4o-mini", APIKey: "k2"},
		"anthropic":  {Name: "anthropic", Model: "claude-sonnet-4-5", APIKey: "k3"},
		"ollama":     {Name: "ollama", Model: "llava", BaseURL: "http://localhost:11434"},
		"openrouter": {Name: "openrouter", Model: "x/y:free", APIKey: "k4", FreePool: &config.FreePoolConfig{Enabled: true}},
	}}
	d := auxVisionDeps(cfg)
	if d.Provider != "openrouter" || d.Model != "free-pool" {
		t.Fatalf("primary = %s/%s, want openrouter/free-pool", d.Provider, d.Model)
	}
	want := [][2]string{
		{"deepseek", "deepseek-flash"},
		{"anthropic", "claude-sonnet-4-5"},
		{"openai", "gpt-4o-mini"},
		{"ollama", "llava"},
	}
	if len(d.Fallbacks) != len(want) {
		t.Fatalf("fallbacks = %d, want %d: %+v", len(d.Fallbacks), len(want), d.Fallbacks)
	}
	for i, w := range want {
		f := d.Fallbacks[i]
		if f.Provider != w[0] || f.Model != w[1] || f.Describe == nil {
			t.Errorf("fallback %d = %s/%s describe=%v, want %s/%s", i, f.Provider, f.Model, f.Describe != nil, w[0], w[1])
		}
	}
	// Explicit primary: discovered routes become fallbacks, and the
	// explicit route is not duplicated in the chain.
	cfg.AuxVision = &config.AuxVisionConfig{Provider: "deepseek", Model: "deepseek-flash"}
	d = auxVisionDeps(cfg)
	if d.Provider != "deepseek" {
		t.Fatalf("explicit primary = %s, want deepseek", d.Provider)
	}
	for _, f := range d.Fallbacks {
		if f.Provider == "deepseek" && f.Model == "deepseek-flash" {
			t.Errorf("explicit route duplicated in fallbacks")
		}
	}
	if len(d.Fallbacks) == 0 || d.Fallbacks[0].Provider != "openrouter" {
		t.Errorf("explicit fallbacks = %+v, want openrouter first", d.Fallbacks)
	}
	// Single route configured: no fallbacks, behaviour unchanged.
	cfg2 := &config.Config{Providers: map[string]config.ProviderConfig{
		"deepseek": {Name: "deepseek", Model: "deepseek-flash", APIKey: "k1"},
	}}
	if d := auxVisionDeps(cfg2); d.Provider != "deepseek" || len(d.Fallbacks) != 0 {
		t.Errorf("single route = %s fallbacks=%d, want deepseek/0", d.Provider, len(d.Fallbacks))
	}
}
