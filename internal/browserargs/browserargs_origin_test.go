package browserargs

import (
	"strings"
	"testing"
)

// N-01: click must name the origin it was approved for. The
// snapshot returns that origin; the parser requires and
// canonicalises expect_origin so gate card and tool agree.
func TestParseClickRequiresExpectOrigin(t *testing.T) {
	for _, raw := range []string{
		`{"action":"click","selector":"#x"}`,
		`{"action":"click","selector":"#x","expect_origin":""}`,
		`{"action":"click","text":"Go","expect_origin":"   "}`,
	} {
		if a, err := Parse([]byte(raw)); err == nil {
			t.Errorf("Parse(%s) = %+v, want expect_origin refusal", raw, a)
		}
	}
	a, err := Parse([]byte(`{"action":"click","selector":"#x","expect_origin":"https://example.com"}`))
	if err != nil || a.ExpectOrigin != "https://example.com" {
		t.Fatalf("click with origin = %+v, %v", a, err)
	}
	// expect_origin rides on no other action (nothing hidden).
	for _, raw := range []string{
		`{"action":"snapshot","expect_origin":"https://example.com"}`,
		`{"action":"navigate","url":"https://example.com/","expect_origin":"https://example.com"}`,
		`{"action":"extract","url":"https://example.com/","expect_origin":"https://example.com"}`,
		`{"action":"click","selector":"#x","Expect_Origin":"https://example.com"}`,
		`{"action":"click","selector":"#x","expect_origin":"https://example.com","expect_origin":"https://evil.example"}`,
	} {
		if a, err := Parse([]byte(raw)); err == nil {
			t.Errorf("Parse(%s) = %+v, want refusal", raw, a)
		}
	}
}

func TestParseExpectOriginCanonicalAndStrict(t *testing.T) {
	good := map[string]string{
		"https://example.com":        "https://example.com",
		"https://EXAMPLE.com:443/":   "https://example.com",
		"http://example.com:80":      "http://example.com",
		"https://example.com:8443":   "https://example.com:8443",
		"https://sub.example.co.uk.": "https://sub.example.co.uk",
		"https://[2001:db8::1]:8443": "https://[2001:db8::1]:8443",
		"about:blank":                "about:blank",
		" https://example.com ":      "https://example.com",
	}
	for raw, want := range good {
		a, err := Parse([]byte(`{"action":"click","selector":"#x","expect_origin":` +
			`"` + raw + `"}`))
		if err != nil || a.ExpectOrigin != want {
			t.Errorf("expect_origin %q = %q, %v; want %q", raw, a.ExpectOrigin, err, want)
		}
	}
	for _, raw := range []string{
		"example.com",                   // no scheme: card/tool could differ
		"https://example.com/path",      // origin has no path
		"https://example.com/?q=secret", // no query (secret carrier)
		"https://example.com/#frag",     // no fragment
		"https://user:pass@example.com", // no userinfo
		"https://example.com:99999",     // port range
		"https://example.com:",          // empty port
		"ftp://example.com",             // http/https/about:blank only
		"javascript:alert(1)",           //
		"https://exam ple.com",          // spaces canonicalised by browsers
		"https://example.com\\@evil.example",
		"https://%65xample.com",                               // percent host canonicalisation differs
		"https://münchen.example",                             // IDN canonicalisation differs
		"https://example..com",                                // empty label
		"https://" + strings.Repeat("a", 64) + ".example.com", // label cap (card shows whole)
		"about:config",
		"https://2130706433", // inet_aton obfuscation: card must name a recognisable site
		"https://0x7f000001", //
		"https://127.1",      //
		"https://0177.0.0.1", // octal label
		"https://8.8.8.256",  // not a dotted quad either
	} {
		rawJSON := `{"action":"click","selector":"#x","expect_origin":"` +
			strings.ReplaceAll(raw, `\`, `\\`) + `"}`
		if a, err := Parse([]byte(rawJSON)); err == nil {
			t.Errorf("expect_origin %q accepted as %q, want refusal", raw, a.ExpectOrigin)
		} else if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "pass") {
			t.Errorf("expect_origin %q error echoes value: %v", raw, err)
		}
	}
}

// OriginOf is the one canonicalisation snapshot, card and the
// click re-check share.
func TestOriginOfPageURL(t *testing.T) {
	good := map[string]string{
		"https://EXAMPLE.com:443/dash?token=x#y": "https://example.com",
		"http://example.com:8080/a":              "http://example.com:8080",
		"https://example.com./a":                 "https://example.com",
		"about:blank":                            "about:blank",
	}
	for raw, want := range good {
		got, err := OriginOf(raw)
		if err != nil || got != want {
			t.Errorf("OriginOf(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{"", "file:///etc/passwd", "https://user:pass@example.com/", "not a url"} {
		if got, err := OriginOf(raw); err == nil {
			t.Errorf("OriginOf(%q) = %q, want refusal", raw, got)
		}
	}
}

// P3: IPv6 origins canonicalise to the compressed form the
// browser reports (location.hostname), so an expanded
// expect_origin copied/derived elsewhere still equals the
// snapshot origin and the in-page guard string. IPv4-mapped
// forms keep the bracketed ::ffff:xxxx:xxxx spelling browsers
// use — never Go's dotted-quad String(), which the in-page
// guard would never match. Zone IDs stay refused.
func TestOriginIPv6Canonicalised(t *testing.T) {
	good := map[string]string{
		"https://[2001:0db8:0000:0000:0000:0000:0000:0001]": "https://[2001:db8::1]",
		"https://[2001:DB8::1]:8443":                        "https://[2001:db8::1]:8443",
		"https://[0:0:0:0:0:0:0:1]:8443":                    "https://[::1]:8443",
		"https://[2001:db8:0000:0001:0001:0001:0001:0001]":  "https://[2001:db8:0:1:1:1:1:1]",
		"https://[::ffff:8.8.8.8]":                          "https://[::ffff:808:808]",
		"https://[0:0:0:0:0:ffff:0808:0808]":                "https://[::ffff:808:808]",
		"https://[::ffff:127.0.0.1]":                        "https://[::ffff:7f00:1]",
		"https://[::8.8.8.8]":                               "https://[::808:808]",
	}
	for raw, want := range good {
		a, err := Parse([]byte(`{"action":"click","selector":"#x","expect_origin":"` + raw + `"}`))
		if err != nil || a.ExpectOrigin != want {
			t.Errorf("expect_origin %q = %q, %v; want %q", raw, a.ExpectOrigin, err, want)
		}
		got, err := OriginOf(raw + "/dash?x=1")
		if err != nil || got != want {
			t.Errorf("OriginOf(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{
		"https://[fe80::1%25eth0]", // zone ID: browser/Go spellings differ
		"https://[2001:db8::g]",    // not an IP literal
	} {
		if a, err := Parse([]byte(`{"action":"click","selector":"#x","expect_origin":"` + raw + `"}`)); err == nil {
			t.Errorf("expect_origin %q accepted as %q, want refusal", raw, a.ExpectOrigin)
		}
	}
}
