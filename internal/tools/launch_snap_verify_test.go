package tools

// Round 21 regression tests (owner turn 2026-12-15): a snap
// Firefox launch reported "pid running" while no firefox process
// existed, and the model claimed playback. Snap apps must start
// through a systemd user scope (the manual command that works on
// the laptop), a transient pid must not count as verification,
// and the result must gate open/playback claims on what was
// actually verified. All seams are test doubles; no real process,
// desktop entry or window is touched.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func snapFirefoxDesktop(lt *launchTool) {
	desktop := []byte("[Desktop Entry]\nType=Application\nName=Firefox\nExec=/snap/bin/firefox %u\n")
	lt.readDir = func(dir string) ([]os.DirEntry, error) {
		if dir == "/var/lib/snapd/desktop/applications" {
			return []os.DirEntry{fakeDirEntry{"firefox_firefox.desktop"}}, nil
		}
		return nil, os.ErrNotExist
	}
	lt.readFile = func(path string) ([]byte, error) {
		if path == "/var/lib/snapd/desktop/applications/firefox_firefox.desktop" {
			return desktop, nil
		}
		return nil, os.ErrNotExist
	}
}

func TestLaunchSnapDesktopEntryUsesSystemdScope(t *testing.T) {
	lt := launchTestTool()
	snapFirefoxDesktop(lt)
	lt.lookPath = func(name string) (string, error) {
		if name == "systemd-run" {
			return "/usr/bin/systemd-run", nil
		}
		return "", errors.New("not found: " + name)
	}
	var gotCmd string
	var gotArgs []string
	lt.start = func(cmd string, args []string, extraEnv []string) (int, error) {
		gotCmd, gotArgs = cmd, append([]string{}, args...)
		return 31337, nil
	}
	lt.pidAlive = func(pid int) bool { return pid == 31337 }
	scans := 0
	lt.procScan = func() []launchProc {
		scans++
		if scans == 1 {
			return nil
		}
		return []launchProc{{PID: 31338, Cmd: "/snap/firefox/1234/usr/lib/firefox/firefox https://youtube.example/watch"}}
	}
	lt.windowScan = func() ([]string, bool) { return nil, false }

	args, _ := json.Marshal(map[string]any{
		"target": "firefox", "kind": "app", "wait_ms": 400,
		"args": []string{"https://youtube.example/watch"},
	})
	// Launch approval through the gate (egress D7b/D7c detected
	// forms bind identity; production path, not direct Execute).
	var prompted atomic.Int32
	var card atomic.Value
	g := egressGate(t, &prompted, &card)
	ok, reason, actx := g.Check(context.Background(), "launch", string(args))
	if !ok {
		t.Fatalf("gate denied snap firefox launch: %s", reason)
	}
	msg, err := lt.Execute(actx, args)
	if err != nil {
		t.Fatalf("launch snap firefox: %v", err)
	}
	if gotCmd != "/usr/bin/systemd-run" {
		t.Fatalf("started %q, want /usr/bin/systemd-run (snap scope path)", gotCmd)
	}
	wantArgs := []string{"--user", "--scope", "--", "/snap/bin/firefox", "https://youtube.example/watch"}
	if strings.Join(gotArgs, " ") != strings.Join(wantArgs, " ") {
		t.Fatalf("systemd-run argv = %q, want %q", gotArgs, wantArgs)
	}
	for _, want := range []string{
		"systemd-run --user --scope",
		"verification: process",
		"window: not checked",
		"tab/media playback: not verified",
		"do NOT claim",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("launch output %q missing %q", msg, want)
		}
	}
}

