// Tests for the M-F6 review fix round 1: bounded exec (per-probe
// and per-capture timeouts, capped output, truncated errors),
// lazy in-chain probing, the DecodeConfig dimension/pixel cap,
// and garbage-file fall-through. All backends are faked through
// the execCmd seam; the one real exec (defaultExecCmd output cap)
// runs a harmless printf, never a capture tool.
package tools

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestScreenshotHangingProbeTimesOutAndFallsThrough: a preferred
// backend whose --version probe hangs must time out at the probe
// bound and fall through to the next backend, not block the
// capture forever (P2-1).
func TestScreenshotHangingProbeTimesOutAndFallsThrough(t *testing.T) {
	fe := newFakeBackendEnv(t, []string{"spectacle", "grim"}, waylandEnv, nil, nil)
	fe.tool.probeTimeout = 50 * time.Millisecond
	fe.tool.execCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		if name == "spectacle" && len(args) == 1 && args[0] == "--version" {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(10 * time.Second):
				return "", errors.New("spectacle probe hung")
			}
		}
		if name == "grim" {
			fe.captureRuns[name]++
			return "", os.WriteFile(args[len(args)-1], fe.png, 0600)
		}
		t.Errorf("unexpected exec: %s %v", name, args)
		return "", errors.New("unexpected")
	}
	start := time.Now()
	s := parseSummary(t, fe.call(t, `{}`))
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Errorf("capture took %v with a hanging probe, want the probe timeout to cut it off", elapsed)
	}
	if s.Backend != "grim" {
		t.Errorf("backend = %q, want grim after spectacle probe timeout", s.Backend)
	}
}

// TestScreenshotHangingCaptureTimesOutAndFallsThrough: same bound
// on the capture exec itself (P2-1).
func TestScreenshotHangingCaptureTimesOutAndFallsThrough(t *testing.T) {
	fe := newFakeBackendEnv(t, []string{"spectacle", "grim"}, waylandEnv, nil, nil)
	fe.tool.captureTimeout = 50 * time.Millisecond
	fe.tool.execCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		if len(args) == 1 && args[0] == "--version" {
			return name + " 1.0\n", nil
		}
		if name == "spectacle" {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(10 * time.Second):
				return "", errors.New("spectacle capture hung")
			}
		}
		if name == "grim" {
			fe.captureRuns[name]++
			return "", os.WriteFile(args[len(args)-1], fe.png, 0600)
		}
		t.Errorf("unexpected exec: %s %v", name, args)
		return "", errors.New("unexpected")
	}
	start := time.Now()
	s := parseSummary(t, fe.call(t, `{}`))
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Errorf("capture took %v with a hanging capture exec, want the capture timeout to cut it off", elapsed)
	}
	if s.Backend != "grim" {
		t.Errorf("backend = %q, want grim after spectacle capture timeout", s.Backend)
	}
}

// TestScreenshotLazyProbeSkipsNonPreferredBackend: probing is
// lazy, in chain order — when the preferred backend captures, a
// later (hanging/broken) backend is never even probed, so it
// cannot block a capture that would have worked (P2-1).
func TestScreenshotLazyProbeSkipsNonPreferredBackend(t *testing.T) {
	env := map[string]string{"WAYLAND_DISPLAY": "wayland-1", "XDG_CURRENT_DESKTOP": "KDE"}
	fe := newFakeBackendEnv(t, []string{"spectacle", "gnome-screenshot"}, env, nil, nil)
	// KDE Wayland (M-J1): KWin enumeration succeeds and is clean,
	// as on a real Plasma session — this test's subject is the
	// lazy backend probe, not the sensitive check.
	fe.tool.kwinWindows = func(ctx context.Context) ([]kwinWindow, error) {
		return []kwinWindow{{Class: "firefox", Active: true}}, nil
	}
	gnomeExecs := 0
	orig := fe.tool.execCmd
	fe.tool.execCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		if name == "gnome-screenshot" {
			gnomeExecs++
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(10 * time.Second):
				return "", errors.New("gnome-screenshot hung")
			}
		}
		return orig(ctx, name, args...)
	}
	start := time.Now()
	s := parseSummary(t, fe.call(t, `{}`))
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Errorf("capture took %v, want the non-preferred backend never probed", elapsed)
	}
	if s.Backend != "spectacle" {
		t.Errorf("backend = %q, want spectacle on KDE", s.Backend)
	}
	if gnomeExecs != 0 {
		t.Errorf("gnome-screenshot exec'd %d times, want 0 (lazy probe: preferred backend already captured)", gnomeExecs)
	}
}

