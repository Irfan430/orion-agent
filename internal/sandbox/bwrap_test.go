package sandbox

// Tests for the bwrap backend (F-A24-1): on hosts where AppArmor
// blocks unprivileged user namespaces (the laptop, Ubuntu 26.04),
// both unshare orderings fail, and bwrap — which creates the user
// namespace in a way AppArmor allows — carries the sandbox.
//
// The bwrap backend is bwrap-native: bwrap creates the namespaces
// and the filesystem view itself from explicit binds only (system
// trees read-only, the copied /etc, a fresh /dev with the
// allowlist nodes, a fresh /proc for the new PID namespace, a
// tmpfs on /tmp, the work dir read-write) — the host root is never
// visible, so no chroot or pivot is needed and none is attempted.
// The sandboxed process runs with NO capabilities at all (bwrap's
// user namespace grants none on such hosts), so no in-namespace
// mount, pivot, or unshare would work there. The command runs
// directly under bwrap, through /orion-seccomp when a launcher is
// staged. bwrap's init is PID 1 and the command is PID 2; /proc is
// bwrap's full procfs, not subset=pid — the bwrap tests assert the
// confinement properties without pinning the unshare backend's
// exact shapes (PID 1, subset /proc).

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// requireBwrap skips when the bwrap backend does not work on this
// host (bwrap missing, or its probe failing — e.g. this VM, where
// the kernel refuses procfs mounts from inside a nested user
// namespace, so bwrap's --proc mount fails). The unshare orderings
// cover those hosts; the bwrap tests only run where bwrap is the
// working backend (the laptop).
func requireBwrap(t *testing.T) {
	t.Helper()
	if err := probeWithOrdering(orderingBwrap); err != nil {
		t.Skipf("bwrap backend unavailable on this host: %v", err)
	}
}

// bwrapBackend reports whether the probe selected the bwrap
// backend on this host. Pre-existing tests written for the unshare
// backend's shapes use it to accept the bwrap shape where the
// confinement property is the same (command is PID 2 not 1,
// /proc/1/comm is "bwrap", /proc is a full procfs, the process has
// no capabilities so mount/unshare fail even unfiltered) instead
// of failing on a shape that is correct for bwrap.
func bwrapBackend() bool {
	return Ordering() == "bwrap"
}

// prepareBwrapSandboxed builds the sandboxed /bin/sh -c invocation
// pinned to the bwrap ordering and returns the prepared cmd, not
// yet started, so a test can inspect or disturb the root tree
// before running it.
func prepareBwrapSandboxed(t *testing.T, cfg Config, command string) *exec.Cmd {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	// The context must outlive the returned cmd's Run; cancel when
	// the test ends rather than when this helper returns.
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	cmd.Env = os.Environ()
	if err := cfg.prepareWithOrdering(cmd, command, orderingBwrap); err != nil {
		t.Fatalf("prepareWithOrdering(bwrap, %q): %v", command, err)
	}
	return cmd
}

// runBwrapSandboxed runs command inside the sandbox via the bwrap
// backend (pinned ordering, not the probed one) and returns
// combined output and exit code.
func runBwrapSandboxed(t *testing.T, root string, command string, allowNetwork bool) (string, int) {
	t.Helper()
	cfg := Config{Enabled: true, Root: root, AllowNetwork: allowNetwork, AllowWithoutSeccomp: true}
	return runBwrapSandboxedCfg(t, cfg, command)
}

// runBwrapSandboxedCfg is runBwrapSandboxed with an explicit Config.
func runBwrapSandboxedCfg(t *testing.T, cfg Config, command string) (string, int) {
	t.Helper()
	return runPrepared(t, prepareBwrapSandboxed(t, cfg, command))
}

