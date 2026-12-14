package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/config"
)

// sandboxCmdHome is scratchHome plus cleared sandbox env, so the
// toggle tests see file state only.
func sandboxCmdHome(t *testing.T) string {
	t.Helper()
	home := scratchHome(t)
	t.Setenv("ORION_SANDBOX", "")
	t.Setenv("ORION_SANDBOX_ROOT", "")
	return home
}

func writeSandboxCmdConfig(t *testing.T, home, body string) string {
	t.Helper()
	dir := filepath.Join(home, ".orion")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestSandboxCmdOffThenOnPersistsExplicitChoice: `orion sandbox
// off` writes an explicit sandbox.enabled=false (respected on
// every later load, KA default or not) and prints the loud
// warning; `orion sandbox on` writes explicit true.
func TestSandboxCmdOffThenOnPersistsExplicitChoice(t *testing.T) {
	home := sandboxCmdHome(t)
	path := writeSandboxCmdConfig(t, home, `{}`)

	out, errOut, err := captureOutput(func() error { return cmdSandbox([]string{"off"}) })
	if err != nil {
		t.Fatalf("sandbox off: %v", err)
	}
	if !strings.Contains(out, "sandbox: off") {
		t.Errorf("sandbox off output = %q, want it to confirm off", out)
	}
	if !strings.Contains(errOut, "WARNING") {
		t.Errorf("sandbox off stderr = %q, want the loud sandbox-off WARNING", errOut)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"enabled": false`) {
		t.Errorf("config after sandbox off must carry explicit \"enabled\": false:\n%s", data)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("reload after off: %v", err)
	}
	if cfg.Sandbox.Enabled {
		t.Error("sandbox must load OFF after `orion sandbox off`")
	}
	if got := cfg.SandboxSource(); got != "explicit (sandbox.enabled in config file)" {
		t.Errorf("SandboxSource after off = %q, want explicit", got)
	}

	out, _, err = captureOutput(func() error { return cmdSandbox([]string{"on"}) })
	if err != nil {
		t.Fatalf("sandbox on: %v", err)
	}
	if !strings.Contains(out, "sandbox: on") {
		t.Errorf("sandbox on output = %q, want it to confirm on", out)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"enabled": true`) {
		t.Errorf("config after sandbox on must carry explicit \"enabled\": true:\n%s", data)
	}
	cfg, err = config.Load(path)
	if err != nil {
		t.Fatalf("reload after on: %v", err)
	}
	if !cfg.Sandbox.Enabled {
		t.Error("sandbox must load ON after `orion sandbox on`")
	}
}

// TestSandboxCmdStatusReportsStateSourceAndWarning: status names
// the enabled state, where it came from, the root, bwrap
// presence, the mechanism probe, and — while off — the one-line
// warning. No argument means status.
func TestSandboxCmdStatusReportsStateSourceAndWarning(t *testing.T) {
	home := sandboxCmdHome(t)
	writeSandboxCmdConfig(t, home, `{"sandbox": {"enabled": false}}`)

	for _, args := range [][]string{{"status"}, {}} {
		out, _, err := captureOutput(func() error { return cmdSandbox(args) })
		if err != nil {
			t.Fatalf("sandbox %v: %v", args, err)
		}
		for _, want := range []string{
			"sandbox_enabled: false",
			"sandbox_source:  explicit (sandbox.enabled in config file)",
			"sandbox_root:",
			"bwrap:",
			"sandbox_probe:",
			"sandbox_warning:",
			"WARNING",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("sandbox %v output missing %q:\n%s", args, want, out)
			}
		}
	}
}

// TestSandboxCmdStatusOnHasNoWarning: with the sandbox explicitly
// on, status reports enabled and prints no warning line.
func TestSandboxCmdStatusOnHasNoWarning(t *testing.T) {
	home := sandboxCmdHome(t)
	writeSandboxCmdConfig(t, home, `{"sandbox": {"enabled": true}}`)
	out, _, err := captureOutput(func() error { return cmdSandbox([]string{"status"}) })
	if err != nil {
		t.Fatalf("sandbox status: %v", err)
	}
	if !strings.Contains(out, "sandbox_enabled: true") {
		t.Errorf("status output missing sandbox_enabled: true:\n%s", out)
	}
	if strings.Contains(out, "sandbox_warning:") {
		t.Errorf("status with sandbox on must not print a warning line:\n%s", out)
	}
}

// TestSandboxCmdRejectsBadArgs: unknown subcommands and extra
// arguments are usage errors, never silent toggles.
func TestSandboxCmdRejectsBadArgs(t *testing.T) {
	sandboxCmdHome(t)
	for _, args := range [][]string{{"maybe"}, {"on", "extra"}, {"status", "extra"}} {
		if err := quiet(func() error { return cmdSandbox(args) }); err == nil {
			t.Errorf("sandbox %v: want error, got nil", args)
		} else if !strings.Contains(err.Error(), "sandbox") {
			t.Errorf("sandbox %v error = %v, want it to name the sandbox command", args, err)
		}
	}
	out, _, err := captureOutput(func() error { return cmdSandbox([]string{"--help"}) })
	if err != nil {
		t.Fatalf("sandbox --help: %v", err)
	}
	if !strings.Contains(out, "orion sandbox on|off|status") {
		t.Errorf("sandbox --help output = %q, want the usage line", out)
	}
}

// TestSandboxCmdOnWithUnusableRootFailsLoudly: turning the sandbox
// on with a root inside a system tree fails at Save validation
// and leaves the file's explicit off untouched — never a saved
// config that cannot start.
func TestSandboxCmdOnWithUnusableRootFailsLoudly(t *testing.T) {
	home := sandboxCmdHome(t)
	path := writeSandboxCmdConfig(t, home, `{"sandbox": {"enabled": false, "root": "/etc/orion-sandbox"}}`)
	err := quiet(func() error { return cmdSandbox([]string{"on"}) })
	if err == nil {
		t.Fatal("sandbox on with root /etc/orion-sandbox: want error, got nil")
	}
	if !strings.Contains(err.Error(), "sandbox") {
		t.Errorf("error = %v, want it to name the sandbox root problem", err)
	}
	data, rerr := os.ReadFile(path)
	if rerr != nil {
		t.Fatal(rerr)
	}
	if !strings.Contains(string(data), `"enabled": false`) {
		t.Errorf("failed sandbox on must leave the file unchanged:\n%s", data)
	}
}

// TestConfigShowPrintsSandboxWarningLine (external audit F-02
// residue): `orion config show` prints the one-line sandbox-off
// warning (and the source) while the sandbox is off, and no
// warning line while it is on.
func TestConfigShowPrintsSandboxWarningLine(t *testing.T) {
	home := sandboxCmdHome(t)
	writeSandboxCmdConfig(t, home, `{"sandbox": {"enabled": false}}`)
	out, _, err := captureOutput(func() error { return cmdConfig([]string{"show"}) })
	if err != nil {
		t.Fatalf("config show: %v", err)
	}
	if !strings.Contains(out, "sandbox_source:  explicit (sandbox.enabled in config file)") {
		t.Errorf("config show missing sandbox_source line:\n%s", out)
	}
	warningLines := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "sandbox_warning:") {
			warningLines++
			if !strings.Contains(line, "WARNING") {
				t.Errorf("sandbox_warning line = %q, want it to carry the WARNING", line)
			}
		}
	}
	if warningLines != 1 {
		t.Errorf("config show printed %d sandbox_warning lines, want exactly 1:\n%s", warningLines, out)
	}

	writeSandboxCmdConfig(t, home, `{"sandbox": {"enabled": true}}`)
	out, _, err = captureOutput(func() error { return cmdConfig([]string{"show"}) })
	if err != nil {
		t.Fatalf("config show (sandbox on): %v", err)
	}
	if strings.Contains(out, "sandbox_warning:") {
		t.Errorf("config show with sandbox on must not print a warning line:\n%s", out)
	}
}
