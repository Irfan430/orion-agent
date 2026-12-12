// Package tools — browser (P2-8c): one-shot headless Chromium via
// the DevTools protocol (CDP), config-gated OFF by default.
//
// Shape: navigate + extract, one call = one browser process.
// Launch headless with a throwaway profile, navigate, wait for
// load (bounded), run ONE fixed extraction script (title, final
// URL, visible text, links — all capped in-page and again here),
// kill the process group, delete the profile. No persistent
// session (state across calls would be a cookie/profile liability
// for no proven need) and no model-supplied JavaScript: arbitrary
// eval is a much larger surface than extraction, so the script is
// a constant in this file.
//
// Headless only, by construction: --headless is always in argv,
// DISPLAY/WAYLAND_DISPLAY are stripped from the child environment,
// and the profile is a fresh 0700 dir under the user cache —
// never the operator's browser profile or cookies. A visible
// window on the owner's screen is impossible through this tool.
//
// SSRF: the browser does its own DNS and follows its own
// redirects, so web_fetch's pinned dialer cannot be reused
// directly. The same rigour is applied at the two points CDP
// allows:
//   - before launch, the target URL is validated exactly like a
//     web_fetch target (http/https only, no credentials, host
//     resolved and EVERY address required public via isPublicIP
//     plus the deployment's trusted egress CIDRs — loopback,
//     private, link-local and metadata addresses refused, so the
//     daemon's own pprof/aggregator are unreachable);
//   - during the page load, Fetch-domain interception pauses
//     EVERY request (main frame, redirects, subresources) and
//     each is validated the same way before it is allowed to
//     proceed; a request to a non-public address is failed
//     inside the browser. Verdicts are cached per host for the
//     call. data:/blob:/about: subresources are allowed (inline
//     content, no network); every other scheme is blocked.
//
// Residual risk, stated plainly: the browser re-resolves DNS
// after our check, so a rebinding host could in principle answer
// public to us and private to the browser (web_fetch closes this
// by pinning the dial; an external browser cannot be pinned).
// The approval gate (ClassDestructive), config opt-in, throwaway
// profile and per-request interception bound that residual; it
// is the reason this tool is destructive-class, not network.
//
// data:text/html URLs are accepted as the main target: the markup
// is model-supplied, renders in an opaque origin, and touches no
// network or file — the offline rendering/proof path. file://
// and every other scheme are refused.
//
// Approval class: ClassDestructive, not ClassNetwork. The tool
// execs a local binary, writes a profile, and runs page JS with
// network egress — the shell_exec/file_write class. That also
// means plan mode refuses it and the child registry excludes it
// entirely (three controls, like image_generate/text_to_speech).
package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/permissions"
)

func init() {
	RegisterFactory("browser", func(deps ToolDeps) (Tool, error) {
		trusted, err := parseTrustedEgressCIDRs(deps.TrustedEgressCIDRs)
		if err != nil {
			return nil, fmt.Errorf("tools: browser: %w", err)
		}
		return newBrowserTool(deps.Browser, trusted)
	})
}

// BrowserDeps is the resolved browser configuration the app hands
// the tool through ToolDeps. Enabled false — the zero value —
// means the tool is OFF. Binary empty means auto-discover a
// Chromium-family binary in PATH at call time. NoSandbox adds
// --no-sandbox (for hosts where Chromium's sandbox cannot start,
// e.g. unprivileged user namespaces disabled and no setuid
// helper); it weakens renderer isolation, so it is an explicit
// operator opt-in, never a default or a silent retry.
type BrowserDeps struct {
	Enabled   bool
	Binary    string
	NoSandbox bool
}

const (
	// maxBrowserURLBytes caps the target URL (data: URLs carry
	// their markup inline, so this also caps inline page size).
	maxBrowserURLBytes = 32 * 1024
	// defaultBrowserMaxChars / maxBrowserMaxChars bound extracted
	// text returned to the model (web_fetch's ~8K default shape).
	defaultBrowserMaxChars = 8000
	maxBrowserMaxChars     = 32000
	// maxBrowserLinks bounds the link list in the result.
	maxBrowserLinks = 50
	// defaultBrowserWaitMs is the post-load settle time for
	// JS-rendered content; maxBrowserWaitMs caps the model's ask.
	defaultBrowserWaitMs = 500
	maxBrowserWaitMs     = 5000
)

