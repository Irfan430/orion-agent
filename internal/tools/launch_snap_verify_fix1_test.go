package tools

// Fix round 1 regression tests (review @ ceeb54f, 1P1/5P2): the
// real snapd desktop Exec is env-prefixed
// (Exec=env BAMF_DESKTOP_FILE_HINT=... /snap/bin/firefox %u), so
// expect="env" broke verification; window evidence was unbound;
// a died candidate with a new bound window double-launched; and
// unverified results were headlined as launched/opened.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func envSnapFirefoxDesktop(lt *launchTool) {
	desktop := []byte("[Desktop Entry]\nType=Application\nName=Firefox\n" +
		"Exec=env BAMF_DESKTOP_FILE_HINT=/var/lib/snapd/desktop/applications/firefox_firefox.desktop /snap/bin/firefox %u\n")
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

// P1: Firefox already running; the env-form launch hands off to
// the running instance and its pid exits. That is one launch,
// window-verified — never a fall-through that launches again.
func TestLaunchEnvSnapAlreadyRunningSingleLaunch(t *testing.T) {
	lt := launchTestTool()
	envSnapFirefoxDesktop(lt)
	lt.lookPath = func(name string) (string, error) {
		switch name {
		case "systemd-run":
			return "/usr/bin/systemd-run", nil
		case "gtk-launch":
			return "/usr/bin/gtk-launch", nil
		case "firefox":
			return "/snap/bin/firefox", nil
		}
		return "", errors.New("not found: " + name)
	}
	starts := 0
	lt.start = func(cmd string, args []string, extraEnv []string) (int, error) {
		starts++
		return 41000 + starts, nil
	}
	lt.pidAlive = func(pid int) bool { return false } // hand-off exit
	lt.procScan = func() []launchProc {
		return []launchProc{{PID: 900, Cmd: "/snap/firefox/1234/usr/lib/firefox/firefox"}}
	}
	winScans := 0
	lt.windowScan = func() ([]string, bool) {
		winScans++
		if winScans == 1 {
			return []string{"Terminal"}, true
		}
		return []string{"Terminal", "Example - Mozilla Firefox"}, true
	}

	args, _ := json.Marshal(map[string]any{"target": "firefox", "kind": "app", "wait_ms": 300})
	msg, err := lt.Execute(context.Background(), args)
	if err != nil {
		t.Fatalf("launch env-form snap firefox (already running): %v", err)
	}
	if starts != 1 {
		t.Fatalf("started %d candidates, want exactly 1 (no double/triple launch): %q", starts, msg)
	}
	for _, want := range []string{`window: verified "Example - Mozilla Firefox"`, "systemd-run --user --scope"} {
		if !strings.Contains(msg, want) {
			t.Errorf("launch output %q missing %q", msg, want)
		}
	}
	if strings.Contains(msg, "skipped:") {
		t.Errorf("launch output %q must not report a skipped (died) attempt", msg)
	}
}

// P1: env-form launch dies with no firefox process. An unrelated
// new `env` process must not count as verification; the chain
// falls through to the binary candidate.
func TestLaunchEnvSnapDiedFallsThrough(t *testing.T) {
	lt := launchTestTool()
	envSnapFirefoxDesktop(lt)
	lt.lookPath = func(name string) (string, error) {
		switch name {
		case "systemd-run":
			return "/usr/bin/systemd-run", nil
		case "firefox":
			return "/snap/bin/firefox", nil
		}
		return "", errors.New("not found: " + name)
	}
	pids := []int{111, 222}
	lt.start = func(cmd string, args []string, extraEnv []string) (int, error) {
		pid := pids[0]
		pids = pids[1:]
		return pid, nil
	}
	lt.pidAlive = func(pid int) bool { return pid == 222 }
	scans := 0
	lt.procScan = func() []launchProc {
		scans++
		if scans == 1 {
			return nil // baseline
		}
		return []launchProc{{PID: 777, Cmd: "env FOO=1 sleep 60"}} // unrelated
	}
	lt.windowScan = func() ([]string, bool) { return nil, false }

	args, _ := json.Marshal(map[string]any{"target": "firefox", "kind": "app", "wait_ms": 300})
	msg, err := lt.Execute(context.Background(), args)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	if !strings.Contains(msg, "via binary") || !strings.Contains(msg, "skipped: desktop entry") {
		t.Errorf("launch output %q, want died env-form desktop entry skipped, binary candidate used", msg)
	}
}

// P2: a failed baseline window scan must not make every existing
// title count as new.
func TestLaunchWindowBaselineFailureNotVerified(t *testing.T) {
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
			return nil, false // baseline scan failed
		}
		return []string{"Example - Mozilla Firefox"}, true
	}

	args, _ := json.Marshal(map[string]any{"target": "firefox", "kind": "app", "wait_ms": 300})
	msg, err := lt.Execute(context.Background(), args)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	if strings.Contains(msg, "window: verified") {
		t.Errorf("launch output %q claims a verified window from a failed baseline scan", msg)
	}
	if !strings.Contains(msg, "window: not checked") {
		t.Errorf("launch output %q, want window honestly not checked", msg)
	}
}

