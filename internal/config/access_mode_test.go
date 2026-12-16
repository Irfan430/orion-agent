package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/accessmode"
)

// Access-mode slice 1: access_mode loads, defaults secure, and an
// invalid value is a Validate error (never silently full).
func TestAccessModeConfigLoadAndValidate(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) string {
		p := filepath.Join(dir, "config.json")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cfg, err := Load(write(`{"access_mode":"full"}`))
	if err != nil {
		t.Fatalf("load full: %v", err)
	}
	if cfg.AccessMode != accessmode.Full {
		t.Errorf("AccessMode = %q, want full", cfg.AccessMode)
	}
	cfg, err = Load(write(`{}`))
	if err != nil {
		t.Fatalf("load empty: %v", err)
	}
	if cfg.AccessMode.Full() {
		t.Error("absent access_mode must default to secure default, not full")
	}
	if _, err := Load(write(`{"access_mode":"everything"}`)); err == nil ||
		!strings.Contains(err.Error(), "access_mode") {
		t.Errorf("invalid access_mode load err = %v, want access_mode error", err)
	}
}
