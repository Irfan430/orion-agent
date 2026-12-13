// Tests for the M-F6 screenshot backend chain (Wayland coverage
// beyond spectacle). Every backend is faked through the execCmd /
// lookPath / getenv seams: no real capture, no visible app, no
// owner's screen — the tests run headless.
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeBackendEnv reconfigures a fakeScreenshotEnv with a chosen
// set of installed backends and session environment. captures
// counts capture invocations per backend; failProbe / failCapture
// name backends whose --version probe / capture exec fails.
type fakeBackendEnv struct {
	*fakeScreenshotEnv
	calls       []string // "name arg..." per exec, in order
	captureRuns map[string]int
}

func newFakeBackendEnv(t *testing.T, installed []string, env map[string]string, failProbe, failCapture map[string]bool) *fakeBackendEnv {
	t.Helper()
	base := newFakeScreenshotEnv(t)
	fe := &fakeBackendEnv{fakeScreenshotEnv: base, captureRuns: map[string]int{}}
	present := map[string]bool{}
	for _, name := range installed {
		present[name] = true
	}
	base.tool.getenv = func(key string) string { return env[key] }
	// These tests' subject is the backend chain, not the
	// sensitive check: KWin enumeration succeeds clean, as on a
	// real Plasma/unknown-desktop session (fix round 1: an
	// unknown desktop with a failing KWin now fails closed, so
	// the old no-KWin stub would refuse every capture here).
	// Sensitive-check tests install their own kwinWindows.
	base.tool.kwinWindows = func(ctx context.Context) ([]kwinWindow, error) {
		return []kwinWindow{{Class: "firefox", Active: true}}, nil
	}
	base.tool.lookPath = func(name string) (string, error) {
		if present[name] {
			return "/usr/bin/" + name, nil
		}
		return "", os.ErrNotExist
	}
	base.tool.execCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		fe.calls = append(fe.calls, name+" "+strings.Join(args, " "))
		if len(args) == 1 && args[0] == "--version" {
			if failProbe[name] {
				return "", errors.New(name + ": broken install")
			}
			return name + " 1.0\n", nil
		}
		// Capture: every backend writes the PNG to its last arg.
		fe.captureRuns[name]++
		if failCapture[name] {
			return "cannot capture", errors.New(name + ": compositor refused")
		}
		out := args[len(args)-1]
		if err := os.WriteFile(out, base.png, 0600); err != nil {
			t.Errorf("fake %s write: %v", name, err)
		}
		return "", nil
	}
	return fe
}

var waylandEnv = map[string]string{"WAYLAND_DISPLAY": "wayland-1", "XDG_SESSION_TYPE": "wayland"}

func TestScreenshotGrimFallbackOnWayland(t *testing.T) {
	// wlroots (sway/Hyprland): no spectacle, grim present. The
	// capture must succeed through grim, bounded by the same
	// downstream scale/format pipeline, and say so in the summary.
	fe := newFakeBackendEnv(t, []string{"grim"}, waylandEnv, nil, nil)
	res := fe.call(t, `{}`)
	s := parseSummary(t, res)
	if s.Backend != "grim" {
		t.Errorf("backend = %q, want grim", s.Backend)
	}
	if s.Session != "wayland" {
		t.Errorf("session = %q, want wayland", s.Session)
	}
	if s.Width != 1280 || s.Height != 720 {
		t.Errorf("size = %dx%d, want 1280x720 (same max_width bound)", s.Width, s.Height)
	}
	if fe.captureRuns["grim"] != 1 {
		t.Errorf("grim captures = %d, want 1 (calls: %v)", fe.captureRuns["grim"], fe.calls)
	}
	joined := strings.Join(fe.calls, "\n")
	if !strings.Contains(joined, "grim -t png ") {
		t.Errorf("grim invoked without explicit PNG type: %v", fe.calls)
	}
}

func TestScreenshotGnomePreferredOnGNOME(t *testing.T) {
	// On GNOME, gnome-screenshot is tried before spectacle (which
	// is KDE's tool and would fail or misbehave there).
	env := map[string]string{"WAYLAND_DISPLAY": "wayland-1", "XDG_CURRENT_DESKTOP": "GNOME"}
	fe := newFakeBackendEnv(t, []string{"spectacle", "gnome-screenshot"}, env, nil, nil)
	s := parseSummary(t, fe.call(t, `{}`))
	if s.Backend != "gnome-screenshot" {
		t.Errorf("backend = %q, want gnome-screenshot on GNOME", s.Backend)
	}
	if fe.captureRuns["spectacle"] != 0 {
		t.Errorf("spectacle captured %d times on GNOME, want 0", fe.captureRuns["spectacle"])
	}
}

func TestScreenshotBrokenSpectacleFallsThroughToGrim(t *testing.T) {
	fe := newFakeBackendEnv(t, []string{"spectacle", "grim"}, waylandEnv,
		map[string]bool{"spectacle": true}, nil)
	s := parseSummary(t, fe.call(t, `{}`))
	if s.Backend != "grim" {
		t.Errorf("backend = %q, want grim after spectacle probe failure", s.Backend)
	}
}

