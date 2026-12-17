package tools

// F-21 resource leg (r206 A2): RLIMIT_NPROC spawn task limit.
// Bounded probes only — the largest spawn in this file is 12
// capped sleeps/forks, waited and cleaned up. Never a live bomb.

import (
	"context"
	"errors"
	"math"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/irfan/orion/internal/sandbox"
)

func TestSpawnCapMath(t *testing.T) {
	cases := []struct {
		baseline, budget, ceiling int
		wantCap                   int
		wantRefuse                bool
	}{
		{100, 512, 2048, 612, false},
		{0, 512, 2048, 512, false},
		{2000, 512, 2048, 2048, false}, // ceiling clamp
		{2047, 512, 2048, 2048, false},
		{2048, 512, 2048, 0, true}, // baseline >= ceiling refuses
		{3000, 512, 2048, 0, true},
		{10, 8, 2048, 18, false},
		// P3-1 (r207): overflow must clamp, never wrap negative.
		{100, math.MaxInt, 2048, 2048, false},
		{100, math.MaxInt, math.MaxInt, math.MaxInt, false},
	}
	for _, c := range cases {
		cap, refuse := computeSpawnCap(c.baseline, c.budget, c.ceiling)
		if cap != c.wantCap || refuse != c.wantRefuse {
			t.Errorf("computeSpawnCap(%d,%d,%d) = %d,%v want %d,%v",
				c.baseline, c.budget, c.ceiling, cap, refuse, c.wantCap, c.wantRefuse)
		}
	}
	// Atlas-pinned defaults; the adversarial 200-sleep probe plus
	// its chain must fit inside the budget.
	if defaultSpawnTaskBudget != 512 || defaultSpawnTaskCeiling != 2048 {
		t.Errorf("defaults budget=%d ceiling=%d, want 512/2048",
			defaultSpawnTaskBudget, defaultSpawnTaskCeiling)
	}
	if defaultSpawnTaskBudget <= 200+8 {
		t.Errorf("budget %d does not cover 200-sleep probe + chain slack", defaultSpawnTaskBudget)
	}
	if cap(globalSpawnSem) != 4 {
		t.Errorf("global spawn semaphore capacity = %d, want 4", cap(globalSpawnSem))
	}
}

func TestSpawnBaselineExcludesDaemonDescendants(t *testing.T) {
	procs := []procTaskInfo{
		{pid: 10, ppid: 1, uid: 1000, threads: 5},   // daemon: own threads count
		{pid: 11, ppid: 10, uid: 1000, threads: 50}, // sibling tool tree: excluded
		{pid: 12, ppid: 11, uid: 1000, threads: 50}, // grandchild: excluded
		{pid: 13, ppid: 1, uid: 1000, threads: 7},   // owner activity: counted
		{pid: 14, ppid: 1, uid: 1001, threads: 99},  // other uid: not counted
		{pid: 15, ppid: 1, uid: 1000, threads: 3},   // setsid survivor: counted (ceiling bounds it)
	}
	if got := baselineFromProcs(procs, 10, 1000); got != 15 {
		t.Errorf("baseline = %d, want 15 (daemon 5 + owner 7 + survivor 3)", got)
	}
	// Daemon threads count only toward the daemon's own UID.
	if got := baselineFromProcs(procs, 10, 1001); got != 99 {
		t.Errorf("other-uid baseline = %d, want 99 (daemon threads excluded)", got)
	}
}

func TestSpawnLimitConfigResolve(t *testing.T) {
	cfg := resolveSpawnLimitConfig(sandbox.Config{})
	if cfg.budget != 512 || cfg.ceiling != 2048 || cfg.disabled {
		t.Errorf("zero config = %+v, want budget 512 ceiling 2048 enabled", cfg)
	}
	cfg = resolveSpawnLimitConfig(sandbox.Config{
		SpawnTaskBudget: 64, SpawnTaskCeiling: 100, DisableSpawnTaskLimit: true,
	})
	if cfg.budget != 64 || cfg.ceiling != 100 || !cfg.disabled {
		t.Errorf("explicit config = %+v, want 64/100/disabled", cfg)
	}
}

