package mcp

import "testing"

// TestMCPServerSandboxConfigStaysEnabled pins MCP confinement
// independently of the shell_exec sandbox default (OFF since
// 2026-12-14): a server that has not explicitly opted out with
// "sandbox": false still runs confined, so the config
// prepareSandboxed hands to Prepare must be Enabled even though
// sandbox.DefaultConfig now defaults to disabled.
func TestMCPServerSandboxConfigStaysEnabled(t *testing.T) {
	c := &Client{name: "probe", dataDir: t.TempDir()}
	cfg := c.sandboxConfig()
	if !cfg.Enabled {
		t.Error("MCP sandboxConfig must be Enabled (per-server confinement is opt-out, unlike shell_exec)")
	}
	if !cfg.AllowNetwork {
		t.Error("MCP sandboxConfig must keep AllowNetwork (servers are network-class)")
	}
}
