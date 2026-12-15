// Package tools — launch (owner order 2026-12-14): first-class
// app / file / URL opening with an ordered fallback chain and an
// honest report of what was tried.
//
// Coordinates are never the primary path: the old way (input
// clicks on a dock icon, or a KWin-only cursor oracle that hard-
// fails on GNOME) is what broke the Firefox open on 2026-12-14
// (171k tokens, 12 steps, KWin oracle error on GNOME). This tool
// starts things the way a desktop session does:
//
//	app   : .desktop entry (Exec) → gtk-launch → flatpak run →
//	        snap run → direct binary → /bin/sh nohup
//	url   : xdg-open → gio open → known browser binary → nohup
//	file  : xdg-open → gio open → nohup (file must exist)
//	binary: the binary in PATH (or an absolute path) → nohup
//
// Snap apps (desktop entry under the snapd applications dir, an
// Exec/binary under /snap/, or `snap run`) are started through
// `systemd-run --user --scope` — the path proven manually on the
// owner's laptop 2026-12-15, after a direct snap launch died
// while reporting a live pid. When systemd-run is unavailable the
// direct launch is still tried, labelled as such, and held to
// the same verification; it never reports fake success.
//
// Every candidate in the chain is tried at most ONCE per call and
// the result names what was attempted, what failed and why — the
// model gets an actionable next step instead of an opaque error.
// A failed call does not retry itself: the error says do not
// repeat the same call; switch method (kind=binary with a full
// path, a different target spelling) or report it missing.
//
// Detached start: setsid, stdio to /dev/null, wait reaped in a
// goroutine. The environment is the daemon's own through the
// scrubEnv choke-point (DISPLAY / WAYLAND_DISPLAY /
// DBUS_SESSION_BUS_ADDRESS / XAUTHORITY survive scrubbing and
// are what makes a GUI app appear on the owner's screen; the
// daemon's credentials do not — the browser auto fallback
// reaches a real chrome/firefox through this path, so an
// unscrubbed env here reopens audit P1-3); nothing is launched
// with a model-supplied environment.
//
// Verification: a pid alive at the first instant proves nothing
// (snap wrappers and xdg-open exit immediately — 2026-12-15 the
// result said "pid running" with no firefox process at all).
// "process" requires the started pid, or a new /proc process
// matching the candidate, still present after a settle period
// inside wait_ms. A candidate whose pid exited with no matching
// process by the deadline is a failure and the chain falls
// through to the next method. A new window title (wmctrl, when
// available) is reported separately; tab/media playback is
// never verified here. Every result carries a claim limit: what
// the model may and may not claim from it.
//
// RiskClass: destructive (execs local programs). Plan mode
// refuses it and the child registry excludes it like the other
// exec-class tools.
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/irfan/orion/internal/launchargs"
	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/permissions"
)

func init() {
	RegisterFactory("launch", func(deps ToolDeps) (Tool, error) { return newLaunchTool(), nil })
}

const (
	launchDefaultWaitMs = 1200
	launchMaxWaitMs     = 5000
	launchMaxTargetLen  = 512
	launchMaxArgs       = 16
	launchMaxArgLen     = 256
	launchQueryTimeout  = 2 * time.Second
)

type launchTool struct {
	mu sync.Mutex // serialises attempts (a launch is a user-visible action)

	// Seams, overridable in tests. Defaults run the real system.
	start func(cmd string, args []string, extraEnv []string) (int, error)
	// startShell runs one POSIX-sh script that must echo the
	// background pid on success (the nohup fallback): unlike a
	// detached /bin/sh start, it reports "command not found" as an
	// error instead of a false success (owner live check
	// 2026-12-14: a missing app must not report "launched").
	startShell func(ctx context.Context, script string) (int, error)
	lookPath   func(string) (string, error)
	readDir    func(string) ([]os.DirEntry, error)
	readFile   func(string) ([]byte, error)
	stat       func(string) (os.FileInfo, error)
	procScan   func() []launchProc
	// pidAlive and windowScan are the verification seams.
	// windowScan returns current window titles and whether a
	// window list could be read at all (false = not checked,
	// e.g. Wayland without wmctrl — reported honestly).
	pidAlive   func(int) bool
	windowScan func() ([]string, bool)
	now        func() time.Time
	runQuery   func(ctx context.Context, name string, args ...string) (string, error)
	getenv     func(string) string
}

type launchProc struct {
	PID int
	Cmd string
}

func newLaunchTool() *launchTool {
	lt := &launchTool{
		start:      launchStartDetached,
		startShell: launchStartShell,
		lookPath:   exec.LookPath,
		readDir:    os.ReadDir,
		readFile:   os.ReadFile,
		stat:       os.Stat,
		procScan:   launchScanProcs,
		pidAlive:   launchPIDAlive,
		now:        time.Now,
		runQuery:   launchRunQuery,
		getenv:     os.Getenv,
	}
	lt.windowScan = lt.scanWindowTitles
	return lt
}

// scanWindowTitles lists window titles via wmctrl -l (X11 /
// XWayland). No wmctrl, or it failing, means "not checked" —
// never an invented empty desktop.
func (t *launchTool) scanWindowTitles() ([]string, bool) {
	p, err := t.lookPath("wmctrl")
	if err != nil {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), launchQueryTimeout)
	defer cancel()
	out, err := t.runQuery(ctx, p, "-l")
	if err != nil {
		return nil, false
	}
	var titles []string
	for _, line := range strings.Split(out, "\n") {
		// wmctrl -l: <id> <desktop> <host> <title...>
		f := strings.Fields(line)
		if len(f) >= 4 {
			titles = append(titles, strings.Join(f[3:], " "))
		}
	}
	return titles, true
}