// TestScreenshotExecOutputCapped: defaultExecCmd must cap combined
// output instead of buffering unboundedly — a spewing binary
// cannot OOM the tool (P2-1). Real exec of a harmless printf.
func TestScreenshotExecOutputCapped(t *testing.T) {
	out, err := defaultExecCmd(context.Background(), "sh", "-c",
		"printf '%3000000s' x; printf '%3000000s' y >&2")
	if err != nil {
		t.Fatalf("defaultExecCmd printf: %v", err)
	}
	if len(out) > 2*screenshotMaxExecOutput+1024 {
		t.Errorf("defaultExecCmd returned %d bytes, want capped at ~%d", len(out), 2*screenshotMaxExecOutput)
	}
}

// TestScreenshotExecTimeoutKillsPipeHoldingGrandchild: context
// expiry must bound defaultExecCmd even when the direct child
// leaves a grandchild holding the stdout/stderr pipes — bare
// CommandContext kills only the child, then Run blocks on pipe
// EOF until the grandchild exits, defeating the probe/capture
// timeouts and orphaning the grandchild (re-review P2). Real
// exec of a harmless sh/sleep; the grandchild's pid is recorded
// so the test can prove no orphan survives.
func TestScreenshotExecTimeoutKillsPipeHoldingGrandchild(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := defaultExecCmd(ctx, "sh", "-c",
		"sleep 5 & echo $! > "+pidFile+"; wait")
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("defaultExecCmd with 200ms timeout on sleep 5 = nil, want timeout kill")
	}
	if elapsed > 2500*time.Millisecond {
		t.Errorf("defaultExecCmd took %v under a 200ms timeout, want the process-group kill to bound it well under the grandchild's 5s sleep", elapsed)
	}
	raw, rerr := os.ReadFile(pidFile)
	if rerr != nil {
		t.Fatalf("read grandchild pid: %v", rerr)
	}
	pid, perr := strconv.Atoi(strings.TrimSpace(string(raw)))
	if perr != nil {
		t.Fatalf("parse grandchild pid %q: %v", raw, perr)
	}
	deadline := time.Now().Add(2 * time.Second)
	for syscall.Kill(pid, 0) == nil {
		if time.Now().After(deadline) {
			t.Fatalf("grandchild pid %d still alive after timeout kill, want no orphan", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestScreenshotAggregatedErrorTruncatesBackendOutput: backend
// stderr embedded in the aggregated all-fail error is truncated
// to a bounded size, never verbatim-unbounded into model context
// (P2-1).
func TestScreenshotAggregatedErrorTruncatesBackendOutput(t *testing.T) {
	fe := newFakeBackendEnv(t, []string{"spectacle", "grim"}, waylandEnv, nil, nil)
	spew := strings.Repeat("s", 100000)
	fe.tool.execCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		if len(args) == 1 && args[0] == "--version" {
			return name + " 1.0\n", nil
		}
		return spew, errors.New(name + ": compositor refused")
	}
	_, err := fe.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("all backends spewing+ failing = nil, want error")
	}
	if len(err.Error()) > 4096 {
		t.Errorf("aggregated error is %d bytes, want bounded (backend output truncated)", len(err.Error()))
	}
	if !strings.Contains(err.Error(), "truncated") {
		t.Errorf("aggregated error %q does not mark the truncation", err.Error()[:200])
	}
}

// bombPNGHeader is a tiny PNG whose IHDR claims huge dimensions
// (no IDAT): DecodeConfig reads the claim, a full decode would
// try to allocate for it.
func bombPNGHeader(w, h uint32) []byte {
	var buf []byte
	buf = append(buf, 0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n')
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], w)
	binary.BigEndian.PutUint32(ihdr[4:8], h)
	ihdr[8] = 8 // bit depth
	ihdr[9] = 6 // colour type RGBA
	chunk := func(typ string, data []byte) {
		var lenBuf [4]byte
		binary.BigEndian.PutUint32(lenBuf[:], uint32(len(data)))
		buf = append(buf, lenBuf[:]...)
		crcData := append([]byte(typ), data...)
		buf = append(buf, crcData...)
		var crcBuf [4]byte
		binary.BigEndian.PutUint32(crcBuf[:], crc32.ChecksumIEEE(crcData))
		buf = append(buf, crcBuf[:]...)
	}
	chunk("IHDR", ihdr)
	chunk("IEND", nil)
	return buf
}

