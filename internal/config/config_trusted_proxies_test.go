package config

// F-23: trusted_proxies is a SEPARATE declaration from
// trusted_egress_cidrs (review amendment P2-1). Empty is the
// secure default (proxy path refused when a proxy is selected);
// loopback/private proxies are declarable explicitly; /0 and
// junk fail loud at load.

import (
	"path/filepath"
	"testing"
)

func TestValidateTrustedProxies(t *testing.T) {
	if err := Default().Validate(); err != nil {
		t.Fatalf("default config: %v", err)
	}
	cfg := Default()
	cfg.TrustedProxies = []string{"127.0.0.1:3128", "proxy.corp.example"}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid trusted_proxies rejected: %v", err)
	}
	for _, bad := range []string{"0.0.0.0/0", "::/0", "*", "http://127.0.0.1:3128", ""} {
		cfg := Default()
		cfg.TrustedProxies = []string{bad}
		if err := cfg.Validate(); err == nil {
			t.Errorf("trusted_proxies %q: expected Validate error, got nil", bad)
		}
	}
}

func TestTrustedProxiesSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	cfg.DataDir = dir
	cfg.TrustedProxies = []string{"127.0.0.1:3128"}
	path := filepath.Join(dir, "config.json")
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(loaded.TrustedProxies) != 1 || loaded.TrustedProxies[0] != "127.0.0.1:3128" {
		t.Fatalf("round-trip TrustedProxies = %v, want [127.0.0.1:3128]", loaded.TrustedProxies)
	}
}