func (t *launchTool) Name() string { return "launch" }

func (t *launchTool) RiskClass() permissions.Class { return permissions.ClassDestructive }

func (t *launchTool) Description() string {
	return "Open an app, file or URL on the desktop with fallbacks: app name or .desktop id (desktop entry → gtk-launch → flatpak → snap → binary → nohup; snap apps run via systemd-run --user --scope), file or URL (xdg-open → gio open → browser/nohup). Returns the method that started it, the pid, and exactly what was verified (sustained process, window title) versus not verified (tab/media playback is never verified by launch). The result's claim limit is binding: never claim an app/window/tab is open or media is playing beyond the verified line — verify with screenshot/ground first. On failure lists what was tried and the next action. Do not use input clicks on icons to launch."
}

func (t *launchTool) Definition() model.ToolDefinition {
	return model.ToolDefinition{
		Name:        t.Name(),
		Description: t.Description(),
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"target": map[string]any{"type": "string", "description": "App name or .desktop id (e.g. \"firefox\", \"org.gnome.Nautilus\"), a file path, a URL (http/https), or a program name/path for kind=binary."},
				"kind":   map[string]any{"type": "string", "description": "auto (default: URL → file → app → binary) | app | file | url | binary"},
				"args": map[string]any{
					"type":        "array",
					"items":       map[string]any{"type": "string"},
					"description": "Extra arguments appended to the program (app/binary only, max 16).",
				},
				"wait_ms": map[string]any{"type": "integer", "description": "How long to wait for process/window confirmation (default 1200, max 5000, 0 = do not wait)."},
			},
			"required": []string{"target"},
		},
	}
}

func (t *launchTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	a, perr := launchargs.Parse(args)
	if perr != nil {
		return "", &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: perr}
	}
	if err := ctx.Err(); err != nil {
		return "", &ToolError{Tool: t.Name(), Kind: "timeout", Err: err}
	}
	waitMs := a.WaitMs
	if waitMs == 0 {
		waitMs = launchDefaultWaitMs
	}
	msg, err := t.launchTarget(ctx, a.Kind, a.Target, a.Args, waitMs)
	if err != nil {
		return "", &ToolError{Tool: t.Name(), Kind: "execution", Err: err}
	}
	return msg, nil
}

// launchTarget runs the ordered fallback chain for one target and
// returns the human-readable outcome. It is also called by the
// browser tool's auto action (real browser window fallback).
func (t *launchTool) launchTarget(ctx context.Context, kind, target string, extra []string, waitMs int) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if kind == "" {
		kind = "auto"
	}
	if waitMs == 0 {
		waitMs = launchDefaultWaitMs
	}
	if kind == "auto" {
		kind = t.detectKind(target)
	}
	if kind == "file" {
		p := launchResolveFile(target)
		if _, err := t.stat(p); err != nil {
			return "", fmt.Errorf("launch %q: file not found (%v) — next: check the path with file_list/file_read, then open it with kind=app and args=[<path>]; do not call launch again with the same target and kind", target, err)
		}
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	attempts := t.candidates(ctx, kind, target, extra)
	if len(attempts) == 0 {
		return "", fmt.Errorf("launch %q: nothing to try (kind=%s). %s", target, kind, launchHint(target, kind))
	}

	baseline := t.procScan()
	baseWindows, baseWindowsOK := t.windowScan()
	var fails []launchFail
	for _, c := range attempts {
		if err := ctx.Err(); err != nil {
			fails = append(fails, launchFail{c.mode, "cancelled: " + err.Error()})
			break
		}
		var pid int
		var err error
		if c.script != "" {
			pid, err = t.startShell(ctx, c.script)
		} else {
			pid, err = t.start(c.cmd, c.args, c.env)
		}
		if err != nil && c.directCmd != "" {
			// systemd-run itself failed to start: name it and
			// try the direct snap launch under the same
			// verification instead of silently losing the method.
			fails = append(fails, launchFail{c.mode, "systemd-run failed to start: " + err.Error()})
			pid, err = t.start(c.directCmd, c.directArgs, c.env)
			if err == nil {
				c.mode = strings.Replace(c.mode, " via systemd-run --user --scope", " (systemd-run failed: direct launch)", 1)
			}
		}
		if err != nil {
			fails = append(fails, launchFail{c.mode, err.Error()})
			continue
		}
		bind := c.bind
		if len(bind) == 0 {
			bind = c.expect
		}
		if c.note != "" {
			bind = append(append([]string{}, bind...), c.note)
		}
		v := t.verify(pid, c.expect, bind, baseline, baseWindows, baseWindowsOK, time.Duration(waitMs)*time.Millisecond)
		if v.state == launchDied && v.windowTitle == "" {
			// Started, then exited with no matching process and
			// no new bound window: that method failed (the
			// 2026-12-15 snap death). Fall through instead of
			// reporting a launch. A bound window means the app
			// opened (hand-off) — retrying would double-launch.
			why := fmt.Sprintf("started pid %d exited, no matching process within %dms", pid, waitMs)
			if v.windowUnbound != "" {
				why += fmt.Sprintf("; new window %q seen but not bound to this app", v.windowUnbound)
			}
			fails = append(fails, launchFail{c.mode, why})
			continue
		}
		var b strings.Builder
		headline := "started"
		if v.state == launchVerified || v.windowTitle != "" {
			headline = "launched"
		}
		fmt.Fprintf(&b, "%s %q via %s: pid %d", headline, target, c.mode, pid)
		if c.note != "" {
			fmt.Fprintf(&b, " (%s)", c.note)
		}
		b.WriteString(launchVerifyReport(v, waitMs))
		if len(fails) > 0 {
			fmt.Fprintf(&b, "; skipped: %s", launchFormatFails(fails))
		}
		return b.String(), nil
	}
	return "", fmt.Errorf(
		"launch %q failed — tried %d method(s): %s. next: %s (do not repeat this same call; pick another method or tell the owner it is not installed)",
		target, len(fails), launchFormatFails(fails), launchHint(target, kind))
}

