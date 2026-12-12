// M-E6 (P2-18): the control UI is config-gated and OFF by
// default; an invalid port, or a port colliding with the pprof
// endpoint when both are enabled, fails validation at load.
package config

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/controlui"
)

func TestControlUIDefaultsDisabled(t *testing.T) {
	cfg := Default()
	if cfg.ControlUI.Enabled {
		t.Error("default ControlUI.Enabled = true, want false (off by default)")
	}
	if got := cfg.ControlUIPort(); got != controlui.DefaultPort {
		t.Errorf("ControlUIPort() = %d, want %d (the default)", got, controlui.DefaultPort)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default config should validate: %v", err)
	}
}

func TestControlUIJSONAndValidation(t *testing.T) {
	cfg := Default()
	if err := json.Unmarshal([]byte(`{"control_ui": {"enabled": true, "port": 18787}}`), cfg); err != nil {
		t.Fatal(err)
	}
	if !cfg.ControlUI.Enabled || cfg.ControlUIPort() != 18787 {
		t.Fatalf("after unmarshal: %+v port %d", cfg.ControlUI, cfg.ControlUIPort())
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("enabled control UI should validate: %v", err)
	}
	out, _ := json.Marshal(cfg.ControlUI)
	if !strings.Contains(string(out), `"enabled":true`) {
		t.Errorf("marshalled = %s", out)
	}
	for _, port := range []int{-1, 65536} {
		cfg.ControlUI.Port = port
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "control_ui.port") {
			t.Errorf("port %d: Validate = %v, want control_ui.port error", port, err)
		}
	}
	// Same effective port as an enabled pprof endpoint: refuse.
	cfg.ControlUI.Port = 6060
	cfg.Debug.PprofEnabled = true
	cfg.Debug.PprofPort = 0 // resolves to 6060
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "control_ui.port") {
		t.Errorf("pprof port collision: Validate = %v, want control_ui.port error", err)
	}
}
