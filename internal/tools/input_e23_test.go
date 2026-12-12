// Tests for M-E2 (scroll + drag) and M-E3 (key chords) on the
// input tool. Same fake desktop as input_test.go: no real
// ydotool/KWin/AT-SPI runs here. Live proof is M-E4, owner-present.
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func wheelCalls(e *fakeInputEnv) []fakeYdotoolCall {
	var out []fakeYdotoolCall
	for _, c := range e.ydotoolCalls {
		if len(c.args) > 1 && c.args[0] == "mousemove" && c.args[1] == "--wheel" {
			out = append(out, c)
		}
	}
	return out
}

func TestInputScrollByCoordinates(t *testing.T) {
	resetGroundSnapshots()
	registerFreshGrounding()
	env := newFakeInputEnv(t)
	res := env.call(t, `{"op": "scroll", "x": 500, "y": 300, "delta_y": 5}`)
	s := parseInputSummary(t, res)
	if s.Op != "scroll" || !s.Reached || s.DeltaY != 5 || s.DeltaX != 0 {
		t.Errorf("summary = %+v, want scroll reached delta_y=5", s)
	}
	if s.Final == nil || *s.Final != (cursorPos{X: 500, Y: 300}) {
		t.Errorf("final = %+v, want cursor moved to the scroll target {500 300}", s.Final)
	}
	w := wheelCalls(env)
	if len(w) != 1 || fmt.Sprint(w[0].args) != fmt.Sprint([]string{"mousemove", "--wheel", "-x", "0", "-y", "5"}) {
		t.Errorf("wheel calls = %v, want one mousemove --wheel -x 0 -y 5", w)
	}
	// Horizontal + up in one call.
	env.advance()
	env.call(t, `{"op": "scroll", "x": 500, "y": 300, "delta_x": -2, "delta_y": -3}`)
	w = wheelCalls(env)
	if len(w) != 2 || fmt.Sprint(w[1].args) != fmt.Sprint([]string{"mousemove", "--wheel", "-x", "-2", "-y", "-3"}) {
		t.Errorf("second wheel call = %v, want -x -2 -y -3", w)
	}
}

func TestInputScrollBySnapshotAndStaleRefused(t *testing.T) {
	resetGroundSnapshots()
	registerSignInSnapshot()
	env := newFakeInputEnv(t)
	env.kwinWindows = firefoxKWinWindow(0)
	env.tree = treeWithButtonJSON(910, 378, 100, 50)
	res := env.call(t, `{"op": "scroll", "snapshot_id": "g-test-1", "element_id": 1, "delta_y": 3}`)
	s := parseInputSummary(t, res)
	if !s.Reached || s.Target == nil || *s.Target != (cursorPos{X: 960, Y: 403}) {
		t.Errorf("summary = %+v, want scroll at the element centre (960, 403)", s)
	}
	if s.Element == nil || s.Element.SnapshotID != "g-test-1" {
		t.Errorf("element = %+v, want the snapshot binding", s.Element)
	}
	// Stale snapshot: refused before any desktop touch.
	resetGroundSnapshots()
	groundSnapshots.register("g-old", 0, time.Now().Add(-61*time.Second), []groundElement{
		{ID: 1, Centre: groundPoint{X: 960, Y: 403}},
	}, nil)
	env.advance()
	before := len(env.ydotoolCalls)
	err := env.callErr(t, `{"op": "scroll", "snapshot_id": "g-old", "element_id": 1, "delta_y": 3}`)
	if !strings.Contains(err.Error(), "old") {
		t.Errorf("stale scroll err = %v, want the age refusal", err)
	}
	if len(env.ydotoolCalls) != before {
		t.Errorf("stale scroll touched the desktop: %d new ydotool calls", len(env.ydotoolCalls)-before)
	}
}

