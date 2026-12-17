package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/accessmode"
	"github.com/irfan/orion/internal/config"
)

// Access-mode slice 1: `orion access-mode full|default|status`
// persists the one shared setting; bad args fail.
func TestAccessModeCmdPersistsToggle(t *testing.T) {
	home := scratchHome(t)
	dir := filepath.Join(home, ".orion")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	out, _, err := captureOutput(func() error { return cmdAccessMode([]string{"status"}) })
	if err != nil || !strings.Contains(out, "access_mode: default") {
		t.Errorf("status = %q, %v; want default", out, err)
	}
	// P0-9 (r216): status is the SAVED config value, not proof a
	// running daemon has applied it — the label must say so.
	if !strings.Contains(out, "saved in config") || !strings.Contains(out, "until restart") {
		t.Errorf("status must label saved-vs-effective: %q", out)
	}
	out, _, err = captureOutput(func() error { return cmdAccessMode([]string{"full"}) })
	if err != nil || !strings.Contains(out, "access-mode: full") {
		t.Fatalf("full = %q, %v", out, err)
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.AccessMode != accessmode.Full {
		t.Errorf("reload after full: mode=%q err=%v", cfg.AccessMode, err)
	}
	if _, _, err := captureOutput(func() error { return cmdAccessMode([]string{"default"}) }); err != nil {
		t.Fatalf("default: %v", err)
	}
	cfg, err = config.Load(path)
	if err != nil || cfg.AccessMode.Full() {
		t.Errorf("reload after default: mode=%q err=%v", cfg.AccessMode, err)
	}
	if err := cmdAccessMode([]string{"everything"}); err == nil {
		t.Error("bad arg must fail")
	}
}
