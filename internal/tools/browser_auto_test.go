package tools

// browser auto action tests (owner order 2026-12-14): the ordered
// fallback ladder reports every mode it tried and never claims a
// mode that was not available.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func autoBrowserCall(t *testing.T) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(map[string]any{"action": "auto", "url": "https://example.com/page"})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBrowserAutoAllModesFailHonestly(t *testing.T) {
	bt, err := newBrowserTool(BrowserDeps{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	bt.launchURL = func(ctx context.Context, rawURL string) (string, error) {
		return "", errors.New("no browser launcher: test")
	}
	_, err = bt.ExecuteResult(context.Background(), autoBrowserCall(t))
	if err == nil {
		t.Fatal("auto with every mode failing must return an error")
	}
	msg := err.Error()
	for _, want := range []string{"headless extract:", "firefox session: not enabled", "real browser window:", "do not repeat this exact call"} {
		if !strings.Contains(msg, want) {
			t.Errorf("auto error %q missing %q", msg, want)
		}
	}
}

func TestBrowserAutoOpensRealBrowserWhenHeadlessOff(t *testing.T) {
	bt, err := newBrowserTool(BrowserDeps{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	bt.launchURL = func(ctx context.Context, rawURL string) (string, error) {
		return "launched \"" + rawURL + "\" via xdg-open: pid 42", nil
	}
	res, err := bt.ExecuteResult(context.Background(), autoBrowserCall(t))
	if err != nil {
		t.Fatalf("auto: %v", err)
	}
	for _, want := range []string{"headless extract failed", "handed the URL to the real-browser launch chain", "claim limit are binding", "via xdg-open"} {
		if !strings.Contains(res.Text, want) {
			t.Errorf("auto result %q missing %q", res.Text, want)
		}
	}
	if !strings.Contains(res.Text, "screenshot or ground") {
		t.Errorf("auto result %q must point at screenshot/ground for verification", res.Text)
	}
}

func TestBrowserAutoRequiresURL(t *testing.T) {
	bt, err := newBrowserTool(BrowserDeps{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bt.ExecuteResult(context.Background(), []byte(`{"action":"auto"}`)); err == nil {
		t.Fatal("auto without url must be refused by the shared parser")
	}
	if _, err := bt.ExecuteResult(context.Background(), []byte(`{"action":"auto","url":"data:text/html,<p>x</p>"}`)); err == nil {
		t.Fatal("auto with a data: URL must be refused (data: is extract-only)")
	}
}

// Muse #1 review round 1, P2: a guard/SSRF refusal is terminal for
// the auto ladder — the session and the real-browser window are
// never tried after a refusal (that would route around the guard).
func TestBrowserAutoGuardRefusalIsTerminal(t *testing.T) {
	bt, err := newBrowserTool(BrowserDeps{Enabled: true, Binary: "/nonexistent/chrome"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	called := false
	bt.launchURL = func(ctx context.Context, rawURL string) (string, error) {
		called = true
		return "should not be called", nil
	}
	_, err = bt.ExecuteResult(context.Background(), []byte(`{"action":"auto","url":"https://127.0.0.1:6060/debug/pprof/"}`))
	if err == nil {
		t.Fatal("auto on a private URL must be refused, not fall back")
	}
	if called {
		t.Error("launchURL was called after a guard refusal (SSRF route-around)")
	}
	if !strings.Contains(err.Error(), "refused by the guard") {
		t.Errorf("error = %v, want the terminal guard refusal", err)
	}
}