func TestLaunchSnapRunCandidateUsesSystemdScope(t *testing.T) {
	lt := launchTestTool()
	lt.readDir = func(string) ([]os.DirEntry, error) { return nil, os.ErrNotExist }
	lt.readFile = func(string) ([]byte, error) { return nil, os.ErrNotExist }
	lt.lookPath = func(name string) (string, error) {
		switch name {
		case "snap":
			return "/usr/bin/snap", nil
		case "systemd-run":
			return "/usr/bin/systemd-run", nil
		}
		return "", errors.New("not found: " + name)
	}
	lt.runQuery = func(ctx context.Context, name string, args ...string) (string, error) {
		if name == "snap" {
			return "Name    Version  Rev\nfirefox 128.0    1234\n", nil
		}
		return "", errors.New("no query")
	}
	var gotCmd string
	var gotArgs []string
	lt.start = func(cmd string, args []string, extraEnv []string) (int, error) {
		gotCmd, gotArgs = cmd, append([]string{}, args...)
		return 22222, nil
	}
	lt.pidAlive = func(pid int) bool { return true }
	lt.procScan = func() []launchProc { return nil }
	lt.windowScan = func() ([]string, bool) { return nil, false }

	args, _ := json.Marshal(map[string]any{"target": "firefox", "kind": "app", "wait_ms": 300})
	// Launch approval through the gate (egress D7b/D7c detected
	// forms bind identity; production path, not direct Execute).
	var prompted atomic.Int32
	var card atomic.Value
	g := egressGate(t, &prompted, &card)
	ok, reason, actx := g.Check(context.Background(), "launch", string(args))
	if !ok {
		t.Fatalf("gate denied snap firefox launch: %s", reason)
	}
	msg, err := lt.Execute(actx, args)
	if err != nil {
		t.Fatalf("launch snap run firefox: %v", err)
	}
	if gotCmd != "/usr/bin/systemd-run" {
		t.Fatalf("started %q, want /usr/bin/systemd-run", gotCmd)
	}
	wantArgs := []string{"--user", "--scope", "--", "/usr/bin/snap", "run", "firefox"}
	if strings.Join(gotArgs, " ") != strings.Join(wantArgs, " ") {
		t.Fatalf("systemd-run argv = %q, want %q", gotArgs, wantArgs)
	}
	if !strings.Contains(msg, "snap run firefox") {
		t.Errorf("launch output %q missing %q", msg, "snap run firefox")
	}
}

func TestLaunchSnapWithoutSystemdRunFailsHonestly(t *testing.T) {
	lt := launchTestTool()
	snapFirefoxDesktop(lt)
	lt.lookPath = func(name string) (string, error) {
		return "", errors.New("not found: " + name) // no systemd-run either
	}
	var started []string
	lt.start = func(cmd string, args []string, extraEnv []string) (int, error) {
		started = append(started, cmd)
		return 11111, nil // starts, then dies: the 2026-12-15 failure
	}
	lt.pidAlive = func(pid int) bool { return false }
	lt.procScan = func() []launchProc { return nil }
	lt.windowScan = func() ([]string, bool) { return nil, false }

	args, _ := json.Marshal(map[string]any{"target": "firefox", "kind": "app", "wait_ms": 300})
	// Launch approval through the gate (egress D7b/D7c detected
	// forms bind identity; production path, not direct Execute).
	var prompted atomic.Int32
	var card atomic.Value
	g := egressGate(t, &prompted, &card)
	ok, reason, actx := g.Check(context.Background(), "launch", string(args))
	if !ok {
		t.Fatalf("gate denied snap firefox launch: %s", reason)
	}
	msg, err := lt.Execute(actx, args)
	if err == nil {
		t.Fatalf("a snap launch that died must not report success, got %q", msg)
	}
	if len(started) != 1 || started[0] != "/snap/bin/firefox" {
		t.Fatalf("started %q, want one direct /snap/bin/firefox attempt", started)
	}
	for _, want := range []string{"systemd-run unavailable", "exited", "no matching process"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err.Error(), want)
		}
	}
}

