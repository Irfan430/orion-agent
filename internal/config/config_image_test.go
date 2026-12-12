package config

// M-C9a (P2-8a): image_generation config — absent means the
// image_generate tool is OFF (API tools OFF without keys/config);
// present means it reuses a configured provider's base URL and
// credential pool for the OpenAI-compatible images endpoint.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadImageConfig(t *testing.T, body string) (*Config, error) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	full := strings.Replace(body, "__DIR__", dir, 1)
	if err := os.WriteFile(path, []byte(full), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func TestImageGenerationOffByDefault(t *testing.T) {
	cfg, err := loadImageConfig(t, `{"default_provider":"ollama","data_dir":"__DIR__"}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.ImageGeneration != nil {
		t.Fatalf("ImageGeneration = %+v, want nil (off) when absent", cfg.ImageGeneration)
	}
	if _, _, _, _, _, enabled := cfg.ImageGenerationEndpoint(); enabled {
		t.Fatal("ImageGenerationEndpoint enabled with no image_generation config")
	}
}

func TestImageGenerationReusesProvider(t *testing.T) {
	cfg, err := loadImageConfig(t, `{
  "default_provider": "ollama",
  "data_dir": "__DIR__",
  "providers": {
    "openai": {"name":"openai","api_key":"key-one","api_keys":["key-two"],"model":"gpt-4o-mini"}
  },
  "image_generation": {"provider":"openai","model":"gpt-image-1"}
}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	provider, baseURL, model, keys, _, enabled := cfg.ImageGenerationEndpoint()
	if !enabled || provider != "openai" || model != "gpt-image-1" {
		t.Fatalf("endpoint = %q %q %q enabled=%v, want openai/gpt-image-1 enabled", provider, baseURL, model, enabled)
	}
	if baseURL != "https://api.openai.com/v1" {
		t.Fatalf("baseURL = %q, want the provider default https://api.openai.com/v1", baseURL)
	}
	if len(keys) != 2 || keys[0] != "key-one" || keys[1] != "key-two" {
		t.Fatalf("keys = %d entries, want the provider pool in order", len(keys))
	}
}

func TestImageGenerationBaseURLOverrideKeyless(t *testing.T) {
	// A local OpenAI-compatible image endpoint: base_url override,
	// no key needed even though the named provider normally is.
	cfg, err := loadImageConfig(t, `{
  "default_provider": "ollama",
  "data_dir": "__DIR__",
  "image_generation": {"provider":"custom","model":"local-sd","base_url":"http://127.0.0.1:7860/v1","output_dir":"~/Pictures/gen"},
  "providers": {"custom": {"name":"custom","base_url":"http://127.0.0.1:8791/v1","model":"or-free"}}
}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	_, baseURL, _, keys, outputDir, enabled := cfg.ImageGenerationEndpoint()
	if !enabled || baseURL != "http://127.0.0.1:7860/v1" || len(keys) != 0 || outputDir != "~/Pictures/gen" {
		t.Fatalf("endpoint base=%q keys=%d out=%q enabled=%v, want override/keyless/~/Pictures/gen", baseURL, len(keys), outputDir, enabled)
	}
}

func TestImageGenerationValidateErrors(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"unknown provider", `{"default_provider":"ollama","data_dir":"__DIR__","image_generation":{"provider":"nope","model":"x"}}`, "image_generation"},
		{"missing model", `{"default_provider":"ollama","data_dir":"__DIR__","image_generation":{"provider":"openai"}}`, "model"},
		{"anthropic has no images endpoint", `{"default_provider":"ollama","data_dir":"__DIR__","image_generation":{"provider":"anthropic","model":"x"}}`, "anthropic"},
		{"keyed provider without key", `{"default_provider":"ollama","data_dir":"__DIR__","image_generation":{"provider":"openai","model":"gpt-image-1"}}`, "api key"},
		{"bad base_url", `{"default_provider":"ollama","data_dir":"__DIR__","image_generation":{"provider":"custom","model":"x","base_url":"ftp://x"},"providers":{"custom":{"name":"custom","base_url":"http://127.0.0.1:8791/v1","model":"or-free"}}}`, "base_url"},
		{"relative output_dir", `{"default_provider":"ollama","data_dir":"__DIR__","image_generation":{"provider":"custom","model":"x","output_dir":"relative/dir"},"providers":{"custom":{"name":"custom","base_url":"http://127.0.0.1:8791/v1","model":"or-free"}}}`, "output_dir"},
		{"fields without provider", `{"default_provider":"ollama","data_dir":"__DIR__","image_generation":{"model":"x"}}`, "provider"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadImageConfig(t, tc.body)
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.want) {
				t.Fatalf("Load err = %v, want containing %q", err, tc.want)
			}
		})
	}
}