type launchFail struct{ mode, why string }

func launchFormatFails(fs []launchFail) string {
	parts := make([]string, 0, len(fs))
	for _, f := range fs {
		parts = append(parts, fmt.Sprintf("%s: %s", f.mode, launchOneLine(f.why)))
	}
	return strings.Join(parts, " | ")
}

func launchOneLine(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\n", " "), "\r", " ")
	s = strings.TrimSpace(s)
	if len(s) > 220 {
		s = s[:220] + "…"
	}
	return s
}

// detectKind resolves kind=auto: URL → file → app → binary.
// A target that names neither a URL nor an existing path is tried
// as an app name first (the common case: "firefox").
func (t *launchTool) detectKind(target string) string {
	if u, err := url.Parse(target); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		return "url"
	}
	if strings.HasPrefix(target, "file://") {
		return "file"
	}
	if strings.HasPrefix(target, "/") || strings.HasPrefix(target, "~/") || strings.HasPrefix(target, "./") {
		return "file"
	}
	if strings.HasSuffix(strings.ToLower(target), ".desktop") {
		return "app"
	}
	if _, err := t.lookPath(target); err == nil {
		// A program on PATH with that exact name is a binary,
		// but an app name can share a binary name ("firefox") —
		// the app candidates (desktop entry → flatpak → snap →
		// binary → nohup) still cover it, so app is the richer
		// try list. Binary is the fallback inside it.
		return "app"
	}
	return "app"
}

type launchCandidate struct {
	mode   string
	cmd    string
	args   []string
	env    []string
	expect []string // process name tokens that confirm it started
	// bind tokens a new window title must contain to count as
	// this app's window; defaults to expect (+ note) when empty.
	bind []string
	note string
	// directCmd/directArgs: the unscoped form of a snap
	// candidate, retried (labelled) if systemd-run fails to start.
	directCmd  string
	directArgs []string
	// snap marks a snap app: maybeScope wraps it in
	// systemd-run --user --scope before it is tried.
	snap bool
	// script is the nohup fallback: a POSIX-sh script that checks
	// the command exists (command -v), starts it with nohup in the
	// background and echoes the pid. cmd/args are unused then.
	script string
}

var launchBrowserNames = []string{"xdg-open", "gio", "google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "firefox"}

func (t *launchTool) candidates(ctx context.Context, kind, target string, extra []string) []launchCandidate {
	switch kind {
	case "url":
		return t.urlCandidates(target)
	case "file":
		return t.fileCandidates(target)
	case "binary":
		return t.binaryCandidates(target, extra)
	case "app":
		return t.appCandidates(ctx, target, extra)
	}
	return nil
}

// launchEffectiveProgram returns the program an Exec/command
// line actually runs, skipping an `env` prefix (options and
// VAR=value assignments — the real snapd form is
// `env BAMF_DESKTOP_FILE_HINT=... /snap/bin/firefox %u`, where
// Exec[0]="env" is not the app). Returns the remaining argv.
func launchEffectiveProgram(argv []string) []string {
	if len(argv) == 0 || filepath.Base(argv[0]) != "env" {
		return argv
	}
	rest := argv[1:]
	for len(rest) > 0 {
		tok := rest[0]
		switch {
		case tok == "--":
			return rest[1:]
		case tok == "-u" || tok == "--unset":
			if len(rest) < 2 {
				return nil
			}
			rest = rest[2:]
		case strings.HasPrefix(tok, "-"):
			rest = rest[1:] // -i, -0, --ignore-environment, --unset=X, …
		case launchIsEnvAssignment(tok):
			rest = rest[1:]
		default:
			return rest
		}
	}
	return nil
}

func launchIsEnvAssignment(tok string) bool {
	name, _, ok := strings.Cut(tok, "=")
	if !ok || name == "" {
		return false
	}
	for i, r := range name {
		if r == '_' || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') || (i > 0 && '0' <= r && r <= '9') {
			continue
		}
		return false
	}
	return true
}

// launchExpectForExec derives the process token that confirms an
// Exec line started, from its effective program: `env …
// /snap/bin/firefox` → "firefox" (never "env"), `snap run
// firefox` → "firefox", `flatpak run org.mozilla.firefox` →
// "firefox".
func launchExpectForExec(argv []string) []string {
	prog := launchEffectiveProgram(argv)
	if len(prog) == 0 {
		return nil
	}
	base := filepath.Base(prog[0])
	if (base == "snap" || base == "flatpak") && len(prog) > 2 && prog[1] == "run" {
		return []string{strings.ToLower(lastSegment(prog[2]))}
	}
	return []string{base}
}

// launchIsSnapCmd reports whether a command line is a snap app:
// a binary under /snap/, `snap run …`, or either behind an
// `env VAR=…` desktop Exec prefix. Detection is by the actual
// command, never by the app's friendly name.
func launchIsSnapCmd(cmd string, args []string) bool {
	prog := launchEffectiveProgram(append([]string{cmd}, args...))
	if len(prog) == 0 {
		return false
	}
	if strings.HasPrefix(prog[0], "/snap/") {
		return true
	}
	return filepath.Base(prog[0]) == "snap" && len(prog) > 1 && prog[1] == "run"
}

