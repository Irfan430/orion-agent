package tools

// Sensitive-capture slice 1 (contract r60 D1-D3, seam S1): ground's
// pre-capture content check. A credential form under an innocent
// title must refuse before capture/filter/snapshot, independent of
// requested roles/cap; exclusion (minimized / out-of-region) only
// on proof. Sessions stated per case: newFakeGroundEnv is X11,
// groundWaylandEnv(t, "KDE") Plasma, ("GNOME") NonPlasma.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// scapTree builds a one-window tree (innocent title) with the given
// elements JSON. Window box 0,0,1920,993 (matches kwinFirefoxJSON).
func scapTree(elements string) string {
	return `{"windows": [
		{"title": "Welcome — Mozilla Firefox", "app": "Firefox", "role": "frame", "focused": true, "x": 0, "y": 0, "w": 1920, "h": 993}],
	"elements": [` + elements + `],
	"focused_window": {"title": "Welcome — Mozilla Firefox", "app": "Firefox"},
	"walked_nodes": 50}`
}

const scapPassword = `{"role": "password text", "name": "Password", "x": 784, "y": 464, "w": 352, "h": 40, "win": 0, "showing": true}`
const scapUsername = `{"role": "entry", "name": "Username or email address", "x": 784, "y": 383, "w": 352, "h": 40, "win": 0, "showing": true}`

func scapDenied(t *testing.T, env *fakeGroundEnv, args, category string) {
	t.Helper()
	_, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(args))
	if err == nil {
		t.Fatalf("ExecuteResult(%s) = nil, want %s denial", args, category)
	}
	var terr *ToolError
	if !errors.As(err, &terr) || terr.Kind != "denied" {
		t.Fatalf("error = %v, want denied ToolError", err)
	}
	if !strings.Contains(err.Error(), "this screen shows a "+category) {
		t.Errorf("error = %v, want category %q only", err, category)
	}
	if strings.Contains(err.Error(), "Password") || strings.Contains(err.Error(), "Welcome") {
		t.Errorf("error leaks element/window name: %v", err)
	}
	if env.captures != 0 {
		t.Errorf("denial still captured %d screenshot(s)", env.captures)
	}
	if len(groundSnapshots.snapshots) != 0 {
		t.Errorf("denial registered %d snapshot(s), want none", len(groundSnapshots.snapshots))
	}
}

func TestGroundSensitiveContentDeniedX11(t *testing.T) {
	// The verbatim login fixture (D2 opt-in) refuses too.
	resetGroundSnapshots()
	env := groundX11Env(t)
	env.helper = groundLoginTreeJSON()
	scapDenied(t, env, `{}`, "sign-in form")
	for _, args := range []string{`{}`, `{"roles": ["link"]}`, `{"max_elements": 1}`} {
		resetGroundSnapshots()
		env := groundX11Env(t)
		env.helper = scapTree(scapUsername + `,` + scapPassword)
		scapDenied(t, env, args, "sign-in form")
	}
}

func TestGroundSensitiveContentOTP(t *testing.T) {
	resetGroundSnapshots()
	env := groundX11Env(t)
	env.helper = scapTree(`{"role": "entry", "name": "Verification code", "x": 784, "y": 464, "w": 352, "h": 40, "win": 0, "showing": true}`)
	scapDenied(t, env, `{}`, "one-time-code / second-factor dialog")
}

func TestGroundSensitiveContentUnplacedAndDegenerate(t *testing.T) {
	cases := map[string]string{
		"win nil":         `{"role": "password text", "name": "Password", "x": 784, "y": 464, "w": 352, "h": 40, "showing": true}`,
		"win out range":   `{"role": "password text", "name": "Password", "x": 784, "y": 464, "w": 352, "h": 40, "win": 7, "showing": true}`,
		"showing unknown": `{"role": "password text", "name": "Password", "x": 784, "y": 464, "w": 352, "h": 40, "win": 0}`,
		"offscreen full":  `{"role": "password text", "name": "Password", "x": 10000, "y": 464, "w": 352, "h": 40, "win": 0, "showing": true}`,
	}
	for name, el := range cases {
		t.Run(name, func(t *testing.T) {
			resetGroundSnapshots()
			env := groundX11Env(t)
			env.helper = scapTree(el)
			scapDenied(t, env, `{}`, "sign-in form")
		})
	}
	// Degenerate box cannot prove region disjointness.
	resetGroundSnapshots()
	env := groundX11Env(t)
	env.helper = scapTree(`{"role": "password text", "name": "Password", "x": 1500, "y": 464, "w": 1, "h": 40, "win": 0, "showing": true}`)
	scapDenied(t, env, `{"region": {"x": 0, "y": 0, "width": 600, "height": 300}}`, "sign-in form")
}

func TestGroundSensitiveContentRegion(t *testing.T) {
	// Straddling the region edge refuses (partial pixels are pixels).
	resetGroundSnapshots()
	env := groundX11Env(t)
	env.helper = scapTree(scapPassword)
	scapDenied(t, env, `{"region": {"x": 700, "y": 300, "width": 600, "height": 300}}`, "sign-in form")

	// Proven disjoint on X11 (boxes screen-true) captures.
	resetGroundSnapshots()
	env = groundX11Env(t)
	env.helper = scapTree(scapUsername + `,` + scapPassword)
	res := env.call(t, `{"region": {"x": 0, "y": 0, "width": 600, "height": 300}}`)
	if len(res.Images) != 1 {
		t.Errorf("disjoint region: got %d images, want 1", len(res.Images))
	}

	// NonPlasma: boxes uncorrected, disjointness unproven, refuses.
	resetGroundSnapshots()
	env = groundWaylandEnv(t, "GNOME")
	env.helper = scapTree(scapPassword)
	scapDenied(t, env, `{"region": {"x": 0, "y": 0, "width": 600, "height": 300}}`, "sign-in form")
}