// Timeouts, as vars so tests can shrink them. The tool timeout is
// the outer bound for the whole call (launch + navigate +
// extract); the step context remains above it.
var (
	browserLaunchTimeout = 15 * time.Second
	browserNavTimeout    = 20 * time.Second
	browserToolTimeout   = 60 * time.Second
)

// browserBinaryCandidates are auto-discovered in PATH order when
// config names no binary. Chromium-family only: the tool speaks
// CDP, Firefox does not.
var browserBinaryCandidates = []string{
	"chromium", "chromium-browser", "google-chrome",
	"google-chrome-stable", "brave", "brave-browser",
	"microsoft-edge", "microsoft-edge-stable",
}

// browserProcess is one launched browser: its loopback CDP port
// and an idempotent close that kills the process group and reaps
// it. stderrTail (when set) returns recent browser stderr for
// error messages.
type browserProcess struct {
	port       int
	stderrTail func() string
	close      func() error
}

type browserTool struct {
	deps    BrowserDeps
	trusted []*net.IPNet
	// start launches the browser and waits for its CDP port.
	// A field so tests can substitute the fake CDP server; the
	// production value is launchBrowser.
	start func(ctx context.Context, binary, profileDir string, noSandbox bool) (*browserProcess, error)
}

func newBrowserTool(deps BrowserDeps, trusted []*net.IPNet) (*browserTool, error) {
	return &browserTool{deps: deps, trusted: trusted, start: launchBrowser}, nil
}

func (t *browserTool) Name() string { return "browser" }

// RiskClass declares the tool destructive: it execs a local
// browser binary, runs page JavaScript, and makes network
// requests — see the package comment for why this is not merely
// ClassNetwork.
func (t *browserTool) RiskClass() permissions.Class { return permissions.ClassDestructive }

func (t *browserTool) Description() string {
	return "Open a web page in a headless browser (JavaScript executed) and return its title, visible text and links. Use for JS-rendered pages web_fetch cannot read. One page per call, no login/session state. Requires browser config; without it the tool reports not configured. Only public http/https URLs (and inline data:text/html) are allowed."
}

func (t *browserTool) Definition() model.ToolDefinition {
	return model.ToolDefinition{
		Name:        t.Name(),
		Description: t.Description(),
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"url": map[string]any{
					"type":        "string",
					"description": "Public http/https URL to open (or inline data:text/html markup).",
				},
				"max_chars": map[string]any{
					"type":        "integer",
					"description": "Max characters of page text to return (default 8000, max 32000).",
				},
				"wait_ms": map[string]any{
					"type":        "integer",
					"description": "Extra milliseconds to wait after load for JS rendering (default 500, max 5000; 0 for none).",
				},
			},
			"required": []string{"url"},
		},
	}
}