func TestWrapSpawnLimitArgv(t *testing.T) {
	cmd := exec.Command("/bin/sh", "-c", "echo hi")
	cmd.Env = []string{"PATH="} // scrubbed PATH: absolute prlimit must still work
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	wrapSpawnLimit(cmd, "/usr/bin/prlimit", 612)
	if cmd.Path != "/usr/bin/prlimit" {
		t.Errorf("Path = %q, want /usr/bin/prlimit", cmd.Path)
	}
	want := []string{"/usr/bin/prlimit", "--nproc=612:612", "--", "/bin/sh", "-c", "echo hi"}
	if strings.Join(cmd.Args, " ") != strings.Join(want, " ") {
		t.Errorf("Args = %q, want %q", cmd.Args, want)
	}
	if len(cmd.Env) != 1 || cmd.Env[0] != "PATH=" {
		t.Errorf("Env mutated: %q", cmd.Env)
	}
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setpgid {
		t.Errorf("SysProcAttr/Setpgid not preserved: %+v", cmd.SysProcAttr)
	}
}

func fakeLimiter(baseline int, baselineErr error, prlimit string, prlimitErr error) *spawnLimiter {
	return &spawnLimiter{
		cfg:         spawnLimitConfig{budget: 512, ceiling: 2048},
		sem:         make(chan struct{}, 4),
		baseline:    func() (int, error) { return baseline, baselineErr },
		prlimitPath: func() (string, error) { return prlimit, prlimitErr },
	}
}

func TestSpawnLimitApplyDegradedWarnContinue(t *testing.T) {
	// Atlas 7ddd6e0b: prlimit absent -> warn+continue (both tools).
	lim := fakeLimiter(100, nil, "", errors.New("prlimit not found in PATH"))
	cmd := exec.Command("/bin/sh", "-c", "echo hi")
	warn, err := lim.apply(cmd, "shell_exec")
	if err != nil {
		t.Fatalf("apply err = %v, want warn+continue", err)
	}
	if !strings.Contains(warn, "prlimit") || !strings.Contains(warn, "without") {
		t.Errorf("warn = %q, want prlimit-absent degraded warning", warn)
	}
	if cmd.Path != "/bin/sh" {
		t.Errorf("cmd wrapped despite absent prlimit: %q", cmd.Path)
	}
	// Baseline scan failure is the same degraded class.
	lim = fakeLimiter(0, errors.New("/proc unreadable"), "/usr/bin/prlimit", nil)
	cmd = exec.Command("/bin/sh", "-c", "echo hi")
	warn, err = lim.apply(cmd, "code_exec")
	if err != nil || !strings.Contains(warn, "without") || cmd.Path != "/bin/sh" {
		t.Errorf("scan-fail apply warn=%q err=%v path=%q, want warn+continue unwrapped", warn, err, cmd.Path)
	}
}

func TestSpawnLimitApplyCeilingRefuses(t *testing.T) {
	// Ceiling refusal is not prlimit-absence: refuse even when
	// prlimit is also absent.
	lim := fakeLimiter(2048, nil, "", errors.New("prlimit not found"))
	cmd := exec.Command("/bin/sh", "-c", "echo hi")
	_, err := lim.apply(cmd, "shell_exec")
	if err == nil || !strings.Contains(err.Error(), "2048") {
		t.Fatalf("apply err = %v, want ceiling refusal naming baseline/ceiling", err)
	}
	if cmd.Path != "/bin/sh" {
		t.Errorf("cmd mutated on refusal: %q", cmd.Path)
	}
}

