package tools

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

// pageGuard, executed for real (not string-matched): the guard
// script runs in node against stubbed location objects shaped
// the way Firefox reports them (IPv6 hostnames bracketed).
// Snapshot has no request interception and wait_ms settles
// before the snapshot script runs, so a page that redirects
// during the wait to a mapped-loopback / NAT64 / unspecified
// address must be refused by pageGuard itself — the prefix
// list that only named ::1/fe8-feb/fc/fd let ::, ::ffff:*
// (IPv4-mapped, e.g. ::ffff:7f00:1 = 127.0.0.1) and
// 64:ff9b:* (NAT64 well-known) through. Innocent colon-free
// names that merely start with a refused prefix
// (fc.example.com) and public addresses stay allowed.
func TestBrowserPageGuardExecutes(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed: cannot execute pageGuard")
	}
	cases := []struct {
		hostname string // as location.hostname reports it
		refused  bool
	}{
		{"[::1]", true},                   // loopback
		{"[::]", true},                    // unspecified
		{"[::ffff:7f00:1]", true},         // mapped 127.0.0.1
		{"[::ffff:a00:1]", true},          // mapped 10.0.0.1
		{"[64:ff9b::7f00:1]", true},       // NAT64 well-known, embedded 127.0.0.1
		{"[fe80::1]", true},               // link-local
		{"[fc00::1]", true},               // unique-local fc
		{"[fd12::1]", true},               // unique-local fd
		{"fc.example.com", false},         // innocent: prefix lookalike, no colon
		{"example.com", false},            // innocent public name
		{"8.8.8.8", false},                // innocent public IPv4
		{"[2606:4700:4700::1111]", false}, // innocent public IPv6
	}
	hosts := make([]string, len(cases))
	for i, c := range cases {
		hosts[i] = c.hostname
	}
	scriptJSON, err := json.Marshal(browserPageGuardScript)
	if err != nil {
		t.Fatal(err)
	}
	hostsJSON, err := json.Marshal(hosts)
	if err != nil {
		t.Fatal(err)
	}
	harness := `const script = ` + string(scriptJSON) + `;
const hosts = ` + string(hostsJSON) + `;
const out = hosts.map(hostname => {
  const location = {href: "https://" + hostname + "/", protocol: "https:", hostname};
  const fn = new Function("location", "window", script + "; return pageGuard();");
  return {hostname, verdict: fn(location, {})};
});
console.log(JSON.stringify(out));`
	out, err := exec.Command(node, "-e", harness).CombinedOutput()
	if err != nil {
		t.Fatalf("execute pageGuard in node: %v\n%s", err, out)
	}
	var results []struct {
		Hostname string `json:"hostname"`
		Verdict  string `json:"verdict"`
	}
	if err := json.Unmarshal(out, &results); err != nil {
		t.Fatalf("decode pageGuard results: %v\n%s", err, out)
	}
	if len(results) != len(cases) {
		t.Fatalf("pageGuard results = %d, want %d", len(results), len(cases))
	}
	attempted, refused, leaked := 0, 0, 0
	for i, c := range cases {
		got := results[i].Verdict != ""
		if c.refused {
			attempted++
			if got {
				refused++
			} else {
				leaked++
			}
		}
		if got != c.refused {
			t.Errorf("pageGuard(%s) refused=%v (verdict %q), want refused=%v",
				c.hostname, got, results[i].Verdict, c.refused)
		}
	}
	t.Logf("pageGuard executed: attempted=%d refused=%d leaked=%d innocent=%d",
		attempted, refused, leaked, len(cases)-attempted)
	if leaked != 0 {
		t.Fatalf("leaked=%d, want 0", leaked)
	}
}

// Click: a direct click on a file input opens the OS picker
// just like label activation (already refused); refuse both
// by the same guard.
func TestBrowserPageGuardIPv6AndFileInput(t *testing.T) {
	if !strings.Contains(browserClickScript("#x", "", "https://example.com"), `type === "file"`) {
		t.Error("click script does not refuse a direct file-input click (picker escape)")
	}
}
