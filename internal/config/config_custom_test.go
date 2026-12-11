package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// M-C1 (P2-1): a generic `custom` OpenAI-compatible provider,
// addable by config alone (base_url + model + optional api_key).
// There is exactly one `custom` entry and it has no shipped
// defaults: an incomplete entry in the default config would fail
// Validate for every operator, so the entry exists only when the
// operator writes it — and then it must be complete.

func TestCustomProviderLoadsAsDefault(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	body := `{
  "default_provider": "custom",
  "providers": {
    "custom": {"name": "custom", "base_url": "http://127.0.0.1:8791/v1", "model": "or-free"}
  },
  "data_dir": "` + dir + `"
}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load custom config: %v", err)
	}
	active, err := cfg.ActiveProvider()
	if err != nil {
		t.Fatalf("ActiveProvider: %v", err)
	}
	if active.Name != "custom" || active.BaseURL != "http://127.0.0.1:8791/v1" || active.Model != "or-free" {
		t.Fatalf("active = %+v, want custom @ http://127.0.0.1:8791/v1 model or-free", active)
	}
	if active.APIKey != "" {
		t.Fatal("custom api_key should stay empty (key is optional for local endpoints)")
	}
	if providerNeedsAPIKey("custom") {
		t.Fatal("providerNeedsAPIKey(custom) = true, want false (key optional)")
	}
	if !KnownProvider("custom") || !KnownProvider(" Custom ") {
		t.Fatal("KnownProvider(custom) = false, want true (case/space-insensitive)")
	}
}

func TestCustomProviderAsFallback(t *testing.T) {
	cfg := Default()
	cfg.DataDir = t.TempDir()
	cfg.Providers["custom"] = ProviderConfig{Name: "custom", BaseURL: "https://example.invalid/v1", Model: "some-model", APIKey: "test-fake-key"}
	cfg.FallbackProviders = []string{"custom"}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate with custom fallback: %v", err)
	}
	chain := cfg.FallbackChain()
	if len(chain) != 2 || chain[1] != "custom" {
		t.Fatalf("FallbackChain() = %v, want [ollama custom]", chain)
	}
	provider, modelName, err := cfg.ResolveRoute("custom")
	if err != nil || provider != "custom" || modelName != "some-model" {
		t.Fatalf("ResolveRoute(custom) = %q, %q, %v; want custom, some-model, nil", provider, modelName, err)
	}
}

func TestCustomProviderValidation(t *testing.T) {
	cases := []struct {
		name    string
		entry   ProviderConfig
		wantSub string
	}{
		{"missing base_url", ProviderConfig{Name: "custom", Model: "m"}, "providers.custom.base_url"},
		{"missing model", ProviderConfig{Name: "custom", BaseURL: "http://127.0.0.1:8791/v1"}, "providers.custom.model"},
		{"missing both", ProviderConfig{Name: "custom"}, "providers.custom.base_url"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// As the default provider: config load must fail.
			cfg := Default()
			cfg.DataDir = t.TempDir()
			cfg.DefaultProvider = "custom"
			cfg.Providers["custom"] = tc.entry
			err := cfg.Validate()
			if err == nil {
				t.Fatalf("Validate custom %s: expected error, got nil", tc.name)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("Validate error = %v, want it to mention %q", err, tc.wantSub)
			}
			// A spare (non-default) incomplete custom entry is
			// also rejected: unlike the shipped providers it has
			// no defaults to merge in later, so an incomplete
			// entry can never become usable by switching to it.
			cfg = Default()
			cfg.DataDir = t.TempDir()
			cfg.Providers["custom"] = tc.entry
			if err := cfg.Validate(); err == nil {
				t.Fatalf("Validate spare custom %s: expected error, got nil", tc.name)
			}
		})
	}
	// Defaulting to custom with no entry at all keeps the
	// existing clear error.
	cfg := Default()
	cfg.DataDir = t.TempDir()
	cfg.DefaultProvider = "custom"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "not in providers") {
		t.Fatalf("Validate default custom without entry: err = %v, want 'not in providers'", err)
	}
	// The shipped defaults carry no custom entry (it would be
	// incomplete by construction) and still validate.
	if _, ok := Default().Providers["custom"]; ok {
		t.Fatal("default config must not include a custom entry (no base_url/model defaults exist)")
	}
}