// maybeScope wraps a snap candidate in `systemd-run --user
// --scope` (the manual launch proven on the owner's laptop).
// Without systemd-run the candidate stays direct but is labelled
// honestly; strict verification then decides success, so an
// unavailable scope can never become a fake "launched".
func (t *launchTool) maybeScope(c launchCandidate) launchCandidate {
	if c.script != "" || (!c.snap && !launchIsSnapCmd(c.cmd, c.args)) {
		return c
	}
	p, err := t.lookPath("systemd-run")
	if err != nil {
		c.mode += " (snap; systemd-run unavailable: direct launch)"
		return c
	}
	c.mode += " via systemd-run --user --scope"
	c.directCmd, c.directArgs = c.cmd, c.args
	c.args = append([]string{"--user", "--scope", "--", c.cmd}, c.args...)
	c.cmd = p
	return c
}

// Held (fix round 1): xdg-open/gio delegate to the default
// handler unscoped — if that handler is a snap app it bypasses
// the systemd scope, and an already-running handler makes the
// result unverified (honestly reported, claim-gated). Scoping it
// needs default-handler resolution (xdg-settings/mimeapps →
// desktop entry → snap?) before reordering the chain; not done
// here rather than guessing the handler.
func (t *launchTool) urlCandidates(raw string) []launchCandidate {
	var out []launchCandidate
	if p, err := t.lookPath("xdg-open"); err == nil {
		out = append(out, launchCandidate{mode: "xdg-open", cmd: p, args: []string{raw}, expect: launchBrowserNames})
	}
	if p, err := t.lookPath("gio"); err == nil {
		out = append(out, launchCandidate{mode: "gio open", cmd: p, args: []string{"open", raw}, expect: launchBrowserNames})
	}
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "firefox"} {
		if p, err := t.lookPath(name); err == nil {
			out = append(out, t.maybeScope(launchCandidate{mode: "browser " + name, cmd: p, args: []string{raw}, expect: []string{name}}))
		}
	}
	out = append(out, launchCandidate{
		mode:   "shell nohup",
		script: launchShellScript("xdg-open", []string{raw}),
		expect: launchBrowserNames,
	})
	return out
}

// launchResolveFile turns ~/… and file:// URLs into a plain path.
func launchResolveFile(path string) string {
	resolved := path
	if strings.HasPrefix(resolved, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			resolved = filepath.Join(home, resolved[2:])
		}
	}
	if strings.HasPrefix(resolved, "file://") {
		if u, err := url.Parse(resolved); err == nil && u.Path != "" {
			resolved = u.Path
		}
	}
	return resolved
}

func (t *launchTool) fileCandidates(path string) []launchCandidate {
	resolved := launchResolveFile(path)
	// No expect tokens: the handler app is unknown (see the held
	// note on urlCandidates), so process verification cannot
	// confirm or refute it. A new window titled with the file
	// name still binds as window evidence.
	bind := []string{filepath.Base(resolved)}
	var out []launchCandidate
	if p, err := t.lookPath("xdg-open"); err == nil {
		out = append(out, launchCandidate{mode: "xdg-open", cmd: p, args: []string{resolved}, bind: bind})
	}
	if p, err := t.lookPath("gio"); err == nil {
		out = append(out, launchCandidate{mode: "gio open", cmd: p, args: []string{"open", resolved}, bind: bind})
	}
	out = append(out, launchCandidate{
		mode:   "shell nohup",
		script: launchShellScript("xdg-open", []string{resolved}),
		bind:   bind,
	})
	return out
}

func (t *launchTool) binaryCandidates(target string, extra []string) []launchCandidate {
	var out []launchCandidate
	if p, err := t.lookPath(target); err == nil {
		out = append(out, t.maybeScope(launchCandidate{mode: "binary", cmd: p, args: extra, expect: []string{filepath.Base(p)}}))
	}
	if strings.HasPrefix(target, "/") || strings.HasPrefix(target, "~/") {
		p := target
		if strings.HasPrefix(p, "~/") {
			if home, err := os.UserHomeDir(); err == nil {
				p = filepath.Join(home, p[2:])
			}
		}
		if fi, err := t.stat(p); err == nil && !fi.IsDir() {
			out = append(out, t.maybeScope(launchCandidate{mode: "binary", cmd: p, args: extra, expect: []string{filepath.Base(p)}}))
		}
	}
	out = append(out, launchCandidate{
		mode:   "shell nohup",
		script: launchShellScript(target, extra),
		expect: []string{filepath.Base(target)},
	})
	return out
}

