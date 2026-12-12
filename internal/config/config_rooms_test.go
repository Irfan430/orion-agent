package config

// Multi-agent rooms config (M-E7): opt-in, default OFF — rooms
// spend model tokens across several personas, so absent block =
// OFF, absent enabled field = OFF, exactly like background_review.

import "testing"

func TestRoomsOffByDefault(t *testing.T) {
	cfg, err := loadTTSConfig(t, `{"default_provider":"ollama","data_dir":"__DIR__"}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Rooms != nil || cfg.RoomsEnabled() {
		t.Fatalf("Rooms = %+v enabled=%v, want nil + disabled when absent", cfg.Rooms, cfg.RoomsEnabled())
	}
	cfg, err = loadTTSConfig(t, `{"default_provider":"ollama","data_dir":"__DIR__","rooms":{}}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.RoomsEnabled() {
		t.Fatal("rooms {} enabled, want OFF (absent enabled field = off)")
	}
	cfg, err = loadTTSConfig(t, `{"default_provider":"ollama","data_dir":"__DIR__","rooms":{"enabled":true}}`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.RoomsEnabled() {
		t.Fatal("rooms {enabled:true} not enabled")
	}
}
