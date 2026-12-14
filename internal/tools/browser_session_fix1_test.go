package tools

// Fix1 attack tests: gate/SSRF/credential/timeout/DOM whole class.

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestBrowserSessionReadableHostFormsRefused(t *testing.T) {
	swapResolver(t, fakeResolver{
		"example.com":      {net.ParseIP("93.184.216.34")},
		"internal.example": {net.ParseIP("10.0.0.5")},
		"mixed.example":    {net.ParseIP("93.184.216.34"), net.ParseIP("127.0.0.1")},
	})
	tool := sessionTool(1)
	for _, raw := range []string{
		"", "http://localhost./", "http://foo.localhost./admin",
		"http://0x7f000001:6060/debug/pprof/", "http://2130706433/",
		"http://127.1/", "http://0177.0.0.1/", "http://0/",
		"https://internal.example/", "https://mixed.example/",
		"http://nas.local/", "http://router.internal/",
		"file:///etc/passwd", "data:text/html,hi", "chrome://settings",
		"about:config", "view-source:https://example.com/",
		"https://user:pass@example.com/",
	} {
		if err := tool.checkReadablePage(context.Background(), raw); err == nil {
			t.Errorf("checkReadablePage(%q) = nil, want refusal", raw)
		}
	}
	for _, raw := range []string{"about:blank", "https://example.com/dash?token=x"} {
		if err := tool.checkReadablePage(context.Background(), raw); err != nil {
			t.Errorf("checkReadablePage(%q) = %v, want ok", raw, err)
		}
	}
}

func TestBrowserGuardInetAtonLiteralsRefused(t *testing.T) {
	swapResolver(t, publicResolver())
	tool := sessionTool(1)
	for _, raw := range []string{
		"http://0x7f000001/", "http://2130706433/", "http://127.1/",
		"http://0177.0.0.1/", "http://0/", "http://0x0a000005/",
	} {
		if err := tool.checkSessionNavigateURL(context.Background(), raw); err == nil {
			t.Errorf("navigate %q allowed, want SSRF refusal", raw)
		}
	}
}

func TestBrowserStripURLSecretsSchemes(t *testing.T) {
	for raw, banned := range map[string]string{
		"https://user:pass@example.com/a?token=SECRET#frag": "SECRET",
		"data:text/html,SECRET":                             "SECRET",
		"javascript:alert('SECRET')":                        "SECRET",
		"file:///home/user/SECRET":                          "SECRET",
	} {
		if got := stripURLSecrets(raw); strings.Contains(got, banned) || strings.Contains(got, "pass") {
			t.Errorf("stripURLSecrets(%q) = %q, leaks", raw, got)
		}
	}
	if got := stripURLSecrets("https://example.com/a?x=1"); got != "https://example.com/a" {
		t.Errorf("strip = %q", got)
	}
}

func TestBrowserSessionInterceptionBlocksPrivate(t *testing.T) {
	swapResolver(t, publicResolver())
	paused := []string{"http://127.0.0.1:6060/debug/pprof/", "https://example.com/ok", "file:///etc/passwd"}

	bidi := newFakeBiDi(t)
	bidi.pausedURLs = paused
	tool := sessionTool(bidi.port(t))
	if _, err := tool.Execute(context.Background(),
		json.RawMessage(`{"action":"navigate","url":"https://example.com/","wait_ms":0}`)); err != nil {
		t.Fatalf("bidi navigate: %v", err)
	}
	waitForCalls(t, bidi, "network.failRequest", "network.continueRequest")
	for _, want := range []string{"session.subscribe", "network.addIntercept", "network.removeIntercept", "session.unsubscribe"} {
		if !strings.Contains(bidi.joined(), want) {
			t.Errorf("bidi calls %q missing %s (intercept setup/teardown)", bidi.joined(), want)
		}
	}
	if n := strings.Count(bidi.joined(), "network.failRequest"); n != 2 {
		t.Errorf("bidi failRequest x%d, want 2 (loopback+file): %q", n, bidi.joined())
	}

}

func waitForCalls(t *testing.T, f *fakeSessionServer, wants ...string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		ok := true
		for _, w := range wants {
			if !strings.Contains(f.joined(), w) {
				ok = false
			}
		}
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("calls %q missing %v", f.joined(), wants)
}

func TestBrowserSessionStalePageURLRechecked(t *testing.T) {
	swapResolver(t, publicResolver())
	f := newFakeBiDi(t)
	f.pageURL = "https://example.com/dash"         // connect-time URL: public
	f.locationURL = "http://127.0.0.1:6060/debug/" // actual page moved private
	f.evalReply = `{"ok":true,"tag":"button","text":"Go","selector":"#go"}`
	tool := sessionTool(f.port(t))
	for _, args := range []string{
		`{"action":"click","selector":"#go","expect_origin":"https://example.com","wait_ms":0}`,
	} {
		if _, err := tool.ExecuteResult(context.Background(), json.RawMessage(args)); err == nil {
			t.Errorf("args %s on stale-private page succeeded, want refusal", args)
		}
	}
	// Only location probes may evaluate; no click script ran.
	for _, p := range strings.Split(f.allParams(), "\n") {
		if strings.Contains(p, "passwordGuard") || strings.Contains(p, "scrollIntoView") {
			t.Fatalf("click script ran on private page: %s", p)
		}
	}
}