// appCandidates builds the app chain: matched .desktop entries
// (Exec), gtk-launch, flatpak run, snap run, direct binary, shell
// nohup. gtk-launch is only added when a matching desktop id was
// found (it needs the id, not a friendly name).
func (t *launchTool) appCandidates(ctx context.Context, target string, extra []string) []launchCandidate {
	var out []launchCandidate
	entries := t.findDesktopEntries(target)
	for _, e := range entries {
		if e.Terminal {
			continue // launching an interactive terminal from a daemon is not a desktop-open
		}
		if len(e.Exec) == 0 {
			continue
		}
		cmd := e.Exec[0]
		if !strings.Contains(cmd, "/") {
			if p, err := t.lookPath(cmd); err == nil {
				cmd = p
			}
		}
		args := append(append([]string{}, e.Exec[1:]...), extra...)
		out = append(out, t.maybeScope(launchCandidate{mode: "desktop entry " + e.ID, cmd: cmd, args: args, expect: launchExpectForExec(e.Exec), note: e.Name, snap: e.Snap}))
	}
	if len(entries) > 0 {
		if p, err := t.lookPath("gtk-launch"); err == nil {
			out = append(out, t.maybeScope(launchCandidate{mode: "gtk-launch", cmd: p, args: []string{entries[0].ID}, expect: launchExpectForExec(entries[0].Exec), note: entries[0].Name, snap: entries[0].Snap}))
		}
	}
	if p, err := t.lookPath("flatpak"); err == nil {
		if id := t.flatpakAppID(ctx, target); id != "" {
			out = append(out, launchCandidate{mode: "flatpak run " + id, cmd: p, args: append([]string{"run", id}, extra...), expect: []string{strings.ToLower(lastSegment(id))}})
		}
	}
	if p, err := t.lookPath("snap"); err == nil {
		if name := t.snapName(ctx, target); name != "" {
			out = append(out, t.maybeScope(launchCandidate{mode: "snap run " + name, cmd: p, args: append([]string{"run", name}, extra...), expect: []string{name}, snap: true}))
		}
	}
	if p, err := t.lookPath(target); err == nil {
		out = append(out, t.maybeScope(launchCandidate{mode: "binary", cmd: p, args: extra, expect: []string{filepath.Base(p)}}))
	}
	out = append(out, launchCandidate{
		mode:   "shell nohup",
		script: launchShellScript(target, extra),
		expect: []string{filepath.Base(target)},
	})
	return out
}

type launchVerifyState int

const (
	launchVerified launchVerifyState = iota
	// launchUnverified: started, but nothing observable proves
	// it opened (no expect tokens, or a matching process was
	// already running). Reported plainly, never as success.
	launchUnverified
	// launchDied: the started pid exited and no new matching
	// process appeared by the deadline. The chain falls through.
	launchDied
)

type launchVerifyResult struct {
	state         launchVerifyState
	who           string // process evidence, when verified
	windowChecked bool
	windowNote    string // why the window was not checked
	windowTitle   string // a new window title bound to this app
	windowUnbound string // a new title that does not bind to this app
}

