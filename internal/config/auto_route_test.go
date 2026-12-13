// M-F1 (P3-1): the `auto` route — server-side model selection.
//
// Review fix round 1 (P2-1): these tests load configs the way
// production does — a JSON file unmarshalled over defaultConfig via
// Load, so BOTH the or-free and openrouter entries always exist in
// the merged map. "Configured" must therefore mean actually set up
// (or-free is the default provider or in the fallback chain;
// openrouter carries an API key), never mere entry presence. No
// delete() hacks: the merged default config is the fixture.
package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// loadMergedConfig writes body as config.json and Loads it, so the
// result is the realistic merged config (file over defaults) a
// daemon actually runs with. Env overrides are cleared so a stray
// ORION_* in the test environment cannot rewrite the fixture.
func loadMergedConfig(t *testing.T, body string) *Config {
	t.Helper()
	for _, env := range []string{"ORION_PROVIDER", "ORION_API_KEY", "ORION_MODEL", "ORION_PRICE_REFRESH"} {
		t.Setenv(env, "")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	full := `{"data_dir":` + strconv.Quote(dir) + `,` + body + `}`
	if err := os.WriteFile(path, []byte(full), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load(%s): %v", full, err)
	}
	return cfg
}

func TestResolveRouteAutoPrefersOrFreeWhenDefault(t *testing.T) {
	// or-free is the default provider AND openrouter has a key:
	// the aggregator cascade wins.
	cfg := loadMergedConfig(t, `"default_provider":"or-free","providers":{"openrouter":{"api_key":"test-fake-key"}}`)
	for _, route := range []string{"auto", "AUTO", "  auto  "} {
		provider, modelName, err := cfg.ResolveRoute(route)
		if err != nil {
			t.Fatalf("ResolveRoute(%q): %v", route, err)
		}
		if provider != "or-free" || modelName != "or-free" {
			t.Errorf("ResolveRoute(%q) = %q/%q, want or-free/or-free (the aggregator cascade is the auto route)", route, provider, modelName)
		}
	}
}

func TestResolveRouteAutoOrFreeInFallbackChain(t *testing.T) {
	// or-free only in the fallback chain still counts as set up:
	// the operator runs the aggregator.
	cfg := loadMergedConfig(t, `"default_provider":"ollama","fallback_providers":["or-free"],"providers":{"openrouter":{"api_key":"test-fake-key"}}`)
	provider, modelName, err := cfg.ResolveRoute("auto")
	if err != nil {
		t.Fatalf("ResolveRoute(auto): %v", err)
	}
	if provider != "or-free" || modelName != "or-free" {
		t.Errorf("ResolveRoute(auto) = %q/%q, want or-free/or-free", provider, modelName)
	}
}

func TestResolveRouteAutoFallsBackToOpenRouterWithKey(t *testing.T) {
	// P2-1 regression: the merged config always contains an
	// or-free entry (defaultConfig), but the operator never set
	// the aggregator up — only OpenRouter has a key. Auto must
	// resolve to openrouter/auto, not dial a dead 127.0.0.1:8791.
	cfg := loadMergedConfig(t, `"default_provider":"ollama","providers":{"openrouter":{"api_key":"test-fake-key"}}`)
	if _, ok := cfg.Providers["or-free"]; !ok {
		t.Fatal("fixture broken: merged config should still carry the default or-free entry")
	}
	provider, modelName, err := cfg.ResolveRoute("auto")
	if err != nil {
		t.Fatalf("ResolveRoute(auto): %v", err)
	}
	if provider != "openrouter" || modelName != "openrouter/auto" {
		t.Errorf("ResolveRoute(auto) = %q/%q, want openrouter/openrouter/auto", provider, modelName)
	}
	// The explicit provider form resolves the same way.
	provider, modelName, err = cfg.ResolveRoute("openrouter/auto")
	if err != nil || provider != "openrouter" || modelName != "openrouter/auto" {
		t.Errorf("ResolveRoute(openrouter/auto) = %q/%q, %v; want openrouter/openrouter/auto", provider, modelName, err)
	}
	if explain := cfg.AutoRouteExplanation(); !strings.Contains(explain, "openrouter/auto") {
		t.Errorf("AutoRouteExplanation() = %q, want it to name openrouter/auto", explain)
	}
}

func TestResolveRouteAutoUnavailableIsHonestError(t *testing.T) {
	// Neither set up: or-free not default/fallback, openrouter
	// keyless. The merged entries exist but auto is unavailable.
	cfg := loadMergedConfig(t, `"default_provider":"ollama"`)
	_, _, err := cfg.ResolveRoute("auto")
	if err == nil {
		t.Fatal("ResolveRoute(auto) with no auto-capable provider set up: expected error, got nil")
	}
	if !strings.Contains(err.Error(), "auto") || !strings.Contains(err.Error(), "or-free") {
		t.Errorf("error = %v, want it to explain auto needs or-free (or openrouter)", err)
	}
	if explain := cfg.AutoRouteExplanation(); !strings.Contains(explain, "unavailable") {
		t.Errorf("AutoRouteExplanation() = %q, want unavailable", explain)
	}
	// A provider with no server-side auto model refuses auto
	// instead of guessing a model.
	if _, _, err := cfg.ResolveRoute("deepseek/auto"); err == nil {
		t.Error("ResolveRoute(deepseek/auto): expected error, got nil")
	}
}

func TestResolveRouteAutoAliasStillWins(t *testing.T) {
	cfg := loadMergedConfig(t, `"default_provider":"or-free","provider_aliases":{"auto":"deepseek/deepseek-flash"},"providers":{"deepseek":{"api_key":"test-fake-key"}}`)
	provider, modelName, err := cfg.ResolveRoute("auto")
	if err != nil {
		t.Fatalf("ResolveRoute(auto) with user alias: %v", err)
	}
	if provider != "deepseek" || modelName != "deepseek-flash" {
		t.Errorf("ResolveRoute(auto) = %q/%q, want the user's alias deepseek/deepseek-flash", provider, modelName)
	}
}

func TestAutoRouteExplanation(t *testing.T) {
	cfg := loadMergedConfig(t, `"default_provider":"or-free"`)
	explain := cfg.AutoRouteExplanation()
	for _, want := range []string{"auto", "or-free", "turn log"} {
		if !strings.Contains(explain, want) {
			t.Errorf("AutoRouteExplanation() = %q, want it to mention %q", explain, want)
		}
	}
}

// P2-4: the startup price refresh egresses to openrouter.ai, so it
// runs only when openrouter/or-free is actually in play (same gate
// as auto), and the operator can opt out entirely.
func TestShouldRefreshPricesGate(t *testing.T) {
	cases := []struct {
		name string
		body string
		want bool
	}{
		{"local ollama only", `"default_provider":"ollama"`, false},
		{"openrouter key set", `"default_provider":"ollama","providers":{"openrouter":{"api_key":"test-fake-key"}}`, true},
		{"or-free default", `"default_provider":"or-free"`, true},
		{"or-free in fallback", `"default_provider":"ollama","fallback_providers":["or-free"]`, true},
		{"opted out with or-free default", `"default_provider":"or-free","price_refresh":false`, false},
		{"opted in explicitly but nothing in play", `"default_provider":"ollama","price_refresh":true`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := loadMergedConfig(t, tc.body)
			if got := cfg.ShouldRefreshPrices(); got != tc.want {
				t.Errorf("ShouldRefreshPrices() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestShouldRefreshPricesEnvOptOut(t *testing.T) {
	cfg := loadMergedConfig(t, `"default_provider":"or-free"`)
	if !cfg.ShouldRefreshPrices() {
		t.Fatal("or-free default should refresh prices")
	}
	t.Setenv("ORION_PRICE_REFRESH", "off")
	cfg2, err := Load(filepath.Join(cfg.DataDir, "config.json"))
	if err != nil {
		t.Fatalf("Load with env opt-out: %v", err)
	}
	if cfg2.ShouldRefreshPrices() {
		t.Error("ORION_PRICE_REFRESH=off should disable the price refresh")
	}
}
