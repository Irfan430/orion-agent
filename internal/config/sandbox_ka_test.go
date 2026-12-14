package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stubBwrapAvailable injects the bwrap probe result config load
// consults to resolve the sandbox default (owner option KA:
// default ON when bwrap is available, warn-and-run when it is
// not), restoring the real probe afterwards. Tests must never
// depend on whether the runner happens to have bubblewrap.
func stubBwrapAvailable(t *testing.T, available bool) {
	t.Helper()
	old := bwrapAvailable
	bwrapAvailable = func() bool { return available }
	t.Cleanup(func() { bwrapAvailable = old })
}

// sandboxKAEnv clears the sandbox env overrides so a test's result
// comes from the file/probe under test, not the ambient env.
func sandboxKAEnv(t *testing.T) {
	t.Helper()
	sandboxTestHome(t)
	t.Setenv("ORION_SANDBOX", "")
	t.Setenv("ORION_SANDBOX_ROOT", "")
	t.Setenv("ORION_DATA_DIR", "")
}

func writeKAConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestSandboxKADefaultOnWhenBwrapAvailable: no config file and a
// working bwrap — the sandbox defaults ON.
func TestSandboxKADefaultOnWhenBwrapAvailable(t *testing.T) {
	sandboxKAEnv(t)
	stubBwrapAvailable(t, true)
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.Sandbox.Enabled {
		t.Error("sandbox must default ON when bwrap is available (owner option KA)")
	}
	if got := cfg.SandboxSource(); got != "default (bwrap available)" {
		t.Errorf("SandboxSource = %q, want %q", got, "default (bwrap available)")
	}
	if w := cfg.SandboxDisabledWarning(); w != "" {
		t.Errorf("SandboxDisabledWarning with default-on sandbox = %q, want empty", w)
	}
	if w := cfg.SandboxWarningLine(); w != "" {
		t.Errorf("SandboxWarningLine with default-on sandbox = %q, want empty", w)
	}
}

// TestSandboxKADefaultOffWarnAndRunWhenBwrapMissing: no config
// file and no working bwrap — the sandbox defaults OFF, startup
// still succeeds (warn-and-run), and the warning is LOUD and names
// bwrap and the toggle.
func TestSandboxKADefaultOffWarnAndRunWhenBwrapMissing(t *testing.T) {
	sandboxKAEnv(t)
	stubBwrapAvailable(t, false)
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatalf("Load without bwrap must warn-and-run, not fail: %v", err)
	}
	if cfg.Sandbox.Enabled {
		t.Error("sandbox must default OFF when bwrap is unavailable")
	}
	if got := cfg.SandboxSource(); got != "default (bwrap unavailable)" {
		t.Errorf("SandboxSource = %q, want %q", got, "default (bwrap unavailable)")
	}
	w := cfg.SandboxDisabledWarning()
	for _, want := range []string{"WARNING", "bwrap", "orion sandbox on"} {
		if !strings.Contains(w, want) {
			t.Errorf("sandbox-off warning does not mention %q:\n%s", want, w)
		}
	}
	line := cfg.SandboxWarningLine()
	if line == "" || strings.Contains(line, "\n") {
		t.Errorf("SandboxWarningLine = %q, want one non-empty line", line)
	}
	if !strings.Contains(line, "WARNING") || !strings.Contains(line, "bwrap") {
		t.Errorf("SandboxWarningLine = %q, want it to name WARNING and bwrap", line)
	}
}

