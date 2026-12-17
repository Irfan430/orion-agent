package tools

// F-21 resource leg (r206 A2, Atlas decision 7ddd6e0b: budget
// 512, prlimit absent warn+continue). The denylist leg blocks
// known fork-bomb spellings; this leg bounds what any spelling
// can actually spawn: shell_exec and code_exec children run
// under RLIMIT_NPROC set by a prlimit wrapper around the final
// command (after sandbox Prepare rewrites it).
//
// Semantics, stated plainly (correction note c0864244): the
// wrapper sits OUTSIDE any user namespace the sandbox creates,
// so the limit counts host per-real-UID tasks exactly like the
// unsandboxed path — there is no fresh per-tree count. The cap
// is therefore baseline+budget, a loose bound: baseline is the
// daemon UID's current task count excluding the daemon's own
// descendant trees (sibling tool trees share the budget
// headroom instead of inflating each other's caps), plus the
// daemon's own threads. An absolute ceiling clamps the cap and
// refuses the spawn when the baseline already reaches it, so
// setsid survivors reparented to init cannot ratchet the bound
// upward without limit. At most 4 resource-limited spawns run
// concurrently across both tools; excess calls queue on ctx.
//
// Degraded mode (Atlas): prlimit absent, baseline scan failure,
// or a non-Linux platform -> warn+continue for BOTH tools, with
// the warning in the result and the log; F-21 stays open on
// that host. Ceiling refusal is not degradation: it refuses
// both tools. Slice 1 is NPROC-only; aggregate memory remains
// an open residual (RLIMIT_AS deferred). A daemon running as
// root gets no binding bound on unsandboxed children (root
// bypasses RLIMIT_NPROC) — logged once, documented in
// SECURITY.md.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	"github.com/irfan/orion/internal/sandbox"
)

const (
	// defaultSpawnTaskBudget is the task headroom over the
	// measured baseline (Atlas-pinned 512; a decision, not a
	// measured legit-peak proof — see status note).
	defaultSpawnTaskBudget = 512
	// defaultSpawnTaskCeiling is the absolute cap ceiling; a
	// baseline at or above it refuses the spawn.
	defaultSpawnTaskCeiling = 2048
	// maxConcurrentSpawnLimited bounds concurrent
	// resource-limited spawns across shell_exec+code_exec.
	maxConcurrentSpawnLimited = 4
	// maxSpawnTaskConfig bounds operator budget/ceiling values
	// (P3-1 r207): absurd values refuse cleanly instead of
	// overflowing the cap math. Mirrors the bound in
	// sandbox.Config.Validate; apply re-checks because config
	// can reach it without Validate.
	maxSpawnTaskConfig = 1 << 20
)

// globalSpawnSem is the shared concurrency semaphore. One
// process-wide instance so shell_exec and code_exec (and every
// registry/subagent in the daemon) share the same cap.
var globalSpawnSem = make(chan struct{}, maxConcurrentSpawnLimited)

// errSpawnLimitUnsupported marks the permanently-degraded
// non-Linux platform leg.
var errSpawnLimitUnsupported = errors.New("spawn task limit is Linux-only")

type spawnLimitConfig struct {
	budget   int
	ceiling  int
	disabled bool
}

func resolveSpawnLimitConfig(cfg sandbox.Config) spawnLimitConfig {
	out := spawnLimitConfig{
		budget:   cfg.SpawnTaskBudget,
		ceiling:  cfg.SpawnTaskCeiling,
		disabled: cfg.DisableSpawnTaskLimit,
	}
	if out.budget == 0 {
		out.budget = defaultSpawnTaskBudget
	}
	if out.ceiling == 0 {
		out.ceiling = defaultSpawnTaskCeiling
	}
	return out
}

// computeSpawnCap is the pinned cap math: min(baseline+budget,
// ceiling), refusing when baseline already reaches the ceiling.
// Overflow-safe (P3-1 r207): clamp against the ceiling before
// adding, so a huge budget can never wrap the cap negative.
func computeSpawnCap(baseline, budget, ceiling int) (cap int, refuse bool) {
	if budget < 0 || baseline >= ceiling {
		return 0, true
	}
	if budget >= ceiling-baseline {
		return ceiling, false
	}
	return baseline + budget, false
}