// verify polls the started pid and /proc for up to wait. Process
// evidence (pid alive, or a new process matching an expect
// token) must still hold after a settle period — half the wait,
// capped at 600ms — so a wrapper that exits immediately (snap,
// xdg-open) is not "running". Evidence first seen at the
// deadline edge is not sustained: polling extends up to one
// settle period past the deadline to prove it, or it does not
// count. A matching process that was already in the baseline is
// "already running": unverified, not died, and not proof this
// launch opened anything new.
//
// Window evidence needs a successful baseline scan AND a new
// title bound to this app (bind tokens); an unbound new title
// is reported as such and grants no claim. The window scan
// grace-polls briefly past the process check, because a snap
// window can appear after the process evidence settles.
func (t *launchTool) verify(pid int, expect, bind []string, baseline []launchProc, baseWindows []string, baseWindowsOK bool, wait time.Duration) launchVerifyResult {
	res := launchVerifyResult{state: launchUnverified}
	if wait <= 0 {
		return res
	}
	settle := wait / 2
	if settle > 600*time.Millisecond {
		settle = 600 * time.Millisecond
	}
	deadline := t.now().Add(wait)
	hardDeadline := deadline.Add(settle)
	basePIDs := make(map[int]bool, len(baseline))
	baseMatch := false
	for _, p := range baseline {
		basePIDs[p.PID] = true
		if launchProcMatches(p, expect) {
			baseMatch = true
		}
	}
	var firstSeen time.Time
	for {
		who := ""
		if pid > 0 && t.pidAlive(pid) {
			who = fmt.Sprintf("pid %d", pid)
		} else {
			for _, p := range t.procScan() {
				if basePIDs[p.PID] {
					continue
				}
				if tok, ok := launchProcMatchToken(p, expect); ok {
					who = fmt.Sprintf("%q (pid %d)", tok, p.PID)
					break
				}
			}
		}
		now := t.now()
		if who != "" {
			if firstSeen.IsZero() {
				firstSeen = now
			}
			if now.Sub(firstSeen) >= settle {
				res.state = launchVerified
				res.who = who
				break
			}
			if !now.Before(hardDeadline) {
				break // seen, but never sustained: unverified
			}
		} else {
			firstSeen = time.Time{}
			if !now.Before(deadline) {
				if len(expect) > 0 && !baseMatch {
					res.state = launchDied
				}
				break
			}
		}
		time.Sleep(40 * time.Millisecond)
	}
	if !baseWindowsOK {
		res.windowNote = "baseline window scan unavailable"
		return res
	}
	graceEnd := t.now().Add(400 * time.Millisecond)
	for scans := 0; ; scans++ {
		titles, ok := t.windowScan()
		if !ok {
			res.windowNote = "no window-list tool in this session"
			return res
		}
		res.windowChecked = true
		for _, title := range launchNewWindowTitles(baseWindows, titles) {
			if launchTitleBinds(title, bind) {
				res.windowTitle = title
				return res
			}
			if res.windowUnbound == "" {
				res.windowUnbound = title
			}
		}
		if scans >= 4 || !t.now().Before(graceEnd) {
			return res
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// launchTitleBinds reports whether a window title names this
// app: a bind token appears in the title, compared with case,
// spaces and -/_/. separators removed ("google-chrome" binds
// "… - Google Chrome", "firefox" binds "… — Mozilla Firefox").
func launchTitleBinds(title string, bind []string) bool {
	norm := func(s string) string {
		return strings.NewReplacer(" ", "", "-", "", "_", "", ".", "").Replace(strings.ToLower(s))
	}
	nt := norm(title)
	for _, tok := range bind {
		if n := norm(tok); len(n) >= 3 && strings.Contains(nt, n) {
			return true
		}
	}
	return false
}

// launchProcMatchToken matches an expect token against a
// process command line by token, not substring: the token is a
// whole argv field, a field's basename, a path component, or a
// dotted-id suffix ("gio" does not match "legion", "firefox"
// does not match "firefox-helper" but matches the snap path
// /snap/firefox/<rev>/usr/lib/firefox/firefox).
func launchProcMatchToken(p launchProc, expect []string) (string, bool) {
	for _, tok := range expect {
		if tok == "" {
			continue
		}
		lt := strings.ToLower(tok)
		for _, field := range strings.Fields(p.Cmd) {
			lf := strings.ToLower(field)
			base := lf
			if i := strings.LastIndex(lf, "/"); i >= 0 {
				base = lf[i+1:]
			}
			if base == lt || strings.HasSuffix(base, "."+lt) || strings.Contains(lf, "/"+lt+"/") {
				return tok, true
			}
		}
	}
	return "", false
}

func launchProcMatches(p launchProc, expect []string) bool {
	_, ok := launchProcMatchToken(p, expect)
	return ok
}

// launchNewWindowTitles returns titles not in the baseline
// (multiset difference), in scan order.
func launchNewWindowTitles(base, now []string) []string {
	seen := make(map[string]int, len(base))
	for _, title := range base {
		seen[title]++
	}
	var out []string
	for _, title := range now {
		if seen[title] > 0 {
			seen[title]--
			continue
		}
		out = append(out, title)
	}
	return out
}

// launchVerifyReport renders what was verified, what was not,
// and the claim limit the model must obey. Tab/media playback
// is never verified by launch, so it is always in the not-claim
// list; an unverified launch forbids the open claim outright.
func launchVerifyReport(v launchVerifyResult, waitMs int) string {
	var b strings.Builder
	switch {
	case v.state == launchVerified:
		fmt.Fprintf(&b, "; verification: process %s running (sustained, not just started)", v.who)
	default:
		fmt.Fprintf(&b, "; verification: unverified — no sustained process confirmation within %dms", waitMs)
	}
	switch {
	case !v.windowChecked:
		note := v.windowNote
		if note == "" {
			note = "no window-list tool in this session"
		}
		fmt.Fprintf(&b, "; window: not checked (%s)", note)
	case v.windowTitle != "":
		fmt.Fprintf(&b, "; window: verified %q", v.windowTitle)
	case v.windowUnbound != "":
		fmt.Fprintf(&b, "; window: new window %q seen but not bound to this app (not verified)", v.windowUnbound)
	default:
		b.WriteString("; window: none seen")
	}
	b.WriteString("; tab/media playback: not verified")
	switch {
	case v.state != launchVerified && v.windowTitle == "":
		b.WriteString("; claim limit: do NOT claim it opened and do NOT claim success — Do NOT relaunch the same target; check once with screenshot or ground first, then tell the user it could not be confirmed")
	case v.windowTitle == "":
		b.WriteString("; claim limit: you may say the process is running; do NOT claim a window/tab is open or media is playing — verify with screenshot or ground first")
	default:
		b.WriteString("; claim limit: you may say that window is open; do NOT claim media is playing — verify playback with screenshot or ground first")
	}
	return b.String()
}

// launchHint is the actionable next step on failure (owner order:
// every failure returns a next-step hint).
func launchHint(target, kind string) string {
	base := "use shell_exec to run it directly (e.g. run the binary with its full path); check `ls /usr/share/applications/*.desktop` or `flatpak list` / `snap list` to see the app's real name"
	switch kind {
	case "url":
		base = "check the URL is reachable with web_fetch; open it in the browser with the browser tool (action=auto) or `xdg-open` via shell_exec"
	case "file":
		base = "check the path exists with file_list/file_read, then open it with the right app (launch kind=app + the app name and args=[the file])"
	case "binary":
		base = "check the binary name with shell_exec `command -v <name>` or use the full path (kind=binary, target=/full/path)"
	}
	return base + "; do not call launch again with the same target and kind"
}

// ---- desktop entries ------------------------------------------------

type launchDesktopEntry struct {
	ID       string
	Name     string
	Exec     []string
	Terminal bool
	// Snap: entry lives in the snapd applications dir or its
	// Exec is a snap command — scope-launch it.
	Snap bool
}

func launchDesktopDirs(t *launchTool) []string {
	home, _ := os.UserHomeDir()
	dataHome := t.getenv("XDG_DATA_HOME")
	if dataHome == "" && home != "" {
		dataHome = filepath.Join(home, ".local", "share")
	}
	dirs := []string{}
	add := func(d string) {
		if d == "" {
			return
		}
		for _, have := range dirs {
			if have == d {
				return
			}
		}
		dirs = append(dirs, d)
	}
	if dataHome != "" {
		add(filepath.Join(dataHome, "applications"))
	}
	if home != "" {
		add(filepath.Join(home, ".local", "share", "flatpak", "exports", "share", "applications"))
	}
	add("/var/lib/flatpak/exports/share/applications")
	add("/var/lib/snapd/desktop/applications")
	dataDirs := t.getenv("XDG_DATA_DIRS")
	if dataDirs == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}
	for _, d := range strings.Split(dataDirs, ":") {
		add(filepath.Join(strings.TrimSpace(d), "applications"))
	}
	return dirs
}

// findDesktopEntries matches target against the desktop ids,
// Name fields and the Exec binary name; exact id/name matches
// come first, then contains-matches by id. Capped at 4 entries.
func (t *launchTool) findDesktopEntries(target string) []launchDesktopEntry {
	want := strings.ToLower(strings.TrimSpace(target))
	want = strings.TrimSuffix(want, ".desktop")
	if want == "" {
		return nil
	}
	type scored struct {
		e     launchDesktopEntry
		score int
	}
	var found []scored
	seenID := map[string]bool{}
	for _, dir := range launchDesktopDirs(t) {
		ents, err := t.readDir(dir)
		if err != nil {
			continue
		}
		for _, de := range ents {
			if de.IsDir() || !strings.HasSuffix(strings.ToLower(de.Name()), ".desktop") {
				continue
			}
			id := strings.TrimSuffix(de.Name(), ".desktop")
			if seenID[id] {
				continue
			}
			raw, err := t.readFile(filepath.Join(dir, de.Name()))
			if err != nil {
				continue
			}
			e, ok := parseLaunchDesktop(raw, id)
			if !ok {
				continue
			}
			e.Snap = dir == "/var/lib/snapd/desktop/applications" ||
				(len(e.Exec) > 0 && launchIsSnapCmd(e.Exec[0], e.Exec[1:]))
			score := 0
			lid := strings.ToLower(id)
			lname := strings.ToLower(e.Name)
			execBase := ""
			if prog := launchEffectiveProgram(e.Exec); len(prog) > 0 {
				execBase = strings.ToLower(filepath.Base(prog[0]))
			}
			switch {
			case lid == want:
				score = 100
			case lname == want:
				score = 90
			case execBase == want:
				score = 80
			case strings.HasSuffix(lid, "."+want) || strings.HasSuffix(lid, "-"+want):
				score = 60
			case strings.Contains(lid, want) || strings.Contains(lname, want):
				score = 40
			}
			if score == 0 {
				continue
			}
			seenID[id] = true
			found = append(found, scored{e: e, score: score})
		}
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].score > found[j].score })
	out := make([]launchDesktopEntry, 0, 4)
	for _, f := range found {
		if len(out) == 4 {
			break
		}
		out = append(out, f.e)
	}
	return out
}

