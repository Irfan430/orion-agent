// M-J1: standalone screenshot sensitive-window check on Wayland.
// xdotool sees XWayland windows only, so a native Wayland
// password-manager window used to be invisible to the check and
// the capture proceeded labelled "ok". These tests pin the KWin
// leg: on Plasma the compositor's own window list (sens flag,
// titles never leave KWin) is unioned with xdotool, and a KWin
// enumeration failure there fails closed. Headless: every seam
// stubbed, no capture backend runs on a refusal.
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// kdeWaylandEnv reconfigures a fake screenshot env as a KDE
// Plasma Wayland session with the given KWin result.
func kdeWaylandEnv(t *testing.T, kwin []kwinWindow, kwinErr error) *fakeScreenshotEnv {
	t.Helper()
	env := newFakeScreenshotEnv(t)
	env.tool.getenv = func(key string) string {
		switch key {
		case "WAYLAND_DISPLAY":
			return "wayland-1"
		case "XDG_SESSION_TYPE":
			return "wayland"
		case "XDG_CURRENT_DESKTOP":
			return "KDE"
		}
		return ""
	}
	env.tool.kwinWindows = func(ctx context.Context) ([]kwinWindow, error) {
		return kwin, kwinErr
	}
	return env
}

func TestScreenshotKWinSensitiveRefusalNativeWayland(t *testing.T) {
	// xdotool sees only clean XWayland titles; the native
	// Wayland KeePass window is visible only to KWin.
	env := kdeWaylandEnv(t, []kwinWindow{
		{Class: "keepassxc", Active: true, Sens: "keepass"},
	}, nil)
	_, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("KWin-flagged sensitive window = nil, want denial")
	}
	var terr *ToolError
	if !errors.As(err, &terr) || terr.Kind != "denied" {
		t.Errorf("error = %v, want denied ToolError", err)
	}
	if !strings.Contains(err.Error(), "password manager") {
		t.Errorf("refusal = %q, want the category only", err.Error())
	}
	if strings.Contains(err.Error(), "keepassxc") {
		t.Errorf("refusal leaks window identity %q", err.Error())
	}
	if env.captures != 0 {
		t.Errorf("sensitive refusal still captured %d screenshot(s)", env.captures)
	}
}

func TestScreenshotKWinFailureOnPlasmaFailsClosed(t *testing.T) {
	// Plasma Wayland + KWin enumeration failure + clean xdotool:
	// native windows are unverifiable, so no capture.
	env := kdeWaylandEnv(t, nil, errors.New("fake KWin helper failure"))
	_, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("KWin failure on Plasma = nil, want fail-closed denial")
	}
	var terr *ToolError
	if !errors.As(err, &terr) || terr.Kind != "denied" {
		t.Errorf("error = %v, want denied ToolError", err)
	}
	if env.captures != 0 {
		t.Errorf("fail-closed refusal still captured %d screenshot(s)", env.captures)
	}
}

func TestScreenshotKWinCleanXdotoolSensitiveStillRefuses(t *testing.T) {
	// Union, not replacement: an XWayland sensitive title refuses
	// even when KWin reports nothing sensitive.
	env := kdeWaylandEnv(t, []kwinWindow{{Class: "firefox", Active: true}}, nil)
	env.tool.windowTitles = func(ctx context.Context) ([]string, error) {
		return []string{"Bitwarden"}, nil
	}
	_, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("xdotool sensitive title with clean KWin = nil, want denial")
	}
	if env.captures != 0 {
		t.Errorf("sensitive refusal still captured %d screenshot(s)", env.captures)
	}
}

func TestScreenshotKWinCleanOnPlasmaReportsPartial(t *testing.T) {
	env := kdeWaylandEnv(t, []kwinWindow{{Class: "firefox", Active: true}}, nil)
	s := parseSummary(t, env.call(t, `{}`))
	// Slice 3 (D8 matrix): KWin verified titles, but with no
	// standalone content walk until slice 5 the label is
	// partial, not ok.
	if s.SensitiveCheck != "partial" {
		t.Errorf("sensitive_check = %q, want partial (titles verified, content absent)", s.SensitiveCheck)
	}
	if s.Session != "wayland" {
		t.Errorf("session = %q, want wayland", s.Session)
	}
}

func TestScreenshotWaylandNonPlasmaReportsPartialNotOK(t *testing.T) {
	// GNOME Wayland: no KWin, xdotool sees XWayland only. The
	// capture proceeds (no enumeration source exists) but must
	// not claim "ok" for windows it cannot see.
	env := newFakeScreenshotEnv(t)
	env.tool.getenv = func(key string) string {
		switch key {
		case "WAYLAND_DISPLAY":
			return "wayland-1"
		case "XDG_CURRENT_DESKTOP":
			return "GNOME"
		}
		return ""
	}
	s := parseSummary(t, env.call(t, `{}`))
	if s.SensitiveCheck != "partial" {
		t.Errorf("sensitive_check = %q, want partial on non-Plasma Wayland", s.SensitiveCheck)
	}
}