// Execute validates config, args and the target URL (SSRF guard)
// before anything is launched, then runs the one-shot browser
// session and shapes the extraction.
func (t *browserTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	if !t.deps.Enabled {
		return "", &ToolError{Tool: t.Name(), Kind: "execution", Err: fmt.Errorf(
			"browser is not configured: add a browser section to ~/.orion/config.json (\"browser\": {} enables the local headless Chromium) to enable it")}
	}
	var parsed struct {
		URL      string `json:"url"`
		MaxChars *int   `json:"max_chars"`
		WaitMs   *int   `json:"wait_ms"`
	}
	if err := json.Unmarshal(args, &parsed); err != nil {
		return "", &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: fmt.Errorf("url must be a string: %v", err)}
	}
	rawURL := strings.TrimSpace(parsed.URL)
	maxChars := defaultBrowserMaxChars
	if parsed.MaxChars != nil {
		maxChars = *parsed.MaxChars
	}
	if maxChars < 1 || maxChars > maxBrowserMaxChars {
		return "", &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: fmt.Errorf("max_chars must be between 1 and %d", maxBrowserMaxChars)}
	}
	waitMs := defaultBrowserWaitMs
	if parsed.WaitMs != nil {
		waitMs = *parsed.WaitMs
	}
	if waitMs < 0 || waitMs > maxBrowserWaitMs {
		return "", &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: fmt.Errorf("wait_ms must be between 0 and %d", maxBrowserWaitMs)}
	}

	runCtx, cancel := context.WithTimeout(ctx, browserToolTimeout)
	defer cancel()

	// SSRF guard BEFORE launch: a refused target never starts a
	// browser process.
	guard := newBrowserGuard(t.trusted)
	if err := guard.checkMainURL(runCtx, rawURL); err != nil {
		return "", &ToolError{Tool: t.Name(), Kind: "denied", Err: err}
	}

	binary, err := resolveBrowserBinary(t.deps.Binary)
	if err != nil {
		return "", &ToolError{Tool: t.Name(), Kind: "execution", Err: err}
	}
	profileDir, cleanupProfile, err := makeBrowserProfileDir()
	if err != nil {
		return "", &ToolError{Tool: t.Name(), Kind: "execution", Err: err}
	}
	defer cleanupProfile()

	proc, err := t.start(runCtx, binary, profileDir, t.deps.NoSandbox)
	if err != nil {
		return "", &ToolError{Tool: t.Name(), Kind: "execution", Err: err}
	}
	// Always reaped, whatever happens below.
	defer proc.close()

	page, loadTimedOut, err := t.drivePage(runCtx, proc, guard, rawURL, time.Duration(waitMs)*time.Millisecond)
	if err != nil {
		return "", &ToolError{Tool: t.Name(), Kind: "execution", Err: err}
	}
	return shapeBrowserResult(page, maxChars, loadTimedOut), nil
}

// resolveBrowserBinary resolves the configured binary (a PATH name
// or an absolute/~/ path) or auto-discovers a Chromium-family
// binary. Missing binary is a clear operator-facing error, never
// a silent fallback to something else.
func resolveBrowserBinary(configured string) (string, error) {
	configured = strings.TrimSpace(configured)
	if configured != "" {
		path := configured
		if strings.HasPrefix(path, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", fmt.Errorf("browser binary %q: %w", configured, err)
			}
			path = filepath.Join(home, path[2:])
		}
		resolved, err := exec.LookPath(path)
		if err != nil {
			return "", fmt.Errorf("browser binary %q not found: install a Chromium-family browser or set browser.binary to an installed one", configured)
		}
		return resolved, nil
	}
	for _, name := range browserBinaryCandidates {
		if resolved, err := exec.LookPath(name); err == nil {
			return resolved, nil
		}
	}
	return "", fmt.Errorf("no Chromium-family browser binary found in PATH (looked for %s): install one or set browser.binary", strings.Join(browserBinaryCandidates, ", "))
}

// makeBrowserProfileDir creates the throwaway profile under the
// user cache dir (0700). It deliberately avoids os.TempDir: snap
// Chromium gets a private /tmp, so a profile there is invisible
// to the daemon and DevToolsActivePort can never be read (proven
// on the deploy laptop 2026-12-11: /tmp profile → port file
// missing; home profile → CDP up). The cache dir is inside HOME,
// which snap and non-snap browsers both see.
func makeBrowserProfileDir() (string, func(), error) {
	cache, err := os.UserCacheDir()
	if err != nil || cache == "" {
		return "", nil, fmt.Errorf("browser profile dir: no user cache dir: %v", err)
	}
	base := filepath.Join(cache, "orion")
	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", nil, fmt.Errorf("browser profile dir: %w", err)
	}
	dir, err := os.MkdirTemp(base, "browser-profile-")
	if err != nil {
		return "", nil, fmt.Errorf("browser profile dir: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		os.RemoveAll(dir)
		return "", nil, fmt.Errorf("browser profile dir: %w", err)
	}
	return dir, func() { os.RemoveAll(dir) }, nil
}

