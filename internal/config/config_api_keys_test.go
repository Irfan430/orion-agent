package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// M-C3 (P2-4): multiple API keys per provider. `api_keys` sits
// alongside the existing single `api_key`: old configs load
// unchanged, a pool-only entry satisfies a key-requiring
// provider, and the pool order is api_key first, then api_keys
// in listed order. All keys here are obviously fake.

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	body = strings.ReplaceAll(body, "__DATADIR__", dir)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAPIKeysOldAndNewShapeLoad(t *testing.T) {
	t.Run("old single-key shape unchanged", func(t *testing.T) {
		path := writeConfig(t, `{
  "default_provider": "deepseek",
  "providers": {
    "deepseek": {"name": "deepseek", "api_key": "fake-key-one-not-real", "base_url": "https://api.deepseek.com/v1", "model": "deepseek-flash"}
  },
  "data_dir": "__DATADIR__"
}`)
		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("Load old shape: %v", err)
		}
		active, err := cfg.ActiveProvider()
		if err != nil {
			t.Fatalf("ActiveProvider: %v", err)
		}
		if got := active.Keys(); len(got) != 1 || got[0] != "fake-key-one-not-real" {
			t.Fatalf("Keys() = %v, want the single configured key", got)
		}
	})
	t.Run("api_keys only satisfies a key-requiring provider", func(t *testing.T) {
		path := writeConfig(t, `{
  "default_provider": "deepseek",
  "providers": {
    "deepseek": {"name": "deepseek", "api_keys": ["fake-key-one-not-real", "fake-key-two-not-real"], "base_url": "https://api.deepseek.com/v1", "model": "deepseek-flash"}
  },
  "data_dir": "__DATADIR__"
}`)
		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("Load api_keys shape: %v", err)
		}
		active, err := cfg.ActiveProvider()
		if err != nil {
			t.Fatalf("ActiveProvider: %v", err)
		}
		want := []string{"fake-key-one-not-real", "fake-key-two-not-real"}
		if got := active.Keys(); strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("Keys() = %v, want %v", got, want)
		}
		if !active.HasAPIKey() {
			t.Fatal("HasAPIKey() = false, want true for a pool-only entry")
		}
	})
	t.Run("api_key first then api_keys", func(t *testing.T) {
		entry := ProviderConfig{
			APIKey:  "fake-key-one-not-real",
			APIKeys: []string{"fake-key-two-not-real", "fake-key-three-not-real"},
		}
		want := "fake-key-one-not-real,fake-key-two-not-real,fake-key-three-not-real"
		if got := strings.Join(entry.Keys(), ","); got != want {
			t.Fatalf("Keys() = %q, want %q", got, want)
		}
	})
	t.Run("keyless providers unaffected", func(t *testing.T) {
		path := writeConfig(t, `{
  "default_provider": "or-free",
  "providers": {
    "or-free": {"name": "or-free", "base_url": "http://127.0.0.1:8791/v1", "model": "or-free"},
    "custom": {"name": "custom", "base_url": "http://127.0.0.1:8791/v1", "model": "or-free"},
    "ollama": {"name": "ollama", "base_url": "http://localhost:11434", "model": "llama3.1"}
  },
  "data_dir": "__DATADIR__"
}`)
		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("Load keyless: %v", err)
		}
		active, err := cfg.ActiveProvider()
		if err != nil {
			t.Fatalf("ActiveProvider: %v", err)
		}
		if active.HasAPIKey() || len(active.Keys()) != 0 {
			t.Fatalf("or-free Keys() = %v, want empty (keyless)", active.Keys())
		}
	})
}

