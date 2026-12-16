package tools

// Sensitive-capture slice 2 (contract r60 D4-D5, seam S2): helper
// completeness counters, tuple label, reconciliation. "ok" only
// when (every-window, complete-reconciled, known-unlocked); any
// incompleteness or unreconciled window caps at "partial"; a
// no-extents sensitive node refuses unless SHOWING=false or its
// window is proven minimized. Sessions stated per case:
// groundX11Env = X11, groundWaylandEnv(t, "KDE") = Plasma,
// ("GNOME") = NonPlasma.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// scap2Complete is the D5 presence-required field set, all clean.
const scap2Complete = `"walk_incomplete": 0, "depth_pruned": 0, "no_extents": 0, "no_extents_sensitive": [], "no_extents_truncated_editable": 0`

// scap2Tree builds a one-window tree (Firefox 1920x993 at 0,0,
// innocent title) with the given elements and extra top-level
// fields ("" = no D5 fields at all).
func scap2Tree(elements, extra string) string {
	if extra != "" {
		extra = ", " + extra
	}
	return `{"windows": [
		{"title": "Welcome — Mozilla Firefox", "app": "Firefox", "role": "frame", "focused": true, "x": 0, "y": 0, "w": 1920, "h": 993}],
	"elements": [` + elements + `],
	"focused_window": {"title": "Welcome — Mozilla Firefox", "app": "Firefox"},
	"walked_nodes": 50` + extra + `}`
}

const scap2KWinFirefox = `{"kwin_windows": [
	{"cls": "firefox-esr", "active": true, "minimized": false, "fg": [0, 0, 1920, 993], "cg": [0, 0, 1920, 993], "sens": ""}]}`

// kwinReconciledJSON matches the default fixture tree exactly
// (Firefox 1920x1080 + Kate 800x600, zero offsets) so the D4
// bijection holds.
func kwinReconciledJSON() string {
	return `{"kwin_windows": [
		{"cls": "firefox-esr", "active": true, "minimized": false, "fg": [0, 0, 1920, 1080], "cg": [0, 0, 1920, 1080], "sens": ""},
		{"cls": "kate", "active": false, "minimized": false, "fg": [0, 0, 800, 600], "cg": [0, 0, 800, 600], "sens": ""}]}`
}

func scap2Plasma(t *testing.T, tree, kwin string) *fakeGroundEnv {
	t.Helper()
	resetGroundSnapshots()
	env := groundWaylandEnv(t, "KDE")
	env.kwinOK = true
	env.kwin = kwin
	env.helper = tree
	return env
}

func scap2Label(t *testing.T, env *fakeGroundEnv, args, want string) {
	t.Helper()
	res := env.call(t, args)
	if got := groundSensitiveCheck(t, res); got != want {
		t.Errorf("sensitive_check = %q, want %q", got, want)
	}
	if env.captures != 1 {
		t.Errorf("captures = %d, want 1 (label case must proceed)", env.captures)
	}
}

func TestGroundLabelCompleteReconciledOK(t *testing.T) {
	// Plasma: complete tree + KWin bijection + known-unlocked.
	env := scap2Plasma(t, scap2Tree(scapUsername, scap2Complete), scap2KWinFirefox)
	scap2Label(t, env, `{}`, "ok")

	// SHOWING-unknown clean reconciled tree still ok (D5.6).
	env = scap2Plasma(t, scap2Tree(
		`{"role": "entry", "name": "Search", "x": 784, "y": 383, "w": 352, "h": 40, "win": 0}`,
		scap2Complete), scap2KWinFirefox)
	scap2Label(t, env, `{}`, "ok")

	// Empty desktop: no windows anywhere reconciles (Plasma).
	env = scap2Plasma(t,
		`{"windows": [], "elements": [], "focused_window": null, "walked_nodes": 0, `+scap2Complete+`}`,
		`{"kwin_windows": []}`)
	scap2Label(t, env, `{}`, "ok")

	// X11: xdotool titles exactly the AT-SPI titles.
	resetGroundSnapshots()
	xenv := groundX11Env(t)
	xenv.helper = scap2Tree(scapUsername, scap2Complete)
	xenv.tool.shot.windowTitles = func(ctx context.Context) ([]string, error) {
		return []string{"Welcome — Mozilla Firefox"}, nil
	}
	scap2Label(t, xenv, `{}`, "ok")

	// NonPlasma never reconciles: partial even when complete.
	resetGroundSnapshots()
	nenv := groundWaylandEnv(t, "GNOME")
	nenv.helper = scap2Tree(scapUsername, scap2Complete)
	scap2Label(t, nenv, `{}`, "partial")
}

