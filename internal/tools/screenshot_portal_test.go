// Tests for the portal Screenshot backend (org.freedesktop.portal.
// Screenshot via the Python gi helper) and the window-list-advisory fix on known
// non-Plasma Wayland. Owner live failure 2026-12-14: on GNOME
// Wayland with only native windows, xdotool enumerates no XWayland
// windows and errors, the sensitive check read that as
// "unavailable" and denied the capture blind — before any backend
// ran, gnome-screenshot installed or not. And gnome-screenshot
// itself is denied by GNOME Shell's restricted Screenshot D-Bus
// API, so the sanctioned portal interface is the GNOME path.
// Every seam is stubbed: no real portal, no dialog, no screen.
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

// gnomePortalEnv is a GNOME Wayland fake desktop: gdbus (portal)
// and gnome-screenshot installed, no XWayland windows at all
// (xdotool enumeration and active-window both fail, exactly the
// owner-turn shape). portalErr makes the portal capture fail;
// probeOut is the gdbus introspect output.
func gnomePortalEnv(t *testing.T, portalErr error, probeOut string) (*fakeScreenshotEnv, *int) {
	t.Helper()
	env := newFakeScreenshotEnv(t)
	tool := env.tool
	tool.getenv = func(key string) string {
		return map[string]string{
			"WAYLAND_DISPLAY":     "wayland-1",
			"XDG_CURRENT_DESKTOP": "GNOME",
		}[key]
	}
	tool.lookPath = func(name string) (string, error) {
		if name == "gdbus" || name == "gnome-screenshot" {
			return "/usr/bin/" + name, nil
		}
		return "", os.ErrNotExist
	}
	tool.execCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		switch {
		case name == "gdbus" && len(args) > 0 && args[0] == "introspect":
			return probeOut, nil
		case name == "gnome-screenshot" && len(args) == 1 && args[0] == "--version":
			return "gnome-screenshot 41.0\n", nil
		case name == "gnome-screenshot":
			env.captures++
			if err := os.WriteFile(args[len(args)-1], env.png, 0600); err != nil {
				t.Errorf("fake gnome-screenshot write: %v", err)
			}
			return "", nil
		}
		t.Errorf("unexpected exec: %s %v", name, args)
		return "", nil
	}
	portalRuns := 0
	tool.portalCapture = func(ctx context.Context, rawPath string) error {
		portalRuns++
		if portalErr != nil {
			return portalErr
		}
		return os.WriteFile(rawPath, env.png, 0600)
	}
	// No XWayland windows: xdotool cannot enumerate, no active
	// X window. This is the normal native-Wayland GNOME shape,
	// not an unverifiable screen.
	tool.windowTitles = func(ctx context.Context) ([]string, error) {
		return nil, errors.New("xdotool: no windows found")
	}
	tool.activeWindow = func(ctx context.Context) (string, error) {
		return "", errors.New("xdotool: no active window")
	}
	return env, &portalRuns
}

const portalIntrospectWithScreenshot = "node /org/freedesktop/portal/desktop {\n" +
	"  interface org.freedesktop.portal.Screenshot {\n" +
	"    methods:\n" +
	"      Screenshot(in  s parent_window,\n" +
	"                 in  a{sv} options,\n" +
	"                 out o handle);\n" +
	"    properties:\n" +
	"      readonly u version = 2;\n" +
	"  };\n};\n"

func TestScreenshotPortalOnGNOMEWithoutXWaylandWindows(t *testing.T) {
	// The owner-turn failure, reproduced at the seam: GNOME
	// Wayland, native windows only. The capture must succeed via
	// the portal, honestly labelled sensitive_check=partial
	// (known non-Plasma has no window-enumeration source; the
	// xdotool failure is advisory there, never a blind denial).
	env, portalRuns := gnomePortalEnv(t, nil, portalIntrospectWithScreenshot)
	res := env.call(t, `{}`)
	s := parseSummary(t, res)
	if s.Backend != "portal" {
		t.Errorf("backend = %q, want portal on GNOME", s.Backend)
	}
	if s.SensitiveCheck != "partial" {
		t.Errorf("sensitive_check = %q, want partial (honest, not ok, not denied)", s.SensitiveCheck)
	}
	if *portalRuns != 1 {
		t.Errorf("portal captures = %d, want 1", *portalRuns)
	}
	if env.captures != 0 {
		t.Errorf("gnome-screenshot ran %d times, want 0 (portal is the GNOME path)", env.captures)
	}
	if len(res.Images) != 1 {
		t.Errorf("images = %d, want 1", len(res.Images))
	}
}

func TestScreenshotPortalFailureFallsThroughToGnomeScreenshot(t *testing.T) {
	// Portal consent denied / service error: the existing
	// backends remain as fall-through, never a dead end while
	// another backend can capture.
	env, portalRuns := gnomePortalEnv(t, errors.New("portal response 1: cancelled"), portalIntrospectWithScreenshot)
	s := parseSummary(t, env.call(t, `{}`))
	if s.Backend != "gnome-screenshot" {
		t.Errorf("backend = %q, want gnome-screenshot after portal failure", s.Backend)
	}
	if *portalRuns != 1 || env.captures != 1 {
		t.Errorf("portal runs = %d, gnome captures = %d, want 1/1", *portalRuns, env.captures)
	}
}