func TestInputScrollValidation(t *testing.T) {
	resetGroundSnapshots() // no grounding: coordinate scroll must refuse
	env := newFakeInputEnv(t)
	cases := map[string]string{
		`{"op": "scroll", "x": 1, "y": 1}`:                                                    "delta",
		`{"op": "scroll", "x": 1, "y": 1, "delta_y": 0}`:                                      "delta",
		`{"op": "scroll", "x": 1, "y": 1, "delta_y": 21}`:                                     "at most",
		`{"op": "scroll", "x": 1, "y": 1, "delta_x": -21}`:                                    "at most",
		`{"op": "scroll", "delta_y": 3}`:                                                      "snapshot_id",
		`{"op": "scroll", "x": 1, "delta_y": 3}`:                                              "both x and y",
		`{"op": "scroll", "x": 500, "y": 300, "delta_y": 3}`:                                  "ground",
		`{"op": "scroll", "snapshot_id": "g", "delta_y": 3}`:                                  "both snapshot_id and element_id",
		`{"op": "scroll", "x": 1, "y": 1, "snapshot_id": "g", "element_id": 1, "delta_y": 3}`: "not both",
	}
	for args, want := range cases {
		err := env.callErr(t, args)
		if !strings.Contains(err.Error(), want) {
			t.Errorf("ExecuteResult(%s) err = %v, want substring %q", args, err, want)
		}
		env.advance()
	}
	if len(env.ydotoolCalls) != 0 {
		t.Errorf("got %d ydotool calls, want 0 (all refused in validation)", len(env.ydotoolCalls))
	}
}

func TestInputScrollSensitiveRefused(t *testing.T) {
	resetGroundSnapshots()
	registerFreshGrounding()
	env := newFakeInputEnv(t)
	env.tree = sensitiveInputTreeJSON()
	env.kwinWindows = []kwinWindow{
		{Class: "keepassxc", FG: [4]int{100, 129, 800, 600}, CG: [4]int{100, 129, 800, 600}},
	}
	// Inside the corrected sensitive box: refused, no wheel, no move.
	err := env.callErr(t, `{"op": "scroll", "x": 500, "y": 200, "delta_y": 3}`)
	if !strings.Contains(err.Error(), "inside a password manager") {
		t.Errorf("err = %v, want the inside-a-sensitive-window refusal", err)
	}
	if len(env.ydotoolCalls) != 0 {
		t.Errorf("got %d ydotool calls, want 0", len(env.ydotoolCalls))
	}
	// Outside it: allowed (precise-box rule, same as click).
	env.advance()
	env.call(t, `{"op": "scroll", "x": 500, "y": 110, "delta_y": 3}`)
	if len(wheelCalls(env)) != 1 {
		t.Errorf("scroll outside the sensitive box: %d wheel calls, want 1", len(wheelCalls(env)))
	}
}

func TestInputDragByCoordinates(t *testing.T) {
	resetGroundSnapshots()
	registerFreshGrounding()
	env := newFakeInputEnv(t)
	res := env.call(t, `{"op": "drag", "from_x": 200, "from_y": 200, "to_x": 600, "to_y": 400, "steps": 4, "duration_ms": 0}`)
	s := parseInputSummary(t, res)
	if s.Op != "drag" || !s.Reached || s.Steps != 4 || s.Button != "left" {
		t.Errorf("summary = %+v, want drag left steps=4 reached", s)
	}
	if s.From == nil || *s.From != (cursorPos{X: 200, Y: 200}) || s.To == nil || *s.To != (cursorPos{X: 600, Y: 400}) {
		t.Errorf("from/to = %+v/%+v, want {200 200}->{600 400}", s.From, s.To)
	}
	if s.Final == nil || *s.Final != (cursorPos{X: 600, Y: 400}) {
		t.Errorf("final = %+v, want {600 400}", s.Final)
	}
	// Press (0x40) ... interpolated moves ... release (0x80), in order.
	var seq []string
	for _, c := range env.ydotoolCalls {
		if len(c.args) > 0 && c.args[0] == "click" {
			seq = append(seq, c.args[len(c.args)-1])
		}
	}
	if fmt.Sprint(seq) != fmt.Sprint([]string{"0x40", "0x80"}) {
		t.Errorf("button sequence = %v, want [0x40 0x80] (down then up)", seq)
	}
	// The drag moves happen between press and release.
	downAt, upAt := -1, -1
	for i, c := range env.ydotoolCalls {
		if len(c.args) > 0 && c.args[0] == "click" && c.args[len(c.args)-1] == "0x40" {
			downAt = i
		}
		if len(c.args) > 0 && c.args[0] == "click" && c.args[len(c.args)-1] == "0x80" {
			upAt = i
		}
	}
	movesBetween := 0
	for i := downAt + 1; i < upAt; i++ {
		if env.ydotoolCalls[i].args[0] == "mousemove" {
			movesBetween++
		}
	}
	if movesBetween < 4 {
		t.Errorf("got %d moves between press and release, want at least the 4 drag steps", movesBetween)
	}
}