func TestAPIKeysValidation(t *testing.T) {
	base := func() *Config {
		cfg := Default()
		cfg.DataDir = t.TempDir()
		cfg.DefaultProvider = "deepseek"
		return cfg
	}
	t.Run("empty entry rejected", func(t *testing.T) {
		cfg := base()
		p := cfg.Providers["deepseek"]
		p.APIKeys = []string{"fake-key-one-not-real", ""}
		cfg.Providers["deepseek"] = p
		err := cfg.Validate()
		if err == nil || !strings.Contains(err.Error(), "api_keys") {
			t.Fatalf("Validate with empty api_keys entry: err = %v, want an api_keys error", err)
		}
		if strings.Contains(err.Error(), "fake-key-one-not-real") {
			t.Fatalf("validation error leaked a key value: %v", err)
		}
	})
	t.Run("whitespace entry rejected", func(t *testing.T) {
		cfg := base()
		p := cfg.Providers["deepseek"]
		p.APIKeys = []string{"   "}
		cfg.Providers["deepseek"] = p
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "api_keys") {
			t.Fatalf("Validate with whitespace api_keys entry: err = %v, want an api_keys error", err)
		}
	})
	t.Run("oversized pool rejected", func(t *testing.T) {
		cfg := base()
		p := cfg.Providers["deepseek"]
		for i := 0; i < MaxAPIKeysPerProvider+1; i++ {
			p.APIKeys = append(p.APIKeys, "fake-key-not-real")
		}
		cfg.Providers["deepseek"] = p
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "api_keys") {
			t.Fatalf("Validate with %d keys: err = %v, want an api_keys size error", len(p.APIKeys), err)
		}
	})
	t.Run("spare entry pool validated too", func(t *testing.T) {
		cfg := base()
		p := cfg.Providers["deepseek"]
		p.APIKey = "fake-key-one-not-real"
		cfg.Providers["deepseek"] = p
		spare := cfg.Providers["openai"]
		spare.APIKeys = []string{""}
		cfg.Providers["openai"] = spare
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "openai") {
			t.Fatalf("Validate with bad spare pool: err = %v, want an error naming openai", err)
		}
	})
}

func TestAPIKeysSaveRoundTrip(t *testing.T) {
	t.Run("pool survives save and reload", func(t *testing.T) {
		path := writeConfig(t, `{
  "default_provider": "deepseek",
  "providers": {
    "deepseek": {"name": "deepseek", "api_keys": ["fake-key-one-not-real", "fake-key-two-not-real"], "base_url": "https://api.deepseek.com/v1", "model": "deepseek-flash"}
  },
  "data_dir": "__DATADIR__"
}`)
		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if err := cfg.Save(path); err != nil {
			t.Fatalf("Save: %v", err)
		}
		reloaded, err := Load(path)
		if err != nil {
			t.Fatalf("reload: %v", err)
		}
		active, err := reloaded.ActiveProvider()
		if err != nil {
			t.Fatalf("ActiveProvider: %v", err)
		}
		if got := strings.Join(active.Keys(), ","); got != "fake-key-one-not-real,fake-key-two-not-real" {
			t.Fatalf("reloaded Keys() = %q, want both fake keys in order", got)
		}
	})
	t.Run("old shape save invents no api_keys field", func(t *testing.T) {
		path := writeConfig(t, `{
  "default_provider": "deepseek",
  "providers": {
    "deepseek": {"name": "deepseek", "api_key": "fake-key-one-not-real", "base_url": "https://api.deepseek.com/v1", "model": "deepseek-flash"}
  },
  "data_dir": "__DATADIR__"
}`)
		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if err := cfg.Save(path); err != nil {
			t.Fatalf("Save: %v", err)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), `"api_keys"`) {
			t.Fatalf("saved old-shape config gained an api_keys field:\n%s", raw)
		}
	})
	t.Run("env key is not persisted, file pool is", func(t *testing.T) {
		t.Setenv("ORION_API_KEY", "fake-env-key-not-real")
		path := writeConfig(t, `{
  "default_provider": "deepseek",
  "providers": {
    "deepseek": {"name": "deepseek", "api_keys": ["fake-key-two-not-real"], "base_url": "https://api.deepseek.com/v1", "model": "deepseek-flash"}
  },
  "data_dir": "__DATADIR__"
}`)
		cfg, err := Load(path)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		active, err := cfg.ActiveProvider()
		if err != nil {
			t.Fatalf("ActiveProvider: %v", err)
		}
		// The env key becomes the pool head at runtime.
		if got := strings.Join(active.Keys(), ","); got != "fake-env-key-not-real,fake-key-two-not-real" {
			t.Fatalf("runtime Keys() = %q, want env key first, then the file pool", got)
		}
		if err := cfg.Save(path); err != nil {
			t.Fatalf("Save: %v", err)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "fake-env-key-not-real") {
			t.Fatal("Save persisted the env-supplied key to disk")
		}
		if !strings.Contains(string(raw), "fake-key-two-not-real") {
			t.Fatal("Save dropped the file api_keys pool")
		}
	})
}