func TestGroundSensitiveContentRegionPlasma(t *testing.T) {
	region := `{"region": {"x": 0, "y": 0, "width": 600, "height": 100}}`
	// Unique KWin match: offset applied (+29), box proven
	// screen-true and disjoint from the region: captures.
	resetGroundSnapshots()
	env := groundWaylandEnv(t, "KDE")
	env.kwinOK = true
	env.kwin = kwinFirefoxJSON()
	env.helper = scapTree(scapPassword)
	if res := env.call(t, region); len(res.Images) != 1 {
		t.Errorf("plasma disjoint: got %d images, want 1", len(res.Images))
	}

	// Unmatched window (size no KWin window has): uncorrected box
	// cannot prove disjointness.
	resetGroundSnapshots()
	env = groundWaylandEnv(t, "KDE")
	env.kwinOK = true
	env.kwin = kwinFirefoxJSON()
	env.helper = strings.Replace(scapTree(scapPassword), `"w": 1920, "h": 993`, `"w": 1000, "h": 700`, 1)
	scapDenied(t, env, region, "sign-in form")

	// Ambiguous match (two visible same class+size): no proof.
	resetGroundSnapshots()
	env = groundWaylandEnv(t, "KDE")
	env.kwinOK = true
	env.kwin = `{"kwin_windows": [
		{"cls": "firefox-esr", "active": true, "minimized": false, "fg": [0, 29, 1920, 993], "cg": [0, 29, 1920, 993]},
		{"cls": "firefox-esr", "active": false, "minimized": false, "fg": [0, 29, 1920, 993], "cg": [0, 29, 1920, 993]}]}`
	env.helper = scapTree(scapPassword)
	scapDenied(t, env, region, "sign-in form")
}

// scapMinimizedTree: benign focused window + a second window
// holding the password form.
func scapMinimizedTree() string {
	return `{"windows": [
		{"title": "Welcome — Mozilla Firefox", "app": "Firefox", "role": "frame", "focused": true, "x": 0, "y": 0, "w": 1920, "h": 993},
		{"title": "Account — Mozilla Firefox", "app": "Firefox", "role": "frame", "focused": false, "x": 0, "y": 0, "w": 800, "h": 600}],
	"elements": [
		{"role": "button", "name": "Continue", "x": 100, "y": 100, "w": 120, "h": 30, "win": 0, "showing": true},
		{"role": "password text", "name": "Password", "x": 100, "y": 200, "w": 352, "h": 40, "win": 1, "showing": true}],
	"focused_window": {"title": "Welcome — Mozilla Firefox", "app": "Firefox"},
	"walked_nodes": 50}`
}

func TestGroundSensitiveContentMinimized(t *testing.T) {
	// Plasma, KWin unique-match proves minimized: captures, and
	// the form is not listed.
	resetGroundSnapshots()
	env := groundWaylandEnv(t, "KDE")
	env.kwinOK = true
	env.kwin = `{"kwin_windows": [
		{"cls": "firefox-esr", "active": true, "minimized": false, "fg": [0, 29, 1920, 993], "cg": [0, 29, 1920, 993]},
		{"cls": "firefox-esr", "active": false, "minimized": true, "fg": [0, 0, 800, 600], "cg": [0, 0, 800, 600]}]}`
	env.helper = scapMinimizedTree()
	res := env.call(t, `{}`)
	if strings.Contains(res.Text, "password text") {
		t.Errorf("minimized form listed in summary: %s", res.Text)
	}

	// Ambiguous minimized match: no proof, refuses.
	resetGroundSnapshots()
	env = groundWaylandEnv(t, "KDE")
	env.kwinOK = true
	env.kwin = `{"kwin_windows": [
		{"cls": "firefox-esr", "active": true, "minimized": false, "fg": [0, 29, 1920, 993], "cg": [0, 29, 1920, 993]},
		{"cls": "firefox-esr", "active": false, "minimized": true, "fg": [0, 0, 800, 600], "cg": [0, 0, 800, 600]},
		{"cls": "firefox-esr", "active": false, "minimized": true, "fg": [0, 0, 800, 600], "cg": [0, 0, 800, 600]}]}`
	env.helper = scapMinimizedTree()
	scapDenied(t, env, `{}`, "sign-in form")

	// X11: no KWin proof exists, unfocused form refuses.
	resetGroundSnapshots()
	env = groundX11Env(t)
	env.helper = scapMinimizedTree()
	scapDenied(t, env, `{}`, "sign-in form")
}

func TestGroundSensitiveContentInnocent(t *testing.T) {
	// Username field + sign-in heading/button only: captures.
	resetGroundSnapshots()
	env := groundX11Env(t)
	env.helper = scapTree(scapUsername + `,
		{"role": "heading", "name": "Sign in", "x": 784, "y": 300, "w": 200, "h": 30, "win": 0, "showing": true},
		{"role": "button", "name": "Sign in", "x": 784, "y": 520, "w": 352, "h": 40, "win": 0, "showing": true}`)
	if res := env.call(t, `{}`); len(res.Images) != 1 {
		t.Errorf("username-only: got %d images, want 1", len(res.Images))
	}

	// SHOWING=false password (closed popup node): captures.
	resetGroundSnapshots()
	env = groundX11Env(t)
	env.helper = scapTree(`{"role": "password text", "name": "Password", "x": 784, "y": 464, "w": 352, "h": 40, "win": 0, "showing": false}`)
	if res := env.call(t, `{}`); len(res.Images) != 1 {
		t.Errorf("hidden password: got %d images, want 1", len(res.Images))
	}
}
