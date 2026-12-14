package browserargs

import (
	"strings"
	"testing"
)

// Fix3 parser: refuse ambiguous by construction — trailing
// closers, scheme/userinfo/host shapes the card cannot show
// whole or the browser canonicalises differently.
func TestParseFix3RefusesAmbiguous(t *testing.T) {
	longHost := "https://" + strings.Repeat("a.", 140) + "example.com/"
	for _, raw := range []string{
		`{"action":"snapshot"} }`,
		`{"action":"snapshot"} ]`,
		`{"action":"snapshot"}}`,
		`{"action":"navigate","url":"data:text/html,hi"}`,
		`{"action":"navigate","url":"javascript:alert(1)"}`,
		`{"action":"navigate","url":"file:///etc/passwd"}`,
		`{"url":"data:text/htmlx,hi"}`,
		`{"url":"data:text/plain,hi"}`,
		`{"action":"navigate","url":"https://user:pass@example.com/"}`,
		`{"url":"https://example.com:99999/"}`,
		`{"url":"https://example.com:0/"}`,
		`{"url":"` + longHost + `"}`,
		`{"url":"https://` + strings.Repeat("a", 64) + `.example.com/"}`,
		"{\"action\":\"click\",\"selector\":\"#a\\u202eb\"}",
		"{\"action\":\"click\",\"text\":\"a\\u0007b\"}",
		"{\"action\":\"click\",\"text\":\"a\\u2066b\"}",
		`{"action":"navigate","url":"https:example.com"}`,
		`{"action":"navigate","url":"//example.com/"}`,
	} {
		if a, err := Parse([]byte(raw)); err == nil {
			t.Errorf("Parse(%s) = %+v, want refusal", raw, a)
		}
	}
	for _, raw := range []string{
		`{"action":"navigate","url":"about:blank"}`,
		`{"url":"data:text/html;charset=utf-8,<h1>hi</h1>"}`,
		`{"url":"https://example.com:8443/x?y=1#z"}`,
	} {
		if _, err := Parse([]byte(raw)); err != nil {
			t.Errorf("Parse(%s): %v, want ok", raw, err)
		}
	}
}
