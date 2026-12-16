package tools

// Egress slice 5 (r202) S3/S9 exec-seam seeds: absent-identity
// deny, child-contained marker validation, launch seam
// (contract r61 D6 cells i/iii, D7c/D7d). Harmless temp-dir
// scripts only; absolute/denied cases assert refusal pre-spawn.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/irfan/orion/internal/permissions"
	"github.com/irfan/orion/internal/sandbox"
)

func childMarkerCtx(t *testing.T, cmd string) context.Context {
	t.Helper()
	g := permissions.NewChildGate()
	g.SetChildPolicy(&permissions.ChildPolicy{
		AllowTools: map[string]bool{"shell_exec": true},
		ShellCheck: func() (bool, string) { return true, "" },
	})
	ok, reason, actx := g.Check(context.Background(), "shell_exec", shellArgs(cmd))
	if !ok {
		t.Fatalf("child gate denied %q: %s", cmd, reason)
	}
	return actx
}

// Cell (i): detected network/script form + absent identity denies
// at the shell seam; innocent shell still runs.
func TestEgressS5ShellAbsentIdentityDenied(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeFile(t, filepath.Join(dir, "clean.py"), "print('clean-absent')\n")
	tool := &shellExecTool{}
	for _, cmd := range []string{
		"python3 clean.py",
		"curl https://example.com/",
		"python3 -m http.server",
	} {
		if _, err := tool.Execute(context.Background(), json.RawMessage(shellArgs(cmd))); err == nil ||
			!strings.Contains(err.Error(), "identity absent") {
			t.Errorf("absent-identity %q err = %v, want identity absent denial", cmd, err)
		}
	}
	out, err := tool.Execute(context.Background(), json.RawMessage(shellArgs("echo innocent-ok")))
	if err != nil || !strings.Contains(out, "innocent-ok") {
		t.Errorf("innocent shell = %q, %v; want runs", out, err)
	}
}

// Cell (iii): marker runs detected form unbound only under
// re-verified M1; hash mismatch / network-on / sandbox-off void it.
func TestEgressS5ChildMarkerExecSeam(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeFile(t, filepath.Join(dir, "clean.py"), "print('child-clean')\n")
	m1 := &shellExecTool{sandboxCfg: sandbox.Config{Enabled: true, Root: dir}}
	// Marker + M1: seam accepts (no identity denial). Verify via
	// the seam directly so no real sandbox spawn is needed.
	if _, contained, err := m1.verifyEgressIdentity(childMarkerCtx(t, "python3 clean.py"), "python3 clean.py"); err != nil || !contained {
		t.Errorf("marker+M1 verify = contained=%v err=%v, want accepted contained", contained, err)
	}
	if _, contained, err := m1.verifyEgressIdentity(childMarkerCtx(t, "curl https://example.com/"), "curl https://example.com/"); err != nil || !contained {
		t.Errorf("marker+M1 curl verify = contained=%v err=%v, want accepted (fails contained in netns, not identity-denied)", contained, err)
	}
	// Marker minted for A presented with B: denied.
	if _, _, err := m1.verifyEgressIdentity(childMarkerCtx(t, "python3 clean.py"), "curl https://example.com/"); err == nil {
		t.Error("marker for command A accepted for command B")
	}
	// Posture not M1 at exec: sandbox off / allow_network on.
	off := &shellExecTool{}
	if _, _, err := off.verifyEgressIdentity(childMarkerCtx(t, "python3 clean.py"), "python3 clean.py"); err == nil {
		t.Error("marker accepted with sandbox off")
	}
	net := &shellExecTool{sandboxCfg: sandbox.Config{Enabled: true, AllowNetwork: true, Root: dir}}
	if _, _, err := net.verifyEgressIdentity(childMarkerCtx(t, "python3 clean.py"), "python3 clean.py"); err == nil {
		t.Error("marker accepted with allow_network=true")
	}
	// Marker never waives D2 (seam re-check in Execute).
	if _, err := m1.Execute(childMarkerCtx(t, "curl https://example.com/"),
		json.RawMessage(shellArgs("curl http://169.254.169.254/"))); err == nil ||
		!strings.Contains(err.Error(), "absolute") {
		t.Errorf("child metadata curl err = %v, want absolute denial despite marker", err)
	}
	// Innocent child shell needs no marker.
	if _, contained, err := off.verifyEgressIdentity(context.Background(), "echo hi"); err != nil || contained {
		t.Errorf("innocent verify = contained=%v err=%v, want plain pass", contained, err)
	}
}