func TestGroundLabelIncompletePartial(t *testing.T) {
	truncEditable := `{"role": "entry", "name": "` + strings.Repeat("a", 256) +
		`", "x": 784, "y": 383, "w": 352, "h": 40, "win": 0, "showing": true, "name_truncated": true}`
	cases := map[string]string{
		"walk truncated": scap2Tree(scapUsername, scap2Complete+`, "truncated": true`),
		"walk incomplete": scap2Tree(scapUsername,
			strings.Replace(scap2Complete, `"walk_incomplete": 0`, `"walk_incomplete": 1`, 1)),
		"depth pruned": scap2Tree(scapUsername,
			strings.Replace(scap2Complete, `"depth_pruned": 0`, `"depth_pruned": 2`, 1)),
		"no-extents truncated editable": scap2Tree(scapUsername,
			strings.Replace(scap2Complete, `"no_extents_truncated_editable": 0`, `"no_extents_truncated_editable": 1`, 1)),
		"absent D5 fields": scap2Tree(scapUsername, ""),
		"absent one field": scap2Tree(scapUsername,
			`"walk_incomplete": 0, "depth_pruned": 0, "no_extents": 0, "no_extents_sensitive": []`),
		"truncated editable name": scap2Tree(truncEditable, scap2Complete),
		"unplaced element": scap2Tree(
			`{"role": "entry", "name": "Search", "x": 784, "y": 383, "w": 352, "h": 40, "showing": true}`,
			scap2Complete),
		"win out of range": scap2Tree(
			`{"role": "entry", "name": "Search", "x": 784, "y": 383, "w": 352, "h": 40, "win": 7, "showing": true}`,
			scap2Complete),
		"window truncated": strings.Replace(
			scap2Tree(scapUsername, scap2Complete),
			`"w": 1920, "h": 993}`, `"w": 1920, "h": 993, "truncated": true}`, 1),
	}
	for name, tree := range cases {
		t.Run(name, func(t *testing.T) {
			env := scap2Plasma(t, tree, scap2KWinFirefox)
			scap2Label(t, env, `{}`, "partial")
		})
	}
	// Lock state unknown caps partial (tuple lock component).
	env := scap2Plasma(t, scap2Tree(scapUsername, scap2Complete), scap2KWinFirefox)
	env.tool.shot.screenLocked = func(ctx context.Context) (bool, bool) { return false, false }
	scap2Label(t, env, `{}`, "partial")
}

