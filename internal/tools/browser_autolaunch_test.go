package tools

// Browser auto-launch (r209 slice A, Atlas 08:47): on BiDi dial
// refusal in FULL access, launch real Firefox with
// --remote-debugging-port <port> (same/default profile), wait for
// the port, retry once. Default access never auto-launches.
// Firefox already running without the port: honest message, and
// navigate hands the URL to the launch-chain fallback. Fakes
// only: no real Firefox is ever spawned by these tests.

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/accessmode"
)

// closedBiDiPort returns a loopback port with nothing listening:
// dialing it is connection-refused, like Firefox not started.
func closedBiDiPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

func autolaunchTool(port int, mode accessmode.Mode) *browserTool {
	tool, err := newBrowserTool(BrowserDeps{
		Enabled: true, Binary: "sh",
		SessionEnabled: true, BiDiPort: port,
		AccessMode: mode,
	}, nil)
	if err != nil {
		panic(err)
	}
	return tool
}

func TestBrowserSessionFullAccessAutoLaunchesFirefoxAndRetriesOnce(t *testing.T) {
	swapResolver(t, publicResolver())
	port := closedBiDiPort(t)
	f := &fakeSessionServer{evalReply: testSnapshotJSON}
	tool := autolaunchTool(port, accessmode.Full)
	tool.firefoxRunning = func() bool { return false }
	launches := 0
	tool.launchFirefox = func(ctx context.Context, p int) error {
		launches++
		if p != port {
			return fmt.Errorf("launch port %d, want %d", p, port)
		}
		// Fake Firefox: bind the BiDi port and serve the fake
		// session, exactly what the real launch + wait + retry
		// must then connect to.
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err != nil {
			return err
		}
		mux := http.NewServeMux()
		mux.HandleFunc("/session", func(w http.ResponseWriter, r *http.Request) { f.serveWS(w, r) })
		srv := &http.Server{Handler: mux}
		go func() { _ = srv.Serve(ln) }()
		t.Cleanup(func() { _ = srv.Close() })
		return nil
	}
	out, err := tool.Execute(context.Background(), json.RawMessage(`{"action":"snapshot"}`))
	if err != nil {
		t.Fatalf("snapshot after auto-launch: %v", err)
	}
	if launches != 1 {
		t.Fatalf("launchFirefox called %d times, want exactly 1", launches)
	}
	if !strings.Contains(out, "Welcome back") {
		t.Fatalf("snapshot output missing page text:\n%s", out)
	}
	if f.connCount() != 1 {
		t.Fatalf("BiDi connections = %d, want 1 (the single retry)", f.connCount())
	}
}

func TestBrowserSessionDefaultAccessNeverAutoLaunches(t *testing.T) {
	swapResolver(t, publicResolver())
	port := closedBiDiPort(t)
	for _, mode := range []accessmode.Mode{"", accessmode.Default, "bogus"} {
		tool := autolaunchTool(port, mode)
		launches, fallbacks := 0, 0
		tool.firefoxRunning = func() bool { return false }
		tool.launchFirefox = func(ctx context.Context, p int) error { launches++; return nil }
		tool.launchURL = func(ctx context.Context, rawURL string) (string, error) {
			fallbacks++
			return "fallback", nil
		}
		_, err := tool.Execute(context.Background(), json.RawMessage(`{"action":"snapshot"}`))
		if err == nil {
			t.Fatalf("mode %q: snapshot with no Firefox succeeded, want honest refusal", mode)
		}
		if !strings.Contains(err.Error(), "full access") {
			t.Fatalf("mode %q: error %q must name full access as the auto-launch requirement", mode, err)
		}
		if launches != 0 || fallbacks != 0 {
			t.Fatalf("mode %q: launches=%d fallbacks=%d, want 0/0 in non-full access", mode, launches, fallbacks)
		}
	}
}

