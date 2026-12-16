// M-J1 fix round 2 (P2-3): ground must align with screenshot's
// sensitive-window policy. Screenshot on Wayland fails closed
// when the desktop is Plasma or unclassifiable and KWin
// enumeration fails; ground used to discard the KWin error,
// skip the query entirely on any non-empty non-KDE desktop
// (unknown included), capture on the AT-SPI tree alone (blind
// to native Qt windows with no accessibility bridge), and label
// the embedded capture sensitive_check "ok". These tests pin
// the aligned matrix: KWin attempted unless the desktop is a
// KNOWN non-Plasma one, fail-closed refusal where KWin is
// required and fails/errors/malformed, the documented partial
// policy on known non-Plasma, and an honest sensitive_check
// label in the ground summary (never "ok" when KWin was
// skipped/failed or the AT-SPI tree is missing).
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// groundWaylandEnv is a fake ground env on a Wayland session
// with the given XDG_CURRENT_DESKTOP ("" = stripped env).
func groundWaylandEnv(t *testing.T, desktop string) *fakeGroundEnv {
	t.Helper()
	env := newFakeGroundEnv(t)
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	t.Setenv("XDG_SESSION_TYPE", "wayland")
	t.Setenv("XDG_CURRENT_DESKTOP", desktop)
	return env
}

// groundSensitiveCheck reads sensitive_check from the raw
// summary JSON (the field itself is part of what is pinned).
func groundSensitiveCheck(t *testing.T, res ToolResult) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(res.Text), &m); err != nil {
		t.Fatalf("ground summary JSON %q does not parse: %v", res.Text, err)
	}
	v, _ := m["sensitive_check"].(string)
	return v
}

func TestGroundWaylandKWinFailureFailsClosed(t *testing.T) {
	// Plasma, stripped env, and unknown desktop alike: a clean
	// AT-SPI tree does not verify native Qt windows, so a KWin
	// failure refuses the capture instead of proceeding blind.
	for _, desktop := range []string{"KDE", "", "FooDE"} {
		resetGroundSnapshots()
		env := groundWaylandEnv(t, desktop)
		env.kwinOK = false // helper fails; tree is clean
		_, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
		if err == nil {
			t.Errorf("desktop %q: KWin failure with clean tree = nil, want fail-closed denial", desktop)
			continue
		}
		var terr *ToolError
		if !errors.As(err, &terr) || terr.Kind != "denied" {
			t.Errorf("desktop %q: error = %v, want denied ToolError", desktop, err)
		}
		if !env.kwinCalled {
			t.Errorf("desktop %q: KWin helper never attempted — unknown desktops must be queried, not skipped", desktop)
		}
		if env.captures != 0 {
			t.Errorf("desktop %q: fail-closed refusal still captured %d screenshot(s)", desktop, env.captures)
		}
	}
}

func TestGroundWaylandKWinMalformedFailsClosed(t *testing.T) {
	// Malformed KWin output is an enumeration failure, never an
	// empty window list (same rule as screenshot, P2-1).
	resetGroundSnapshots()
	env := groundWaylandEnv(t, "")
	env.kwinOK = true
	env.kwin = `{}`
	_, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("malformed KWin output on stripped-env Wayland = nil, want fail-closed denial")
	}
	var terr *ToolError
	if !errors.As(err, &terr) || terr.Kind != "denied" {
		t.Errorf("error = %v, want denied ToolError", err)
	}
	if env.captures != 0 {
		t.Errorf("fail-closed refusal still captured %d screenshot(s)", env.captures)
	}
}

func TestGroundWaylandKnownNonPlasmaPartial(t *testing.T) {
	// Known non-Plasma Wayland: no KWin exists to query, so the
	// documented partial policy applies — capture proceeds on
	// the AT-SPI check, honestly labelled partial, and the KWin
	// helper is never spawned.
	resetGroundSnapshots()
	env := groundWaylandEnv(t, "GNOME")
	env.kwinOK = false
	res := env.call(t, `{}`)
	if env.kwinCalled {
		t.Errorf("KWin helper ran on known non-Plasma desktop — must be skipped")
	}
	if got := groundSensitiveCheck(t, res); got != "partial" {
		t.Errorf("sensitive_check = %q, want partial on known non-Plasma Wayland", got)
	}
}