// TestSandboxKAExplicitOffRespected: an explicit
// sandbox.enabled=false in the file wins over the bwrap default —
// the owner's off is never flipped by KA.
func TestSandboxKAExplicitOffRespected(t *testing.T) {
	sandboxKAEnv(t)
	stubBwrapAvailable(t, true)
	cfg, err := Load(writeKAConfig(t, `{"sandbox": {"enabled": false}}`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Sandbox.Enabled {
		t.Error("explicit sandbox.enabled=false must stay OFF even when bwrap is available")
	}
	if got := cfg.SandboxSource(); got != "explicit (sandbox.enabled in config file)" {
		t.Errorf("SandboxSource = %q, want %q", got, "explicit (sandbox.enabled in config file)")
	}
}

// TestSandboxKAExplicitOnWithoutBwrap: an explicit
// sandbox.enabled=true loads ON even when bwrap is unavailable
// (the userns backend may still work; if no backend works,
// shell_exec refuses fail-closed — the explicit choice is kept).
func TestSandboxKAExplicitOnWithoutBwrap(t *testing.T) {
	sandboxKAEnv(t)
	stubBwrapAvailable(t, false)
	cfg, err := Load(writeKAConfig(t, `{"sandbox": {"enabled": true}}`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.Sandbox.Enabled {
		t.Error("explicit sandbox.enabled=true must load ON even without bwrap")
	}
	if got := cfg.SandboxSource(); got != "explicit (sandbox.enabled in config file)" {
		t.Errorf("SandboxSource = %q, want %q", got, "explicit (sandbox.enabled in config file)")
	}
}

// TestSandboxKAOmittedEnabledFollowsBwrap: a sandbox block that
// omits "enabled" takes the KA default, in both directions.
func TestSandboxKAOmittedEnabledFollowsBwrap(t *testing.T) {
	sandboxKAEnv(t)
	root := filepath.Join(t.TempDir(), "sbx")
	path := writeKAConfig(t, `{"sandbox": {"root": "`+root+`"}}`)

	stubBwrapAvailable(t, true)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load (bwrap available): %v", err)
	}
	if !cfg.Sandbox.Enabled {
		t.Error("omitted \"enabled\" with bwrap available must default ON")
	}
	if cfg.Sandbox.Root != root {
		t.Errorf("sandbox root = %q, want %q", cfg.Sandbox.Root, root)
	}

	stubBwrapAvailable(t, false)
	cfg, err = Load(path)
	if err != nil {
		t.Fatalf("Load (bwrap unavailable): %v", err)
	}
	if cfg.Sandbox.Enabled {
		t.Error("omitted \"enabled\" without bwrap must default OFF (warn-and-run)")
	}
}

// TestSandboxKAEnvOverridesDefault: ORION_SANDBOX wins over both
// the KA default and the file, in both directions.
func TestSandboxKAEnvOverridesDefault(t *testing.T) {
	sandboxKAEnv(t)

	stubBwrapAvailable(t, false)
	t.Setenv("ORION_SANDBOX", "on")
	cfg, err := Load(writeKAConfig(t, `{"sandbox": {"enabled": false}}`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.Sandbox.Enabled {
		t.Error("ORION_SANDBOX=on must enable the sandbox over explicit-off file and missing bwrap")
	}
	if got := cfg.SandboxSource(); got != "environment (ORION_SANDBOX)" {
		t.Errorf("SandboxSource = %q, want %q", got, "environment (ORION_SANDBOX)")
	}

	stubBwrapAvailable(t, true)
	t.Setenv("ORION_SANDBOX", "off")
	cfg, err = Load(writeKAConfig(t, `{"sandbox": {"enabled": true}}`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Sandbox.Enabled {
		t.Error("ORION_SANDBOX=off must disable the sandbox over explicit-on file and available bwrap")
	}
	if got := cfg.SandboxSource(); got != "environment (ORION_SANDBOX)" {
		t.Errorf("SandboxSource = %q, want %q", got, "environment (ORION_SANDBOX)")
	}
}

// TestSandboxKADefaultOnRootHomeWarnAndRun: HOME=/root with bwrap
// available and no explicit sandbox choice must still start
// (audit step 1 must not regress): the HOME-derived default root
// sits inside the /root system tree, so the KA default downgrades
// to OFF with a loud warning naming the root, instead of failing
// startup or confining to an unsafe root.
func TestSandboxKADefaultOnRootHomeWarnAndRun(t *testing.T) {
	t.Setenv("HOME", "/root")
	t.Setenv("ORION_SANDBOX", "")
	t.Setenv("ORION_SANDBOX_ROOT", "")
	t.Setenv("ORION_DATA_DIR", "")
	stubBwrapAvailable(t, true)
	dir := t.TempDir()
	cfg, err := Load(writeKAConfig(t, `{"data_dir": "`+dir+`"}`))
	if err != nil {
		t.Fatalf("Load with HOME=/root and bwrap available must warn-and-run, not fail: %v", err)
	}
	if cfg.Sandbox.Enabled {
		t.Error("sandbox must downgrade to OFF when the default root is inside a system tree")
	}
	if got := cfg.SandboxSource(); got != "default (sandbox root unusable)" {
		t.Errorf("SandboxSource = %q, want %q", got, "default (sandbox root unusable)")
	}
	if w := cfg.SandboxDisabledWarning(); !strings.Contains(w, "/root/.orion/sandbox") {
		t.Errorf("warning must name the unusable root, got:\n%s", w)
	}
}

// TestSandboxKADefaultNotCementedBySave: a KA-default state saved
// by an unrelated config write must NOT become an explicit
// sandbox.enabled in the file — the default follows the host, so
// the same file loaded without bwrap defaults OFF again.
func TestSandboxKADefaultNotCementedBySave(t *testing.T) {
	sandboxKAEnv(t)
	stubBwrapAvailable(t, true)
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.Sandbox.Enabled {
		t.Fatal("precondition: KA default-on with bwrap available")
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Sandbox map[string]json.RawMessage `json:"sandbox"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("saved config is not valid JSON: %v\n%s", err, data)
	}
	if _, ok := raw.Sandbox["enabled"]; ok {
		t.Errorf("Save cemented the KA default as explicit sandbox.enabled:\n%s", data)
	}
	stubBwrapAvailable(t, false)
	reloaded, err := Load(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Sandbox.Enabled {
		t.Error("saved KA-default config must default OFF again on a host without bwrap")
	}
}

// TestSandboxKAEnvNotCementedBySave: an env-supplied sandbox
// state is never persisted (like env secrets): ORION_SANDBOX=off
// plus a Save leaves no sandbox.enabled in the file.
func TestSandboxKAEnvNotCementedBySave(t *testing.T) {
	sandboxKAEnv(t)
	stubBwrapAvailable(t, true)
	t.Setenv("ORION_SANDBOX", "off")
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Sandbox.Enabled {
		t.Fatal("precondition: ORION_SANDBOX=off disables")
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Sandbox map[string]json.RawMessage `json:"sandbox"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("saved config is not valid JSON: %v\n%s", err, data)
	}
	if _, ok := raw.Sandbox["enabled"]; ok {
		t.Errorf("Save cemented the env sandbox state as explicit sandbox.enabled:\n%s", data)
	}
	t.Setenv("ORION_SANDBOX", "")
	reloaded, err := Load(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !reloaded.Sandbox.Enabled {
		t.Error("after env is gone, the saved config must take the KA default (ON with bwrap)")
	}
}

// TestSandboxKASetSandboxEnabledPersistsExplicitly: the toggle
// seam — SetSandboxEnabled marks the choice explicit, so Save
// writes sandbox.enabled and it survives on any host.
func TestSandboxKASetSandboxEnabledPersistsExplicitly(t *testing.T) {
	sandboxKAEnv(t)
	stubBwrapAvailable(t, false)
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Sandbox.Enabled {
		t.Fatal("precondition: default OFF without bwrap")
	}
	cfg.SetSandboxEnabled(true)
	if got := cfg.SandboxSource(); got != "explicit (sandbox.enabled in config file)" {
		t.Errorf("SandboxSource after SetSandboxEnabled = %q, want explicit", got)
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"enabled": true`) {
		t.Errorf("saved config must carry explicit \"enabled\": true:\n%s", data)
	}
	reloaded, err := Load(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !reloaded.Sandbox.Enabled {
		t.Error("explicit sandbox on must survive Save/Load even without bwrap")
	}
}

// TestSandboxKADefaultFollowsBwrap: config.Default() (the
// no-file fallback used across the app) resolves the same KA
// default as Load.
func TestSandboxKADefaultFollowsBwrap(t *testing.T) {
	sandboxKAEnv(t)
	stubBwrapAvailable(t, true)
	if cfg := Default(); !cfg.Sandbox.Enabled {
		t.Error("Default() with bwrap available must default the sandbox ON")
	}
	stubBwrapAvailable(t, false)
	if cfg := Default(); cfg.Sandbox.Enabled {
		t.Error("Default() without bwrap must default the sandbox OFF")
	}
}

// savedSandboxKeys returns the sandbox block keys of a saved
// config file, for cementing assertions.
func savedSandboxKeys(t *testing.T, path string) map[string]json.RawMessage {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Sandbox map[string]json.RawMessage `json:"sandbox"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("saved config is not valid JSON: %v\n%s", err, data)
	}
	return raw.Sandbox
}

// TestSandboxKARootHomeDowngradeSaveDoesNotCementRoot (review
// P2-1): HOME=/root downgrades the KA default to warn-and-run
// off; a Save in that state must not cement the unusable
// /root/.orion/sandbox root into the file, or every later load
// — even after HOME is fixed — would downgrade OFF forever.
// After the fix, the same file under a sane HOME defaults ON.
func TestSandboxKARootHomeDowngradeSaveDoesNotCementRoot(t *testing.T) {
	t.Setenv("HOME", "/root")
	t.Setenv("ORION_SANDBOX", "")
	t.Setenv("ORION_SANDBOX_ROOT", "")
	t.Setenv("ORION_DATA_DIR", "")
	stubBwrapAvailable(t, true)
	dir := t.TempDir()
	cfg, err := Load(writeKAConfig(t, `{"data_dir": "`+dir+`"}`))
	if err != nil {
		t.Fatalf("Load HOME=/root: %v", err)
	}
	if cfg.Sandbox.Enabled {
		t.Fatal("precondition: root-HOME downgrade leaves sandbox OFF")
	}
	path := filepath.Join(dir, "config.json")
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	keys := savedSandboxKeys(t, path)
	if _, ok := keys["root"]; ok {
		t.Errorf("Save cemented the downgrade root into the file: %s", keys["root"])
	}
	if _, ok := keys["enabled"]; ok {
		t.Errorf("Save cemented the downgrade enabled state: %s", keys["enabled"])
	}
	// HOME fixed: the same file must re-resolve the KA default.
	home := t.TempDir()
	t.Setenv("HOME", home)
	reloaded, err := Load(path)
	if err != nil {
		t.Fatalf("reload under fixed HOME: %v", err)
	}
	if !reloaded.Sandbox.Enabled {
		t.Error("after HOME is fixed the sandbox must default ON again, not stay downgraded OFF")
	}
	if want := filepath.Join(home, ".orion", "sandbox"); reloaded.Sandbox.Root != want {
		t.Errorf("reloaded root = %q, want re-derived %q", reloaded.Sandbox.Root, want)
	}
}

// TestSandboxKAEnvRootNotCementedBySave (review P2-1): an
// ORION_SANDBOX_ROOT value is env state and is never persisted,
// like env secrets and the env enabled state.
func TestSandboxKAEnvRootNotCementedBySave(t *testing.T) {
	sandboxKAEnv(t)
	stubBwrapAvailable(t, true)
	envRoot := filepath.Join(t.TempDir(), "env-root")
	t.Setenv("ORION_SANDBOX_ROOT", envRoot)
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Sandbox.Root != envRoot {
		t.Fatalf("precondition: root = %q, want env root %q", cfg.Sandbox.Root, envRoot)
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if raw, ok := savedSandboxKeys(t, path)["root"]; ok {
		t.Errorf("Save cemented ORION_SANDBOX_ROOT into the file: %s", raw)
	}
	t.Setenv("ORION_SANDBOX_ROOT", "")
	reloaded, err := Load(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Sandbox.Root == envRoot {
		t.Error("env root survived Save/Load after the env was removed")
	}
}

// TestSandboxKADefaultRootNotCementedBySave (review P2-1): the
// HOME-derived default root is not an explicit choice either;
// Save omits it so the next load re-derives it.
func TestSandboxKADefaultRootNotCementedBySave(t *testing.T) {
	sandboxKAEnv(t)
	stubBwrapAvailable(t, true)
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if raw, ok := savedSandboxKeys(t, path)["root"]; ok {
		t.Errorf("Save cemented the default root into the file: %s", raw)
	}
}

// TestSandboxKAExplicitRootPersisted (review P2-1): an explicit
// sandbox.root in the file is respected and persisted across
// Save/Load, even under a different HOME.
func TestSandboxKAExplicitRootPersisted(t *testing.T) {
	sandboxKAEnv(t)
	stubBwrapAvailable(t, true)
	root := filepath.Join(t.TempDir(), "explicit-root")
	cfg, err := Load(writeKAConfig(t, `{"sandbox": {"root": "`+root+`"}}`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, ok := savedSandboxKeys(t, path)["root"]
	if !ok {
		t.Fatal("Save dropped the explicit sandbox.root")
	}
	var savedRoot string
	if err := json.Unmarshal(raw, &savedRoot); err != nil || savedRoot != root {
		t.Errorf("saved root = %q (err %v), want %q", savedRoot, err, root)
	}
	t.Setenv("HOME", t.TempDir())
	reloaded, err := Load(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Sandbox.Root != root {
		t.Errorf("reloaded root = %q, want explicit %q", reloaded.Sandbox.Root, root)
	}
}

// TestSandboxKASetSandboxRootPersistsExplicitly: SetSandboxRoot
// marks the root explicit, so Save writes it.
func TestSandboxKASetSandboxRootPersistsExplicitly(t *testing.T) {
	sandboxKAEnv(t)
	stubBwrapAvailable(t, true)
	cfg := Default()
	root := filepath.Join(t.TempDir(), "chosen-root")
	cfg.SetSandboxRoot(root)
	path := filepath.Join(t.TempDir(), "config.json")
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, ok := savedSandboxKeys(t, path)["root"]
	if !ok {
		t.Fatal("Save dropped the SetSandboxRoot root")
	}
	var savedRoot string
	if err := json.Unmarshal(raw, &savedRoot); err != nil || savedRoot != root {
		t.Errorf("saved root = %q (err %v), want %q", savedRoot, err, root)
	}
}

// TestSandboxKAExplicitRootSurvivesEnvOverrideSave (KA re-review
// P2): an explicit sandbox.root in the file must not be destroyed
// by a Save that happens while ORION_SANDBOX_ROOT overrides it.
// The env root wins live, but Save writes the underlying explicit
// file value — never the env value, and never omits the key.
func TestSandboxKAExplicitRootSurvivesEnvOverrideSave(t *testing.T) {
	sandboxKAEnv(t)
	stubBwrapAvailable(t, true)
	explicitRoot := filepath.Join(t.TempDir(), "explicit-root")
	envRoot := filepath.Join(t.TempDir(), "env-root")
	t.Setenv("ORION_SANDBOX_ROOT", envRoot)
	cfg, err := Load(writeKAConfig(t, `{"sandbox": {"root": "`+explicitRoot+`"}}`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Sandbox.Root != envRoot {
		t.Fatalf("precondition: env root must win live, root = %q, want %q", cfg.Sandbox.Root, envRoot)
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, ok := savedSandboxKeys(t, path)["root"]
	if !ok {
		t.Fatal("Save under ORION_SANDBOX_ROOT deleted the explicit sandbox.root")
	}
	var savedRoot string
	if err := json.Unmarshal(raw, &savedRoot); err != nil || savedRoot != explicitRoot {
		t.Errorf("saved root = %q (err %v), want explicit %q (not env %q)", savedRoot, err, explicitRoot, envRoot)
	}
	t.Setenv("ORION_SANDBOX_ROOT", "")
	reloaded, err := Load(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Sandbox.Root != explicitRoot {
		t.Errorf("reloaded root = %q, want explicit %q", reloaded.Sandbox.Root, explicitRoot)
	}
}

// TestSandboxKAExplicitOnSurvivesEnvOffSave (KA re-review P2): an
// explicit sandbox.enabled=true must not be destroyed by a Save
// under ORION_SANDBOX=off. Without the retained file value the
// key vanished and a later no-bwrap load warn-and-ran OFF,
// silently losing the owner's explicit on.
func TestSandboxKAExplicitOnSurvivesEnvOffSave(t *testing.T) {
	sandboxKAEnv(t)
	stubBwrapAvailable(t, true)
	t.Setenv("ORION_SANDBOX", "off")
	cfg, err := Load(writeKAConfig(t, `{"sandbox": {"enabled": true}}`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Sandbox.Enabled {
		t.Fatal("precondition: ORION_SANDBOX=off must win live over explicit-on file")
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, ok := savedSandboxKeys(t, path)["enabled"]
	if !ok {
		t.Fatal("Save under ORION_SANDBOX=off deleted the explicit sandbox.enabled=true")
	}
	if string(raw) != "true" {
		t.Errorf("saved enabled = %s, want true (the explicit file value, not the env state)", raw)
	}
	t.Setenv("ORION_SANDBOX", "")
	stubBwrapAvailable(t, false)
	reloaded, err := Load(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !reloaded.Sandbox.Enabled {
		t.Error("explicit sandbox on must survive env-off Save and load ON even without bwrap")
	}
	if got := reloaded.SandboxSource(); got != "explicit (sandbox.enabled in config file)" {
		t.Errorf("SandboxSource = %q, want explicit", got)
	}
}

// TestSandboxKAExplicitOffSurvivesEnvOnSave (KA re-review P2):
// the mirror case — an explicit sandbox.enabled=false (the
// owner's off, never flipped) must not be destroyed by a Save
// under ORION_SANDBOX=on.
func TestSandboxKAExplicitOffSurvivesEnvOnSave(t *testing.T) {
	sandboxKAEnv(t)
	stubBwrapAvailable(t, false)
	t.Setenv("ORION_SANDBOX", "on")
	cfg, err := Load(writeKAConfig(t, `{"sandbox": {"enabled": false}}`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.Sandbox.Enabled {
		t.Fatal("precondition: ORION_SANDBOX=on must win live over explicit-off file")
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := cfg.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, ok := savedSandboxKeys(t, path)["enabled"]
	if !ok {
		t.Fatal("Save under ORION_SANDBOX=on deleted the explicit sandbox.enabled=false")
	}
	if string(raw) != "false" {
		t.Errorf("saved enabled = %s, want false (the explicit file value, not the env state)", raw)
	}
	t.Setenv("ORION_SANDBOX", "")
	stubBwrapAvailable(t, true)
	reloaded, err := Load(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Sandbox.Enabled {
		t.Error("explicit sandbox off must survive env-on Save and stay OFF even with bwrap available")
	}
	if got := reloaded.SandboxSource(); got != "explicit (sandbox.enabled in config file)" {
		t.Errorf("SandboxSource = %q, want explicit", got)
	}
}