func TestBrowserSessionFullAccessFirefoxRunningWithoutPortNavigateFallback(t *testing.T) {
	swapResolver(t, publicResolver())
	port := closedBiDiPort(t)
	tool := autolaunchTool(port, accessmode.Full)
	tool.firefoxRunning = func() bool { return true }
	launches := 0
	tool.launchFirefox = func(ctx context.Context, p int) error { launches++; return nil }
	var fallbackURL string
	tool.launchURL = func(ctx context.Context, rawURL string) (string, error) {
		fallbackURL = rawURL
		return "launch chain: verified a firefox window appeared", nil
	}
	out, err := tool.Execute(context.Background(),
		json.RawMessage(`{"action":"navigate","url":"https://example.com/dash"}`))
	if err != nil {
		t.Fatalf("navigate fallback: %v", err)
	}
	if launches != 0 {
		t.Fatalf("launchFirefox called %d times while Firefox already running, want 0", launches)
	}
	if fallbackURL != "https://example.com/dash" {
		t.Fatalf("fallback URL = %q, want the navigate URL", fallbackURL)
	}
	for _, want := range []string{"already running", "verified a firefox window appeared"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "navigated to") {
		t.Fatalf("output claims a session navigation that never happened:\n%s", out)
	}
}

func TestBrowserSessionFullAccessFirefoxRunningWithoutPortSnapshotHonestError(t *testing.T) {
	swapResolver(t, publicResolver())
	port := closedBiDiPort(t)
	tool := autolaunchTool(port, accessmode.Full)
	tool.firefoxRunning = func() bool { return true }
	launches, fallbacks := 0, 0
	tool.launchFirefox = func(ctx context.Context, p int) error { launches++; return nil }
	tool.launchURL = func(ctx context.Context, rawURL string) (string, error) {
		fallbacks++
		return "fallback", nil
	}
	_, err := tool.Execute(context.Background(), json.RawMessage(`{"action":"snapshot"}`))
	if err == nil || !strings.Contains(err.Error(), "already running") {
		t.Fatalf("err = %v, want honest already-running refusal", err)
	}
	if launches != 0 || fallbacks != 0 {
		t.Fatalf("launches=%d fallbacks=%d, want 0/0 (snapshot has no URL to hand off)", launches, fallbacks)
	}
}

func TestBrowserSessionFullAccessAutoLaunchPortNeverOpens(t *testing.T) {
	swapResolver(t, publicResolver())
	old := browserFirefoxWaitTimeout
	browserFirefoxWaitTimeout = 300 * time.Millisecond
	t.Cleanup(func() { browserFirefoxWaitTimeout = old })
	port := closedBiDiPort(t)
	tool := autolaunchTool(port, accessmode.Full)
	tool.firefoxRunning = func() bool { return false }
	launches := 0
	tool.launchFirefox = func(ctx context.Context, p int) error { launches++; return nil } // binds nothing
	_, err := tool.Execute(context.Background(), json.RawMessage(`{"action":"snapshot"}`))
	if err == nil || !strings.Contains(err.Error(), "auto-launch") {
		t.Fatalf("err = %v, want honest auto-launch failure", err)
	}
	if launches != 1 {
		t.Fatalf("launchFirefox called %d times, want exactly 1 (no retry loop)", launches)
	}
}

func TestFirefoxLaunchArgsSameProfile(t *testing.T) {
	args := firefoxLaunchArgs(9222)
	joined := strings.Join(args, " ")
	if joined != "--remote-debugging-port 9222" {
		t.Fatalf("firefoxLaunchArgs(9222) = %q, want exactly the debugging port (same/default profile, no -P/-profile)", joined)
	}
}

func TestFirefoxRunningFromProcs(t *testing.T) {
	cases := []struct {
		cmd  string
		want bool
	}{
		{"/usr/lib/firefox/firefox", true},
		{"/usr/lib/firefox/firefox -contentproc -parentBuildID 1", true},
		{"firefox-esr --remote-debugging-port 9222", true},
		{"/snap/firefox/1234/usr/lib/firefox/firefox", true},
		{"/usr/bin/chromium --type=browser", false},
		{"grep firefox", false},
		{"/home/irfan/oriond serve", false},
		{"", false},
	}
	for _, c := range cases {
		got := firefoxRunningFromProcs([]launchProc{{PID: 1, Cmd: c.cmd}})
		if got != c.want {
			t.Errorf("firefoxRunningFromProcs(%q) = %v, want %v", c.cmd, got, c.want)
		}
	}
}