func TestGroundWaylandKWinCleanTreeReportsOK(t *testing.T) {
	// KWin verified every window AND the AT-SPI tree is clean
	// and complete, and the two account for the same windows
	// (D4 reconciliation): "ok" is honest.
	resetGroundSnapshots()
	env := groundWaylandEnv(t, "KDE")
	env.kwinOK = true
	env.kwin = kwinReconciledJSON()
	res := env.call(t, `{}`)
	if got := groundSensitiveCheck(t, res); got != "ok" {
		t.Errorf("sensitive_check = %q, want ok (KWin + AT-SPI verified)", got)
	}
}

func TestGroundWaylandKWinCleanNoTreeReportsPartial(t *testing.T) {
	// KWin clean but no AT-SPI tree: vision_only proceeds, but
	// the label must not claim "ok" — one of the two sources
	// never verified anything.
	resetGroundSnapshots()
	env := groundWaylandEnv(t, "KDE")
	env.helperOK = false
	env.kwinOK = true
	env.kwin = `{"kwin_windows": []}`
	res := env.call(t, `{}`)
	if s := parseGroundSummary(t, res); s.Coverage != "vision_only" {
		t.Errorf("coverage = %q, want vision_only", s.Coverage)
	}
	if got := groundSensitiveCheck(t, res); got != "partial" {
		t.Errorf("sensitive_check = %q, want partial (no AT-SPI tree)", got)
	}
}

func TestGroundX11KWinSkippedXdotoolAndTreeReportsOK(t *testing.T) {
	// X11 (M-J1 fix round 3): KWin is skipped, but xdotool sees
	// every X11 window and the AT-SPI tree is clean and
	// complete, titles reconciling exactly (D4) — "ok" is
	// honest.
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_SESSION_TYPE", "x11")
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	env.tool.shot.windowTitles = func(ctx context.Context) ([]string, error) {
		return []string{"Example — Mozilla Firefox", "Kate — notes.txt"}, nil
	}
	res := env.call(t, `{}`)
	if env.kwinCalled {
		t.Errorf("KWin helper ran on X11 — pre-check must skip it")
	}
	if got := groundSensitiveCheck(t, res); got != "ok" {
		t.Errorf("sensitive_check = %q, want ok on X11 (xdotool + tree verified)", got)
	}
}

func TestScreenshotEmbeddedCaptureCarriesGroundLabel(t *testing.T) {
	// The embedded capture must report ground's label, never a
	// hardcoded "ok" (P2-3): a partial ground verification
	// stays partial in the screenshot summary, and a bogus
	// label can never manufacture "ok".
	for _, label := range []string{"partial", "bogus", ""} {
		env := newFakeScreenshotEnv(t)
		res, err := env.tool.ExecuteResult(
			WithSensitiveVerified(context.Background(), label), json.RawMessage(`{}`))
		if err != nil {
			t.Fatalf("label %q: ExecuteResult = %v, want nil", label, err)
		}
		if s := parseSummary(t, res); s.SensitiveCheck != "partial" {
			t.Errorf("label %q: sensitive_check = %q, want partial", label, s.SensitiveCheck)
		}
	}
}

func TestDesktopKindKnownNonPlasmaAdditions(t *testing.T) {
	// Availability (P3): these desktops are definitely not
	// Plasma, so they keep the partial policy instead of
	// failing closed on a KWin query that can never answer.
	for _, desktop := range []string{"DDE", "UKUI", "gamescope", "weston", "qtile", "dwl"} {
		if got := desktopKind(desktop); got != "non-plasma" {
			t.Errorf("desktopKind(%q) = %q, want non-plasma", desktop, got)
		}
		t.Setenv("XDG_SESSION_TYPE", "wayland")
		t.Setenv("XDG_CURRENT_DESKTOP", desktop)
		if kwinPrecheckUncached() {
			t.Errorf("kwinPrecheckUncached(desktop=%q) = true, want false (known non-Plasma)", desktop)
		}
	}
	// Unknown stays unknown and is queried.
	t.Setenv("XDG_SESSION_TYPE", "wayland")
	t.Setenv("XDG_CURRENT_DESKTOP", "FooDE")
	if kwinPrecheckUncached() != true {
		t.Errorf("kwinPrecheckUncached(unknown desktop) = false, want true (attempt KWin)")
	}
}