func TestLaunchTransientPidIsNotVerification(t *testing.T) {
	lt := launchTestTool()
	desktop := []byte("[Desktop Entry]\nType=Application\nName=Firefox\nExec=/usr/bin/firefox %u\n")
	lt.readDir = func(dir string) ([]os.DirEntry, error) {
		if dir == "/fx/xdg/applications" {
			return []os.DirEntry{fakeDirEntry{"firefox.desktop"}}, nil
		}
		return nil, os.ErrNotExist
	}
	lt.readFile = func(string) ([]byte, error) { return desktop, nil }
	lt.lookPath = func(name string) (string, error) {
		if name == "firefox" {
			return "/usr/bin/firefox", nil
		}
		return "", errors.New("not found: " + name)
	}
	pids := []int{111, 222}
	lt.start = func(cmd string, args []string, extraEnv []string) (int, error) {
		pid := pids[0]
		pids = pids[1:]
		return pid, nil
	}
	aliveChecks := 0
	lt.pidAlive = func(pid int) bool {
		if pid == 222 {
			return true
		}
		aliveChecks++
		return aliveChecks == 1 // alive at the first instant only
	}
	lt.procScan = func() []launchProc { return nil }
	lt.windowScan = func() ([]string, bool) { return nil, false }

	args, _ := json.Marshal(map[string]any{"target": "firefox", "kind": "app", "wait_ms": 400})
	// Launch approval through the gate (egress D7b/D7c detected
	// forms bind identity; production path, not direct Execute).
	var prompted atomic.Int32
	var card atomic.Value
	g := egressGate(t, &prompted, &card)
	ok, reason, actx := g.Check(context.Background(), "launch", string(args))
	if !ok {
		t.Fatalf("gate denied snap firefox launch: %s", reason)
	}
	msg, err := lt.Execute(actx, args)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	if !strings.Contains(msg, "via binary") {
		t.Errorf("launch output %q, want fall-through to the binary candidate", msg)
	}
	if !strings.Contains(msg, "skipped: desktop entry firefox") || !strings.Contains(msg, "exited") {
		t.Errorf("launch output %q, want the died desktop-entry attempt named as skipped", msg)
	}
	if strings.Contains(msg, "systemd-run") {
		t.Errorf("non-snap launch must not be scope-wrapped: %q", msg)
	}
}

func TestLaunchWindowVerifiedStillGatesPlaybackClaim(t *testing.T) {
	lt := launchTestTool()
	snapFirefoxDesktop(lt)
	lt.lookPath = func(name string) (string, error) {
		if name == "systemd-run" {
			return "/usr/bin/systemd-run", nil
		}
		return "", errors.New("not found: " + name)
	}
	lt.start = func(cmd string, args []string, extraEnv []string) (int, error) { return 31337, nil }
	lt.pidAlive = func(pid int) bool { return true }
	lt.procScan = func() []launchProc { return nil }
	winScans := 0
	lt.windowScan = func() ([]string, bool) {
		winScans++
		if winScans == 1 {
			return []string{"Terminal"}, true // baseline
		}
		return []string{"Terminal", "Khasara - YouTube — Mozilla Firefox"}, true
	}

	args, _ := json.Marshal(map[string]any{"target": "firefox", "kind": "app", "wait_ms": 300})
	// Launch approval through the gate (egress D7b/D7c detected
	// forms bind identity; production path, not direct Execute).
	var prompted atomic.Int32
	var card atomic.Value
	g := egressGate(t, &prompted, &card)
	ok, reason, actx := g.Check(context.Background(), "launch", string(args))
	if !ok {
		t.Fatalf("gate denied snap firefox launch: %s", reason)
	}
	msg, err := lt.Execute(actx, args)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	for _, want := range []string{
		`window: verified "Khasara - YouTube — Mozilla Firefox"`,
		"tab/media playback: not verified",
		"do NOT claim media is playing",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("launch output %q missing %q", msg, want)
		}
	}
}

func TestLaunchUnverifiedResultForbidsOpenClaim(t *testing.T) {
	lt := launchTestTool()
	lt.stat = func(string) (os.FileInfo, error) { return fakeFileInfo{}, nil }
	lt.lookPath = func(name string) (string, error) {
		if name == "xdg-open" {
			return "/usr/bin/xdg-open", nil
		}
		return "", errors.New("not found: " + name)
	}
	lt.start = func(cmd string, args []string, extraEnv []string) (int, error) { return 44444, nil }
	lt.pidAlive = func(pid int) bool { return false }
	lt.procScan = func() []launchProc { return nil }
	lt.windowScan = func() ([]string, bool) { return nil, false }
	// startShell stays the launchTestTool default: it errors.

	args, _ := json.Marshal(map[string]any{"target": "/tmp/report.pdf", "kind": "file", "wait_ms": 200})
	// Launch approval through the gate (egress D7b/D7c detected
	// forms bind identity; production path, not direct Execute).
	var prompted atomic.Int32
	var card atomic.Value
	g := egressGate(t, &prompted, &card)
	ok, reason, actx := g.Check(context.Background(), "launch", string(args))
	if !ok {
		t.Fatalf("gate denied snap firefox launch: %s", reason)
	}
	msg, err := lt.Execute(actx, args)
	if err != nil {
		t.Fatalf("launch file: %v", err)
	}
	for _, want := range []string{
		"verification: unverified",
		"do NOT claim it opened",
		"screenshot",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("launch output %q missing %q", msg, want)
		}
	}
}
