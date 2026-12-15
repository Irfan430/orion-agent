package messaging

import (
	"strings"
	"testing"
)

// Card-UX fix round 4 pinning tests (binding verdict FAIL 1 P2
// @ c693967): underscore-compound credential names leaked —
// set_cookie, auth_token, access_token, refresh_token,
// HTTP_COOKIE and friends. The round-3 enumeration of exact
// spellings was insufficient; the name pattern is generalised
// (optional HTTP_ prefix, optional X prefix,
// Api/Auth/Access/Refresh + optional [_-] + Key/Token,
// Set[_-]?Cookie, Cookie, camelCase via the optional
// separator). Every spelling below is pinned; prose that merely
// names a credential concept, or a longer identifier that merely
// starts with one, must pass through unchanged.
func TestCardFix4CompoundCredentialNames(t *testing.T) {
	const secret = "abcdefgh1234secret"
	for _, in := range []string{
		// set_cookie family (underscore, camel, JSON, equals).
		"set_cookie: session=" + secret,
		"set_cookie=session=" + secret,
		"SET_COOKIE: session=" + secret,
		"Set_Cookie: session=" + secret,
		"setcookie: session=" + secret,
		"SetCookie: session=" + secret,
		`{"set_cookie": "` + secret + `"}`,
		"cookie=session=" + secret,
		"X-Cookie: session=" + secret,
		// auth_token family (bare, X-prefixed, camel, quoted).
		"auth_token: " + secret,
		"auth_token=" + secret,
		`auth_token="` + secret + `"`,
		"AUTH_TOKEN: " + secret,
		"Auth_Token: " + secret,
		"auth-token: " + secret,
		"authtoken: " + secret,
		"AuthToken: " + secret,
		`{"auth_token": "` + secret + `"}`,
		"X-Auth-Token: " + secret,
		"X_Auth_Token: " + secret,
		"XAuthToken: " + secret,
		// access_token family.
		"access_token: " + secret,
		"access_token=" + secret,
		"ACCESS_TOKEN: " + secret,
		"AccessToken: " + secret,
		"access-token: " + secret,
		"X-Access-Token: " + secret,
		"X_Access_Token: " + secret,
		"XAccessToken: " + secret,
		// refresh_token family.
		"refresh_token: " + secret,
		"refresh_token=" + secret,
		"REFRESH_TOKEN: " + secret,
		"RefreshToken: " + secret,
		"refresh-token: " + secret,
		"X-Refresh-Token: " + secret,
		// HTTP_ env-style prefix (CGI) over every core name.
		"HTTP_COOKIE: session=" + secret,
		"HTTP_COOKIE=session=" + secret,
		"http_cookie: session=" + secret,
		"HTTP_SET_COOKIE: session=" + secret,
		"HTTP_AUTHORIZATION: Bearer " + secret,
		"HTTP_X_API_KEY: " + secret,
		"HTTP_X_AUTH_TOKEN=" + secret,
		"HttpCookie: session=" + secret,
		// camelCase / fused Api-Key family.
		"XApiKey: " + secret,
		"XApiKey=" + secret,
		"ApiKey: " + secret,
		"apiKey: " + secret,
		"apikey: " + secret,
		"APIKEY=" + secret,
		// Generalised cross-combinations the enumeration missed:
		// any of Api/Auth/Access/Refresh with Key or Token.
		"api_token: " + secret,
		"ApiToken: " + secret,
		"auth_key: " + secret,
		"access_key: " + secret,
		"refresh_key: " + secret,
		"X-Api-Token: " + secret,
	} {
		got := RedactDisplayText(in)
		if strings.Contains(got, secret) {
			t.Errorf("RedactDisplayText(%q) = %q, credential value leaked", in, got)
		}
		// Either marker: RedactSecrets (applied first) may
		// already have consumed some env-style assignments
		// whole, leaving its [REDACTED] instead.
		if !strings.Contains(got, "[redacted]") && !strings.Contains(got, "[REDACTED]") {
			t.Errorf("RedactDisplayText(%q) = %q, want a redaction marker", in, got)
		}
	}
	// Consumption still stops at end of line.
	got := RedactDisplayText("auth_token: " + secret + "\nnext line stays")
	if strings.Contains(got, secret) || !strings.Contains(got, "next line stays") {
		t.Errorf("RedactDisplayText multiline = %q, want secret gone, next line kept", got)
	}
}

// Prose passthrough: naming a credential concept without a value
// assignment, and longer identifiers that merely begin with a
// credential name, are not credentials. (The round-4 pin
// "key: value pairs are documented" was removed in fix round 5:
// under the structural final-segment rule a bare key: is a
// credential assignment, indistinguishable from key: <secret>,
// exactly as cookie:/authorization: already were.)
func TestCardFix4ProsePassthrough(t *testing.T) {
	for _, in := range []string{
		"Authorization is required for this endpoint",
		"Cookie settings are in the browser menu",
		"Set-Cookie handling is automatic",
		"the access token rotation is weekly",
		"AuthToken handling is automatic",
		"refresh the page and try again",
		"author: Irfan",
		"monkey: banana",
		"tokens: 5 remaining",
		"api: https://example.com/v1",
		"auth_tokens: 5 issued today",
		"cookie_count: 3",
		"access_token_expiry: tomorrow",
		"http_cookie_count: 3",
		"set: cookie preferences first",
	} {
		if got := RedactDisplayText(in); got != in {
			t.Errorf("RedactDisplayText(%q) = %q, want unchanged", in, got)
		}
	}
}
