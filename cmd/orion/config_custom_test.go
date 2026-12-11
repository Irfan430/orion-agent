package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// M-C1 (P2-1): `custom` is a known provider with no shipped
// entry, so the config CLI must not call it "unknown": switching
// to it before the entry exists fails with the not-configured
// error, and once providers.custom is written by hand,
// set-provider custom works like any other provider.
func TestConfigSetProviderCustom(t *testing.T) {
	home := scratchHome(t)
	if err := quiet(func() error { return cmdConfig([]string{"set-provider", "custom"}) }); err == nil ||
		!strings.Contains(err.Error(), "not in providers") {
		t.Errorf("set-provider custom without entry: got err %v, want 'not in providers'", err)
	}
	dir := filepath.Join(home, ".orion")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"default_provider":"ollama","providers":{"custom":{"name":"custom","base_url":"http://127.0.0.1:8791/v1","model":"or-free"}},"data_dir":"` + dir + `"}`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := quiet(func() error { return cmdConfig([]string{"set-provider", "custom"}) }); err != nil {
		t.Fatalf("set-provider custom with entry: %v", err)
	}
	if err := quiet(func() error { return cmdConfig([]string{"show"}) }); err != nil {
		t.Fatalf("show with custom default: %v", err)
	}
}