func TestScreenshotPortalProbeWithoutScreenshotInterfaceFallsThrough(t *testing.T) {
	// gdbus installed but the portal service does not offer the
	// Screenshot interface (no backend portal running): probe
	// failure, fall through — never call a method that is not
	// there and never claim the portal captured.
	env, portalRuns := gnomePortalEnv(t, nil, "node /org/freedesktop/portal/desktop {\n};\n")
	s := parseSummary(t, env.call(t, `{}`))
	if s.Backend != "gnome-screenshot" {
		t.Errorf("backend = %q, want gnome-screenshot when portal lacks Screenshot", s.Backend)
	}
	if *portalRuns != 0 {
		t.Errorf("portal capture ran %d times without the interface, want 0", *portalRuns)
	}
}

func TestScreenshotSensitiveTitleStillRefusesOnGNOMEPortal(t *testing.T) {
	// Advisory window list never weakens a positive hit: a
	// sensitive XWayland window visible on GNOME still refuses
	// before any capture, portal included.
	env, portalRuns := gnomePortalEnv(t, nil, portalIntrospectWithScreenshot)
	env.tool.windowTitles = func(ctx context.Context) ([]string, error) {
		return []string{"Firefox", "1Password — vault"}, nil
	}
	_, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("sensitive window on GNOME = nil error, want refusal")
	}
	var terr *ToolError
	if !errors.As(err, &terr) || terr.Kind != "denied" {
		t.Errorf("error = %v, want denied ToolError", err)
	}
	if *portalRuns != 0 || env.captures != 0 {
		t.Errorf("refusal still captured: portal %d, gnome %d", *portalRuns, env.captures)
	}
	if strings.Contains(err.Error(), "1Password") {
		t.Errorf("refusal names the sensitive window: %v", err)
	}
}

func TestScreenshotPortalNotPreferredOnKDE(t *testing.T) {
	// KDE keeps spectacle first (proven, no dialog); the portal
	// is fall-through there, not a dialog in front of a working
	// silent backend.
	env := newFakeScreenshotEnv(t)
	tool := env.tool
	tool.getenv = func(key string) string {
		return map[string]string{
			"WAYLAND_DISPLAY":     "wayland-1",
			"XDG_CURRENT_DESKTOP": "KDE",
		}[key]
	}
	tool.lookPath = func(name string) (string, error) {
		if name == "gdbus" || name == "spectacle" {
			return "/usr/bin/" + name, nil
		}
		return "", os.ErrNotExist
	}
	tool.kwinWindows = func(ctx context.Context) ([]kwinWindow, error) {
		return []kwinWindow{{Class: "firefox", Active: true}}, nil
	}
	portalRuns := 0
	tool.portalCapture = func(ctx context.Context, rawPath string) error {
		portalRuns++
		return os.WriteFile(rawPath, env.png, 0600)
	}
	// execCmd from the fake env handles spectacle; gdbus must
	// not even be probed when spectacle captures.
	s := parseSummary(t, env.call(t, `{}`))
	if s.Backend != "spectacle" {
		t.Errorf("backend = %q, want spectacle on KDE", s.Backend)
	}
	if portalRuns != 0 {
		t.Errorf("portal ran %d times on KDE, want 0", portalRuns)
	}
}

func TestParsePortalHelperOutput(t *testing.T) {
	code, uri, err := parsePortalHelperOutput(`{"code": 0, "uri": "file:///home/u/Pictures/Screenshot-1.png"}` + "\n")
	if err != nil || code != 0 || uri != "file:///home/u/Pictures/Screenshot-1.png" {
		t.Fatalf("success: code %d uri %q err %v", code, uri, err)
	}
	if code, _, err := parsePortalHelperOutput(`{"code": 1, "uri": null}`); err != nil || code != 1 {
		t.Fatalf("cancel: code %d err %v", code, err)
	}
	for _, bad := range []string{
		`{"error": "timeout waiting for the portal Response"}`,
		`{}`,
		"",
		"not json",
		`{"code": "x"}`,
	} {
		if _, _, err := parsePortalHelperOutput(bad); err == nil {
			t.Errorf("parsePortalHelperOutput(%q) = nil error, want failure", bad)
		}
	}
	// Anything before the JSON line (e.g. a gi warning) is tolerated.
	if code, _, err := parsePortalHelperOutput("gi warning\n{\"code\": 2}\n"); err != nil || code != 2 {
		t.Errorf("warn+json: code %d err %v", code, err)
	}
}

func TestPortalURIToPath(t *testing.T) {
	path, err := portalURIToPath("file:///home/u/Pictures/Screenshot%20from.png")
	if err != nil || path != "/home/u/Pictures/Screenshot from.png" {
		t.Errorf("portalURIToPath = %q, %v", path, err)
	}
	for _, bad := range []string{
		"https://example.com/x.png",
		"file://host/share/x.png",
		"file:///etc/passwd%00.png",
		"/home/u/x.png",
		"",
	} {
		if _, err := portalURIToPath(bad); err == nil {
			t.Errorf("portalURIToPath(%q) = nil error, want refusal", bad)
		}
	}
}