func TestInputDragBySnapshot(t *testing.T) {
	resetGroundSnapshots()
	groundSnapshots.register("g-drag", 0, time.Now(), []groundElement{
		{ID: 1, Centre: groundPoint{X: 300, Y: 300}},
		{ID: 2, Centre: groundPoint{X: 900, Y: 500}},
	}, nil)
	env := newFakeInputEnv(t)
	res := env.call(t, `{"op": "drag", "snapshot_id": "g-drag", "element_id": 1, "to_snapshot_id": "g-drag", "to_element_id": 2}`)
	s := parseInputSummary(t, res)
	if !s.Reached || s.From == nil || *s.From != (cursorPos{X: 300, Y: 300}) || s.To == nil || *s.To != (cursorPos{X: 900, Y: 500}) {
		t.Errorf("summary = %+v, want drag {300 300}->{900 500} reached", s)
	}
	// Stale to-snapshot refuses before touching the desktop.
	resetGroundSnapshots()
	groundSnapshots.register("g-old", 0, time.Now().Add(-61*time.Second), []groundElement{
		{ID: 1, Centre: groundPoint{X: 300, Y: 300}},
	}, nil)
	env.advance()
	before := len(env.ydotoolCalls)
	err := env.callErr(t, `{"op": "drag", "snapshot_id": "g-old", "element_id": 1, "to_snapshot_id": "g-old", "to_element_id": 1}`)
	if !strings.Contains(err.Error(), "old") {
		t.Errorf("stale drag err = %v, want the age refusal", err)
	}
	if len(env.ydotoolCalls) != before {
		t.Errorf("stale drag touched the desktop")
	}
}

func TestInputDragValidation(t *testing.T) {
	resetGroundSnapshots()
	env := newFakeInputEnv(t)
	cases := map[string]string{
		`{"op": "drag", "to_x": 1, "to_y": 1}`:                                                  "from",
		`{"op": "drag", "from_x": 1, "from_y": 1}`:                                              "to",
		`{"op": "drag", "from_x": 1, "from_y": 1, "to_x": 2, "to_y": 2, "steps": 51}`:           "steps",
		`{"op": "drag", "from_x": 1, "from_y": 1, "to_x": 2, "to_y": 2, "steps": 0}`:            "steps",
		`{"op": "drag", "from_x": 1, "from_y": 1, "to_x": 2, "to_y": 2, "duration_ms": 5001}`:   "duration_ms",
		`{"op": "drag", "from_x": 1, "from_y": 1, "to_x": 2, "to_y": 2, "duration_ms": -1}`:     "duration_ms",
		`{"op": "drag", "from_x": 1, "from_y": 1, "to_x": 2, "to_y": 2, "button": "side"}`:      "button must be",
		`{"op": "drag", "from_x": 500, "from_y": 300, "to_x": 600, "to_y": 400}`:                "ground",
		`{"op": "drag", "snapshot_id": "g", "from_x": 1, "from_y": 1, "to_x": 2, "to_y": 2}`:    "not both",
		`{"op": "drag", "from_x": 1, "from_y": 1, "to_snapshot_id": "g", "to_x": 2, "to_y": 2}`: "not both",
	}
	for args, want := range cases {
		err := env.callErr(t, args)
		if !strings.Contains(err.Error(), want) {
			t.Errorf("ExecuteResult(%s) err = %v, want substring %q", args, err, want)
		}
		env.advance()
	}
	if len(env.ydotoolCalls) != 0 {
		t.Errorf("got %d ydotool calls, want 0", len(env.ydotoolCalls))
	}
}

// dragFailEnv wraps the fake ydotool so a hook can fail calls
// after the button press.
func wrapYdotool(env *fakeInputEnv, hook func(ctx context.Context, args []string) error) {
	orig := env.tool.ydotool
	env.tool.ydotool = func(ctx context.Context, stdin string, args ...string) (string, error) {
		if err := hook(ctx, args); err != nil {
			env.ydotoolCalls = append(env.ydotoolCalls, fakeYdotoolCall{stdin: stdin, args: append([]string{}, args...)})
			return "", err
		}
		return orig(ctx, stdin, args...)
	}
}

func lastButtonCode(env *fakeInputEnv) string {
	last := ""
	for _, c := range env.ydotoolCalls {
		if len(c.args) > 0 && c.args[0] == "click" {
			last = c.args[len(c.args)-1]
		}
	}
	return last
}

