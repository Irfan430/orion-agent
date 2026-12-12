package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// P0 #9: telegram_owner_id is the explicit owner user ID. It loads
// from JSON, defaults to 0 (unset: fall back to first allowlist
// entry), survives Save/Load, and a negative (group) ID is refused
// at validation instead of silently leaving the daemon ownerless.

func TestP0TelegramOwnerIDRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	body := `{"default_provider":"ollama","providers":{"ollama":{"name":"ollama","base_url":"http://localhost:11434","model":"llama3.1"}},"telegram_token":"123456:AAAAAAAAAAAAAAAAAAAA","telegram_allowed_chats":[77,42],"telegram_owner_id":42}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.TelegramOwnerID != 42 {
		t.Errorf("TelegramOwnerID = %d, want 42 (explicit, not first entry 77)", cfg.TelegramOwnerID)
	}
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	cfg2, err := Load(path)
	if err != nil {
		t.Fatalf("Load after Save: %v", err)
	}
	if cfg2.TelegramOwnerID != 42 {
		t.Errorf("TelegramOwnerID after round-trip = %d, want 42", cfg2.TelegramOwnerID)
	}
}

func TestP0TelegramOwnerIDValidation(t *testing.T) {
	cfg := Default()
	cfg.TelegramOwnerID = -100123
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "telegram_owner_id") {
		t.Fatalf("negative owner id: err=%v, want telegram_owner_id error", err)
	}
	cfg.TelegramOwnerID = 0
	if err := cfg.Validate(); err != nil {
		t.Fatalf("unset owner id: %v, want nil (fallback)", err)
	}
	cfg.TelegramOwnerID = 77
	if err := cfg.Validate(); err != nil {
		t.Fatalf("positive owner id: %v, want nil", err)
	}
}