// launchBrowser starts the headless browser and waits for its CDP
// endpoint (DevToolsActivePort in the profile dir). The process
// runs in its own group; close() SIGTERMs the group, escalates
// to SIGKILL, and Waits — no orphan Chromium survives a call,
// including on timeout or panic paths in the caller (deferred).
func launchBrowser(ctx context.Context, binary, profileDir string, noSandbox bool) (*browserProcess, error) {
	argv := []string{
		"--headless=new",
		"--disable-gpu",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-extensions",
		"--disable-sync",
		"--disable-dev-shm-usage",
		"--mute-audio",
		"--remote-debugging-address=127.0.0.1",
		"--remote-debugging-port=0",
		"--user-data-dir=" + profileDir,
	}
	if noSandbox {
		argv = append(argv, "--no-sandbox")
	}
	argv = append(argv, "about:blank")

	cmd := exec.Command(binary, argv...)
	// Headless by flag AND by environment: no display variables
	// reach the child, so there is no screen it could appear on.
	cmd.Env = browserChildEnv()
	stderr := &cappedBuffer{cap: 8192}
	cmd.Stderr = stderr
	cmd.Stdout = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("launch browser %q: %w", binary, err)
	}
	proc := &browserProcess{stderrTail: stderr.String}
	var once sync.Once
	proc.close = func() error {
		var err error
		once.Do(func() { err = reapBrowser(cmd) })
		return err
	}

	portFile := filepath.Join(profileDir, "DevToolsActivePort")
	deadline := time.Now().Add(browserLaunchTimeout)
	for {
		if raw, err := os.ReadFile(portFile); err == nil {
			lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
			if len(lines) > 0 {
				if port, perr := strconv.Atoi(strings.TrimSpace(lines[0])); perr == nil && port > 0 {
					proc.port = port
					return proc, nil
				}
			}
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			proc.close()
			tail := strings.TrimSpace(stderr.String())
			if tail != "" {
				return nil, fmt.Errorf("browser %q did not open its DevTools port within %s: %s", binary, browserLaunchTimeout, tail)
			}
			return nil, fmt.Errorf("browser %q did not open its DevTools port within %s", binary, browserLaunchTimeout)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// reapBrowser terminates the browser's whole process group and
// waits for the leader: SIGTERM, short grace, SIGKILL. Chromium
// spawns renderer/zygote children; killing only the leader would
// orphan them.
func reapBrowser(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	pid := cmd.Process.Pid
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		// Group may still hold stragglers after the leader exits.
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		return err
	case <-time.After(3 * time.Second):
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		return <-done
	}
}

// browserChildEnv is the browser's environment: the daemon's,
// minus display variables (headless guarantee) — everything else
// (PATH, HOME, proxy variables the operator set) passes through.
func browserChildEnv() []string {
	env := os.Environ()
	out := env[:0]
	for _, kv := range env {
		if strings.HasPrefix(kv, "DISPLAY=") || strings.HasPrefix(kv, "WAYLAND_DISPLAY=") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// cappedBuffer keeps only the last cap bytes (browser stderr for
// diagnostics; Chromium is chatty and none of it is model-facing).
type cappedBuffer struct {
	mu  sync.Mutex
	buf []byte
	cap int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if len(b.buf) > b.cap {
		b.buf = append([]byte(nil), b.buf[len(b.buf)-b.cap:]...)
	}
	return len(p), nil
}

func (b *cappedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}

// drivePage connects CDP to the launched browser's page target,
// enables Fetch interception, navigates, waits for load, and
// runs the fixed extraction script.
func (t *browserTool) drivePage(ctx context.Context, proc *browserProcess, guard *browserGuard, rawURL string, settle time.Duration) (*browserPage, bool, error) {
	wsURL, err := pageTargetWSURL(ctx, proc.port)
	if err != nil {
		return nil, false, err
	}
	ws, err := dialCDPWebSocket(ctx, wsURL)
	if err != nil {
		return nil, false, err
	}
	loadCh := make(chan struct{}, 1)
	var client *cdpClient
	client = newCDPClient(ws, func(method string, params json.RawMessage) {
		switch method {
		case "Page.loadEventFired":
			select {
			case loadCh <- struct{}{}:
			default:
			}
		case "Fetch.requestPaused":
			guard.handlePaused(ctx, client, params)
		}
	})
	defer client.close()

	if _, err := client.call(ctx, "Page.enable", map[string]any{}); err != nil {
		return nil, false, fmt.Errorf("CDP Page.enable: %w", err)
	}
	// Intercept every request stage so redirects and subresources
	// pass the SSRF guard before the browser fetches them.
	if _, err := client.call(ctx, "Fetch.enable", map[string]any{
		"patterns": []map[string]any{{"urlPattern": "*"}},
	}); err != nil {
		return nil, false, fmt.Errorf("CDP Fetch.enable (SSRF interception): %w", err)
	}
	// Downloads are never wanted from an extraction tool.
	_, _ = client.call(ctx, "Browser.setDownloadBehavior", map[string]any{"behavior": "deny"})

	navRaw, err := client.call(ctx, "Page.navigate", map[string]any{"url": rawURL})
	if err != nil {
		return nil, false, fmt.Errorf("CDP Page.navigate: %w", err)
	}
	var nav struct {
		ErrorText string `json:"errorText"`
	}
	_ = json.Unmarshal(navRaw, &nav)
	if nav.ErrorText != "" {
		return nil, false, fmt.Errorf("navigation to %s failed: %s", redactBrowserURL(rawURL), nav.ErrorText)
	}

	loadTimedOut := false
	navCtx, cancel := context.WithTimeout(ctx, browserNavTimeout)
	select {
	case <-loadCh:
	case <-navCtx.Done():
		if ctx.Err() != nil {
			cancel()
			return nil, false, ctx.Err()
		}
		// Slow page: extract what rendered rather than failing
		// the whole call; the result header says load timed out.
		loadTimedOut = true
	}
	cancel()
	if settle > 0 {
		select {
		case <-time.After(settle):
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
	}

	evalRaw, err := client.call(ctx, "Runtime.evaluate", map[string]any{
		"expression":    browserExtractScript,
		"returnByValue": true,
	})
	if err != nil {
		return nil, false, fmt.Errorf("CDP Runtime.evaluate: %w", err)
	}
	var eval struct {
		Result struct {
			Type  string `json:"type"`
			Value string `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(evalRaw, &eval); err != nil {
		return nil, false, fmt.Errorf("decode extraction result: %w", err)
	}
	if eval.ExceptionDetails != nil {
		return nil, false, fmt.Errorf("page extraction failed: %s", eval.ExceptionDetails.Text)
	}
	var page browserPage
	if err := json.Unmarshal([]byte(eval.Result.Value), &page); err != nil {
		return nil, false, fmt.Errorf("decode extracted page: %w", err)
	}
	// Final-URL sanity: interception should have kept the page on
	// http/https/data, but never report content from a scheme the
	// guard would have refused.
	if u, err := url.Parse(page.URL); err == nil {
		switch strings.ToLower(u.Scheme) {
		case "http", "https", "data", "about":
		default:
			return nil, false, fmt.Errorf("page ended on disallowed scheme %q, refusing its content", u.Scheme)
		}
	}
	return &page, loadTimedOut, nil
}

// browserExtractScript is the ONLY JavaScript this tool runs: a
// fixed extraction (title, final URL, visible text, links), with
// in-page caps so a huge page cannot produce a huge CDP reply.
// innerText is the rendered visible text (what a reader sees);
// textContent is the fallback for non-HTML documents.
const browserExtractScript = `(() => {
  const text = (document.body && (document.body.innerText || document.body.textContent)) || "";
  const links = [];
  for (const a of document.querySelectorAll("a[href]")) {
    if (links.length >= 50) break;
    links.push({text: (a.innerText || a.textContent || "").trim().slice(0, 200), href: String(a.href).slice(0, 2048)});
  }
  return JSON.stringify({
    title: String(document.title || "").slice(0, 500),
    url: String(location.href).slice(0, 4096),
    text: text.slice(0, 100000),
    links: links
  });
})()`

type browserPage struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	Text  string `json:"text"`
	Links []struct {
		Text string `json:"text"`
		Href string `json:"href"`
	} `json:"links"`
}

// shapeBrowserResult renders the extraction for the model: header
// (final URL, title), capped text with an explicit truncation
// note, then the capped link list. Downstream M-C7 truncation is
// a second net, not the primary cap.
func shapeBrowserResult(page *browserPage, maxChars int, loadTimedOut bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Browser page: %s\n", page.URL)
	if page.Title != "" {
		fmt.Fprintf(&b, "Title: %s\n", page.Title)
	}
	if loadTimedOut {
		b.WriteString("(page load timed out; showing what had rendered)\n")
	}
	text := strings.TrimSpace(page.Text)
	if text == "" {
		b.WriteString("\n[no visible text extracted from the rendered page]\n")
	} else {
		b.WriteString("\n")
		if utf8.RuneCountInString(text) > maxChars {
			runes := []rune(text)
			b.WriteString(string(runes[:maxChars]))
			fmt.Fprintf(&b, "\n[truncated: showing %d of %d chars of page text; raise max_chars for more]\n", maxChars, len(runes))
		} else {
			b.WriteString(text)
			b.WriteString("\n")
		}
	}
	if len(page.Links) > 0 {
		b.WriteString("\nLinks:\n")
		for i, l := range page.Links {
			if i >= maxBrowserLinks {
				break
			}
			label := strings.TrimSpace(l.Text)
			if label == "" {
				label = l.Href
			}
			fmt.Fprintf(&b, "- %s <%s>\n", label, l.Href)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// pageTargetWSURL reads /json/list from the browser's loopback
// CDP HTTP endpoint and returns the page target's websocket URL.
// The HTTP client never uses a proxy: the endpoint is loopback
// and an environment proxy must not see (or break) it.
func pageTargetWSURL(ctx context.Context, port int) (string, error) {
	client := &http.Client{
		Transport: &http.Transport{Proxy: nil},
		Timeout:   5 * time.Second,
	}
	deadline := time.Now().Add(browserLaunchTimeout)
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet,
			fmt.Sprintf("http://127.0.0.1:%d/json/list", port), nil)
		if err != nil {
			return "", err
		}
		resp, err := client.Do(req)
		if err == nil {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
			var targets []struct {
				Type                 string `json:"type"`
				WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
			}
			if json.Unmarshal(body, &targets) == nil {
				for _, target := range targets {
					if target.Type == "page" && target.WebSocketDebuggerURL != "" {
						return target.WebSocketDebuggerURL, nil
					}
				}
			}
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return "", fmt.Errorf("browser DevTools endpoint on 127.0.0.1:%d never listed a page target", port)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// ---- SSRF guard ---------------------------------------------------

// browserGuard validates URLs the browser may fetch: the main
// target before launch and every intercepted request during the
// load. Host verdicts are cached per call so a page with many
// subresources on one host resolves once.
type browserGuard struct {
	trusted []*net.IPNet
	mu      sync.Mutex
	verdict map[string]error // host -> nil (public) or refusal
}

func newBrowserGuard(trusted []*net.IPNet) *browserGuard {
	return &browserGuard{trusted: trusted, verdict: map[string]error{}}
}

// checkMainURL validates the model-supplied target before launch.
func (g *browserGuard) checkMainURL(ctx context.Context, raw string) error {
	if raw == "" {
		return fmt.Errorf("url must not be empty: give the page to open")
	}
	if len(raw) > maxBrowserURLBytes {
		return fmt.Errorf("url is %d bytes, over the %d limit", len(raw), maxBrowserURLBytes)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("url %q does not parse: %v", raw, err)
	}
	switch strings.ToLower(u.Scheme) {
	case "data":
		// Inline markup only: data:text/html renders in an opaque
		// origin with no network/file access.
		rest := strings.ToLower(raw[len("data:"):])
		if strings.HasPrefix(rest, "text/html") {
			return nil
		}
		return fmt.Errorf("refusing data: URL that is not text/html")
	case "http", "https":
		return g.checkHTTPURL(ctx, u)
	default:
		return fmt.Errorf("refusing URL scheme %q: only public http/https (and inline data:text/html) pages may be opened", u.Scheme)
	}
}

// checkRequestURL validates one intercepted request. Inline
// schemes (data/blob/about) carry no network fetch and are
// allowed as subresources; http/https goes through the same
// public-address check as the main target; everything else
// (file, chrome, ws to private, ...) is blocked.
func (g *browserGuard) checkRequestURL(ctx context.Context, raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("unparseable request URL")
	}
	switch strings.ToLower(u.Scheme) {
	case "data", "blob", "about":
		return nil
	case "http", "https", "ws", "wss":
		return g.checkHTTPURL(ctx, u)
	default:
		return fmt.Errorf("blocked request scheme %q", u.Scheme)
	}
}

func (g *browserGuard) checkHTTPURL(ctx context.Context, u *url.URL) error {
	if u.Host == "" {
		return fmt.Errorf("URL %q has no host", u.Redacted())
	}
	if u.User != nil {
		return fmt.Errorf("refusing URL with embedded credentials")
	}
	host := stripFetchHost(u.Host)
	g.mu.Lock()
	if verdict, ok := g.verdict[host]; ok {
		g.mu.Unlock()
		return verdict
	}
	g.mu.Unlock()
	err := g.resolvePublic(ctx, host)
	g.mu.Lock()
	g.verdict[host] = err
	g.mu.Unlock()
	return err
}

// resolvePublic requires EVERY address the host resolves to be
// public (isPublicIP + trusted egress CIDRs) — the web_fetch
// rule, so a host answering public+private is refused whole.
func (g *browserGuard) resolvePublic(ctx context.Context, host string) error {
	if ip := net.ParseIP(host); ip != nil {
		if !isPublicIP(ip, g.trusted) {
			return fmt.Errorf("refusing to open a non-public address %q (loopback/private/link-local targets are blocked)", host)
		}
		return nil
	}
	resolveCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ips, err := fetchResolver.LookupIP(resolveCtx, "ip", host)
	if err != nil {
		return fmt.Errorf("cannot resolve host %q: %w", host, err)
	}
	if len(ips) == 0 {
		return fmt.Errorf("host %q has no addresses", host)
	}
	for _, ip := range ips {
		if !isPublicIP(ip, g.trusted) {
			return fmt.Errorf("refusing to open host %q: it resolves to non-public address %s (loopback/private/link-local targets are blocked)", host, ip)
		}
	}
	return nil
}

// handlePaused answers one Fetch.requestPaused event: continue
// the request when the guard allows its URL, fail it inside the
// browser otherwise. Runs on its own goroutine (CDP event
// dispatch), so DNS here never stalls the reader.
func (g *browserGuard) handlePaused(ctx context.Context, client *cdpClient, params json.RawMessage) {
	var p struct {
		RequestID string `json:"requestId"`
		Request   struct {
			URL string `json:"url"`
		} `json:"request"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.RequestID == "" {
		return
	}
	callCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := g.checkRequestURL(callCtx, p.Request.URL); err != nil {
		_, _ = client.call(callCtx, "Fetch.failRequest", map[string]any{
			"requestId":   p.RequestID,
			"errorReason": "BlockedByClient",
		})
		return
	}
	_, _ = client.call(callCtx, "Fetch.continueRequest", map[string]any{
		"requestId": p.RequestID,
	})
}

// redactBrowserURL renders a URL for error messages without any
// embedded credentials or a long data: payload.
func redactBrowserURL(raw string) string {
	if strings.HasPrefix(strings.ToLower(raw), "data:") {
		return "data:text/html (inline)"
	}
	if u, err := url.Parse(raw); err == nil {
		return u.Redacted()
	}
	return "(unparseable URL)"
}