func TestSpawnLimitApplyWrapsAndDisabled(t *testing.T) {
	lim := fakeLimiter(100, nil, "/usr/bin/prlimit", nil)
	cmd := exec.Command("/bin/sh", "-c", "echo hi")
	warn, err := lim.apply(cmd, "shell_exec")
	if err != nil || warn != "" {
		t.Fatalf("apply warn=%q err=%v, want clean wrap", warn, err)
	}
	if cmd.Path != "/usr/bin/prlimit" || cmd.Args[1] != "--nproc=612:612" {
		t.Errorf("wrapped cmd = %q %q, want prlimit --nproc=612:612", cmd.Path, cmd.Args)
	}
	// Disabled: no baseline/prlimit calls, no semaphore held.
	lim = fakeLimiter(99999, errors.New("boom"), "", errors.New("boom"))
	lim.cfg.disabled = true
	release, err := lim.acquire(context.Background())
	if err != nil {
		t.Fatalf("disabled acquire: %v", err)
	}
	if len(lim.sem) != 0 {
		t.Errorf("disabled limiter holds semaphore slot")
	}
	release()
	cmd = exec.Command("/bin/sh", "-c", "echo hi")
	if warn, err := lim.apply(cmd, "shell_exec"); err != nil || warn != "" || cmd.Path != "/bin/sh" {
		t.Errorf("disabled apply warn=%q err=%v path=%q, want no-op", warn, err, cmd.Path)
	}
	// Cap above the daemon hard limit clamps to it (prlimit
	// EPERMs above hard instead of running the command).
	lim = fakeLimiter(100, nil, "/usr/bin/prlimit", nil)
	lim.hardLimit = func() (int, error) { return 600, nil }
	cmd = exec.Command("/bin/sh", "-c", "echo hi")
	if warn, err := lim.apply(cmd, "shell_exec"); err != nil || warn != "" ||
		cmd.Args[1] != "--nproc=600:600" {
		t.Errorf("hard-clamp apply warn=%q err=%v args=%q, want --nproc=600:600", warn, err, cmd.Args)
	}
	if hard, err := parseHardNprocLimit("Max processes             1024                27881                processes \n"); err != nil || hard != 27881 {
		t.Errorf("parseHardNprocLimit = %d, %v; want 27881", hard, err)
	}
	if hard, err := parseHardNprocLimit("Max processes             unlimited           unlimited           processes \n"); err != nil || hard != 0 {
		t.Errorf("parseHardNprocLimit unlimited = %d, %v; want 0", hard, err)
	}
	// Invalid config refuses rather than silently defaulting.
	lim = fakeLimiter(0, nil, "/usr/bin/prlimit", nil)
	lim.cfg.budget = -5
	if _, err := lim.apply(exec.Command("/bin/sh"), "shell_exec"); err == nil {
		t.Errorf("negative budget apply = nil error, want refusal")
	}
}

func TestSpawnLimitConcurrencyQueue(t *testing.T) {
	lim := fakeLimiter(0, nil, "/usr/bin/prlimit", nil)
	lim.sem = make(chan struct{}, 1)
	release, err := lim.acquire(context.Background())
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := lim.acquire(ctx); err == nil {
		t.Errorf("second acquire past cap = nil, want ctx queue timeout")
	}
	release()
	release2, err := lim.acquire(context.Background())
	if err != nil {
		t.Fatalf("acquire after release: %v", err)
	}
	release2()
}

func TestShellExecSpawnLimitDegradedWarning(t *testing.T) {
	tool := &shellExecTool{spawn: fakeLimiter(10, nil, "", errors.New("prlimit not found"))}
	out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"command": "echo spawnwarn-ok"}))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(out, "spawnwarn-ok") || !strings.Contains(out, "[warning:") ||
		!strings.Contains(out, "prlimit") {
		t.Errorf("output missing run result or degraded warning:\n%s", out)
	}
}

func TestShellExecSpawnCeilingRefuses(t *testing.T) {
	tool := &shellExecTool{spawn: fakeLimiter(9999, nil, "/usr/bin/prlimit", nil)}
	_, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"command": "echo should-not-run"}))
	if err == nil || !strings.Contains(err.Error(), "ceiling") {
		t.Fatalf("Execute err = %v, want ceiling refusal", err)
	}
}

func TestCodeExecSpawnLimitDegradedWarning(t *testing.T) {
	if !sandbox.Available() {
		t.Skipf("sandbox unavailable: %v", sandbox.AvailabilityError())
	}
	root := filepath.Join(t.TempDir(), "root")
	tool := &codeExecTool{
		sandboxCfg: sandbox.Config{Root: root, AllowWithoutSeccomp: true},
		spawn:      fakeLimiter(10, nil, "", errors.New("prlimit not found")),
	}
	out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"language": "python", "code": "print('codewarn-ok')",
	}))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	// Atlas warn+continue covers code_exec too (tension flagged
	// in the r206 status note, not silently deviated from).
	if !strings.Contains(out, "codewarn-ok") || !strings.Contains(out, "[warning:") ||
		!strings.Contains(out, "prlimit") {
		t.Errorf("output missing run result or degraded warning:\n%s", out)
	}
}

func TestCodeExecSpawnCeilingRefuses(t *testing.T) {
	if !sandbox.Available() {
		t.Skipf("sandbox unavailable: %v", sandbox.AvailabilityError())
	}
	root := filepath.Join(t.TempDir(), "root")
	tool := &codeExecTool{
		sandboxCfg: sandbox.Config{Root: root, AllowWithoutSeccomp: true},
		spawn:      fakeLimiter(9999, nil, "/usr/bin/prlimit", nil),
	}
	_, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"language": "python", "code": "print('should-not-run')",
	}))
	if err == nil || !strings.Contains(err.Error(), "ceiling") {
		t.Fatalf("Execute err = %v, want ceiling refusal", err)
	}
}

