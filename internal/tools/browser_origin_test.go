package tools

// N-01: snapshot returns the page Origin, click requires it
// back as expect_origin (approval card shows it — gate tests),
// and the tool re-checks the tab is still that origin
// immediately before clicking: Go-side before the click script
// and in-page inside validate(), which runs again after
// scrollIntoView (scroll handlers may navigate/mutate) and
// immediately before el.click().

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestBrowserSnapshotReturnsOrigin(t *testing.T) {
	f := newFakeBiDi(t)
	tool := sessionTool(f.port(t))
	out, err := tool.Execute(context.Background(), json.RawMessage(`{"action":"snapshot"}`))
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if !strings.Contains(out, "Origin: https://example.com") ||
		!strings.Contains(out, "expect_origin") {
		t.Errorf("snapshot missing Origin/expect_origin line:\n%s", out)
	}
	if strings.Contains(out, "token=") {
		t.Errorf("snapshot leaked URL query:\n%s", out)
	}
	// Navigate's trailing snapshot carries the origin too, so
	// navigate -> click needs no extra snapshot round-trip.
	out, err = tool.Execute(context.Background(),
		json.RawMessage(`{"action":"navigate","url":"https://example.com/","wait_ms":0}`))
	if err != nil {
		t.Fatalf("navigate: %v", err)
	}
	if !strings.Contains(out, "Origin: https://example.com") {
		t.Errorf("navigate snapshot missing Origin line:\n%s", out)
	}
}

func TestBrowserClickOriginMismatchRefused(t *testing.T) {
	f := newFakeBiDi(t) // tab on https://example.com/dash
	f.evalReply = `{"ok":true,"tag":"button","text":"Save","selector":"#save"}`
	tool := sessionTool(f.port(t))
	_, err := tool.Execute(context.Background(), json.RawMessage(
		`{"action":"click","selector":"#save","expect_origin":"https://cdn.example","wait_ms":0}`))
	if err == nil {
		t.Fatal("click approved for cdn.example ran on example.com tab")
	}
	if !strings.Contains(err.Error(), "origin") || !strings.Contains(err.Error(), "snapshot") {
		t.Errorf("mismatch error %q, want origin/snapshot guidance", err)
	}
	// The refusal must not reveal where the tab actually is:
	// that site was never snapshot-approved for disclosure.
	if strings.Contains(err.Error(), "example.com") {
		t.Errorf("mismatch error leaks actual origin: %v", err)
	}
	for _, p := range strings.Split(f.allParams(), "\n") {
		if strings.Contains(p, "scrollIntoView") {
			t.Fatalf("click script ran despite origin mismatch: %s", p)
		}
	}
	// Matching origin (canonicalised by the parser) clicks.
	out, err := tool.Execute(context.Background(), json.RawMessage(
		`{"action":"click","selector":"#save","expect_origin":"https://EXAMPLE.com:443/","wait_ms":0}`))
	if err != nil {
		t.Fatalf("click with matching origin: %v", err)
	}
	if !strings.Contains(out, "Save") {
		t.Errorf("click out = %q", out)
	}
	if !strings.Contains(f.allParams(), `https://example.com`) ||
		!strings.Contains(f.allParams(), "originGuard") {
		t.Errorf("click script does not carry the in-page origin re-check: %s", f.allParams())
	}
	// Origin-less click never dials.
	before := f.connCount()
	if _, err := tool.Execute(context.Background(), json.RawMessage(
		`{"action":"click","selector":"#save","wait_ms":0}`)); err == nil {
		t.Fatal("origin-less click accepted")
	}
	if f.connCount() != before {
		t.Errorf("origin-less click dialed BiDi (%d -> %d)", before, f.connCount())
	}
}

// The race the Go-side check cannot close — tab moves between
// the location probe and the click, or a scroll handler
// navigates — is closed in-page: validate() includes the
// origin guard and is re-run after scrollIntoView,
// immediately before el.click(), in the same JS turn.
func TestBrowserClickScriptOriginRecheckOrdering(t *testing.T) {
	script := browserClickScript("#x", "", "https://example.com")
	scroll := strings.Index(script, "scrollIntoView")
	revalidate := strings.LastIndex(script, "err = validate()")
	click := strings.Index(script, "found.el.click()")
	if scroll < 0 || revalidate < scroll || click < revalidate {
		t.Fatalf("origin re-check ordering broken: scroll=%d revalidate=%d click=%d", scroll, revalidate, click)
	}
	validate := script[strings.Index(script, "const validate"):]
	if !strings.Contains(validate[:strings.Index(validate, "let err")], "originGuard") {
		t.Errorf("validate() does not include the origin guard")
	}
	if !strings.Contains(script, `"https://example.com"`) {
		t.Errorf("click script does not embed the expected origin as a literal")
	}
}