func TestInputDragReleasesOnMoveFailure(t *testing.T) {
	resetGroundSnapshots()
	registerFreshGrounding()
	env := newFakeInputEnv(t)
	down := false
	wrapYdotool(env, func(ctx context.Context, args []string) error {
		if len(args) > 0 && args[0] == "click" && args[len(args)-1] == "0x40" {
			down = true
			return nil
		}
		if down && len(args) > 0 && args[0] == "mousemove" {
			return errors.New("fake mousemove failure mid-drag")
		}
		return nil
	})
	err := env.callErr(t, `{"op": "drag", "from_x": 200, "from_y": 200, "to_x": 600, "to_y": 400}`)
	if !strings.Contains(err.Error(), "released") {
		t.Errorf("err = %v, want it to state the button was released", err)
	}
	if got := lastButtonCode(env); got != "0x80" {
		t.Errorf("last button code = %q, want 0x80 (release after failure)", got)
	}
}

func TestInputDragReleasesOnCancel(t *testing.T) {
	resetGroundSnapshots()
	registerFreshGrounding()
	env := newFakeInputEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	down := false
	wrapYdotool(env, func(c context.Context, args []string) error {
		if len(args) > 0 && args[0] == "click" && args[len(args)-1] == "0x40" {
			down = true
			return nil
		}
		if c.Err() != nil {
			return c.Err()
		}
		return nil
	})
	env.tool.sleep = func(c context.Context, d time.Duration) error {
		if down {
			cancel()
		}
		return c.Err()
	}
	_, err := env.tool.ExecuteResult(ctx, json.RawMessage(`{"op": "drag", "from_x": 200, "from_y": 200, "to_x": 600, "to_y": 400, "duration_ms": 1000}`))
	if err == nil {
		t.Fatalf("cancelled drag = nil error, want a failure")
	}
	if !strings.Contains(err.Error(), "cancelled") {
		t.Errorf("err = %v, want the cancelled-drag wording", err)
	}
	if got := lastButtonCode(env); got != "0x80" {
		t.Errorf("last button code = %q, want 0x80 (release despite cancellation)", got)
	}
	// The cancel path runs on the detached context: Escape was
	// sent while held and the cursor returned to the start
	// instead of dropping at the cancel point.
	if escapeKeyIndex(env) < 0 {
		t.Errorf("cancelled drag sent no Escape cancel")
	}
	if env.cursor != (cursorPos{X: 200, Y: 200}) {
		t.Errorf("cursor = %+v, want returned to the drag start {200 200}", env.cursor)
	}
}

// F4: the default sleep is ctx-interruptible — a cancel during
// a long drag-step sleep returns at once with ctx.Err(), and a
// short sleep still completes normally.
func TestInputSleepCtxInterruptible(t *testing.T) {
	tool := newInputTool()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- tool.sleep(ctx, time.Hour) }()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("interrupted sleep err = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("sleep did not return within 2 s of cancellation")
	}
	if err := tool.sleep(context.Background(), time.Millisecond); err != nil {
		t.Errorf("short sleep err = %v, want nil", err)
	}
	if err := tool.sleep(ctx, 0); !errors.Is(err, context.Canceled) {
		t.Errorf("zero sleep on cancelled ctx err = %v, want context.Canceled", err)
	}
}

func TestInputDragStuckStillReleases(t *testing.T) {
	resetGroundSnapshots()
	registerFreshGrounding()
	env := newFakeInputEnv(t)
	down := false
	orig := env.tool.ydotool
	env.tool.ydotool = func(ctx context.Context, stdin string, args ...string) (string, error) {
		if len(args) > 0 && args[0] == "click" && args[len(args)-1] == "0x40" {
			down = true
		}
		if down && len(args) > 0 && args[0] == "mousemove" {
			// Record but never move: the cursor is stuck with
			// the button held.
			env.ydotoolCalls = append(env.ydotoolCalls, fakeYdotoolCall{stdin: stdin, args: append([]string{}, args...)})
			return "", nil
		}
		return orig(ctx, stdin, args...)
	}
	err := env.callErr(t, `{"op": "drag", "from_x": 200, "from_y": 200, "to_x": 600, "to_y": 400}`)
	if !strings.Contains(err.Error(), "released") {
		t.Errorf("err = %v, want it to state the button was released", err)
	}
	if got := lastButtonCode(env); got != "0x80" {
		t.Errorf("last button code = %q, want 0x80", got)
	}
}

