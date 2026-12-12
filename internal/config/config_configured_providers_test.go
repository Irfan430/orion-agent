package config

import (
	"reflect"
	"testing"
)

// The /model picker lists only providers the operator actually
// added. Load merges shipped default entries for every known
// provider, so mere presence in Providers proves nothing: a fresh
// default config (ollama default, no keys) has exactly one
// configured provider.
func TestConfiguredProviderNamesDefaultOnlyOllama(t *testing.T) {
	cfg := Default()
	if got, want := cfg.ConfiguredProviderNames(), []string{"ollama"}; !reflect.DeepEqual(got, want) {
		t.Errorf("ConfiguredProviderNames on defaults = %v, want %v (keyless spares and the merged or-free entry are not added providers)", got, want)
	}
}

func TestConfiguredProviderNamesAddedProviders(t *testing.T) {
	setKey := func(cfg *Config, name string) {
		e := cfg.Providers[name]
		e.APIKey = "test-fake-key"
		cfg.Providers[name] = e
	}
	cases := []struct {
		name  string
		setup func(cfg *Config)
		want  []string
	}{
		{
			name:  "keyed providers are added, keyless spares are not",
			setup: func(cfg *Config) { setKey(cfg, "deepseek"); setKey(cfg, "openrouter") },
			want:  []string{"deepseek", "ollama", "openrouter"},
		},
		{
			name: "api_keys pool counts as a key",
			setup: func(cfg *Config) {
				e := cfg.Providers["anthropic"]
				e.APIKeys = []string{"test-fake-key"}
				cfg.Providers["anthropic"] = e
			},
			want: []string{"anthropic", "ollama"},
		},
		{
			name: "complete custom endpoint is added",
			setup: func(cfg *Config) {
				cfg.Providers["custom"] = ProviderConfig{Name: "custom", BaseURL: "http://127.0.0.1:9999/v1", Model: "my-model"}
			},
			want: []string{"custom", "ollama"},
		},
		{
			name: "incomplete custom endpoint is not added",
			setup: func(cfg *Config) {
				cfg.Providers["custom"] = ProviderConfig{Name: "custom", Model: "my-model"}
			},
			want: []string{"ollama"},
		},
		{
			name:  "or-free as default counts without a key",
			setup: func(cfg *Config) { cfg.DefaultProvider = "or-free" },
			want:  []string{"or-free"},
		},
		{
			name:  "or-free in the fallback chain counts without a key",
			setup: func(cfg *Config) { cfg.FallbackProviders = []string{"or-free"} },
			want:  []string{"ollama", "or-free"},
		},
		{
			name: "or-free spare with its own endpoint counts",
			setup: func(cfg *Config) {
				e := cfg.Providers["or-free"]
				e.BaseURL = "http://127.0.0.1:9998/v1"
				cfg.Providers["or-free"] = e
			},
			want: []string{"ollama", "or-free"},
		},
		{
			name: "ollama spare with its own model counts",
			setup: func(cfg *Config) {
				cfg.DefaultProvider = "or-free"
				e := cfg.Providers["ollama"]
				e.Model = "qwen2.5"
				cfg.Providers["ollama"] = e
			},
			want: []string{"ollama", "or-free"},
		},
		{
			name: "keyless fallback entry is not switchable, so not listed",
			setup: func(cfg *Config) {
				cfg.FallbackProviders = []string{"openai"}
			},
			want: []string{"ollama"},
		},
		{
			name: "unknown entry is never listed",
			setup: func(cfg *Config) {
				cfg.Providers["bogus"] = ProviderConfig{Name: "bogus", APIKey: "test-fake-key", Model: "m"}
			},
			want: []string{"ollama"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			tc.setup(cfg)
			if got := cfg.ConfiguredProviderNames(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ConfiguredProviderNames = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestConfiguredProviderNamesNilConfig(t *testing.T) {
	var cfg *Config
	if got := cfg.ConfiguredProviderNames(); len(got) != 0 {
		t.Errorf("nil config ConfiguredProviderNames = %v, want empty", got)
	}
	empty := &Config{}
	if got := empty.ConfiguredProviderNames(); len(got) != 0 {
		t.Errorf("empty config ConfiguredProviderNames = %v, want empty", got)
	}
}

// Provider keys in the config file are case-insensitive everywhere
// else (providerEntry/lookupProviderEntry), so a hand-written
// "Custom" entry lists in the picker as "custom" — the picker's
// configured-model lookup must resolve it too, or the button
// dead-ends with "No models known for custom".
func TestConfiguredModelCapitalizedCustomKey(t *testing.T) {
	cfg := Default()
	cfg.Providers["Custom"] = ProviderConfig{Name: "custom", BaseURL: "http://127.0.0.1:9999/v1", Model: "my-model"}
	if got, want := cfg.ConfiguredProviderNames(), []string{"custom", "ollama"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ConfiguredProviderNames = %v, want %v", got, want)
	}
	if got, ok := cfg.ConfiguredModel("custom"); !ok || got != "my-model" {
		t.Errorf("ConfiguredModel(%q) = %q, %v; want %q, true", "custom", got, ok, "my-model")
	}
}

// Same for a known provider written capitalised: "OpenAI" with an
// unpriced configured model must still offer that model when the
// picker asks for "openai".
func TestConfiguredModelCapitalizedOpenAIKey(t *testing.T) {
	cfg := Default()
	delete(cfg.Providers, "openai")
	cfg.Providers["OpenAI"] = ProviderConfig{Name: "openai", APIKey: "test-fake-key", Model: "unpriced-model"}
	if got, ok := cfg.ConfiguredModel("openai"); !ok || got != "unpriced-model" {
		t.Errorf("ConfiguredModel(%q) = %q, %v; want %q, true", "openai", got, ok, "unpriced-model")
	}
}

// A whitespace-only entry model is no model: the top-level model
// is the effective one (the fallback ResolveRoute applies).
func TestConfiguredModelWhitespaceEntryFallsBack(t *testing.T) {
	cfg := Default()
	cfg.Model = "fallback-model"
	cfg.Providers["Custom"] = ProviderConfig{Name: "custom", BaseURL: "http://127.0.0.1:9999/v1", Model: "   "}
	if got, ok := cfg.ConfiguredModel("custom"); !ok || got != "fallback-model" {
		t.Errorf("ConfiguredModel(%q) = %q, %v; want %q, true", "custom", got, ok, "fallback-model")
	}
	if got, ok := cfg.ConfiguredModel("bogus"); ok || got != "" {
		t.Errorf("ConfiguredModel(%q) = %q, %v; want \"\", false", "bogus", got, ok)
	}
	var nilCfg *Config
	if got, ok := nilCfg.ConfiguredModel("custom"); ok || got != "" {
		t.Errorf("nil ConfiguredModel(%q) = %q, %v; want \"\", false", "custom", got, ok)
	}
}
