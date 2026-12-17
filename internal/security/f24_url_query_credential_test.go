package security

import (
	"strings"
	"testing"
)

// F-24 (security seams plan e6f9c34f), text seam: RedactSecrets
// feeds errlog/audit/events, so a credential in a URL
// query/fragment parameter must be redacted there too, with
// innocent neighbouring parameters preserved. All values fake.
func TestF24RedactSecretsURLQueryCredential(t *testing.T) {
	cases := []struct{ in, want string }{
		{
			"GET https://api.example.com/v1?api_key=f24fakevalue01&page=2 failed",
			"GET https://api.example.com/v1?api_key=" + Redacted + "&page=2 failed",
		},
		{
			"callback https://app.example.com/cb#access_token=f24fakevalue02&state=xyz",
			"callback https://app.example.com/cb#access_token=" + Redacted + "&state=xyz",
		},
		{
			"signed https://cdn.example.com/f?expires=1893456000&sig=f24fakevalue03",
			"signed https://cdn.example.com/f?expires=1893456000&sig=" + Redacted,
		},
		{
			"map https://maps.example.com/embed?key=f24fakevalue04&zoom=12",
			"map https://maps.example.com/embed?key=" + Redacted + "&zoom=12",
		},
		{
			"hook https://hooks.example.com/x?client_secret=f24fakevalue05",
			"hook https://hooks.example.com/x?client_secret=" + Redacted,
		},
		{
			// A fragment after a query credential is consumed
			// with the value (egress-card hygiene: fragments
			// are non-displayable).
			"curl https://example.com/path?token=f24fakevalue06#frag",
			"curl https://example.com/path?token=" + Redacted,
		},
	}
	for _, c := range cases {
		if got := RedactSecrets(c.in); got != c.want {
			t.Errorf("RedactSecrets(%q) = %q, want %q", c.in, got, c.want)
		}
		if strings.Contains(RedactSecrets(c.in), "f24fakevalue") {
			t.Errorf("RedactSecrets(%q) leaked the credential", c.in)
		}
	}
}

func TestF24RedactSecretsInnocentURLsUntouched(t *testing.T) {
	innocent := []string{
		"GET https://example.com/search?q=hello&page=2 ok",
		"https://example.com/u?monkey=banana&author=irfan&keyboard=us",
		"https://example.com/s?signal=strong&tokenize=yes",
		"https://user@example.com/path?section=auth&topic=token",
		"plain prose: the token economy and secret sauce",
	}
	for _, in := range innocent {
		if got := RedactSecrets(in); got != in {
			t.Errorf("RedactSecrets(%q) = %q, want unchanged", in, got)
		}
	}
}

func TestF24ScanSecretsURLQueryCredential(t *testing.T) {
	findings := ScanSecrets("GET https://api.example.com/v1?api_key=f24fakevalue01&page=2")
	found := false
	for _, f := range findings {
		if f.Type == "url_query_credential" {
			found = true
		}
	}
	if !found {
		t.Errorf("ScanSecrets findings = %+v, want a url_query_credential finding", findings)
	}
	if got := ScanSecrets("https://example.com/search?q=hello&page=2"); len(got) != 0 {
		t.Errorf("ScanSecrets(innocent URL) = %+v, want none", got)
	}
}
