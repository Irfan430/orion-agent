package security

import (
	"testing"

	"github.com/irfan/orion/internal/accessmode"
)

// Access-mode slice 1 (strings only, never executed): full mode
// enters sensitive home paths; destructive and /proc legs stay
// hard-blocked in both modes; default is unchanged.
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
	always := []string{"rm -rf /", "cat /proc/1/environ"}
	for _, cmd := range always {
		if !IsBlockedCommandMode(cmd, accessmode.Full) {
			t.Errorf("full: critical %q must stay hard-blocked", cmd)
		}
	}
	if IsBlockedCommandMode("ls ~/workspace", accessmode.Full) {
		t.Error("full: innocent ls must stay allowed")
	}
}