// parseLaunchDesktop reads the [Desktop Entry] section: Name (first
// unlocalized), Exec (field codes stripped), Terminal. Type must be
// Application if present.
func parseLaunchDesktop(raw []byte, id string) (launchDesktopEntry, bool) {
	e := launchDesktopEntry{ID: id}
	inEntry := false
	sawSection := false
	typeSeen := ""
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimRight(line, "\r")
		s := strings.TrimSpace(line)
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		if strings.HasPrefix(s, "[") {
			if sawSection && inEntry {
				break // the [Desktop Entry] section ended
			}
			if s == "[Desktop Entry]" {
				inEntry = true
				sawSection = true
			} else {
				inEntry = false
			}
			continue
		}
		if !inEntry {
			continue
		}
		k, v, ok := strings.Cut(s, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch k {
		case "Name":
			if e.Name == "" {
				e.Name = v
			}
		case "Exec":
			e.Exec = launchSplitExec(v)
		case "Terminal":
			e.Terminal = strings.EqualFold(v, "true")
		case "Type":
			typeSeen = v
		}
	}
	if !sawSection || len(e.Exec) == 0 || (typeSeen != "" && typeSeen != "Application") {
		return launchDesktopEntry{}, false
	}
	return e, true
}

// launchSplitExec splits a .desktop Exec line the way the desktop
// entry spec quotes arguments, then strips the field codes (%f,
// %U, %i, … and %%). No shell expansion happens here.
func launchSplitExec(exec string) []string {
	var out []string
	var cur strings.Builder
	started := false
	inSingle, inDouble, escaped := false, false, false
	flush := func() {
		if started {
			out = append(out, cur.String())
			cur.Reset()
			started = false
		}
	}
	for _, r := range exec {
		if escaped {
			cur.WriteRune(r)
			started = true
			escaped = false
			continue
		}
		switch {
		case r == '\\' && !inSingle:
			if inDouble {
				cur.WriteRune(r)
				started = true
				continue
			}
			escaped = true
			started = true
		case r == '\'' && !inDouble:
			inSingle = !inSingle
			started = true
		case r == '"' && !inSingle:
			inDouble = !inDouble
			started = true
		case (r == ' ' || r == '\t') && !inSingle && !inDouble:
			flush()
		default:
			cur.WriteRune(r)
			started = true
		}
	}
	flush()
	// Field codes: a token that is only a field code is dropped; in
	// other tokens the code is removed (%U → "", %%) → %.
	cleaned := make([]string, 0, len(out))
	for _, tok := range out {
		if launchIsFieldCode(tok) {
			continue
		}
		tok = launchStripFieldCodes(tok)
		if tok == "" {
			continue
		}
		cleaned = append(cleaned, tok)
	}
	return cleaned
}

func launchIsFieldCode(tok string) bool {
	if len(tok) != 2 || tok[0] != '%' {
		return false
	}
	return strings.ContainsRune("fFuUdDnNickvm", rune(tok[1]))
}