func TestGroundLabelReconciliationPartial(t *testing.T) {
	// Kate-shaped: KWin window with no AT-SPI counterpart.
	env := scap2Plasma(t, scap2Tree(scapUsername, scap2Complete), kwinFirefoxJSON())
	scap2Label(t, env, `{}`, "partial")

	// Ambiguous: two same class+size windows on both sides,
	// counts equal but no unique pairing.
	twoWin := `{"windows": [
		{"title": "Welcome — Mozilla Firefox", "app": "Firefox", "role": "frame", "focused": true, "x": 0, "y": 0, "w": 1920, "h": 993},
		{"title": "Other — Mozilla Firefox", "app": "Firefox", "role": "frame", "focused": false, "x": 0, "y": 0, "w": 1920, "h": 993}],
	"elements": [` + scapUsername + `],
	"focused_window": {"title": "Welcome — Mozilla Firefox", "app": "Firefox"},
	"walked_nodes": 50, ` + scap2Complete + `}`
	twoKWin := `{"kwin_windows": [
		{"cls": "firefox-esr", "active": true, "minimized": false, "fg": [0, 0, 1920, 993], "cg": [0, 0, 1920, 993]},
		{"cls": "firefox-esr", "active": false, "minimized": false, "fg": [0, 0, 1920, 993], "cg": [0, 0, 1920, 993]}]}`
	env = scap2Plasma(t, twoWin, twoKWin)
	scap2Label(t, env, `{}`, "partial")

	// Zero-size KWin geometry can never reconcile.
	env = scap2Plasma(t, scap2Tree(scapUsername, scap2Complete),
		`{"kwin_windows": [{"cls": "firefox-esr", "active": true, "minimized": false, "fg": [0, 0, 0, 0], "cg": [0, 0, 0, 0]}]}`)
	scap2Label(t, env, `{}`, "partial")

	// X11 legs: duplicate titles, mismatch, empty AT-SPI title,
	// title at the 200-char helper cap.
	x11 := func(t *testing.T, tree string, titles []string) {
		t.Helper()
		resetGroundSnapshots()
		env := groundX11Env(t)
		env.helper = tree
		env.tool.shot.windowTitles = func(ctx context.Context) ([]string, error) {
			return titles, nil
		}
		scap2Label(t, env, `{}`, "partial")
	}
	x11(t, scap2Tree(scapUsername, scap2Complete),
		[]string{"Welcome — Mozilla Firefox", "Welcome — Mozilla Firefox"})
	x11(t, scap2Tree(scapUsername, scap2Complete), []string{"Firefox"})
	emptyTitle := strings.Replace(scap2Tree(scapUsername, scap2Complete),
		`"title": "Welcome — Mozilla Firefox", "app"`, `"title": "", "app"`, 1)
	x11(t, emptyTitle, []string{})
	longTitle := strings.Replace(scap2Tree(scapUsername, scap2Complete),
		"Welcome — Mozilla Firefox", strings.Repeat("t", 200), -1)
	x11(t, longTitle, []string{strings.Repeat("t", 200)})
}

func TestGroundNoExtentsSensitive(t *testing.T) {
	withSensitive := func(entry string) string {
		return scap2Tree(scapUsername, strings.Replace(scap2Complete,
			`"no_extents_sensitive": []`, `"no_extents_sensitive": [`+entry+`]`, 1))
	}
	// SHOWING unknown, valid window, full-screen: refuse.
	resetGroundSnapshots()
	env := groundX11Env(t)
	env.helper = withSensitive(`{"category": "sign-in form", "win": 0}`)
	scapDenied(t, env, `{}`, "sign-in form")

	// Region never excludes a box-less node.
	resetGroundSnapshots()
	env = groundX11Env(t)
	env.helper = withSensitive(`{"category": "sign-in form", "win": 0, "showing": true}`)
	scapDenied(t, env, `{"region": {"x": 0, "y": 0, "width": 100, "height": 100}}`, "sign-in form")

	// Invalid window: refuse. OTP category carried through.
	resetGroundSnapshots()
	env = groundX11Env(t)
	env.helper = withSensitive(`{"category": "one-time-code / second-factor dialog", "win": 9, "showing": true}`)
	scapDenied(t, env, `{}`, "one-time-code / second-factor dialog")

	// Hit + incompleteness still refuses, never partial-proceeds.
	resetGroundSnapshots()
	env = groundX11Env(t)
	env.helper = strings.Replace(withSensitive(`{"category": "sign-in form", "win": 0, "showing": true}`),
		`"walk_incomplete": 0`, `"walk_incomplete": 3`, 1)
	scapDenied(t, env, `{}`, "sign-in form")

	// SHOWING=false (closed popup): proceeds, capped partial.
	env = scap2Plasma(t, withSensitive(`{"category": "sign-in form", "win": 0, "showing": false}`),
		scap2KWinFirefox)
	scap2Label(t, env, `{}`, "partial")

	// Proven-minimized window (unique KWin match): proceeds.
	env = scap2Plasma(t, withSensitive(`{"category": "sign-in form", "win": 0, "showing": true}`),
		`{"kwin_windows": [{"cls": "firefox-esr", "active": false, "minimized": true, "fg": [0, 0, 1920, 993], "cg": [0, 0, 1920, 993]}]}`)
	scap2Label(t, env, `{}`, "partial")
}