// --- M-J1 fix round 3: X11 ground must union xdotool titles ---
//
// Round 2 made KWin required on Wayland, but X11 ground still
// checked only AT-SPI titles: a sensitive Qt window with no
// AT-SPI bridge was invisible to the tree, xdotool (which sees
// every X11 window, and is what standalone screenshot refuses
// on) was never consulted, and the embedded capture skipped
// its own check via the verified mark — ground captured,
// labelled partial, what screenshot refuses. On an X11 session
// (WAYLAND_DISPLAY unset, DISPLAY set — sessionKind's rule, not
// XDG_SESSION_TYPE) ground now unions shot.windowTitles into
// the sensitive check before capture.

func groundX11Env(t *testing.T) *fakeGroundEnv {
	t.Helper()
	env := newFakeGroundEnv(t) // DISPLAY=:1, WAYLAND_DISPLAY=""
	t.Setenv("XDG_SESSION_TYPE", "x11")
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	return env
}

func TestGroundX11SensitiveXdotoolTitleRefusesCleanTree(t *testing.T) {
	// Clean AT-SPI tree, sensitive window visible only to
	// xdotool (Qt, no AT-SPI bridge): refuse before the walk,
	// capture nothing, name the category never the title.
	resetGroundSnapshots()
	env := groundX11Env(t)
	env.tool.shot.windowTitles = func(ctx context.Context) ([]string, error) {
		return []string{"Firefox", "Bitwarden — Vault"}, nil
	}
	_, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("X11 sensitive xdotool title with clean tree = nil, want denial")
	}
	var terr *ToolError
	if !errors.As(err, &terr) || terr.Kind != "denied" {
		t.Errorf("error = %v, want denied ToolError", err)
	}
	if !strings.Contains(err.Error(), "password manager") {
		t.Errorf("refusal = %q, want the category (never the title)", err.Error())
	}
	if strings.Contains(err.Error(), "Bitwarden") {
		t.Errorf("refusal names the window title %q — titles can carry secrets", err.Error())
	}
	if env.helperCalled {
		t.Errorf("xdotool refusal still ran the AT-SPI walk — enumeration must happen after the check")
	}
	if env.captures != 0 {
		t.Errorf("sensitive refusal still captured %d screenshot(s)", env.captures)
	}
}

func TestGroundX11EnvInconsistentSessionTypeStillUnionsXdotool(t *testing.T) {
	// Env inconsistency: XDG_SESSION_TYPE claims wayland but
	// there is no WAYLAND_DISPLAY, only DISPLAY — sessionKind
	// calls this X11, so the xdotool union must apply whatever
	// XDG_SESSION_TYPE says.
	resetGroundSnapshots()
	env := newFakeGroundEnv(t) // DISPLAY=:1, WAYLAND_DISPLAY=""
	t.Setenv("XDG_SESSION_TYPE", "wayland")
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	env.tool.shot.windowTitles = func(ctx context.Context) ([]string, error) {
		return []string{"Bitwarden — Vault"}, nil
	}
	_, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("env-inconsistent X11 sensitive xdotool title = nil, want denial")
	}
	var terr *ToolError
	if !errors.As(err, &terr) || terr.Kind != "denied" {
		t.Errorf("error = %v, want denied ToolError", err)
	}
	if env.captures != 0 {
		t.Errorf("sensitive refusal still captured %d screenshot(s)", env.captures)
	}
}

func TestGroundX11XdotoolFailureCleanTreeReportsPartial(t *testing.T) {
	// xdotool unavailable but the AT-SPI tree is clean: proceed
	// under the partial policy (consistent with screenshot's
	// fallback), honestly labelled partial — never ok, since
	// only one source verified.
	resetGroundSnapshots()
	env := groundX11Env(t)
	env.tool.shot.windowTitles = func(ctx context.Context) ([]string, error) {
		return nil, errors.New("xdotool not installed")
	}
	res := env.call(t, `{}`)
	if got := groundSensitiveCheck(t, res); got != "partial" {
		t.Errorf("sensitive_check = %q, want partial (xdotool failed, tree clean)", got)
	}
	if env.captures != 1 {
		t.Errorf("partial proceed captured %d screenshot(s), want 1", env.captures)
	}
}

func TestGroundX11XdotoolCleanNoTreeReportsPartial(t *testing.T) {
	// No AT-SPI tree, but xdotool enumerated every X11 window
	// clean: vision_only proceeds (xdotool is a verifying
	// source), labelled partial — "ok" needs xdotool AND tree.
	resetGroundSnapshots()
	env := groundX11Env(t)
	env.helperOK = false
	res := env.call(t, `{}`)
	if s := parseGroundSummary(t, res); s.Coverage != "vision_only" {
		t.Errorf("coverage = %q, want vision_only", s.Coverage)
	}
	if got := groundSensitiveCheck(t, res); got != "partial" {
		t.Errorf("sensitive_check = %q, want partial (no AT-SPI tree)", got)
	}
}

