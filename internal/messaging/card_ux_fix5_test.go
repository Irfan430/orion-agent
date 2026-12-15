package messaging

import (
	"strings"
	"testing"
)

// Card-UX fix round 5 pinning tests (binding verdict FAIL 1 P2
// @ 46339b5): the round-4 generalisation still enumerated the
// PREFIX vocabulary (Api/Auth/Access/Refresh/X/HTTP/Set), so
// provider-prefixed compounds leaked — OPENAI_API_KEY:,
// telegram_bot_token:, app_cookie= — and canonical names whose
// final segment was outside the vocabulary leaked too —
// client_secret, private_key, session_token,
// secret_access_key. The fix is structural, not a longer list:
// ANY identifier whose final segment (split on [_-] or a
// camelCase boundary) is a credential segment — token, key,
// secret, cookie, password, authorization — with arbitrary
// prefix segments, in colon/equals/JSON/backtick-quoted forms,
// value consumed to end of line. Prose identifiers that merely
// contain a credential segment non-finally (auth_tokens:,
// cookie_count:, access_token_expiry:, authorization_url:,
// cookie_recipe:) must pass through unchanged.
func TestCardFix5StructuralCredentialNames(t *testing.T) {
	const secret = "abcdefgh1234secret"
	for _, in := range []string{
		// Provider-prefixed compounds named in the verdict.
		"OPENAI_API_KEY: " + secret,
		"OPENAI_API_KEY=" + secret,
		"ANTHROPIC_API_KEY: " + secret,
		"telegram_bot_token: " + secret,
		"telegram_bot_token=" + secret,
		"DISCORD_BOT_TOKEN: " + secret,
		"app_cookie=" + secret,
		"app_cookie: session=" + secret,
		"github_token: " + secret,
		"AWS_SECRET_ACCESS_KEY: " + secret,
		"aws_secret_access_key=" + secret,
		"stripe_secret_key: " + secret,
		"google_client_secret: " + secret,
		// Canonical names outside the round-4 vocabulary.
		"client_secret: " + secret,
		"client_secret=" + secret,
		`{"client_secret": "` + secret + `"}`,
		"private_key: " + secret,
		"private_key=" + secret,
		"session_token: " + secret,
		"session_token=" + secret,
		"secret_access_key: " + secret,
		"db_password: " + secret,
		"user_password=" + secret,
		"admin_authorization: Bearer " + secret,
		// Arbitrary deep / digit-bearing / hyphen prefix segments.
		"foo_bar_baz_token: " + secret,
		"a1_b2_key: " + secret,
		"provider2-api-key: " + secret,
		"x-session-cookie: session=" + secret,
		"my-app-cookie=session=" + secret,
		"svc2_client_secret: " + secret,
		// Bare credential segments (colon and equals).
		"token: " + secret,
		"key: " + secret,
		"secret: " + secret,
		"password: " + secret,
		"cookie: session=" + secret,
		"authorization: Bearer " + secret,
		// CamelCase segment boundary, arbitrary prefix.
		"openaiApiKey: " + secret,
		"telegramBotToken: " + secret,
		"clientSecret: " + secret,
		"privateKey: " + secret,
		"sessionToken: " + secret,
		"secretAccessKey: " + secret,
		"appCookie: session=" + secret,
		"dbPassword: " + secret,
		"my_appToken: " + secret,
		// Backtick quote class: around the name, around the
		// value, and both, colon and equals forms.
		"`client_secret`: " + secret,
		"client_secret: `" + secret + "`",
		"`OPENAI_API_KEY`=" + secret,
		"session_token=`" + secret + "`",
		"`telegram_bot_token`: `" + secret + "`",
		// Real-world header compounds with arbitrary prefixes.
		"cf-access-token: " + secret,
		"proxy-authorization: Basic " + secret,
		"x-amz-security-token: " + secret,
		"APIKey: " + secret,
		"OAuthToken: " + secret,
		// Leading flag hyphens do not hide the name.
		"--client-secret=" + secret,
		"--token: " + secret,
		// Single/double quote class still applies to the new
		// structural names.
		`'private_key': ` + secret,
		`"session_token": "` + secret + `"`,
	} {
		got := RedactDisplayText(in)
		if strings.Contains(got, secret) {
			t.Errorf("RedactDisplayText(%q) = %q, credential value leaked", in, got)
		}
		if !strings.Contains(got, "[redacted]") && !strings.Contains(got, "[REDACTED]") {
			t.Errorf("RedactDisplayText(%q) = %q, want a redaction marker", in, got)
		}
	}
	// Consumption still stops at end of line.
	got := RedactDisplayText("client_secret: " + secret + "\nnext line stays")
	if strings.Contains(got, secret) || !strings.Contains(got, "next line stays") {
		t.Errorf("RedactDisplayText multiline = %q, want secret gone, next line kept", got)
	}
}

// Prose passthrough pins that MUST stay (verdict): a credential
// segment that is not the identifier's final segment is not a
// credential assignment, however many prefix segments precede
// it. Fused words merely ending in the letters of a credential
// segment (monkey) are not segments either.
func TestCardFix5ProsePassthrough(t *testing.T) {
	for _, in := range []string{
		"auth_tokens: 5 issued today",
		"cookie_count: 3",
		"access_token_expiry: tomorrow",
		"authorization_url: https://example.com/oauth",
		"cookie_recipe: chocolate chip",
		"client_secret_rotation: weekly",
		"private_key_path: /home/irfan/keys",
		"session_token_count: 2",
		"monkey: banana",
		"hotkey: Ctrl+S",
		"turnkey: solution",
		"api_keys: 3 configured",
		"turkey: dinner",
		"tokens: 5 remaining",
		"secrets: 2 configured",
		"password_hint: first pet",
		"key_id: abc123",
		"author: Irfan",
		"api: https://example.com/v1",
		"the client secret rotation is weekly",
		"private key handling is automatic",
	} {
		if got := RedactDisplayText(in); got != in {
			t.Errorf("RedactDisplayText(%q) = %q, want unchanged", in, got)
		}
	}
}