// P2: a new window title that does not bind to the launched app
// is not window verification and grants no window claim.
func TestLaunchUnboundNewWindowNotVerified(t *testing.T) {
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
			return []string{"Terminal"}, true
		}
		return []string{"Terminal", "Calculator"}, true
	}

	args, _ := json.Marshal(map[string]any{"target": "firefox", "kind": "app", "wait_ms": 300})
	msg, err := lt.Execute(context.Background(), args)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	if strings.Contains(msg, `window: verified "Calculator"`) {
		t.Errorf("launch output %q verifies an unbound window title", msg)
	}
	if !strings.Contains(msg, "not bound") {
		t.Errorf("launch output %q, want the unbound new window named as not bound", msg)
	}
	if !strings.Contains(msg, "do NOT claim a window/tab is open") {
		t.Errorf("launch output %q, want claim limit to forbid the window claim", msg)
	}
}

// P2: candidate pid dies but a new bound window appeared — that
// is the app opening (hand-off), not a failure to retry.
func TestLaunchDiedWithBoundWindowNoDoubleLaunch(t *testing.T) {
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
	starts := 0
	lt.start = func(cmd string, args []string, extraEnv []string) (int, error) {
		starts++
		return 500 + starts, nil
	}
	lt.pidAlive = func(pid int) bool { return false }
	lt.procScan = func() []launchProc { return nil }
	winScans := 0
	lt.windowScan = func() ([]string, bool) {
		winScans++
		if winScans == 1 {
			return []string{"Terminal"}, true
		}
		return []string{"Terminal", "Example - Mozilla Firefox"}, true
	}

	args, _ := json.Marshal(map[string]any{"target": "firefox", "kind": "app", "wait_ms": 300})
	msg, err := lt.Execute(context.Background(), args)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	if starts != 1 {
		t.Fatalf("started %d candidates, want 1 (bound window proves it opened): %q", starts, msg)
	}
	if !strings.Contains(msg, `window: verified "Example - Mozilla Firefox"`) {
		t.Errorf("launch output %q, want bound window verified", msg)
	}
}

// P2: an unverified result is headlined "started", never
// "launched".
func TestLaunchUnverifiedHeadlineIsStarted(t *testing.T) {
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

	args, _ := json.Marshal(map[string]any{"target": "/tmp/report.pdf", "kind": "file", "wait_ms": 200})
	msg, err := lt.Execute(context.Background(), args)
	if err != nil {
		t.Fatalf("launch file: %v", err)
	}
	if !strings.HasPrefix(msg, `started "/tmp/report.pdf"`) {
		t.Errorf("launch output %q, want unverified headline %q", msg, `started "/tmp/report.pdf"`)
	}
	if strings.Contains(msg, `launched "`) {
		t.Errorf("launch output %q headlines an unverified launch as launched", msg)
	}
}