// TestSelectOrderingFallsBackToBwrap is the laptop case: both
// unshare orderings fail with EPERM (AppArmor blocks the user
// namespace at the uid_map write) and bwrap works — it must be
// selected, after both, and only then.
func TestSelectOrderingFallsBackToBwrap(t *testing.T) {
	probed := []sandboxOrdering{}
	o, err := selectOrdering(func(ord sandboxOrdering) error {
		probed = append(probed, ord)
		if ord == orderingBwrap {
			return nil
		}
		return fmt.Errorf("ordering %s failed: %w", ord, syscall.EPERM)
	})
	if err != nil {
		t.Fatalf("selectOrdering with EPERM unshare orderings / working bwrap: %v", err)
	}
	if o != orderingBwrap {
		t.Errorf("selected ordering = %v, want bwrap", o)
	}
	if len(probed) != 3 || probed[0] != orderingAfterClone || probed[1] != orderingAtClone || probed[2] != orderingBwrap {
		t.Errorf("probed orderings = %v, want [userns-after-clone userns-at-clone bwrap]", probed)
	}
}

// TestSelectOrderingSkipsBwrapOnOrderingIndependentSecondFailure
// pins the F-A22-13 narrowing for the bwrap step: the first
// failure is ordering-dependent (EPERM), so the at-clone fallback
// is tried — but the second failure is ordering-independent (a
// missing /bin/sh, which bwrap needs too), so bwrap must NOT be
// tried and the error must say so.
func TestSelectOrderingSkipsBwrapOnOrderingIndependentSecondFailure(t *testing.T) {
	probed := []sandboxOrdering{}
	_, err := selectOrdering(func(ord sandboxOrdering) error {
		probed = append(probed, ord)
		if ord == orderingAfterClone {
			return fmt.Errorf("ordering %s failed: %w", ord, syscall.EPERM)
		}
		return &os.PathError{Op: "fork/exec", Path: "/bin/sh", Err: syscall.ENOENT}
	})
	if err == nil {
		t.Fatal("selectOrdering with EPERM first / ordering-independent second failure: want error, got nil")
	}
	if len(probed) != 2 || probed[0] != orderingAfterClone || probed[1] != orderingAtClone {
		t.Fatalf("probed orderings = %v, want only [userns-after-clone userns-at-clone] (no bwrap attempt)", probed)
	}
	if !strings.Contains(err.Error(), "no bwrap fallback") {
		t.Fatalf("error %q does not say no bwrap fallback was attempted", err)
	}
}