func TestGroundX11XdotoolFailureNoTreeRefuses(t *testing.T) {
	// No tree and xdotool failed: no source verified anything
	// on X11 — fail closed, capture nothing.
	resetGroundSnapshots()
	env := groundX11Env(t)
	env.helperOK = false
	env.tool.shot.windowTitles = func(ctx context.Context) ([]string, error) {
		return nil, errors.New("xdotool not installed")
	}
	_, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("X11 no tree + xdotool failure = nil, want fail-closed denial")
	}
	var terr *ToolError
	if !errors.As(err, &terr) || terr.Kind != "denied" {
		t.Errorf("error = %v, want denied ToolError", err)
	}
	if env.captures != 0 {
		t.Errorf("fail-closed refusal still captured %d screenshot(s)", env.captures)
	}
}

func TestGroundWaylandForcedKWinSkipRefuses(t *testing.T) {
	// P3 pin: XDG_SESSION_TYPE=x11 forces the KWin pre-check to
	// skip even on a Wayland session where KWin is required and
	// would have answered clean — the forced skip must refuse
	// (fail closed), never capture on the tree alone.
	resetGroundSnapshots()
	env := groundWaylandEnv(t, "KDE")
	t.Setenv("XDG_SESSION_TYPE", "x11") // inconsistent: forces the skip
	env.kwinOK = true
	env.kwin = `{"kwin_windows": []}`
	_, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("forced KWin skip on required Wayland = nil, want fail-closed denial")
	}
	var terr *ToolError
	if !errors.As(err, &terr) || terr.Kind != "denied" {
		t.Errorf("error = %v, want denied ToolError", err)
	}
	if env.kwinCalled {
		t.Errorf("KWin helper ran despite the forced skip — test no longer pins the skip")
	}
	if env.helperCalled {
		t.Errorf("forced-skip refusal still ran the AT-SPI walk")
	}
	if env.captures != 0 {
		t.Errorf("fail-closed refusal still captured %d screenshot(s)", env.captures)
	}
}

func TestGroundDeadlineDuringRequiredKWin(t *testing.T) {
	// P3 pin: the ground time budget expiring during a required
	// KWin query is a budget failure, not a sensitive denial.
	resetGroundSnapshots()
	oldBudget := groundTimeBudget
	groundTimeBudget = 150 * time.Millisecond
	defer func() { groundTimeBudget = oldBudget }()
	env := groundWaylandEnv(t, "KDE")
	env.tool.runKWinHelper = func(ctx context.Context, helperPath string) ([]byte, error) {
		env.kwinCalled = true
		<-ctx.Done()
		return nil, ctx.Err()
	}
	_, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("deadline during required KWin = nil, want budget failure")
	}
	var terr *ToolError
	if errors.As(err, &terr) && terr.Kind == "denied" {
		t.Errorf("error = %v, want budget failure, not denied", err)
	}
	if !strings.Contains(err.Error(), "time budget") {
		t.Errorf("error = %v, want the time-budget failure", err)
	}
	if env.captures != 0 {
		t.Errorf("budget failure still captured %d screenshot(s)", env.captures)
	}
}

func TestGroundParentCancelDuringRequiredKWin(t *testing.T) {
	// P3: the parent cancelling during a required KWin query
	// surfaces as cancellation — never mislabelled as a
	// sensitive-window denial.
	resetGroundSnapshots()
	env := groundWaylandEnv(t, "KDE")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	env.tool.runKWinHelper = func(hctx context.Context, helperPath string) ([]byte, error) {
		env.kwinCalled = true
		cancel() // parent cancels mid-query
		<-hctx.Done()
		return nil, hctx.Err()
	}
	_, err := env.tool.ExecuteResult(ctx, json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("parent cancel during required KWin = nil, want cancellation")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want it to wrap context.Canceled", err)
	}
	var terr *ToolError
	if errors.As(err, &terr) && terr.Kind == "denied" {
		t.Errorf("error = %v, want cancellation, not denied", err)
	}
	if env.captures != 0 {
		t.Errorf("cancelled grounding still captured %d screenshot(s)", env.captures)
	}
}