// TestScreenshotHugeDimensionTinyPNGRefused: a small-compressed
// huge-dimension PNG is refused at DecodeConfig, before decode
// allocates for the claimed pixels (P2-2). The 64 MiB raw bound
// alone does not stop this file.
func TestScreenshotHugeDimensionTinyPNGRefused(t *testing.T) {
	fe := newFakeBackendEnv(t, []string{"grim"}, waylandEnv, nil, nil)
	fe.tool.execCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		return "", os.WriteFile(args[len(args)-1], bombPNGHeader(30000, 30000), 0600)
	}
	_, err := fe.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("huge-dimension tiny PNG = nil, want refusal")
	}
	msg := err.Error()
	if !strings.Contains(msg, "30000") || !strings.Contains(msg, "too large") {
		t.Errorf("error = %q, want it to name the dimensions and say too large", msg)
	}
}

// TestScreenshotGarbageCaptureFallsThrough: a backend exiting 0
// with a non-empty non-image file is a capture failure like any
// other — the chain falls through instead of dying at decode
// (P3).
func TestScreenshotGarbageCaptureFallsThrough(t *testing.T) {
	fe := newFakeBackendEnv(t, []string{"spectacle", "grim"}, waylandEnv, nil, nil)
	orig := fe.tool.execCmd
	fe.tool.execCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		if name == "spectacle" && !(len(args) == 1 && args[0] == "--version") {
			fe.captureRuns[name]++
			return "", os.WriteFile(args[len(args)-1], []byte("not an image at all"), 0600)
		}
		return orig(ctx, name, args...)
	}
	s := parseSummary(t, fe.call(t, `{}`))
	if s.Backend != "grim" {
		t.Errorf("backend = %q, want grim after spectacle wrote garbage", s.Backend)
	}
}

// TestScreenshotNoBackendDesktopSanitised: XDG_CURRENT_DESKTOP is
// echoed into the no-backend error truncated and stripped of
// control characters, never verbatim-unbounded (P3).
func TestScreenshotNoBackendDesktopSanitised(t *testing.T) {
	desktop := strings.Repeat("A", 500) + "\nINJECTED\x1b[31m"
	env := map[string]string{"WAYLAND_DISPLAY": "wayland-1", "XDG_CURRENT_DESKTOP": desktop}
	fe := newFakeBackendEnv(t, nil, env, nil, nil)
	_, err := fe.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("no backend = nil, want error")
	}
	msg := err.Error()
	if strings.Contains(msg, strings.Repeat("A", 100)) {
		t.Errorf("no-backend error echoes the desktop value unbounded (%d bytes)", len(msg))
	}
	if strings.Contains(msg, "\nINJECTED") || strings.Contains(msg, "\x1b") {
		t.Errorf("no-backend error echoes control characters from the desktop value: %q", msg)
	}
}