// P2: browser auto must not wrap an unverified launch result as
// "opened the URL in a real browser window".
func TestBrowserAutoUnverifiedLaunchNotClaimedOpened(t *testing.T) {
	bt, err := newBrowserTool(BrowserDeps{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	bt.launchURL = func(ctx context.Context, rawURL string) (string, error) {
		return `started "` + rawURL + `" via xdg-open: pid 42; verification: unverified; claim limit: do NOT claim it opened`, nil
	}
	res, err := bt.ExecuteResult(context.Background(), autoBrowserCall(t))
	if err != nil {
		t.Fatalf("auto: %v", err)
	}
	if strings.Contains(res.Text, "opened the URL in a real browser window") {
		t.Errorf("auto result %q claims the URL opened from an unverified launch", res.Text)
	}
	if !strings.Contains(res.Text, "do NOT claim it opened") {
		t.Errorf("auto result %q must carry the launch claim limit through", res.Text)
	}
}

// P2: process evidence first seen at the deadline edge is not
// "sustained" — it must survive the settle period.
func TestLaunchVerifySustainedAtDeadlineEdge(t *testing.T) {
	lt := launchTestTool()
	clock := time.Unix(1700000000, 0)
	lt.now = func() time.Time {
		clock = clock.Add(90 * time.Millisecond)
		return clock
	}
	checks := 0
	lt.pidAlive = func(pid int) bool {
		checks++
		return checks == 4 || checks == 5 // appears late, then dies
	}
	lt.procScan = func() []launchProc { return nil }
	lt.windowScan = func() ([]string, bool) { return nil, false }

	res := lt.verify(4242, launchPIDTrust, []string{"firefox"}, []string{"firefox"}, nil, nil, false, "", nil, nil, false, 400*time.Millisecond)
	if res.state == launchVerified {
		t.Fatalf("evidence seen only at the deadline edge counted as sustained: %+v", res)
	}
	if res.state != launchDied {
		t.Fatalf("verify state = %v, want died (pid gone, no matching process)", res.state)
	}
}

// P2: a slow snap window appearing just after the process check
// is still caught by a short window grace poll.
func TestLaunchSlowWindowGracePoll(t *testing.T) {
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
		switch winScans {
		case 1:
			return []string{"Terminal"}, true // baseline
		case 2, 3:
			return []string{"Terminal"}, true // window not up yet
		default:
			return []string{"Terminal", "Example - Mozilla Firefox"}, true
		}
	}

	args, _ := json.Marshal(map[string]any{"target": "firefox", "kind": "app", "wait_ms": 300})
	msg, err := lt.Execute(context.Background(), args)
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	if !strings.Contains(msg, `window: verified "Example - Mozilla Firefox"`) {
		t.Errorf("launch output %q, want slow window caught by grace poll", msg)
	}
}

// P3: expect matching is token-bound, not loose substring.
func TestLaunchExpectMatchIsTokenBound(t *testing.T) {
	if launchProcMatches(launchProc{PID: 1, Cmd: "/usr/lib/legion/legiond --serve"}, []string{"gio"}) {
		t.Error(`expect "gio" must not match "legion"`)
	}
	if launchProcMatches(launchProc{PID: 1, Cmd: "/usr/bin/firefox-helper"}, []string{"firefox"}) {
		t.Error(`expect "firefox" must not match "firefox-helper"`)
	}
	if !launchProcMatches(launchProc{PID: 1, Cmd: "/usr/bin/gio open /tmp/x"}, []string{"gio"}) {
		t.Error(`expect "gio" must match the gio binary`)
	}
	if !launchProcMatches(launchProc{PID: 1, Cmd: "/snap/firefox/1234/usr/lib/firefox/firefox"}, []string{"firefox"}) {
		t.Error(`expect "firefox" must match the snap firefox process`)
	}
}

// P3: env-wrapped snap run is still a snap command.
func TestLaunchIsSnapCmdEnvSnapRun(t *testing.T) {
	if !launchIsSnapCmd("env", []string{"FOO=1", "snap", "run", "firefox"}) {
		t.Error("env FOO=1 snap run firefox must be detected as snap")
	}
	if !launchIsSnapCmd("/usr/bin/env", []string{"-i", "/snap/bin/firefox"}) {
		t.Error("env -i /snap/bin/firefox must be detected as snap")
	}
}

// P3: a systemd-run start failure is visible and falls back to
// the direct snap launch instead of silently losing the method.
func TestLaunchSystemdRunStartFailureFallsBackDirect(t *testing.T) {
	lt := launchTestTool()
	snapFirefoxDesktop(lt)
	lt.lookPath = func(name string) (string, error) {
		if name == "systemd-run" {
			return "/usr/bin/systemd-run", nil
		}
		return "", errors.New("not found: " + name)
	}
	var started []string
	lt.start = func(cmd string, args []string, extraEnv []string) (int, error) {
		started = append(started, cmd)
		if cmd == "/usr/bin/systemd-run" {
			return 0, errors.New("systemd-run: Failed to start transient scope")
		}
		return 31337, nil
	}
	lt.pidAlive = func(pid int) bool { return pid == 31337 }
	lt.procScan = func() []launchProc { return nil }
	lt.windowScan = func() ([]string, bool) { return nil, false }

	args, _ := json.Marshal(map[string]any{"target": "firefox", "kind": "app", "wait_ms": 300})
	msg, err := lt.Execute(context.Background(), args)
	if err != nil {
		t.Fatalf("launch: %v (started %q)", err, started)
	}
	if len(started) != 2 || started[1] != "/snap/bin/firefox" {
		t.Fatalf("started %q, want systemd-run then direct /snap/bin/firefox", started)
	}
	if !strings.Contains(msg, "systemd-run failed") {
		t.Errorf("launch output %q must name the systemd-run failure", msg)
	}
}

// P1: expect comes from the effective program after env
// assignments/options, never "env" itself.
func TestLaunchExpectForExecEffectiveProgram(t *testing.T) {
	cases := []struct {
		exec []string
		want string
	}{
		{[]string{"env", "BAMF_DESKTOP_FILE_HINT=/x/firefox_firefox.desktop", "/snap/bin/firefox"}, "firefox"},
		{[]string{"env", "-i", "-u", "FOO", "BAR=1", "/usr/bin/code"}, "code"},
		{[]string{"/usr/bin/firefox"}, "firefox"},
		{[]string{"snap", "run", "firefox"}, "firefox"},
		{[]string{"env", "X=1", "snap", "run", "chromium"}, "chromium"},
		{[]string{"flatpak", "run", "org.mozilla.firefox"}, "firefox"},
	}
	for _, c := range cases {
		got := launchExpectForExec(c.exec)
		if len(got) != 1 || got[0] != c.want {
			t.Errorf("launchExpectForExec(%q) = %q, want [%q]", c.exec, got, c.want)
		}
	}
}
