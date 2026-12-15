package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// simulateReexecHandover acquires the instance lock in dir and
// adopts it back through the re-exec env marker, returning the
// adopted (new image) and held (old image) wrappers.
//
// The handover names a dup of the lock fd in the env. The dup is
// essential: naming held's own fd would give two os.File wrappers
// ownership of one fd number — closing the adopted wrapper frees
// the number, and the held wrapper's GC finalizer later closes
// whatever unrelated file (a test server listener, a TempDir dir
// fd) reused it. That stray close flaked later tests in this
// package (watcher send connection-refused; TempDir RemoveAll
// unlinkat EBADF in CI). Across a real exec the old image is
// gone, so exactly one wrapper owns the fd; the dup reproduces
// that ownership here. TestWatcherSnippetSendSurvivesHandoverGC
// pins the cross-test interaction: it fails deterministically if
// the dup is removed.
func simulateReexecHandover(t *testing.T, dir string) (adopted, held *os.File) {
	t.Helper()
	held, err := acquireInstanceLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	inherited, err := syscall.Dup(int(held.Fd()))
	if err != nil {
		_ = held.Close()
		t.Fatal(err)
	}
	t.Setenv(reexecLockFDEnv, fmt.Sprint(inherited))
	adopted, ok := adoptInheritedLock(dir)
	if !ok || adopted == nil {
		_ = syscall.Close(inherited)
		_ = held.Close()
		t.Fatal("inherited lock fd not adopted")
	}
	if adopted.Fd() != uintptr(inherited) {
		t.Errorf("adopted fd %d, want inherited fd %d", adopted.Fd(), inherited)
	}
	return adopted, held
}

// M-G3: the flock handover across re-exec. The inherited fd must be
// adopted as the instance lock (a second acquire still refuses),
// and a bogus inherited fd must be refused so the caller acquires
// the real lock normally.
func TestAdoptInheritedLock(t *testing.T) {
	dir := t.TempDir()
	adopted, held := simulateReexecHandover(t, dir)
	if os.Getenv(reexecLockFDEnv) != "" {
		t.Error("reexec env marker not cleared after adoption")
	}
	// The lock is still held: a second instance must refuse.
	if _, err := acquireInstanceLock(dir); err == nil {
		t.Error("second acquire succeeded while inherited lock held")
	}
	// Release both descriptions exactly once: adopted is the
	// new image's lock, held is the old image's.
	_ = adopted.Close()
	_ = held.Close()
	// After release the lock can be taken again.
	again, err := acquireInstanceLock(dir)
	if err != nil {
		t.Fatalf("acquire after release: %v", err)
	}
	_ = again.Close()
}

func TestAdoptInheritedLockRefusesBogusFD(t *testing.T) {
	dir := t.TempDir()
	// A regular file that is NOT the lock file.
	other, err := os.CreateTemp(dir, "other-*")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	t.Setenv(reexecLockFDEnv, fmt.Sprint(other.Fd()))
	if f, ok := adoptInheritedLock(dir); ok || f != nil {
		t.Errorf("bogus fd adopted: f=%v ok=%v", f, ok)
	}
	// Caller falls back to a normal acquire, which must succeed.
	held, err := acquireInstanceLock(dir)
	if err != nil {
		t.Fatalf("normal acquire after bogus fd: %v", err)
	}
	_ = held.Close()

	// No marker at all: nothing to adopt.
	t.Setenv(reexecLockFDEnv, "")
	if f, ok := adoptInheritedLock(dir); ok || f != nil {
		t.Errorf("empty marker adopted: f=%v ok=%v", f, ok)
	}
}

// Fix round 1 (P1-1): the inherited lock fd arrives non-CLOEXEC;
// it must be secured before app.Build spawns MCP children, or a
// child inherits the flock and holds it after the daemon dies.
// A child spawned after securing must not see the fd.
func TestSecureInheritedLockFDChildDoesNotInherit(t *testing.T) {
	dir := t.TempDir()
	held, err := acquireInstanceLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	// Simulate execve arrival: CLOEXEC cleared by the old image.
	setCloexec(int(held.Fd()), false)
	t.Setenv(reexecLockFDEnv, fmt.Sprint(held.Fd()))
	secureInheritedLockFD()
	out, err := exec.Command("sh", "-c", "ls /proc/$$/fd").Output()
	if err != nil {
		t.Fatalf("spawn child: %v", err)
	}
	for _, line := range strings.Fields(string(out)) {
		if line == fmt.Sprint(held.Fd()) {
			t.Errorf("child inherited lock fd %d (fds: %s)", held.Fd(), out)
		}
	}
}

// Fix round 1 (P2-2): a spoofed ORION_REEXEC_LOCK_FD naming some
// other open file must never be closed by adoption — closing it
// would corrupt the real owner's fd (reuse + stray writes).
func TestAdoptBogusFDNotClosed(t *testing.T) {
	dir := t.TempDir()
	other, err := os.CreateTemp(dir, "store-*")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	t.Setenv(reexecLockFDEnv, fmt.Sprint(other.Fd()))
	if f, ok := adoptInheritedLock(dir); ok || f != nil {
		t.Fatalf("bogus fd adopted: f=%v ok=%v", f, ok)
	}
	if _, err := other.WriteString("still mine\n"); err != nil {
		t.Errorf("bogus fd was closed by adoption: %v", err)
	}
	if _, err := other.Stat(); err != nil {
		t.Errorf("bogus fd invalid after adoption refusal: %v", err)
	}
}

// Fix round 1 (P2-4): re-exec preflight must refuse a deleted /
// missing / non-executable binary BEFORE teardown, so the daemon
// keeps running instead of stranding unsupervised.
func TestPreflightExecutable(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "oriond")
	if err := os.WriteFile(good, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := preflightExecutable(good); err != nil {
		t.Errorf("executable refused: %v", err)
	}
	if err := preflightExecutable(filepath.Join(dir, "gone")); err == nil {
		t.Error("missing binary passed preflight")
	}
	if err := preflightExecutable(good + " (deleted)"); err == nil {
		t.Error("deleted binary passed preflight")
	}
	notExec := filepath.Join(dir, "data")
	if err := os.WriteFile(notExec, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := preflightExecutable(notExec); err == nil {
		t.Error("non-executable file passed preflight")
	}
	if err := preflightExecutable(dir); err == nil {
		t.Error("directory passed preflight")
	}
	if err := preflightExecutable(""); err == nil {
		t.Error("empty path passed preflight")
	}
}

// Fix round 1 (P3): a spoofed ORION_PROXY_DISCOVERED must not drop
// PATH/HOME from the re-exec environment — only allowlisted proxy
// keys may be dropped.
func TestDiscoveredDropKeysAllowlistOnly(t *testing.T) {
	got := discoveredDropKeys("PATH,HOME,HTTPS_PROXY,https_proxy,ORION_TELEGRAM_TOKEN,NO_PROXY")
	want := map[string]bool{"HTTPS_PROXY": true, "https_proxy": true, "NO_PROXY": true}
	if len(got) != len(want) {
		t.Fatalf("drop keys %v, want only %v", got, want)
	}
	for _, k := range got {
		if !want[k] {
			t.Errorf("non-proxy key %q in drop list %v", k, got)
		}
	}
}