func TestInputDragSensitivePathRefused(t *testing.T) {
	resetGroundSnapshots()
	registerFreshGrounding()
	env := newFakeInputEnv(t)
	env.tree = sensitiveInputTreeJSON()
	env.kwinWindows = []kwinWindow{
		{Class: "keepassxc", FG: [4]int{100, 129, 800, 600}, CG: [4]int{100, 129, 800, 600}},
	}
	// Both endpoints outside the corrected box (100,129)-(900,729),
	// but the straight path crosses it.
	err := env.callErr(t, `{"op": "drag", "from_x": 50, "from_y": 400, "to_x": 1500, "to_y": 400}`)
	if !strings.Contains(err.Error(), "password manager") {
		t.Errorf("err = %v, want the sensitive-path refusal", err)
	}
	if len(env.ydotoolCalls) != 0 {
		t.Errorf("got %d ydotool calls, want 0 (refused before press)", len(env.ydotoolCalls))
	}
	// Endpoint inside the box refuses too.
	env.advance()
	err = env.callErr(t, `{"op": "drag", "from_x": 500, "from_y": 200, "to_x": 1500, "to_y": 400}`)
	if !strings.Contains(err.Error(), "inside a password manager") {
		t.Errorf("err = %v, want the inside refusal", err)
	}
}

func keyCalls(e *fakeInputEnv) []fakeYdotoolCall {
	var out []fakeYdotoolCall
	for _, c := range e.ydotoolCalls {
		if len(c.args) > 0 && c.args[0] == "key" {
			out = append(out, c)
		}
	}
	return out
}

func TestInputKeyChordExecutes(t *testing.T) {
	env := newFakeInputEnv(t)
	cases := []struct{ key, wantSummary, wantArgs string }{
		{"ctrl+c", "ctrl+c", "[key 29:1 46:1 46:0 29:0]"},
		{"Ctrl+Shift+T", "ctrl+shift+t", "[key 29:1 42:1 20:1 20:0 42:0 29:0]"},
		{"alt+Tab", "alt+tab", "[key 56:1 15:1 15:0 56:0]"},
		// super+d (show desktop) is the one WM-class chord
		// allowed by decision: a reversible visibility toggle —
		// it launches, closes, locks and moves nothing, and the
		// next click re-grounds anyway. The known default
		// launcher / lock / close / move-resize doors are
		// denied (table below).
		{"super+d", "super+d", "[key 125:1 32:1 32:0 125:0]"},
		{"ctrl+1", "ctrl+1", "[key 29:1 2:1 2:0 29:0]"},
		{"shift+PageDown", "shift+pagedown", "[key 42:1 109:1 109:0 42:0]"},
		// Single keys keep the exact old behaviour.
		{"Return", "return", "[key 28:1 28:0]"},
	}
	for _, c := range cases {
		res := env.call(t, `{"op": "key", "key": "`+c.key+`"}`)
		s := parseInputSummary(t, res)
		if s.Key != c.wantSummary {
			t.Errorf("key %q summary = %q, want %q", c.key, s.Key, c.wantSummary)
		}
		kc := keyCalls(env)
		if got := fmt.Sprint(kc[len(kc)-1].args); got != c.wantArgs {
			t.Errorf("key %q ydotool args = %s, want %s (mods down, base down/up, mods up reversed)", c.key, got, c.wantArgs)
		}
		env.advance()
	}
}

func TestInputKeyChordDenied(t *testing.T) {
	env := newFakeInputEnv(t)
	denied := []string{
		"ctrl+alt+delete", "alt+ctrl+del", "ctrl+alt+shift+delete", // secure-attention / superset
		"ctrl+alt+backspace",      // kill X session
		"super+l", "ctrl+super+l", // lock screen
		"alt+f4", "ctrl+alt+f4", // close window / VT switch
		"ctrl+alt+f1", "ctrl+alt+f12", // VT switch
		"ctrl+alt+t",   // spawn terminal
		"super+return", // spawn terminal (common WM binding)
		"super+enter",  // same, alias
		"ctrl+alt+escape",
		// F1 fix round: run-command / lock doors of the same
		// class as ctrl+alt+t / super+l, incl. supersets.
		"alt+f2", "alt+shift+f2", "ctrl+alt+f2", // GNOME run-command / KDE KRunner
		"ctrl+alt+l", "ctrl+alt+shift+l", // lock (GNOME/Unity family)
		// F1 WM class, decided denied: app-launch doors.
		"super+1", "super+0", "win+9", "super+shift+1", // dock launch/focus by position
		"super+e", "meta+e", // file-manager launch
		// R1 fix round 2: launcher doors of the same class.
		"super+a", "meta+a", "win+a", "ctrl+super+a", // GNOME app grid (aliases + superset)
		"alt+f1", "alt+shift+f1", // GNOME Activities / KDE Kickoff (superset; ctrl+alt+f1 is VT above)
		"ctrl+escape", "ctrl+esc", // KDE launcher (ctrl+alt+escape above is its superset)
		"ctrl+shift+escape",            // system monitor (can kill processes)
		"alt+space", "alt+shift+space", // KDE KRunner / window menu (close/move/resize entries)
		// F1 WM class, decided denied: move/resize doors — a
		// keyboard move/resize leaves the window wherever the
		// next keys drop it, ungrounded; snapshot drag is the
		// reviewed path for moving things.
		"alt+f7", "alt+f8", "ctrl+alt+f7",
	}
	for _, key := range denied {
		err := env.callErr(t, `{"op": "key", "key": "`+key+`"}`)
		if !strings.Contains(err.Error(), "denied") {
			t.Errorf("key %q err = %v, want a denied-chord refusal", key, err)
		}
		env.advance()
	}
	if len(env.ydotoolCalls) != 0 {
		t.Errorf("got %d ydotool calls, want 0 (denied before touching the desktop)", len(env.ydotoolCalls))
	}
}

