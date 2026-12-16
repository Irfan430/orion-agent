//go:build linux

package tools

// Linux leg of the F-21 spawn task limit: prlimit resolution
// and the /proc baseline counter.

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// prlimit resolution is cached once: LookPath on the DAEMON's
// PATH (before any child-env scrubbing — scrubEnv only shapes
// the child's environment), absolute path required, logged.
// Never resolved inside the scrubbed env or a user-influenced
// PATH, so a command cannot shadow prlimit.
var (
	prlimitOnce sync.Once
	prlimitAbs  string
	prlimitErr  error
)

func resolvePrlimitPath() (string, error) {
	prlimitOnce.Do(func() {
		p, err := exec.LookPath("prlimit")
		if err != nil {
			prlimitErr = fmt.Errorf("prlimit not found in daemon PATH: %w", err)
			log.Printf("orion: spawn task limit: %v; shell_exec/code_exec will warn and run without a spawn task bound", prlimitErr)
			return
		}
		if !filepath.IsAbs(p) {
			prlimitErr = fmt.Errorf("prlimit resolved to non-absolute path %q via daemon PATH", p)
			log.Printf("orion: spawn task limit: %v; shell_exec/code_exec will warn and run without a spawn task bound", prlimitErr)
			return
		}
		prlimitAbs = p
		log.Printf("orion: spawn task limit: prlimit at %s (RLIMIT_NPROC budget %d over baseline, ceiling %d)",
			p, defaultSpawnTaskBudget, defaultSpawnTaskCeiling)
	})
	return prlimitAbs, prlimitErr
}

// readHardNprocLimit returns the daemon's hard RLIMIT_NPROC
// from /proc/self/limits (0 = unlimited).
func readHardNprocLimit() (int, error) {
	raw, err := os.ReadFile("/proc/self/limits")
	if err != nil {
		return 0, fmt.Errorf("read hard RLIMIT_NPROC: %w", err)
	}
	return parseHardNprocLimit(string(raw))
}

// countSpawnBaseline measures the current baseline for the
// daemon's real UID (see baselineFromProcs for the exclusion
// semantics). hidepid note: same-UID /proc entries are the
// ones counted; if /proc itself is unreadable the scan errors
// and the caller degrades warn+continue.
func countSpawnBaseline() (int, error) {
	procs, err := scanProcTasks()
	if err != nil {
		return 0, err
	}
	return baselineFromProcs(procs, os.Getpid(), os.Getuid()), nil
}

// scanProcTasks reads pid/ppid/real-uid/thread-count for every
// process from /proc/<pid>/status. Processes that exit (or
// become unreadable) mid-scan are skipped — the baseline is a
// measurement with named race slack, not a snapshot lock.
func scanProcTasks() ([]procTaskInfo, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, fmt.Errorf("baseline scan: read /proc: %w", err)
	}
	procs := make([]procTaskInfo, 0, len(entries))
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 {
			continue
		}
		raw, err := os.ReadFile(filepath.Join("/proc", e.Name(), "status"))
		if err != nil {
			continue // exited mid-scan or not visible
		}
		info := procTaskInfo{pid: pid, uid: -1, threads: 1}
		for _, line := range strings.Split(string(raw), "\n") {
			switch {
			case strings.HasPrefix(line, "PPid:"):
				info.ppid, _ = strconv.Atoi(strings.TrimSpace(line[len("PPid:"):]))
			case strings.HasPrefix(line, "Uid:"):
				fields := strings.Fields(line[len("Uid:"):])
				if len(fields) > 0 {
					info.uid, _ = strconv.Atoi(fields[0]) // real UID first
				}
			case strings.HasPrefix(line, "Threads:"):
				if n, err := strconv.Atoi(strings.TrimSpace(line[len("Threads:"):])); err == nil && n > 0 {
					info.threads = n
				}
			}
		}
		if info.uid < 0 {
			continue
		}
		procs = append(procs, info)
	}
	return procs, nil
}
