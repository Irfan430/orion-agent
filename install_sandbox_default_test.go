// install_sandbox_default_test.go — pin the first-install
// sandbox default (owner option KA): install.sh must NOT cement
// an explicit sandbox.enabled in the generated config — the
// default is resolved at load (on when bwrap is available,
// warn-and-run off when it is missing) — and the install output
// must say so. Runs the real script against a scratch HOME /
// prefix, like install_systemd_test.go, so it never touches the
// real ~/.orion.
package orion_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInstallDefaultConfigSandboxKA(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is a bash script; not runnable on Windows")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not on PATH")
	}
	goDir := installTestGoDir(t)
	if goDir == "" {
		t.Skip("no Go toolchain found (install.sh needs Go 1.27+)")
	}
	repoRoot := installTestRepoRoot(t)
	scratch := t.TempDir()
	home := filepath.Join(scratch, "home")
	prefix := filepath.Join(scratch, "prefix")
	for _, dir := range []string{home, prefix} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env := []string{
		"HOME=" + home,
		"USER=testuser",
		"PATH=" + goDir + ":" + os.Getenv("PATH"),
		"GOTMPDIR=" + filepath.Join(scratch, "gotmp"),
	}
	if err := os.MkdirAll(filepath.Join(scratch, "gotmp"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bash, filepath.Join(repoRoot, "install.sh"), "--prefix", prefix)
	cmd.Dir = repoRoot
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("install.sh --prefix %s failed: %v\noutput:\n%s", prefix, err, out)
	}
	if !strings.Contains(string(out), "sandbox: on by default when bwrap is available") {
		t.Errorf("install output does not state the KA sandbox default:\n%s", out)
	}
	data, err := os.ReadFile(filepath.Join(home, ".orion", "config.json"))
	if err != nil {
		t.Fatalf("read generated config: %v", err)
	}
	var cfg struct {
		Sandbox map[string]json.RawMessage `json:"sandbox"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("generated config is not valid JSON: %v\n%s", err, data)
	}
	if _, ok := cfg.Sandbox["enabled"]; ok {
		t.Errorf("generated config cements an explicit sandbox.enabled, want it omitted so the KA default resolves at load:\n%s", data)
	}
	var root string
	if raw, ok := cfg.Sandbox["root"]; !ok || json.Unmarshal(raw, &root) != nil || root == "" {
		t.Errorf("generated config sandbox.root is missing/empty, want the root recorded:\n%s", data)
	}
}