func TestInputKeyChordValidation(t *testing.T) {
	env := newFakeInputEnv(t)
	cases := map[string]string{
		`{"op": "key", "key": "hyper+c"}`:                "not in the allowlist",
		`{"op": "key", "key": "ctrl+ctrl+c"}`:            "duplicate",
		`{"op": "key", "key": "ctrl"}`:                   "not in the allowlist",
		`{"op": "key", "key": "c"}`:                      "not in the allowlist",
		`{"op": "key", "key": "29"}`:                     "not in the allowlist",
		`{"op": "key", "key": "ctrl+29"}`:                "not in the allowlist",
		`{"op": "key", "key": "ctrl+c+v"}`:               "not in the allowlist",
		`{"op": "key", "key": "ctrl+"}`:                  "not in the allowlist",
		`{"op": "key", "key": "+c"}`:                     "not in the allowlist",
		`{"op": "key", "key": "ctrl+alt"}`:               "not in the allowlist",
		`{"op": "key", "key": "ctrl+shift+alt+super+c"}`: "at most",
	}
	for args, want := range cases {
		err := env.callErr(t, args)
		if !strings.Contains(err.Error(), want) {
			t.Errorf("ExecuteResult(%s) err = %v, want substring %q", args, err, want)
		}
		env.advance()
	}
	if len(env.ydotoolCalls) != 0 {
		t.Errorf("got %d ydotool calls, want 0", len(env.ydotoolCalls))
	}
}

func TestInputKeyChordSensitiveRefused(t *testing.T) {
	env := newFakeInputEnv(t)
	env.tree = sensitiveInputTreeJSON()
	err := env.callErr(t, `{"op": "key", "key": "ctrl+c"}`)
	if !strings.Contains(err.Error(), "password manager") {
		t.Errorf("err = %v, want the sensitive-window refusal (same guard as key/type)", err)
	}
	if len(env.ydotoolCalls) != 0 {
		t.Errorf("got %d ydotool calls, want 0", len(env.ydotoolCalls))
	}
}

func TestInputKeyChordReleasesOnFailure(t *testing.T) {
	env := newFakeInputEnv(t)
	calls := 0
	wrapYdotool(env, func(ctx context.Context, args []string) error {
		if len(args) > 0 && args[0] == "key" {
			calls++
			if calls == 1 {
				return errors.New("fake ydotool key failure mid-chord")
			}
		}
		return nil
	})
	err := env.callErr(t, `{"op": "key", "key": "ctrl+shift+t"}`)
	if !strings.Contains(err.Error(), "released") {
		t.Errorf("err = %v, want it to state the keys were released", err)
	}
	kc := keyCalls(env)
	if len(kc) != 2 {
		t.Fatalf("got %d key calls, want 2 (chord + release)", len(kc))
	}
	if got := fmt.Sprint(kc[1].args); got != "[key 20:0 42:0 29:0]" {
		t.Errorf("release call = %s, want [key 20:0 42:0 29:0] (base then mods, all up)", got)
	}
}

// escapeKeyIndex returns the ydotool call index of the Escape
// cancel keystroke ([key 1:1 1:0]), or -1.
func escapeKeyIndex(env *fakeInputEnv) int {
	for i, c := range env.ydotoolCalls {
		if fmt.Sprint(c.args) == "[key 1:1 1:0]" {
			return i
		}
	}
	return -1
}

func releaseIndex(env *fakeInputEnv) int {
	idx := -1
	for i, c := range env.ydotoolCalls {
		if len(c.args) > 0 && c.args[0] == "click" && c.args[len(c.args)-1] == "0x80" {
			idx = i
		}
	}
	return idx
}