// withRunWarnings carries run warnings (spawn-limit degraded,
// sandbox fallback) into an error return (P2 r207): the warning
// must reach the result on timeout/cancel/execution paths too,
// not only on the completed-run path. Empty warnings are
// skipped; the error chain is preserved.
func withRunWarnings(err error, warns ...string) error {
	for _, warn := range warns {
		if warn != "" {
			err = fmt.Errorf("%w\n[warning: %s]", err, warn)
		}
	}
	return err
}

// procTaskInfo is one process row for baseline counting: the
// fake-/proc seam the unit tests drive.
type procTaskInfo struct {
	pid     int
	ppid    int
	uid     int // real UID
	threads int
}

// baselineFromProcs counts uid tasks not descended from the
// daemon, plus the daemon's own threads. Descendants (sibling
// tool trees, other daemon children) are excluded so they
// cannot inflate the cap; setsid/double-fork survivors
// (ppid=1) are not excludable and are counted — the ceiling
// bounds their ratchet.
func baselineFromProcs(procs []procTaskInfo, daemonPID, uid int) int {
	children := make(map[int][]int, len(procs))
	for _, p := range procs {
		children[p.ppid] = append(children[p.ppid], p.pid)
	}
	descendant := map[int]bool{}
	stack := append([]int(nil), children[daemonPID]...)
	for len(stack) > 0 {
		pid := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if pid == daemonPID || descendant[pid] {
			continue // cycle / pid-reuse guard
		}
		descendant[pid] = true
		stack = append(stack, children[pid]...)
	}
	total := 0
	for _, p := range procs {
		if p.pid == daemonPID {
			if p.uid == uid {
				total += p.threads
			}
			continue
		}
		if p.uid == uid && !descendant[p.pid] {
			total += p.threads
		}
	}
	return total
}

// wrapSpawnLimit rewrites cmd to run under prlimit with
// soft=hard RLIMIT_NPROC=cap. prlimit execs the wrapped
// command, so pid/pgid identity, exit/signal status, and the
// callers' Cancel pgid-kill are preserved. Env, Dir, stdio and
// SysProcAttr (Setpgid, sandbox clone flags/mappings) are
// untouched; argv[0] of the wrapped command becomes its path
// (both tools and Prepare already set Args[0] == Path).
func wrapSpawnLimit(cmd *exec.Cmd, prlimitPath string, cap int) {
	args := cmd.Args
	if len(args) == 0 {
		args = []string{cmd.Path}
	}
	wrapped := make([]string, 0, len(args)+3)
	wrapped = append(wrapped, prlimitPath,
		fmt.Sprintf("--nproc=%d:%d", cap, cap), "--", cmd.Path)
	wrapped = append(wrapped, args[1:]...)
	cmd.Path = prlimitPath
	cmd.Args = wrapped
}

// spawnLimiter is the shared helper both tools use. The
// baseline/prlimitPath seams are platform implementations in
// production (spawnlimit_linux.go / spawnlimit_other.go) and
// fakes in tests.
type spawnLimiter struct {
	cfg         spawnLimitConfig
	sem         chan struct{}
	baseline    func() (int, error)
	prlimitPath func() (string, error)
	// hardLimit returns the daemon's hard RLIMIT_NPROC (0 =
	// unlimited); nil means no clamp (tests). A cap above the
	// hard limit makes prlimit fail with EPERM instead of
	// running the command, so apply clamps to it.
	hardLimit func() (int, error)
}

// parseHardNprocLimit extracts the hard "Max processes" value
// from /proc/self/limits content; "unlimited" returns 0.
func parseHardNprocLimit(content string) (int, error) {
	for _, line := range strings.Split(content, "\n") {
		if !strings.HasPrefix(line, "Max processes") {
			continue
		}
		fields := strings.Fields(line[len("Max processes"):])
		if len(fields) < 2 {
			return 0, fmt.Errorf("parse Max processes line %q", line)
		}
		if fields[1] == "unlimited" {
			return 0, nil
		}
		return strconv.Atoi(fields[1])
	}
	return 0, errors.New("Max processes line not found in limits")
}