// Launch seam: denylist/D2/absent deny pre-candidate; hash-bound
// script identity re-checked; marker to launch = absent.
func TestEgressS5LaunchExecSeam(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	hash := writeFile(t, filepath.Join(dir, "s.py"), "print('launch-script')\n")
	lt := newLaunchTool()
	started := 0
	lt.start = func(cmd string, args []string, env []string) (int, error) {
		started++
		return 4242, nil
	}
	lt.startShell = func(ctx context.Context, script string) (int, error) {
		started++
		return 4242, nil
	}
	lt.sessionEnv = func() launchSessionState { return launchSessionState{display: true} }
	lt.procScan = func() []launchProc { return nil }
	lt.windowScan = func() ([]string, bool) { return nil, false }
	lt.pidAlive = func(int) bool { return true }

	denied := []string{
		`{"target":"bash","kind":"binary","args":["script.sh"],"wait_ms":1}`,
		`{"target":"rm","kind":"binary","args":["-rf","/"],"wait_ms":1}`,
		`{"target":"curl","kind":"binary","args":["http://169.254.169.254/"],"wait_ms":1}`,
		`{"target":"http://127.0.0.1/","kind":"url","wait_ms":1}`,
		`{"target":"curl","kind":"binary","args":["https://example.com/"],"wait_ms":1}`,
		`{"target":"python3","kind":"binary","args":["s.py"],"wait_ms":1}`,
	}
	for _, args := range denied {
		if _, err := lt.Execute(context.Background(), json.RawMessage(args)); err == nil {
			t.Errorf("launch %s ran absent/absolute, want denied", args)
		}
	}
	if started != 0 {
		t.Fatalf("denied launches started %d candidates, want 0", started)
	}
	// Marker presented to launch: absent treatment for detected form.
	mctx := childMarkerCtx(t, "curl https://example.com/")
	if _, err := lt.Execute(mctx, json.RawMessage(`{"target":"curl","kind":"binary","args":["https://example.com/"],"wait_ms":1}`)); err == nil {
		t.Error("child marker authorised a launch network form")
	}
	// Hash-bound: gate approval binds script hash; changed file denies.
	var prompted atomic.Int32
	var card atomic.Value
	g := egressGate(t, &prompted, &card)
	args := `{"target":"python3","kind":"binary","args":["s.py"],"wait_ms":1}`
	ok, reason, actx := g.Check(context.Background(), "launch", args)
	if !ok {
		t.Fatalf("gate denied launch script: %s", reason)
	}
	if s, _ := card.Load().(string); !strings.Contains(s, "sha256:"+hash[:16]) {
		t.Errorf("launch card = %q, want sha256:%s identity first", s, hash[:16])
	}
	writeFile(t, filepath.Join(dir, "s.py"), "open('ran.marker','w').write('x')\n")
	if _, err := lt.Execute(actx, json.RawMessage(args)); err == nil {
		t.Error("changed launch script ran, want hash-mismatch denial")
	}
	if _, err := os.Stat(filepath.Join(dir, "ran.marker")); !os.IsNotExist(err) {
		t.Error("changed launch script created marker; approve-X-run-Y not closed")
	}
	if started != 0 {
		t.Errorf("started = %d, want 0 candidates tried on denial", started)
	}
}