func TestScreenshotCaptureFailureFallsThrough(t *testing.T) {
	// A backend that probes fine but cannot capture on this
	// compositor (e.g. grim on KDE) must not dead-end the tool
	// when another backend works.
	fe := newFakeBackendEnv(t, []string{"spectacle", "grim"}, waylandEnv,
		nil, map[string]bool{"spectacle": true})
	s := parseSummary(t, fe.call(t, `{}`))
	if s.Backend != "grim" {
		t.Errorf("backend = %q, want grim after spectacle capture failure", s.Backend)
	}
}

func TestScreenshotAllBackendsFailAggregates(t *testing.T) {
	fe := newFakeBackendEnv(t, []string{"spectacle", "grim"}, waylandEnv,
		nil, map[string]bool{"spectacle": true, "grim": true})
	_, err := fe.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("all backends failing = nil, want execution error")
	}
	var terr *ToolError
	if !errors.As(err, &terr) || terr.Kind != "execution" {
		t.Fatalf("error = %v, want execution ToolError", err)
	}
	for _, want := range []string{"spectacle", "grim"} {
		if !strings.Contains(terr.Err.Error(), want) {
			t.Errorf("aggregated error %q does not name %s", terr.Err.Error(), want)
		}
	}
}

func TestScreenshotScrotNotUsedOnWayland(t *testing.T) {
	// scrot is X11-only: on a pure Wayland session it must never
	// run (it would capture the XWayland root, not the desktop).
	// With nothing else installed the error is the honest
	// capability error with install guidance.
	fe := newFakeBackendEnv(t, []string{"scrot"}, waylandEnv, nil, nil)
	_, err := fe.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("scrot-only on Wayland = nil, want no-backend error")
	}
	if fe.captureRuns["scrot"] != 0 {
		t.Errorf("scrot ran %d captures on Wayland, want 0", fe.captureRuns["scrot"])
	}
	msg := err.Error()
	for _, want := range []string{"wayland", "grim", "spectacle", "gnome-screenshot", "not supported yet"} {
		if !strings.Contains(strings.ToLower(msg), want) {
			t.Errorf("no-backend error %q missing %q", msg, want)
		}
	}
}

func TestScreenshotScrotOnX11(t *testing.T) {
	env := map[string]string{"DISPLAY": ":0", "XDG_SESSION_TYPE": "x11"}
	fe := newFakeBackendEnv(t, []string{"scrot"}, env, nil, nil)
	s := parseSummary(t, fe.call(t, `{}`))
	if s.Backend != "scrot" || s.Session != "x11" {
		t.Errorf("backend/session = %q/%q, want scrot/x11", s.Backend, s.Session)
	}
}

func TestScreenshotNoBackendNamesDesktopAndInstall(t *testing.T) {
	env := map[string]string{"WAYLAND_DISPLAY": "wayland-1", "XDG_CURRENT_DESKTOP": "KDE"}
	fe := newFakeBackendEnv(t, nil, env, nil, nil)
	_, err := fe.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("no backend = nil, want error")
	}
	msg := err.Error()
	for _, want := range []string{"KDE", "spectacle", "PipeWire"} {
		if !strings.Contains(msg, want) {
			t.Errorf("no-backend error %q missing %q", msg, want)
		}
	}
	var terr *ToolError
	if !errors.As(err, &terr) || terr.Kind != "invalid_args" {
		t.Errorf("error = %v, want invalid_args ToolError", err)
	}
}

func TestScreenshotSensitiveRefusalBeforeGrimCapture(t *testing.T) {
	// The sensitive-window gate runs before ANY backend capture,
	// not just spectacle's.
	fe := newFakeBackendEnv(t, []string{"grim"}, waylandEnv, nil, nil)
	fe.tool.windowTitles = func(ctx context.Context) ([]string, error) {
		return []string{"Firefox", "KeePassXC"}, nil
	}
	_, err := fe.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("sensitive window with grim backend = nil, want denial")
	}
	var terr *ToolError
	if !errors.As(err, &terr) || terr.Kind != "denied" {
		t.Errorf("error = %v, want denied ToolError", err)
	}
	if fe.captureRuns["grim"] != 0 {
		t.Errorf("grim captured %d times after sensitive refusal, want 0", fe.captureRuns["grim"])
	}
}

func TestScreenshotOversizedRawRefused(t *testing.T) {
	// A backend producing an unbounded raw file must be refused
	// before decode (memory bound), not decoded.
	fe := newFakeBackendEnv(t, []string{"grim"}, waylandEnv, nil, nil)
	fe.tool.execCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		out := args[len(args)-1]
		f, err := os.Create(out)
		if err != nil {
			return "", err
		}
		defer f.Close()
		// Sparse file just over the raw cap: Stat sees the size,
		// the test does not allocate it.
		return "", f.Truncate(screenshotMaxRawBytes + 1)
	}
	_, err := fe.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("oversized raw capture = nil, want refusal")
	}
	if !strings.Contains(err.Error(), "too large") {
		t.Errorf("error = %q, want it to say the raw capture is too large", err.Error())
	}
}

func TestScreenshotWaylandDoc(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "screenshot-wayland.md"))
	if err != nil {
		t.Fatalf("read docs/screenshot-wayland.md: %v", err)
	}
	doc := string(raw)
	for _, want := range []string{
		"PipeWire", "portal", "dialog", "grim", "gnome-screenshot",
		"scrot", "spectacle", "fail", "sensitive",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("docs/screenshot-wayland.md missing %q", want)
		}
	}
}