func TestGroundLongOTPNamePast60(t *testing.T) {
	// OTP marker past char 60 (visible only under the 256 cap):
	// ground refuses; input's classifier refuses the same name.
	longOTP := strings.Repeat("please enter the code from your app ", 2) + "verification code"
	resetGroundSnapshots()
	env := groundX11Env(t)
	env.helper = scap2Tree(`{"role": "entry", "name": "`+longOTP+
		`", "x": 784, "y": 464, "w": 352, "h": 40, "win": 0, "showing": true}`, scap2Complete)
	scapDenied(t, env, `{}`, "one-time-code / second-factor dialog")

	win := 0
	cat, _ := FindSensitiveContent([]atspiElement{
		{Role: "entry", Name: longOTP, Win: &win},
	})
	if cat != "one-time-code / second-factor dialog" {
		t.Errorf("FindSensitiveContent long OTP = %q, want one-time-code category", cat)
	}

	// Innocent long name proceeds (ground + classifier).
	longInnocent := strings.Repeat("search the catalogue for ", 4) + "shoes"
	resetGroundSnapshots()
	env = groundX11Env(t)
	env.helper = scap2Tree(`{"role": "entry", "name": "`+longInnocent+
		`", "x": 784, "y": 464, "w": 352, "h": 40, "win": 0, "showing": true}`, scap2Complete)
	if res := env.call(t, `{}`); len(res.Images) != 1 {
		t.Errorf("innocent long name: got %d images, want 1", len(res.Images))
	}
	if cat, _ := FindSensitiveContent([]atspiElement{
		{Role: "entry", Name: longInnocent, Win: &win},
	}); cat != "" {
		t.Errorf("FindSensitiveContent innocent long name = %q, want \"\"", cat)
	}
}

func TestInputLongNameNormalisation(t *testing.T) {
	// Snapshot names are capped at 60 runes (59 + ellipsis); fresh
	// raw-view names now reach 256 chars. Role+name comparisons
	// must normalise both sides through the summary cap.
	full := strings.Repeat("a", 100)
	capped := strings.Repeat("a", 59) + "…"
	win := 0
	target := atspiElement{Role: "push button", Name: capped, X: 910, Y: 378, W: 100, H: 50, Win: &win}
	fresh := atspiElement{Role: "push button", Name: full, X: 910, Y: 378, W: 100, H: 50, Win: &win}
	if !sameElement(fresh, target) {
		t.Errorf("sameElement(full, capped) = false, want true")
	}
	if !hasSameBox([]atspiElement{fresh}, target) {
		t.Errorf("hasSameBox([full], capped) = false, want true")
	}
	if _, ok := findTarget([]atspiElement{fresh}, target, cursorPos{X: 960, Y: 403}); !ok {
		t.Errorf("findTarget(full vs capped) not found, want found")
	}
	// A genuinely different long name still differs.
	other := fresh
	other.Name = strings.Repeat("b", 100)
	if sameElement(other, target) {
		t.Errorf("sameElement(other, capped) = true, want false")
	}

	// Ground→click revalidation with a >60-rune element name:
	// snapshot holds the capped name, fresh tree the full name.
	resetGroundSnapshots()
	groundSnapshots.register("g-long", 0, time.Now(), []groundElement{
		{ID: 1, Role: "push button", Name: capped, Centre: groundPoint{X: 960, Y: 403}},
	}, nil)
	env := newFakeInputEnv(t)
	env.kwinWindows = firefoxKWinWindow(0)
	env.tree = `{"windows": [
		{"title": "Welcome — Mozilla Firefox", "app": "Firefox", "role": "frame", "focused": true, "x": 0, "y": 0, "w": 1920, "h": 1080}],
	"elements": [
		{"role": "push button", "name": "` + full + `", "x": 910, "y": 378, "w": 100, "h": 50, "win": 0, "showing": true}],
	"focused_window": {"title": "Welcome — Mozilla Firefox", "app": "Firefox"},
	"walked_nodes": 5}`
	res := env.call(t, `{"op": "click", "snapshot_id": "g-long", "element_id": 1}`)
	if s := parseInputSummary(t, res); !s.Reached {
		t.Errorf("long-name click summary = %+v, want reached", s)
	}
}