// F2: a mid-drag failure must not just release wherever the
// cursor is (that is a drop). It returns to the drag start and
// sends Escape while still held, then releases — and says so.
func TestInputDragFailureCancelsAndReturnsToOrigin(t *testing.T) {
	resetGroundSnapshots()
	registerFreshGrounding()
	env := newFakeInputEnv(t)
	down := false
	movesAfterDown := 0
	wrapYdotool(env, func(ctx context.Context, args []string) error {
		if len(args) > 0 && args[0] == "click" && args[len(args)-1] == "0x40" {
			down = true
			return nil
		}
		if down && len(args) > 0 && args[0] == "mousemove" {
			movesAfterDown++
			if movesAfterDown == 3 {
				return errors.New("fake mousemove failure mid-drag")
			}
		}
		return nil
	})
	err := env.callErr(t, `{"op": "drag", "from_x": 200, "from_y": 200, "to_x": 600, "to_y": 400, "duration_ms": 0}`)
	for _, want := range []string{"cancelled", "drag start", "button released"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want substring %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "drop may") {
		t.Errorf("err = %v, want no drop warning when cancel+return both succeeded", err)
	}
	esc, rel := escapeKeyIndex(env), releaseIndex(env)
	if esc < 0 || rel < 0 || esc > rel {
		t.Errorf("escape at %d, release at %d: want Escape sent while held, before the release", esc, rel)
	}
	if env.cursor != (cursorPos{X: 200, Y: 200}) {
		t.Errorf("cursor = %+v, want back at the drag start {200 200}", env.cursor)
	}
	if got := lastButtonCode(env); got != "0x80" {
		t.Errorf("last button code = %q, want 0x80", got)
	}
}

// F2: when the cancel cannot be carried out (return moves and
// Escape both fail), the release is a possible drop and the
// error must say exactly that, not "(button released)" as if
// safe.
func TestInputDragFailureWarnsDropMayHaveOccurred(t *testing.T) {
	resetGroundSnapshots()
	registerFreshGrounding()
	env := newFakeInputEnv(t)
	down := false
	wrapYdotool(env, func(ctx context.Context, args []string) error {
		if len(args) > 0 && args[0] == "click" && args[len(args)-1] == "0x40" {
			down = true
			return nil
		}
		if down && len(args) > 0 && (args[0] == "mousemove" || args[0] == "key") {
			return errors.New("fake transport failure while held")
		}
		return nil
	})
	err := env.callErr(t, `{"op": "drag", "from_x": 200, "from_y": 200, "to_x": 600, "to_y": 400, "duration_ms": 0}`)
	if !strings.Contains(err.Error(), "drop may have occurred") {
		t.Errorf("err = %v, want the drop-may-have-occurred warning", err)
	}
	if !strings.Contains(err.Error(), "button released") {
		t.Errorf("err = %v, want it to state the button was released", err)
	}
	if got := lastButtonCode(env); got != "0x80" {
		t.Errorf("last button code = %q, want 0x80 (release still attempted last)", got)
	}
}

// F2 press path: if the press itself failed it may still have
// landed, so the safety release at the drag start may have
// acted as a click there. No Escape is sent — with no drag
// known to exist, a stray Escape could close a dialog.
func TestInputDragPressFailureWarnsClickMayHaveLanded(t *testing.T) {
	resetGroundSnapshots()
	registerFreshGrounding()
	env := newFakeInputEnv(t)
	wrapYdotool(env, func(ctx context.Context, args []string) error {
		if len(args) > 0 && args[0] == "click" && args[len(args)-1] == "0x40" {
			return errors.New("fake press failure")
		}
		return nil
	})
	err := env.callErr(t, `{"op": "drag", "from_x": 200, "from_y": 200, "to_x": 600, "to_y": 400, "duration_ms": 0}`)
	if !strings.Contains(err.Error(), "may have acted as a click") {
		t.Errorf("err = %v, want the click-may-have-landed warning", err)
	}
	if escapeKeyIndex(env) >= 0 {
		t.Errorf("press failure sent an Escape; want release only")
	}
	if got := lastButtonCode(env); got != "0x80" {
		t.Errorf("last button code = %q, want 0x80", got)
	}
}