// spawnLimiterFor returns the tool's injected limiter (tests)
// or the production limiter for cfg.
func spawnLimiterFor(cfg sandbox.Config, override *spawnLimiter) *spawnLimiter {
	if override != nil {
		return override
	}
	return &spawnLimiter{
		cfg:         resolveSpawnLimitConfig(cfg),
		sem:         globalSpawnSem,
		baseline:    countSpawnBaseline,
		prlimitPath: resolvePrlimitPath,
		hardLimit:   readHardNprocLimit,
	}
}

// acquire takes a concurrency slot, queueing on ctx (the
// caller's timeout applies to the queue wait). Disabled means
// no slot and no queue. Release is idempotent-safe to defer.
func (l *spawnLimiter) acquire(ctx context.Context) (func(), error) {
	if l.cfg.disabled {
		return func() {}, nil
	}
	select {
	case l.sem <- struct{}{}:
		var once sync.Once
		return func() { once.Do(func() { <-l.sem }) }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

var warnRootSpawnOnce sync.Once

// apply measures the baseline, enforces the ceiling, and wraps
// cmd with prlimit. It returns a degraded warning (warn+
// continue, cmd unwrapped) or a refusal error (ceiling /
// invalid config, cmd unwrapped). Call after sandbox Prepare,
// before Run, while holding the acquire slot.
func (l *spawnLimiter) apply(cmd *exec.Cmd, tool string) (string, error) {
	if l.cfg.disabled {
		return "", nil
	}
	if l.cfg.budget < 0 || l.cfg.ceiling < 0 ||
		l.cfg.budget > maxSpawnTaskConfig || l.cfg.ceiling > maxSpawnTaskConfig {
		return "", fmt.Errorf("spawn task limit misconfigured (budget %d, ceiling %d): refusing to run; fix sandbox.spawn_task_budget/spawn_task_ceiling (0 means default, max %d)", l.cfg.budget, l.cfg.ceiling, maxSpawnTaskConfig)
	}
	baseline, err := l.baseline()
	if err != nil {
		return l.degraded(tool, err), nil
	}
	cap, refuse := computeSpawnCap(baseline, l.cfg.budget, l.cfg.ceiling)
	if refuse {
		msg := fmt.Sprintf("spawn task limit ceiling reached: baseline %d tasks for this UID is at or above the ceiling %d; refusing to run (kill leftover processes or raise sandbox.spawn_task_ceiling consciously)", baseline, l.cfg.ceiling)
		log.Printf("orion: %s: %s", tool, msg)
		return "", errors.New(msg)
	}
	prlimit, err := l.prlimitPath()
	if err != nil {
		return l.degraded(tool, err), nil
	}
	warn := ""
	if l.hardLimit != nil {
		hard, err := l.hardLimit()
		if err != nil {
			return l.degraded(tool, err), nil
		}
		if hard > 0 && cap > hard {
			cap = hard
			if cap <= baseline {
				// P3-2 (r207): clamp at/below baseline means
				// every fork EAGAINs; say why in the result.
				warn = fmt.Sprintf("spawn task limit cap clamped to the daemon hard RLIMIT_NPROC %d, at or below the current baseline %d tasks for this UID; new forks may fail with EAGAIN until the task count drops or the hard limit is raised", hard, baseline)
				log.Printf("orion: %s: %s", tool, warn)
			}
		}
	}
	if os.Geteuid() == 0 {
		warnRootSpawnOnce.Do(func() {
			log.Printf("orion: spawn task limit: daemon runs as root; RLIMIT_NPROC does not bind unsandboxed root children (sandboxed children are still bounded)")
		})
	}
	wrapSpawnLimit(cmd, prlimit, cap)
	return warn, nil
}

// degraded formats the warn+continue warning: result-visible
// and logged, naming that the run had no task bound.
func (l *spawnLimiter) degraded(tool string, cause error) string {
	var warn string
	if errors.Is(cause, errSpawnLimitUnsupported) {
		warn = "spawn task limit unavailable on this platform (Linux-only prlimit/RLIMIT_NPROC leg); ran without a spawn task bound — fork-bomb resource leg degraded on this host"
	} else {
		warn = fmt.Sprintf("spawn task limit unavailable (%v); ran without a spawn task bound (prlimit/RLIMIT_NPROC) — fork-bomb resource leg degraded on this host", cause)
	}
	log.Printf("orion: %s: %s", tool, warn)
	return warn
}