// stubAtspiS2Source: window with a no-extents password node, a
// 300-char entry name, and a deep chain for depth pruning.
const stubAtspiS2Source = `
import os

class CoordType:
    SCREEN = 0

class StateType:
    SHOWING = 0
    FOCUSED = 1

class _Extents:
    def __init__(self, x, y, w, h):
        self.x, self.y, self.width, self.height = x, y, w, h

class _StateSet:
    def __init__(self, states):
        self._states = states
    def contains(self, st):
        return st in self._states

class _Component:
    def __init__(self, box):
        self._box = box
    def get_extents(self, _ct):
        return _Extents(*self._box)

class _Node:
    def __init__(self, name, role, box=None, children=None, showing=True, focused=False):
        self._name = name
        self._role = role
        self._box = box
        self._children = children or []
        self._showing = showing
        self._focused = focused
    def get_name(self):
        return self._name
    def get_role_name(self):
        return self._role
    def get_component_iface(self):
        if self._box is None:
            return None
        return _Component(self._box)
    def get_state_set(self):
        states = set()
        if self._showing:
            states.add(StateType.SHOWING)
        if self._focused:
            states.add(StateType.FOCUSED)
        return _StateSet(states)
    def get_child_count(self):
        return len(self._children)
    def get_child_at_index(self, i):
        return self._children[i]

def _build_tree():
    deep = _Node("deep", "label", (10, 10, 50, 20))
    for _ in range(6):
        deep = _Node("nest", "panel", (10, 10, 50, 20), children=[deep])
    password = _Node("Password", "password text", None)
    entry = _Node("e" * 300, "entry", (100, 150, 200, 30))
    window = _Node("Test Window", "frame", (0, 0, 800, 600),
                   children=[password, entry, deep], focused=True)
    app = _Node("Firefox", "application", None, children=[window])
    return _Node("desktop", "desktop", None, children=[app])

_DESKTOP = _build_tree()

class Atspi:
    CoordType = CoordType
    StateType = StateType
    @staticmethod
    def init():
        pass
    @staticmethod
    def get_desktop_count():
        return 1
    @staticmethod
    def get_desktop(d):
        return _DESKTOP
`

func TestRealAtspiHelperCompletenessSignals(t *testing.T) {
	stubDir := writeStubGi(t, t.TempDir(), stubAtspiS2Source)
	// MAX_DEPTH=2 prunes the deep chain.
	stdout, stderr, err := runRealHelper(t, atspiHelperSource, []string{"2", "1000"}, stubDir, nil)
	if err != nil {
		t.Fatalf("helper failed: %v (stderr: %s)", err, stderr)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("helper stdout does not parse: %v", err)
	}
	for _, field := range []string{"walk_incomplete", "depth_pruned", "no_extents",
		"no_extents_sensitive", "no_extents_truncated_editable"} {
		if _, ok := out[field]; !ok {
			t.Errorf("helper output missing %q (presence-required D5 field)", field)
		}
	}
	if got, _ := out["depth_pruned"].(float64); got < 1 {
		t.Errorf("depth_pruned = %v, want >= 1", out["depth_pruned"])
	}
	if got, _ := out["no_extents"].(float64); got < 1 {
		t.Errorf("no_extents = %v, want >= 1 (password node)", out["no_extents"])
	}
	sens, _ := out["no_extents_sensitive"].([]any)
	if len(sens) != 1 {
		t.Fatalf("no_extents_sensitive = %v, want one sign-in entry", out["no_extents_sensitive"])
	}
	entry, _ := sens[0].(map[string]any)
	if entry["category"] != "sign-in form" || entry["win"] != float64(0) {
		t.Errorf("no_extents_sensitive[0] = %v, want sign-in form win 0", entry)
	}
	if _, leaked := entry["name"]; leaked {
		t.Errorf("no_extents_sensitive leaks a name: %v", entry)
	}
	// Entry name capped at 256 chars with name_truncated set.
	els, _ := out["elements"].([]any)
	found := false
	for _, raw := range els {
		el, _ := raw.(map[string]any)
		if el["role"] == "entry" {
			found = true
			if name, _ := el["name"].(string); len(name) != 256 {
				t.Errorf("entry name len = %d, want 256-char cap", len(name))
			}
			if el["name_truncated"] != true {
				t.Errorf("entry name_truncated = %v, want true", el["name_truncated"])
			}
		}
	}
	if !found {
		t.Errorf("no entry element in helper output: %v", out["elements"])
	}
}