// originGuard executed for real in node (pageGuard precedent):
// canonicalisation must match browserargs.OriginOf — default
// port omitted (location.port is ""), trailing dot dropped,
// IPv6 bracketed, about:blank exact.
func TestBrowserOriginGuardExecutes(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed: cannot execute originGuard")
	}
	type loc struct {
		Href     string `json:"href"`
		Protocol string `json:"protocol"`
		Hostname string `json:"hostname"`
		Port     string `json:"port"`
	}
	cases := []struct {
		location loc
		expect   string
		refused  bool
	}{
		{loc{"https://example.com/dash", "https:", "example.com", ""}, "https://example.com", false},
		{loc{"https://example.com:8443/", "https:", "example.com", "8443"}, "https://example.com:8443", false},
		{loc{"https://example.com./", "https:", "example.com.", ""}, "https://example.com", false},
		{loc{"https://[2001:db8::1]/", "https:", "[2001:db8::1]", ""}, "https://[2001:db8::1]", false},
		{loc{"https://[::ffff:808:808]/", "https:", "[::ffff:808:808]", ""}, "https://[::ffff:808:808]", false},
		{loc{"about:blank", "about:", "", ""}, "about:blank", false},
		{loc{"https://evil.example/", "https:", "evil.example", ""}, "https://example.com", true},
		{loc{"http://example.com/", "http:", "example.com", ""}, "https://example.com", true},
		{loc{"https://example.com:8443/", "https:", "example.com", "8443"}, "https://example.com", true},
		{loc{"https://sub.example.com/", "https:", "sub.example.com", ""}, "https://example.com", true},
		{loc{"https://example.com/", "https:", "example.com", ""}, "about:blank", true},
		{loc{"about:blank", "about:", "", ""}, "https://example.com", true},
	}
	scriptJSON, _ := json.Marshal(browserPageGuardScript)
	type wire struct {
		Location loc    `json:"location"`
		Expect   string `json:"expect"`
	}
	wires := make([]wire, len(cases))
	for i, c := range cases {
		wires[i] = wire{c.location, c.expect}
	}
	casesJSON, _ := json.Marshal(wires)
	harness := `const script = ` + string(scriptJSON) + `;
const cases = ` + string(casesJSON) + `;
const out = cases.map(c => {
  const fn = new Function("location", "window", script + "; return originGuard(" + JSON.stringify(c.expect) + ");");
  return fn(c.location, {});
});
console.log(JSON.stringify(out));`
	out, err := exec.Command(node, "-e", harness).CombinedOutput()
	if err != nil {
		t.Fatalf("execute originGuard in node: %v\n%s", err, out)
	}
	var verdicts []string
	if err := json.Unmarshal(out, &verdicts); err != nil {
		t.Fatalf("decode originGuard results: %v\n%s", err, out)
	}
	leaked := 0
	for i, c := range cases {
		got := verdicts[i] != ""
		if got != c.refused {
			t.Errorf("originGuard(%s vs %s) refused=%v, want %v", c.location.Href, c.expect, got, c.refused)
			if c.refused && !got {
				leaked++
			}
		}
		if strings.Contains(verdicts[i], "evil.example") {
			t.Errorf("originGuard verdict leaks actual origin: %q", verdicts[i])
		}
	}
	t.Logf("originGuard executed: attempted=%d leaked=%d", len(cases), leaked)
	if leaked != 0 {
		t.Fatalf("leaked=%d, want 0", leaked)
	}
}

// P2 regression: the mismatch refusal must leak nothing about
// where the tab actually moved to — not even when the moved-to
// page is non-public or unresolvable, where the readable-page
// check (which echoes host+path) used to run BEFORE the origin
// comparison, at connect time and again on the re-read location.
func TestBrowserClickMismatchToNonPublicTabLeaksNothing(t *testing.T) {
	cases := []struct {
		name     string
		pageURL  string // connect-time URL
		location string // in-page location.href
		expect   string
		banned   []string
	}{
		{"private connect and location",
			"http://127.0.0.1:6060/debug/pprof/", "http://127.0.0.1:6060/debug/pprof/",
			"https://example.com", []string{"127.0.0.1", "6060", "debug", "pprof"}},
		{"unresolvable moved-to host",
			"https://example.com/dash", "https://vault.moved.invalid/secret-path",
			"https://example.com", []string{"vault", "moved.invalid", "secret-path"}},
		{"internal moved-to host",
			"https://example.com/dash", "https://nas.internal/admin-panel",
			"https://example.com", []string{"nas.internal", "admin-panel"}},
		{"internal scheme moved-to page",
			"https://example.com/dash", "file:///home/user/secret-file",
			"https://example.com", []string{"file:", "secret-file", "/home/user"}},
		// Origin matches but the page is not readable-public
		// (host resolves public+private): refusal stays generic,
		// no path, no resolved address.
		{"matched origin but non-public",
			"https://rebind.example/secret-path", "https://rebind.example/secret-path",
			"https://rebind.example", []string{"secret-path", "10.0.0.5"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeBiDi(t)
			f.pageURL = c.pageURL
			f.locationURL = c.location
			f.evalReply = `{"ok":true,"tag":"button","text":"Save","selector":"#save"}`
			tool := sessionTool(f.port(t))
			_, err := tool.Execute(context.Background(), json.RawMessage(
				`{"action":"click","selector":"#save","expect_origin":"`+c.expect+`","wait_ms":0}`))
			if err == nil {
				t.Fatal("click on moved-to/non-public tab succeeded, want refusal")
			}
			for _, banned := range c.banned {
				if strings.Contains(err.Error(), banned) {
					t.Errorf("refusal leaks %q: %v", banned, err)
				}
			}
			if !strings.Contains(err.Error(), "snapshot") {
				t.Errorf("refusal %q, want snapshot guidance", err)
			}
			for _, p := range strings.Split(f.allParams(), "\n") {
				if strings.Contains(p, "scrollIntoView") || strings.Contains(p, "passwordGuard") {
					t.Fatalf("click script ran despite refusal: %s", p)
				}
			}
		})
	}
}