func launchStripFieldCodes(tok string) string {
	if !strings.Contains(tok, "%") {
		return tok
	}
	var b strings.Builder
	for i := 0; i < len(tok); i++ {
		if tok[i] == '%' && i+1 < len(tok) {
			switch tok[i+1] {
			case '%':
				b.WriteByte('%')
				i++
				continue
			case 'f', 'F', 'u', 'U', 'd', 'D', 'n', 'N', 'i', 'c', 'k', 'v', 'm':
				i++
				continue
			}
		}
		b.WriteByte(tok[i])
	}
	return b.String()
}

func (t *launchTool) flatpakAppID(ctx context.Context, target string) string {
	qctx, cancel := context.WithTimeout(ctx, launchQueryTimeout)
	defer cancel()
	out, err := t.runQuery(qctx, "flatpak", "list", "--app", "--columns=application")
	if err != nil {
		return ""
	}
	want := strings.ToLower(strings.TrimSuffix(target, ".desktop"))
	for _, line := range strings.Split(out, "\n") {
		id := strings.TrimSpace(line)
		if id == "" {
			continue
		}
		lid := strings.ToLower(id)
		if lid == want || lid == want+".desktop" || lastSegment(lid) == want || strings.Contains(lid, want) {
			return id
		}
	}
	return ""
}

func (t *launchTool) snapName(ctx context.Context, target string) string {
	qctx, cancel := context.WithTimeout(ctx, launchQueryTimeout)
	defer cancel()
	out, err := t.runQuery(qctx, "snap", "list")
	if err != nil {
		return ""
	}
	want := strings.ToLower(target)
	lines := strings.Split(out, "\n")
	for i, line := range lines {
		if i == 0 {
			continue // header
		}
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if strings.ToLower(f[0]) == want {
			return f[0]
		}
	}
	return ""
}

func lastSegment(id string) string {
	if i := strings.LastIndexAny(id, "./"); i >= 0 {
		return id[i+1:]
	}
	return id
}

// launchShellScript builds the nohup fallback: command -v proves
// the program exists (a missing one is an error, not a silent
// background failure), nohup starts it detached, and $! is echoed
// for process verification.
func launchShellScript(cmd string, args []string) string {
	var b strings.Builder
	b.WriteString("command -v ")
	b.WriteString(launchShellQuote(cmd))
	b.WriteString(" >/dev/null 2>&1 || { echo 'launch: command not found' >&2; exit 127; }; nohup ")
	b.WriteString(launchShellQuote(cmd))
	if len(args) > 0 {
		b.WriteString(" ")
		b.WriteString(launchShellArgs(args))
	}
	b.WriteString(" >/dev/null 2>&1 & echo $!")
	return b.String()
}

// launchStartShell runs the nohup script synchronously just long
// enough to learn the background pid (or the script's failure),
// then returns; the started program is not waited on.
func launchStartShell(ctx context.Context, script string) (int, error) {
	c := exec.CommandContext(ctx, "/bin/sh", "-c", script)
	c.Env = scrubEnv() // audit P1-3: no daemon credentials in the launched app (or its shell)
	out, err := c.Output()
	if err != nil {
		var ee *exec.ExitError
		reason := strings.TrimSpace(string(out))
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			reason = strings.TrimSpace(string(ee.Stderr))
		}
		if reason == "" {
			reason = err.Error()
		}
		return 0, fmt.Errorf("shell: %s", launchOneLine(reason))
	}
	pid, perr := strconv.Atoi(strings.TrimSpace(string(out)))
	if perr != nil || pid <= 0 {
		return 0, fmt.Errorf("shell: no pid from the launcher (%q)", strings.TrimSpace(string(out)))
	}
	return pid, nil
}

func launchShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func launchShellArgs(args []string) string {
	if len(args) == 0 {
		return ""
	}
	parts := make([]string, 0, len(args))
	for _, a := range args {
		parts = append(parts, launchShellQuote(a))
	}
	return strings.Join(parts, " ")
}

// ---- process helpers ------------------------------------------------

// launchStartDetached starts cmd with setsid and stdio on /dev/null,
// returns the pid and reaps it in the background (no zombies).
func launchStartDetached(cmd string, args []string, extraEnv []string) (int, error) {
	c := exec.Command(cmd, args...)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	c.Stdin, c.Stdout, c.Stderr = nil, nil, nil
	// Base is always the scrubbed env (audit P1-3) — never nil
	// (full inheritance) and never os.Environ(). extraEnv is
	// internal-only and appended after, so an explicit override
	// wins over the scrubbed base.
	c.Env = append(scrubEnv(), extraEnv...)
	if err := c.Start(); err != nil {
		return 0, err
	}
	pid := c.Process.Pid
	go func() { _ = c.Wait() }()
	return pid, nil
}

func launchScanProcs() []launchProc {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	out := make([]launchProc, 0, 64)
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 {
			continue
		}
		raw, err := os.ReadFile("/proc/" + e.Name() + "/cmdline")
		cmdline := ""
		if err == nil {
			cmdline = strings.TrimSpace(strings.ReplaceAll(string(raw), "\x00", " "))
		}
		if cmdline == "" {
			if c, err := os.ReadFile("/proc/" + e.Name() + "/comm"); err == nil {
				cmdline = strings.TrimSpace(string(c))
			}
		}
		if cmdline == "" {
			continue
		}
		out = append(out, launchProc{PID: pid, Cmd: cmdline})
	}
	return out
}

func launchPIDAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func launchRunQuery(ctx context.Context, name string, args ...string) (string, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", err
	}
	c := exec.CommandContext(ctx, path, args...)
	c.Env = scrubEnv() // audit P1-3: query helpers get no daemon credentials either
	out, err := c.Output()
	return string(out), err
}
