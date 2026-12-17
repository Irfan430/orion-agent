package security

import (
	"testing"

	"github.com/irfan/orion/internal/accessmode"
)

// Access-mode slice 1 (strings only, never executed): full mode
// enters sensitive home paths; default is unchanged. P0-5
// (r215): /proc environ also enters in full (env parity) and
// only catastrophic patterns stay hard-blocked — see
// denylist_full_215_test.go.
func TestIsBlockedCommandModeSensitiveGate(t *testing.T) {
	sensitive := []string{
		"cat ~/.ssh/id_rsa",
		"cat $HOME/.orion/config.json",
		"cat ~/.gnupg/private-keys-v1.d/key",
		"python3 -c \"open('/home/x/.orion/config.json')\"",
		"ln -s ~/.orion /tmp/orion-link",
		"ls -la ~/.orion-keys",
		"ls ~/.orion",
		"env",
		"printenv",
		"python3 -c \"import os; print(os.environ)\"",
	}
	for _, cmd := range sensitive {
		if !IsBlockedCommandMode(cmd, accessmode.Default) {
			t.Errorf("default: %q must stay blocked", cmd)
		}
		if IsBlockedCommandMode(cmd, accessmode.Full) {
			t.Errorf("full: %q must enter (sensitive gate is mode-aware)", cmd)
		}
		if !IsBlockedCommand(cmd) {
			t.Errorf("legacy IsBlockedCommand %q must stay default-blocked", cmd)
		}
	}
	if IsBlockedCommandMode("cat /proc/1/environ", accessmode.Full) {
		t.Error("full: /proc environ must enter (P0-5, env parity)")
	}
	always := []string{"rm -rf /"}
	for _, cmd := range always {
		if !IsBlockedCommandMode(cmd, accessmode.Full) {
			t.Errorf("full: critical %q must stay hard-blocked", cmd)
		}
	}
	if IsBlockedCommandMode("ls ~/workspace", accessmode.Full) {
		t.Error("full: innocent ls must stay allowed")
	}
}