// F2: the to-element is re-validated at the cursor while the
// button is still held, before release. A drop target that
// moved during the drag cancels the drag (return + Escape +
// release) instead of receiving the drop at stale coordinates;
// an unmoved target still receives it.
func TestInputDragToElementRevalidatedBeforeRelease(t *testing.T) {
	resetGroundSnapshots()
	groundSnapshots.register("g-drop", 0, time.Now(), []groundElement{
		{ID: 2, Role: "button", Name: "Drop", Box: groundBox{X: 850, Y: 475, W: 100, H: 50}, Centre: groundPoint{X: 900, Y: 500}},
	}, map[int]WindowGeometry{
		2: {App: "Firefox", X: 0, Y: 0, W: 1920, H: 1080},
	})
	env := newFakeInputEnv(t)
	env.kwinWindows = firefoxKWinWindow(0)
	// The drop target moved after grounding: fresh tree has it
	// at centre (250, 625), not (900, 500).
	env.tree = `{"windows": [
		{"title": "Sign in to GitHub · GitHub — Mozilla Firefox", "app": "Firefox", "role": "frame", "focused": true, "x": 0, "y": 0, "w": 1920, "h": 1080}],
	"elements": [
		{"role": "button", "name": "Drop", "x": 200, "y": 600, "w": 100, "h": 50, "win": 0}],
	"focused_window": {"title": "Sign in to GitHub · GitHub — Mozilla Firefox", "app": "Firefox"},
	"walked_nodes": 140}`
	err := env.callErr(t, `{"op": "drag", "from_x": 200, "from_y": 200, "to_snapshot_id": "g-drop", "to_element_id": 2, "duration_ms": 0}`)
	if !strings.Contains(err.Error(), "drop target") {
		t.Errorf("err = %v, want the drop-target re-validation refusal", err)
	}
	if escapeKeyIndex(env) < 0 {
		t.Errorf("moved drop target: no Escape cancel sent while held")
	}
	if env.cursor != (cursorPos{X: 200, Y: 200}) {
		t.Errorf("cursor = %+v, want returned to the drag start {200 200}", env.cursor)
	}
	if got := lastButtonCode(env); got != "0x80" {
		t.Errorf("last button code = %q, want 0x80", got)
	}
	// Unmoved target: the drop proceeds.
	env.advance()
	env.tree = `{"windows": [
		{"title": "Sign in to GitHub · GitHub — Mozilla Firefox", "app": "Firefox", "role": "frame", "focused": true, "x": 0, "y": 0, "w": 1920, "h": 1080}],
	"elements": [
		{"role": "button", "name": "Drop", "x": 850, "y": 475, "w": 100, "h": 50, "win": 0}],
	"focused_window": {"title": "Sign in to GitHub · GitHub — Mozilla Firefox", "app": "Firefox"},
	"walked_nodes": 140}`
	res := env.call(t, `{"op": "drag", "from_x": 200, "from_y": 200, "to_snapshot_id": "g-drop", "to_element_id": 2, "duration_ms": 0}`)
	s := parseInputSummary(t, res)
	if !s.Reached || s.Final == nil || *s.Final != (cursorPos{X: 900, Y: 500}) {
		t.Errorf("summary = %+v, want drag released on the unmoved drop target {900 500}", s)
	}
}

// F3: the drag path is tested against BOTH endpoint window
// enumerations. A sensitive window that appears (or was only
// in the first enumeration) between the two AT-SPI walks must
// still refuse a path crossing it.
func TestInputDragSensitivePathUsesBothEnumerations(t *testing.T) {
	for _, tc := range []struct {
		name  string
		first string // tree for the from-endpoint walk
		rest  string // tree for the to-endpoint walk and later
	}{
		{"appears between walks", benignInputTreeJSON(), sensitiveInputTreeJSON()},
		{"only in first walk", sensitiveInputTreeJSON(), benignInputTreeJSON()},
	} {
		func() {
			resetGroundSnapshots()
			registerFreshGrounding()
			env := newFakeInputEnv(t)
			env.kwinWindows = []kwinWindow{
				{Class: "keepassxc", FG: [4]int{100, 129, 800, 600}, CG: [4]int{100, 129, 800, 600}},
			}
			walks := 0
			env.tool.ground.runHelper = func(ctx context.Context, helperPath string) ([]byte, error) {
				walks++
				if walks == 1 {
					return []byte(tc.first), nil
				}
				return []byte(tc.rest), nil
			}
			err := env.callErr(t, `{"op": "drag", "from_x": 50, "from_y": 400, "to_x": 1500, "to_y": 400}`)
			if !strings.Contains(err.Error(), "password manager") {
				t.Errorf("%s: err = %v, want the sensitive-path refusal from either enumeration", tc.name, err)
			}
			if len(env.ydotoolCalls) != 0 {
				t.Errorf("%s: got %d ydotool calls, want 0 (refused before press)", tc.name, len(env.ydotoolCalls))
			}
		}()
	}
}