// P2 (r207): the degraded warning must ride the error return on
// timeout/cancel paths, not only the completed-run result — a
// degraded run that times out is the fork-bomb-shaped case.
func TestShellExecSpawnDegradedWarningOnTimeoutAndCancel(t *testing.T) {
	tool := &shellExecTool{spawn: fakeLimiter(10, nil, "", errors.New("prlimit not found"))}
	_, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"command": "sleep 3", "timeout_seconds": 1,
	}))
	if err == nil || !strings.Contains(err.Error(), "timed out") ||
		!strings.Contains(err.Error(), "[warning:") || !strings.Contains(err.Error(), "prlimit") {
		t.Fatalf("timeout err = %v, want timeout carrying degraded prlimit warning", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(150 * time.Millisecond)
		cancel()
	}()
	_, err = tool.Execute(ctx, mustJSON(t, map[string]any{"command": "sleep 3"}))
	if err == nil || !strings.Contains(err.Error(), "cancelled") ||
		!strings.Contains(err.Error(), "[warning:") || !strings.Contains(err.Error(), "prlimit") {
		t.Fatalf("cancel err = %v, want cancel carrying degraded prlimit warning", err)
	}
}

func TestCodeExecSpawnDegradedWarningOnTimeout(t *testing.T) {
	if !sandbox.Available() {
		t.Skipf("sandbox unavailable: %v", sandbox.AvailabilityError())
	}
	root := filepath.Join(t.TempDir(), "root")
	tool := &codeExecTool{
		sandboxCfg: sandbox.Config{Root: root, AllowWithoutSeccomp: true},
		spawn:      fakeLimiter(10, nil, "", errors.New("prlimit not found")),
	}
	_, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"language": "python", "code": "import time; time.sleep(3)", "timeout_seconds": 1,
	}))
	if err == nil || !strings.Contains(err.Error(), "timed out") ||
		!strings.Contains(err.Error(), "[warning:") || !strings.Contains(err.Error(), "prlimit") {
		t.Fatalf("timeout err = %v, want timeout carrying degraded prlimit warning", err)
	}
}

// P3-1 (r207): absurd budget/ceiling refuses cleanly in Validate
// and in apply (config can reach apply without Validate).
func TestSpawnLimitConfigUpperBoundRefuses(t *testing.T) {
	if err := (sandbox.Config{SpawnTaskBudget: 1 << 20}).Validate(); err != nil {
		t.Errorf("budget at max Validate = %v, want ok", err)
	}
	if err := (sandbox.Config{SpawnTaskBudget: 1<<20 + 1}).Validate(); err == nil {
		t.Errorf("budget above max Validate = nil, want refusal")
	}
	if err := (sandbox.Config{SpawnTaskCeiling: math.MaxInt}).Validate(); err == nil {
		t.Errorf("ceiling MaxInt Validate = nil, want refusal")
	}
	lim := fakeLimiter(0, nil, "/usr/bin/prlimit", nil)
	lim.cfg.budget = math.MaxInt
	cmd := exec.Command("/bin/sh", "-c", "echo hi")
	if _, err := lim.apply(cmd, "shell_exec"); err == nil || cmd.Path != "/bin/sh" {
		t.Errorf("huge budget apply err=%v path=%q, want refusal unwrapped", err, cmd.Path)
	}
}

// P3-2 (r207): hard-limit clamp at/below baseline must warn —
// every fork EAGAINs and the result must say why.
func TestSpawnLimitHardClampBelowBaselineWarns(t *testing.T) {
	lim := fakeLimiter(1000, nil, "/usr/bin/prlimit", nil)
	lim.hardLimit = func() (int, error) { return 100, nil }
	cmd := exec.Command("/bin/sh", "-c", "echo hi")
	warn, err := lim.apply(cmd, "shell_exec")
	if err != nil {
		t.Fatalf("apply err = %v, want wrap+warn", err)
	}
	if cmd.Args[1] != "--nproc=100:100" {
		t.Errorf("wrapped args = %q, want --nproc=100:100", cmd.Args)
	}
	if !strings.Contains(warn, "hard") || !strings.Contains(warn, "100") ||
		!strings.Contains(warn, "1000") {
		t.Errorf("warn = %q, want hard-clamp warning naming hard limit and baseline", warn)
	}
}
