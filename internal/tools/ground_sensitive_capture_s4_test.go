package tools

// Sensitive-capture slice 4 (contract r60 D8 ground legs, D9, D10
// ground leg; seams S4/S5): ground post-capture union + typed
// outcome + deletion. A sensitive window/form/lock appearing
// during capture, a verification downgrade, or a moved window
// discards the capture AND deletes the inner screenshot file;
// summary titles/apps are gated (focused sensitive discards,
// proven-excluded windows-list title+app omitted). Sessions
// stated per case: newFakeGroundEnv is X11, groundWaylandEnv
// ("KDE") Plasma, ("GNOME") NonPlasma.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/model"
)

// scap4Files lists files under the fake home's screenshots dir.
func scap4Files(t *testing.T, env *fakeGroundEnv) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(env.home, ".orion", "screenshots"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

// scap4Discard asserts a post-capture discard: error kind, no
// image, no file left, no snapshot, exactly one capture, and the
// sensitive string absent from the error.
func scap4Discard(t *testing.T, env *fakeGroundEnv, res ToolResult, err error, kind, leak string) {
	t.Helper()
	if err == nil {
		t.Fatalf("ExecuteResult = nil (text %s), want %s discard", res.Text, kind)
	}
	var terr *ToolError
	if !errors.As(err, &terr) || terr.Kind != kind {
		t.Errorf("error = %v, want %s ToolError", err, kind)
	}
	if leak != "" && strings.Contains(err.Error(), leak) {
		t.Errorf("error leaks %q: %v", leak, err)
	}
	if len(res.Images) != 0 {
		t.Errorf("discard returned %d image(s)", len(res.Images))
	}
	if files := scap4Files(t, env); len(files) != 0 {
		t.Errorf("discard left screenshot file(s) %v, want none", files)
	}
	if len(groundSnapshots.snapshots) != 0 {
		t.Errorf("discard registered %d snapshot(s), want none", len(groundSnapshots.snapshots))
	}
	if env.captures != 1 {
		t.Errorf("captures = %d, want exactly 1", env.captures)
	}
}

func TestGroundPostXdotoolSensitiveDiscards(t *testing.T) {
	// X11: sensitive title visible only to xdotool on the post
	// re-check (Qt window opened during capture).
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	calls := 0
	env.tool.shot.windowTitles = func(ctx context.Context) ([]string, error) {
		calls++
		if calls == 1 {
			return []string{"Example — Mozilla Firefox", "Kate — notes.txt"}, nil
		}
		return []string{"Example — Mozilla Firefox", "Bitwarden — Vault"}, nil
	}
	res, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	scap4Discard(t, env, res, err, "denied", "Bitwarden")
}

func TestGroundPostKWinFailurePlasmaDiscards(t *testing.T) {
	// Plasma: KWin post failure is a title-source downgrade, not
	// geometry_verified=false proceed.
	resetGroundSnapshots()
	env := groundWaylandEnv(t, "KDE")
	calls := 0
	env.tool.runKWinHelper = func(ctx context.Context, helperPath string) ([]byte, error) {
		env.kwinCalled = true
		calls++
		if calls == 1 {
			return []byte(kwinFirefoxJSON()), nil
		}
		return nil, errors.New("fake KWin post failure")
	}
	res, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	scap4Discard(t, env, res, err, "denied", "")
}

func TestGroundPostFormAppearsDiscards(t *testing.T) {
	// X11: innocent-title sign-in form appears in the post
	// re-walk; titles never changed.
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	calls := 0
	env.tool.runHelper = func(ctx context.Context, helperPath string) ([]byte, error) {
		env.helperCalled = true
		calls++
		if calls == 1 {
			return []byte(groundTreeJSON()), nil
		}
		return []byte(scapTree(scapUsername + `,` + scapPassword)), nil
	}
	res, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	scap4Discard(t, env, res, err, "denied", "Password")
	if !strings.Contains(err.Error(), "sign-in form") {
		t.Errorf("error = %v, want sign-in form category", err)
	}
}

func TestGroundPostGeometryMovedDeletesFile(t *testing.T) {
	// Plasma: window moved between walk and capture, sensitive
	// legs clean: failed re-ground, inner file deleted.
	resetGroundSnapshots()
	env := groundWaylandEnv(t, "KDE")
	calls := 0
	env.tool.runKWinHelper = func(ctx context.Context, helperPath string) ([]byte, error) {
		env.kwinCalled = true
		calls++
		if calls == 1 {
			return []byte(kwinFirefoxJSON()), nil
		}
		return []byte(`{"kwin_windows": [
			{"cls": "firefox-esr", "active": true, "minimized": false, "fg": [10, 29, 1920, 993], "cg": [10, 29, 1920, 993], "sens": ""},
			{"cls": "kate", "active": false, "minimized": false, "fg": [0, 0, 800, 600], "cg": [0, 0, 800, 600], "sens": ""}]}`), nil
	}
	res, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	scap4Discard(t, env, res, err, "execution", "")
}

func TestGroundPostTreeLostDowngradeDiscards(t *testing.T) {
	// X11: tree present pre, walk fails post: content downgrade.
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	calls := 0
	env.tool.runHelper = func(ctx context.Context, helperPath string) ([]byte, error) {
		env.helperCalled = true
		calls++
		if calls == 1 {
			return []byte(groundTreeJSON()), nil
		}
		return nil, errors.New("fake post walk failure")
	}
	res, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	scap4Discard(t, env, res, err, "denied", "")
}

func TestGroundPostLockDiscards(t *testing.T) {
	// X11: screen locks mid-capture. Lock calls: early check,
	// pre union, post union — locked from the third.
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	calls := 0
	env.tool.shot.screenLocked = func(ctx context.Context) (bool, bool) {
		calls++
		return calls >= 3, true
	}
	res, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	scap4Discard(t, env, res, err, "execution", "")
}

func TestGroundPostNonPlasmaDowngradeDiscards(t *testing.T) {
	// NonPlasma: pre advisory xdotool list, post list fails and
	// only the active title answers: advisory -> active-only is
	// a downgrade discard (contract §3 rank order).
	resetGroundSnapshots()
	env := groundWaylandEnv(t, "GNOME")
	calls := 0
	env.tool.shot.windowTitles = func(ctx context.Context) ([]string, error) {
		calls++
		if calls == 1 {
			return []string{"Example — Mozilla Firefox", "Kate — notes.txt"}, nil
		}
		return nil, errors.New("fake xdotool post failure")
	}
	env.tool.shot.activeWindow = func(ctx context.Context) (string, error) {
		return "Example — Mozilla Firefox", nil
	}
	res, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	scap4Discard(t, env, res, err, "denied", "")
}

func TestGroundPostBudgetExpiryDiscards(t *testing.T) {
	// X11: post re-walk blocks past the shrunk whole-grounding
	// budget: timeout discard, no file, no snapshot, never a
	// partial proceed.
	resetGroundSnapshots()
	oldBudget := groundTimeBudget
	groundTimeBudget = 400 * time.Millisecond
	defer func() { groundTimeBudget = oldBudget }()
	env := newFakeGroundEnv(t)
	calls := 0
	env.tool.runHelper = func(ctx context.Context, helperPath string) ([]byte, error) {
		env.helperCalled = true
		calls++
		if calls == 1 {
			return []byte(groundTreeJSON()), nil
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	res, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	scap4Discard(t, env, res, err, "timeout", "")
}

func TestGroundSalvagePostFormRefuses(t *testing.T) {
	// X11 tree-only salvage: capture fails, but a form appeared
	// during the failed capture — the salvaged element list must
	// not name it; denial, no snapshot.
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	env.tool.shot.execCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		if name == "spectacle" && len(args) == 1 && args[0] == "--version" {
			return "spectacle 6.6.5\n", nil
		}
		env.captures++
		return "", errors.New("fake spectacle capture failure")
	}
	calls := 0
	env.tool.runHelper = func(ctx context.Context, helperPath string) ([]byte, error) {
		env.helperCalled = true
		calls++
		if calls == 1 {
			return []byte(groundTreeJSON()), nil
		}
		return []byte(scapTree(scapUsername + `,` + scapPassword)), nil
	}
	res, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	scap4Discard(t, env, res, err, "denied", "Password")
}

func TestGroundSummaryFocusedSensitiveDiscards(t *testing.T) {
	// D10: focused title sensitive at summary build (tree
	// focused_window; windows list clean) discards + deletes.
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	env.helper = strings.Replace(groundTreeJSON(),
		`"focused_window": {"title": "Example — Mozilla Firefox", "app": "Firefox"}`,
		`"focused_window": {"title": "Bitwarden — Vault", "app": "Bitwarden"}`, 1)
	res, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	scap4Discard(t, env, res, err, "denied", "Bitwarden")
}

func TestGroundSummaryShotFocusedSensitiveDiscards(t *testing.T) {
	// D10: focused title from the inner screenshot summary
	// fallback (activeWindow) sensitive, tree focused empty:
	// discard + delete, title absent from error.
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	env.helper = strings.Replace(groundTreeJSON(),
		`"focused_window": {"title": "Example — Mozilla Firefox", "app": "Firefox"}`,
		`"focused_window": null`, 1)
	env.tool.shot.activeWindow = func(ctx context.Context) (string, error) {
		return "Bitwarden — Vault", nil
	}
	res, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	scap4Discard(t, env, res, err, "denied", "Bitwarden")
}

func TestGroundSummaryMinimizedSensitiveOmitted(t *testing.T) {
	// D10 innocent, Plasma: proven-minimized sensitive window
	// (KWin Sens + unique minimized match) proceeds; windows
	// list omits its title AND app, no correction entry, and
	// the sensitive string appears nowhere in the summary.
	resetGroundSnapshots()
	env := groundWaylandEnv(t, "KDE")
	env.kwinOK = true
	env.kwin = `{"kwin_windows": [
		{"cls": "firefox-esr", "active": true, "minimized": false, "fg": [0, 29, 1920, 993], "cg": [0, 29, 1920, 993], "sens": ""},
		{"cls": "bitwarden", "active": false, "minimized": true, "fg": [0, 0, 800, 600], "cg": [0, 0, 800, 600], "sens": "bitwarden"}]}`
	env.helper = `{"windows": [
		{"title": "Welcome — Mozilla Firefox", "app": "Firefox", "role": "frame", "focused": true, "x": 0, "y": 0, "w": 1920, "h": 993},
		{"title": "Bitwarden — Vault", "app": "Bitwarden", "role": "frame", "focused": false, "x": 0, "y": 0, "w": 800, "h": 600}],
	"elements": [
		{"role": "button", "name": "Continue", "x": 100, "y": 100, "w": 120, "h": 30, "win": 0, "showing": true}],
	"focused_window": {"title": "Welcome — Mozilla Firefox", "app": "Firefox"},
	"walked_nodes": 50,
	"walk_incomplete": 0, "depth_pruned": 0, "no_extents": 0,
	"no_extents_sensitive": [], "no_extents_truncated_editable": 0}`
	res := env.call(t, `{}`)
	if len(res.Images) != 1 {
		t.Fatalf("minimized sensitive: got %d images, want 1", len(res.Images))
	}
	if strings.Contains(res.Text, "Bitwarden") {
		t.Errorf("summary leaks omitted window title/app: %s", res.Text)
	}
	s := parseGroundSummary(t, res)
	if len(s.Windows) != 2 || s.Windows[1].Title != "" || s.Windows[1].App != "" {
		t.Errorf("windows = %+v, want second title+app omitted", s.Windows)
	}
	if s.Correction != nil {
		for _, w := range s.Correction.Windows {
			if strings.Contains(w.App, "itwarden") {
				t.Errorf("correction leaks omitted window: %+v", w)
			}
		}
	}
}

func TestGroundSummaryAppCapped(t *testing.T) {
	// D10: app strings capped at 60 runes, control-stripped.
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	longApp := strings.Repeat("A", 80)
	tree := strings.Replace(groundTreeJSON(), `"app": "Firefox"`, `"app": "`+longApp+`\u0001B"`, 1)
	env.helper = tree
	res := env.call(t, `{}`)
	s := parseGroundSummary(t, res)
	if len(s.Windows) == 0 {
		t.Fatal("no windows in summary")
	}
	if n := len([]rune(s.Windows[0].App)); n > 60 {
		t.Errorf("windows[0].app = %d runes, want <= 60", n)
	}
	if strings.ContainsRune(s.Windows[0].App, '\x01') {
		t.Errorf("windows[0].app carries control char: %q", s.Windows[0].App)
	}
}

func TestGroundPostCleanInnocent(t *testing.T) {
	// Innocent X11: clean pre+post returns image+summary, inner
	// file kept, snapshot registered.
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	res := env.call(t, `{}`)
	if len(res.Images) != 1 {
		t.Fatalf("clean post: got %d images, want 1", len(res.Images))
	}
	if files := scap4Files(t, env); len(files) != 1 {
		t.Errorf("clean post files = %v, want the 1 inner capture kept", files)
	}
	if len(groundSnapshots.snapshots) != 1 {
		t.Errorf("snapshots = %d, want 1", len(groundSnapshots.snapshots))
	}
}

func TestGroundPostNonPlasmaSameTuplePartial(t *testing.T) {
	// Innocent NonPlasma: same partial tuple pre+post proceeds
	// labelled partial.
	resetGroundSnapshots()
	env := groundWaylandEnv(t, "GNOME")
	res := env.call(t, `{}`)
	if got := groundSensitiveCheck(t, res); got != "partial" {
		t.Errorf("sensitive_check = %q, want partial", got)
	}
	if len(res.Images) != 1 {
		t.Errorf("same-tuple partial: got %d images, want 1", len(res.Images))
	}
}

func TestGroundAuxFailureKeepsCapture(t *testing.T) {
	// Innocent: aux describe failure keeps capture+snapshot
	// (existing semantics), description_error disclosed.
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	env.tool.aux = AuxVisionDeps{
		Provider: "deepseek", Model: "deepseek-flash",
		Describe: func(ctx context.Context, img []byte, mime, prompt string) (string, model.Usage, error) {
			return "", model.Usage{}, errors.New("fake aux failure")
		},
	}
	ctx := WithVisionSupport(WithVisionInfo(context.Background(), "or-free", "or-free"), false)
	res, err := env.tool.ExecuteResult(ctx, json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("aux failure = %v, want nil (capture stands)", err)
	}
	s := parseGroundSummary(t, res)
	if s.DescriptionError == "" || len(s.Elements) == 0 {
		t.Errorf("summary = %+v, want description_error + elements", s)
	}
	if len(groundSnapshots.snapshots) != 1 {
		t.Errorf("snapshots = %d, want 1 kept", len(groundSnapshots.snapshots))
	}
	if files := scap4Files(t, env); len(files) != 1 {
		t.Errorf("files = %v, want inner capture kept", files)
	}
}

// --- D9 seam tests (shotCapture typed outcome) ---

// scap4WriteFile writes a real file under the fake home.
func scap4WriteFile(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("screen copy"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestGroundMalformedInnerTextDeletesFile(t *testing.T) {
	// D9 red shape: injected outcome with unparseable Text + a
	// real file in the screenshots dir: ground fails and the
	// file is gone (parse-first + typed outcome).
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	file := scap4WriteFile(t, filepath.Join(env.home, ".orion", "screenshots", "screenshot-x.jpg"))
	env.tool.shotCapture = func(ctx context.Context, args json.RawMessage) (captureOutcome, error) {
		env.captures++
		return captureOutcome{
			result: ToolResult{Text: "{not json", Images: []ToolImage{{Data: env.png, MIMEType: "image/png"}}},
			file:   file,
		}, nil
	}
	res, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	scap4Discard(t, env, res, err, "execution", "")
	if _, serr := os.Stat(file); !os.IsNotExist(serr) {
		t.Errorf("malformed Text left inner file %s", file)
	}
}

func TestGroundImageCountDeletesFile(t *testing.T) {
	// Image-count != 1 after a parseable summary deletes too.
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	file := scap4WriteFile(t, filepath.Join(env.home, ".orion", "screenshots", "screenshot-x.jpg"))
	env.tool.shotCapture = func(ctx context.Context, args json.RawMessage) (captureOutcome, error) {
		env.captures++
		return captureOutcome{result: ToolResult{Text: `{"file":"x"}`}, file: file}, nil
	}
	res, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	scap4Discard(t, env, res, err, "execution", "")
}

// scap4PostDenialOutcome injects an outcome with the given
// file/mediaFile and a post-capture xdotool sensitive hit, so
// the discard path must delete under the per-kind allowlists.
func scap4PostDenialOutcome(t *testing.T, env *fakeGroundEnv, file, mediaFile string) error {
	t.Helper()
	calls := 0
	env.tool.shot.windowTitles = func(ctx context.Context) ([]string, error) {
		calls++
		if calls == 1 {
			return []string{"Example — Mozilla Firefox", "Kate — notes.txt"}, nil
		}
		return []string{"Bitwarden — Vault"}, nil
	}
	env.tool.shotCapture = func(ctx context.Context, args json.RawMessage) (captureOutcome, error) {
		env.captures++
		return captureOutcome{
			result: ToolResult{
				Text:   `{"file":"x","focused_window":"Kate — notes.txt"}`,
				Images: []ToolImage{{Data: env.png, MIMEType: "image/png"}},
			},
			file: file, mediaFile: mediaFile,
		}, nil
	}
	_, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("post denial = nil, want denied")
	}
	var terr *ToolError
	if !errors.As(err, &terr) || terr.Kind != "denied" {
		t.Fatalf("error = %v, want denied ToolError (refusal stands)", err)
	}
	if strings.Contains(err.Error(), "Bitwarden") && !strings.Contains(err.Error(), "cleanup") {
		t.Errorf("error leaks title outside cleanup note: %v", err)
	}
	return err
}

func TestGroundStagedMediaFileDeletedWithFinal(t *testing.T) {
	// Staged copy under Pictures/orion-screenshots is deleted
	// with the final on post denial (per-kind allowlists).
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	file := scap4WriteFile(t, filepath.Join(env.home, ".orion", "screenshots", "screenshot-x.jpg"))
	media := scap4WriteFile(t, filepath.Join(env.home, "Pictures", "orion-screenshots", "screenshot-x.jpg"))
	scap4PostDenialOutcome(t, env, file, media)
	for _, p := range []string{file, media} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("post denial left %s", p)
		}
	}
}

func TestGroundSymlinkMediaFilePreserved(t *testing.T) {
	// Symlink mediaFile: preserved with cleanup note, denial
	// stands, final still deleted, link target intact.
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	file := scap4WriteFile(t, filepath.Join(env.home, ".orion", "screenshots", "screenshot-x.jpg"))
	target := scap4WriteFile(t, filepath.Join(env.home, "Documents", "keep.txt"))
	media := filepath.Join(env.home, "Pictures", "orion-screenshots", "screenshot-x.jpg")
	if err := os.MkdirAll(filepath.Dir(media), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, media); err != nil {
		t.Fatal(err)
	}
	err := scap4PostDenialOutcome(t, env, file, media)
	if !strings.Contains(err.Error(), "cleanup") || !strings.Contains(err.Error(), media) {
		t.Errorf("error = %v, want cleanup note naming preserved path", err)
	}
	if _, serr := os.Lstat(media); serr != nil {
		t.Errorf("symlink mediaFile was deleted: %v", serr)
	}
	if _, serr := os.Stat(target); serr != nil {
		t.Errorf("symlink target harmed: %v", serr)
	}
	if _, serr := os.Stat(file); !os.IsNotExist(serr) {
		t.Errorf("final file left behind")
	}
}

func TestGroundOutOfAllowlistMediaFilePreserved(t *testing.T) {
	// mediaFile outside its staging root (and file inside
	// Pictures — wrong kind) are preserved with cleanup notes;
	// never delete an arbitrary claimed path.
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	file := scap4WriteFile(t, filepath.Join(env.home, "Pictures", "orion-screenshots", "screenshot-x.jpg"))
	media := scap4WriteFile(t, filepath.Join(env.home, "Documents", "screenshot-x.jpg"))
	err := scap4PostDenialOutcome(t, env, file, media)
	if !strings.Contains(err.Error(), "cleanup") {
		t.Errorf("error = %v, want cleanup note", err)
	}
	for _, p := range []string{file, media} {
		if _, serr := os.Stat(p); serr != nil {
			t.Errorf("out-of-allowlist %s was deleted: %v", p, serr)
		}
	}
}

func TestGroundRemoveFailureCleanupNote(t *testing.T) {
	// Remove failure: still denied, cleanup note names the path.
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	file := scap4WriteFile(t, filepath.Join(env.home, ".orion", "screenshots", "screenshot-x.jpg"))
	env.tool.removeFile = func(path string) error { return errors.New("fake remove failure") }
	err := scap4PostDenialOutcome(t, env, file, "")
	if !strings.Contains(err.Error(), "cleanup failed") || !strings.Contains(err.Error(), file) {
		t.Errorf("error = %v, want cleanup-failed note naming %s", err, file)
	}
}

func TestGroundSalvageDeletesInnerFile(t *testing.T) {
	// Tree-only salvage with an inner file named by the typed
	// outcome: file deleted, post union clean, elements +
	// snapshot salvaged, summary names no file.
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	file := scap4WriteFile(t, filepath.Join(env.home, ".orion", "screenshots", "screenshot-x.jpg"))
	env.tool.shotCapture = func(ctx context.Context, args json.RawMessage) (captureOutcome, error) {
		env.captures++
		return captureOutcome{file: file},
			&ToolError{Tool: "screenshot", Kind: "execution", Err: errors.New("fake capture failure")}
	}
	res, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("salvage = %v, want tree-only result", err)
	}
	if _, serr := os.Stat(file); !os.IsNotExist(serr) {
		t.Errorf("salvage left inner file %s", file)
	}
	s := parseGroundSummary(t, res)
	if s.ScreenshotError == "" || len(s.Elements) == 0 {
		t.Errorf("summary = %+v, want screenshot_error + elements", s)
	}
	if strings.Contains(res.Text, file) {
		t.Errorf("salvage summary names the deleted file: %s", res.Text)
	}
	if len(groundSnapshots.snapshots) != 1 {
		t.Errorf("snapshots = %d, want 1 salvaged", len(groundSnapshots.snapshots))
	}
}

func TestScreenshotNoVisionDenialDeletesFinal(t *testing.T) {
	// D9 screenshot leg: residual post-write no-vision denial
	// deletes its own final file before returning.
	env := newFakeScreenshotEnv(t)
	ctx := WithVisionInfo(context.Background(), "or-free", "or-free")
	_, err := env.tool.ExecuteResult(ctx, json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("no-vision screenshot = nil, want denial")
	}
	entries, rerr := os.ReadDir(filepath.Join(env.home, ".orion", "screenshots"))
	if rerr != nil {
		t.Fatal(rerr)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "screenshot-") {
			t.Errorf("no-vision denial left final file %s", e.Name())
		}
	}
}