func TestBrowserSessionScriptsCredentialAndDOMGuards(t *testing.T) {
	snap := browserSnapshotScript
	for _, want := range []string{
		"opacity", "aria-hidden", "inert", "CSS.escape",
		"contenteditable", "TEXTAREA", "redact", "5000",
	} {
		if !strings.Contains(snap, want) {
			t.Errorf("snapshot script missing %q", want)
		}
	}
	for _, banned := range []string{"document.cookie", "localStorage", "sessionStorage"} {
		if strings.Contains(snap, banned) {
			t.Errorf("snapshot script contains banned %q", banned)
		}
	}
	click := browserClickScript("#x", "", "https://example.com")
	for _, want := range []string{
		"one-time-code", "cc-number", "current-password", // autocomplete credentials
		"closest", "shadowRoot", // container + shadow password search
		"aria-disabled", "disabled", "opacity",
		"location.protocol", // in-page private-page guard
	} {
		if !strings.Contains(click, want) {
			t.Errorf("click script missing %q", want)
		}
	}
	for _, want := range []string{"_self", "download"} {
		if !strings.Contains(click, want) {
			t.Errorf("click script missing new-tab/download refusal %q", want)
		}
	}
	// Snapshot selector/role/type pass through redact (a page
	// can copy a field value into id/role).
	if !strings.Contains(snap, "redact(sel(el))") || !strings.Contains(snap, "redact(type)") {
		t.Error("snapshot selector/type not redacted")
	}
	// describe must not leak editable values and must escape ids.
	if !strings.Contains(click, "isContentEditable") || !strings.Contains(click, "CSS.escape") {
		t.Error("describe lacks editable-value blanking / id escaping")
	}
}

func TestBrowserSessionSnapshotShapingCapsAndSanitizes(t *testing.T) {
	f := newFakeBiDi(t)
	long := strings.Repeat("A", 5000)
	f.evalReply = fmt.Sprintf(`{"title":"T\nINJECTED %s","url":"https://example.com/","text":"hi","elements":[{"tag":"button\nEVIL","type":"x","text":"L\nEVIL %s","selector":"#s\nEVIL %s","href":"data:text/html,SECRET"}]}`,
		long, long, long)
	tool := sessionTool(f.port(t))
	out, err := tool.Execute(context.Background(), json.RawMessage(`{"action":"snapshot"}`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "SECRET") || strings.Contains(out, "\nINJECTED") || strings.Contains(out, "\nEVIL") {
		t.Fatalf("snapshot shaping leaked/injected:\n%.500s", out)
	}
	if len(out) > 4000 {
		t.Fatalf("snapshot output %d bytes, want Go-side caps", len(out))
	}
}

func TestBrowserSessionOnlyDeps(t *testing.T) {
	f := newFakeBiDi(t)
	tool, err := newBrowserTool(BrowserDeps{
		Enabled: false, SessionEnabled: true, BiDiPort: f.port(t),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := tool.Execute(context.Background(), json.RawMessage(`{"action":"snapshot"}`))
	if err != nil || !strings.Contains(out, "Welcome") {
		t.Fatalf("session-only snapshot = %q, %v", out, err)
	}
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"action":"extract","url":"https://example.com/"}`)); err == nil {
		t.Fatal("extract ran with headless disabled")
	}
}

func TestCDPCallWriteBounded(t *testing.T) {
	clientEnd, _ := net.Pipe() // peer never reads: write blocks
	ws := &wsConn{conn: clientEnd}
	c := &cdpClient{ws: ws, pending: map[int]chan cdpReply{}, done: make(chan struct{})}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := c.call(ctx, "Page.navigate", map[string]any{"url": strings.Repeat("x", 4096)})
	if err == nil {
		t.Fatal("blocked write: want error")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("call write not bounded by ctx: %v", elapsed)
	}
}

func TestDialCDPWebSocketRejectsNonLiteral(t *testing.T) {
	for _, raw := range []string{
		"ws://localhost:9222/devtools/page/1",
		"ws://user:pass@127.0.0.1:9222/devtools/page/1",
		"ws://example.com:9222/devtools/page/1",
	} {
		_, err := dialCDPWebSocket(context.Background(), raw)
		if err == nil || !strings.Contains(err.Error(), "loopback") {
			t.Errorf("dial %q err = %v, want loopback refusal before dial", raw, err)
		}
	}
}