// unknownWaylandEnv is a Wayland session whose desktop Orion
// cannot classify (stripped env or an unrecognised name): it
// might be Plasma with XDG_CURRENT_DESKTOP lost, so KWin is the
// only source that can verify native windows.
func unknownWaylandEnv(t *testing.T, desktop string, kwin []kwinWindow, kwinErr error) *fakeScreenshotEnv {
	t.Helper()
	env := newFakeScreenshotEnv(t)
	env.tool.getenv = func(key string) string {
		switch key {
		case "WAYLAND_DISPLAY":
			return "wayland-1"
		case "XDG_CURRENT_DESKTOP":
			return desktop
		}
		return ""
	}
	env.tool.kwinWindows = func(ctx context.Context) ([]kwinWindow, error) {
		return kwin, kwinErr
	}
	return env
}

func TestScreenshotUnknownDesktopKWinFailureFailsClosed(t *testing.T) {
	// M-J1 fix round 1 (P2-2): unknown desktop + KWin failure +
	// clean XWayland used to capture labelled "partial" — Plasma
	// with a stripped env leaked native sensitive windows. An
	// unclassifiable desktop must fail closed like Plasma; only
	// a KNOWN non-Plasma desktop keeps the partial policy.
	for _, desktop := range []string{"", "FooDE"} {
		env := unknownWaylandEnv(t, desktop, nil, errors.New("fake KWin helper failure"))
		_, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
		if err == nil {
			t.Errorf("desktop %q: KWin failure = nil, want fail-closed denial", desktop)
			continue
		}
		var terr *ToolError
		if !errors.As(err, &terr) || terr.Kind != "denied" {
			t.Errorf("desktop %q: error = %v, want denied ToolError", desktop, err)
		}
		if env.captures != 0 {
			t.Errorf("desktop %q: fail-closed refusal still captured %d screenshot(s)", desktop, env.captures)
		}
	}
}

func TestScreenshotUnknownDesktopKWinCleanReportsPartial(t *testing.T) {
	// Unknown desktop but KWin answers clean: every window's
	// title was verified; the label is partial since slice 3
	// (content absent standalone until slice 5).
	env := unknownWaylandEnv(t, "", []kwinWindow{{Class: "firefox", Active: true}}, nil)
	s := parseSummary(t, env.call(t, `{}`))
	if s.SensitiveCheck != "partial" {
		t.Errorf("sensitive_check = %q, want partial (KWin verified titles on unknown desktop)", s.SensitiveCheck)
	}
}

func TestScreenshotUnknownDesktopKWinSensitiveRefuses(t *testing.T) {
	env := unknownWaylandEnv(t, "FooDE", []kwinWindow{
		{Class: "keepassxc", Active: true, Sens: "keepass"},
	}, nil)
	if _, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`)); err == nil {
		t.Fatal("KWin-flagged sensitive window on unknown desktop = nil, want denial")
	}
	if env.captures != 0 {
		t.Errorf("sensitive refusal still captured %d screenshot(s)", env.captures)
	}
}

func TestParseKWinWindowsMalformedFailsClosed(t *testing.T) {
	// M-J1 fix round 1 (P2-1): malformed helper output used to
	// unmarshal to Windows=nil, err=nil, so checkSensitive
	// reported "ok" on an unverified screen. Only a genuine
	// kwin_windows array (empty desktop = []) parses; anything
	// else is an error the caller fails closed on.
	for _, raw := range []string{
		`{}`,
		`{"kwin_windows":null}`,
		`{"windows":[]}`,
		`{"kwin_windows":"none"}`,
		``,
		`not json`,
	} {
		if wins, err := parseKWinWindows([]byte(raw)); err == nil {
			t.Errorf("parseKWinWindows(%q) = %v, nil; want error", raw, wins)
		}
	}
	wins, err := parseKWinWindows([]byte(`{"kwin_windows":[]}`))
	if err != nil {
		t.Fatalf("empty desktop: %v", err)
	}
	if wins == nil || len(wins) != 0 {
		t.Errorf("empty desktop = %v, want non-nil empty list", wins)
	}
	wins, err = parseKWinWindows([]byte(`{"kwin_windows":[{"cls":"keepassxc","active":true,"sens":"keepass"}]}`))
	if err != nil || len(wins) != 1 || wins[0].Sens != "keepass" {
		t.Errorf("one window = %+v, %v; want the sens flag parsed", wins, err)
	}
}