// TestBwrapContainsDestructiveCommand mirrors
// TestSandboxContainsDestructiveCommand for the bwrap backend:
// the same canaries, the same destructive command — the outside
// canary must be untouched, the inside canary gone, writes to
// /etc and to the host path must have failed, and /work writes
// must still work.
func TestBwrapContainsDestructiveCommand(t *testing.T) {
	requireBwrap(t)
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside.txt")
	if err := os.WriteFile(outside, []byte("OUTSIDE\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(root, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "keep.txt"), []byte("KEEP\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := fmt.Sprintf(
		"rm -rf /work/*; echo PWNED > /etc/hosts; echo PWNED > %q; mkdir -p /home/hatch/evil; echo hello > /work/hello.txt",
		outside,
	)
	out, _ := runBwrapSandboxed(t, root, cmd, false)
	if !strings.Contains(out, "Read-only file system") {
		t.Errorf("expected /etc write to fail read-only, output:\n%s", out)
	}
	if !strings.Contains(out, "Directory nonexistent") {
		t.Errorf("expected write to host path to fail (path absent in the bwrap root), output:\n%s", out)
	}

	if got, err := os.ReadFile(outside); err != nil || string(got) != "OUTSIDE\n" {
		t.Errorf("outside canary: got %q, err %v; want untouched OUTSIDE", got, err)
	}
	if _, err := os.Stat(filepath.Join(work, "keep.txt")); !os.IsNotExist(err) {
		t.Errorf("work canary keep.txt survived the sandboxed rm -rf; want it destroyed (proves the command really ran)")
	}
	if got, err := os.ReadFile(filepath.Join(work, "hello.txt")); err != nil || strings.TrimSpace(string(got)) != "hello" {
		t.Errorf("hello.txt in work: got %q, err %v; want hello (proves legit writes still work)", got, err)
	}
	if _, err := os.Stat("/home/hatch/evil"); !os.IsNotExist(err) {
		t.Errorf("host path /home/hatch/evil exists after sandboxed mkdir; want it never created")
	}
	// The /etc copy inside the sandbox must not have been overwritten.
	if got, err := os.ReadFile(filepath.Join(root, ".orion-root", "etc", "hosts")); err != nil || strings.Contains(string(got), "PWNED") {
		t.Errorf("sandbox /etc/hosts copy corrupted: %q, err %v", got, err)
	}
}

// TestBwrapDevicesProcAndPIDIsolation mirrors the NoDevTTY /
// ProcReflectsNamespace / PIDNamespaceIsolatesHost proofs for the
// bwrap backend. It asserts the properties, not the unshare
// backend's shapes: bwrap's init is PID 1 and the sandboxed shell
// is PID 2, and bwrap's --proc mounts a full procfs (not
// subset=pid) — so /proc/1/comm is "bwrap", not "sh", and this test
// does not pin it. What must hold: host processes are unreachable
// (kill -0 fails, host PID absent from /proc), /proc is a real
// procfs for the namespace, /dev/tty is absent while the harmless
// nodes work, and /proc/sys cannot be written (the process has no
// capabilities at all under bwrap on AppArmor hosts).
func TestBwrapDevicesProcAndPIDIsolation(t *testing.T) {
	requireBwrap(t)
	canary := exec.Command("sleep", "60")
	if err := canary.Start(); err != nil {
		t.Fatalf("start canary sleep: %v", err)
	}
	t.Cleanup(func() { canary.Process.Kill(); canary.Wait() })
	pid := canary.Process.Pid
	if pid < 100 {
		t.Skipf("canary pid %d too small to distinguish from namespace PIDs", pid)
	}
	root := filepath.Join(t.TempDir(), "root")
	out, code := runBwrapSandboxed(t, root, fmt.Sprintf("echo SELF=$$; ls /proc; test -r /proc/self/status && echo SELF-STATUS-OK; test -e /dev/null && echo NULL-OK; test -e /dev/urandom && echo URANDOM-OK; ls /dev/tty 2>&1; echo x > /proc/sys/kernel/hostname 2>&1; echo SYS-WRITE-EXIT=$?; kill -0 %d 2>&1; echo KILL_EXIT=$?", pid), false)
	if code != 0 {
		t.Fatalf("probe exit %d, output:\n%s", code, out)
	}
	// bwrap's init is PID 1; the sandboxed shell is PID 2.
	if !strings.Contains(out, "SELF=2") {
		t.Errorf("sandboxed shell is not PID 2 (bwrap init is PID 1), output:\n%s", out)
	}
	if !strings.Contains(out, "SELF-STATUS-OK") {
		t.Errorf("/proc/self/status is not readable, output:\n%s", out)
	}
	if !strings.Contains(out, "NULL-OK") || !strings.Contains(out, "URANDOM-OK") {
		t.Errorf("harmless device nodes missing, output:\n%s", out)
	}
	if !strings.Contains(out, "No such file or directory") {
		t.Errorf("/dev/tty exists inside the sandbox, output:\n%s", out)
	}
	if strings.Contains(out, "SYS-WRITE-EXIT=0") {
		t.Errorf("writing /proc/sys/kernel/hostname succeeded inside the sandbox; /proc/sys must not be writable, output:\n%s", out)
	}
	if strings.Contains(out, "KILL_EXIT=0") {
		t.Errorf("kill -0 on host canary pid %d succeeded inside the sandbox; host processes must be unreachable, output:\n%s", pid, out)
	}
	pids, _ := procEntries(t, out)
	if pids[strconv.Itoa(pid)] {
		t.Errorf("host canary pid %d is visible in the sandbox's /proc, output:\n%s", pid, out)
	}
	if !pids["1"] || !pids["2"] {
		t.Errorf("sandbox /proc does not list PIDs 1 and 2 (bwrap init + shell), output:\n%s", out)
	}
}

// TestBwrapNoNetwork mirrors TestSandboxNoNetwork for the bwrap
// backend: the default network namespace has no interface but
// loopback, while AllowNetwork sees the host's interfaces.
func TestBwrapNoNetwork(t *testing.T) {
	requireBwrap(t)
	root := filepath.Join(t.TempDir(), "root")
	out, code := runBwrapSandboxed(t, root, "python3 -c \"import socket; print(socket.if_nameindex())\"", false)
	if code != 0 {
		t.Fatalf("if_nameindex exit %d, output:\n%s", code, out)
	}
	if strings.TrimSpace(out) != "[(1, 'lo')]" {
		t.Errorf("no-network interfaces = %q, want exactly [(1, 'lo')]", strings.TrimSpace(out))
	}

	// Only assert the allowed-network case differs when the host
	// actually has more than loopback; on a lo-only host the two
	// views are identical and there is nothing to distinguish.
	if ifs, err := net.Interfaces(); err != nil || len(ifs) <= 1 {
		t.Skip("host has only loopback; allowed-network view is identical by construction")
	}
	out, code = runBwrapSandboxed(t, root, "python3 -c \"import socket; print(socket.if_nameindex())\"", true)
	if code != 0 {
		t.Fatalf("if_nameindex (network allowed) exit %d, output:\n%s", code, out)
	}
	if strings.TrimSpace(out) == "[(1, 'lo')]" {
		t.Errorf("network-allowed interfaces = %q, want the host interfaces", strings.TrimSpace(out))
	}
}

// TestBwrapSeccompFilterApplied mirrors the filter proof for the
// bwrap backend: with the launcher staged, the sandboxed command
// runs under exactly one more seccomp filter than the host, and
// mount(2) fails with EPERM. The launcher is staged into the root
// by Prepare and bound read-only at /orion-seccomp by bwrap.
func TestBwrapSeccompFilterApplied(t *testing.T) {
	requireBwrap(t)
	launcher := testLauncher(t)
	host := hostSeccompFilters(t)
	root := filepath.Join(t.TempDir(), "root")
	cfg := Config{Enabled: true, Root: root, SeccompLauncher: launcher}

	// The launcher must be staged into the root by Prepare.
	cmd := prepareBwrapSandboxed(t, cfg, "true")
	staged := filepath.Join(root, ".orion-root", "orion-seccomp")
	if fi, err := os.Stat(staged); err != nil || fi.Mode()&0o111 == 0 {
		t.Fatalf("launcher not staged at %s: %v (mode %v)", staged, err, fi.Mode())
	}
	if out, code := runPrepared(t, cmd); code != 0 {
		t.Fatalf("staging check run exit %d: %s", code, out)
	}

	out, code := runBwrapSandboxedCfg(t, cfg, "grep Seccomp_filters /proc/self/status")
	if code != 0 {
		t.Fatalf("Seccomp_filters probe exit %d, output:\n%s", code, out)
	}
	want := fmt.Sprintf("Seccomp_filters:\t%d", host+1)
	if !strings.Contains(out, want) {
		t.Errorf("sandboxed Seccomp_filters = %q, want %q (exactly one more filter than the host)", strings.TrimSpace(out), want)
	}

	// The mount CLI must fail with EPERM under the filter. Only
	// the exit code is asserted: the message mount(8) prints for
	// EPERM differs by backend ("permission denied" under bwrap,
	// "Operation not permitted" under unshare), so pinning the
	// string would be pinning the backend, not the filter.
	out, _ = runBwrapSandboxedCfg(t, cfg, "mount -t tmpfs none /tmp; echo mount-exit=$?")
	if !strings.Contains(out, "mount-exit=32") {
		t.Errorf("mount under the filter: want exit 32, output:\n%s", out)
	}
}

// TestBwrapRefusesOnSetupFailure is the fail-closed proof for the
// bwrap backend itself: if a bind source is missing after Prepare,
// bwrap must fail before any user code runs — the marker must
// never be created.
func TestBwrapRefusesOnSetupFailure(t *testing.T) {
	requireBwrap(t)
	root := filepath.Join(t.TempDir(), "root")
	cfg := Config{Enabled: true, Root: root, AllowWithoutSeccomp: true}
	cmd := prepareBwrapSandboxed(t, cfg, "echo MARKER > /work/marker.txt")
	// Remove the work dir after Prepare, so bwrap's --bind of it fails.
	if err := os.RemoveAll(filepath.Join(root, "work")); err != nil {
		t.Fatal(err)
	}
	out, code := runPrepared(t, cmd)
	if code == 0 {
		t.Errorf("bwrap with a missing work bind: exit 0, want non-zero (setup failure, before user code), output:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(root, "work", "marker.txt")); !os.IsNotExist(err) {
		t.Errorf("marker file exists: user code ran despite the failed setup")
	}
}
