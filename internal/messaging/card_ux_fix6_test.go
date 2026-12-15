package messaging

import (
	"strings"
	"testing"
)

// Card-UX fix round 6 pinning tests (binding verdict FAIL 1 P2
// @ 7378138): four structural gaps remained in the round-5
// final-segment rule.
//
//  1. Digit/version-suffixed final segments leaked: token2,
//     api_key_v2, OPENAI_API_KEY_2. The final segment is a
//     credential word plus an optional digit / _vN suffix.
//  2. Boundary-less fused forms were still enumerated by
//     qualifier, so encryptionkey, githubtoken, and
//     loginpassword leaked. Fused is structural: an identifier
//     ENDING in a credential word is a credential name, with a
//     small prose guard for English words that merely end in
//     "key" (monkey, turkey, hotkey, turnkey). passkey is
//     deliberately NOT in the guard: a passkey is credential
//     material, so passkey: <value> redacts — decision pinned
//     here.
//  3. Wrapper characters between name and separator leaked:
//     **token**:, config["client_secret"]=, escaped JSON
//     {\"client_secret\": ...}. Wrapper runs (markdown emphasis,
//     brackets, quotes, backtick, escaped quote) are stripped
//     between name and separator, in any order/combination.
//  4. Whitespace before the separator was narrowed to space/tab
//     in round 5, so \n, \f, \v, and NBSP before the colon or
//     equals leaked. The gap is full whitespace (unicode spaces
//     included), not space/tab.
func TestCardFix6StructuralCredentialNames(t *testing.T) {
	const secret = "abcdefgh1234secret"
	for _, in := range []string{
		// Digit-suffixed final segment (verdict cases first).
		"token2: " + secret,
		"token2=" + secret,
		"api_key_v2: " + secret,
		"api_key_v2=" + secret,
		"OPENAI_API_KEY_2: " + secret,
		"OPENAI_API_KEY_2=" + secret,
		"key1: " + secret,
		"secret2=" + secret,
		"password2: " + secret,
		"cookie2: session=" + secret,
		"authorization2: Bearer " + secret,
		"client_secret2: " + secret,
		"token_2: " + secret,
		"token-v2: " + secret,
		"tokenV2: " + secret,
		"tokenv2: " + secret,
		"apiKey2: " + secret,
		"apiKeyV2: " + secret,
		"clientSecretV2: " + secret,
		"token_v10: " + secret,
		"api_key_12=" + secret,
		"svc_token_2: " + secret,
		// Fused forms: identifier ends in a credential word,
		// arbitrary fused prefix, no qualifier vocabulary
		// (verdict cases first).
		"encryptionkey: " + secret,
		"encryptionkey=" + secret,
		"githubtoken: " + secret,
		"githubtoken=" + secret,
		"loginpassword: " + secret,
		"loginpassword=" + secret,
		"foosecret: " + secret,
		"barcookie: session=" + secret,
		"xauthorization: Bearer " + secret,
		"GITHUBTOKEN: " + secret,
		"ENCRYPTIONKEY=" + secret,
		"app_githubtoken: " + secret,
		"svc-encryptionkey: " + secret,
		"masterpassword: " + secret,
		"secretkey: " + secret,
		// Fused + digit/version suffix combined.
		"githubtoken2: " + secret,
		"encryptionkey_v2: " + secret,
		"loginpassword2=" + secret,
		// passkey decision: credential, not prose guard.
		"passkey: " + secret,
		"passkey=" + secret,
		// Wrappers between name and separator (verdict cases
		// first): markdown bold, bracket-index access, escaped
		// JSON quotes.
		"**token**: " + secret,
		"**token**=" + secret,
		"config[\"client_secret\"]=" + secret,
		`{\"client_secret\": \"` + secret + `\"}`,
		"*token*: " + secret,
		"~~token~~: " + secret,
		"***client_secret***: " + secret,
		"**api_key**: " + secret,
		"``token``: " + secret,
		"[token]: " + secret,
		"[[token]]: " + secret,
		"config['client_secret']=" + secret,
		"config[`client_secret`]=" + secret,
		"config[client_secret]=" + secret,
		"env[\"OPENAI_API_KEY\"]=" + secret,
		`\"token\": \"` + secret + `\"`,
		`\'token\': ` + secret,
		"**\"token\"**: " + secret,
		"\"**token**\": " + secret,
		"`**token**`: " + secret,
		"token**: " + secret,
		"token]: " + secret,
		"**token:** " + secret,
		`token\: ` + secret,
		`token\=` + secret,
		// Bracket index on the credential name itself.
		"token[0]=" + secret,
		"token[0]: " + secret,
		"client_secret[\"primary\"]=" + secret,
		// Plural credential name under an index is an element
		// assignment, not a count.
		"tokens[0]=" + secret,
		"api_keys[0]=" + secret,
		"config[\"tokens\"][0]=" + secret,
		// Whitespace before the separator: full \s class plus
		// NBSP and other unicode spaces (verdict cases first).
		"token\n: " + secret,
		"client_secret\n: " + secret,
		"token\f: " + secret,
		"client_secret\f: " + secret,
		"token\v: " + secret,
		"token\u00a0: " + secret,
		"token\u00a0=" + secret,
		"client_secret\u2003: " + secret,
		"token\r\n: " + secret,
		"token \t\f\v\u00a0 : " + secret,
		"token\u200b: " + secret,
		// Wrappers and whitespace combined.
		"**token**\u00a0: " + secret,
		"config[\"client_secret\"]\u00a0= " + secret,
		"**token2**\n: " + secret,
	} {
		got := RedactDisplayText(in)
		if strings.Contains(got, secret) {
			t.Errorf("RedactDisplayText(%q) = %q, credential value leaked", in, got)
		}
		if !strings.Contains(got, "[redacted]") && !strings.Contains(got, "[REDACTED]") {
			t.Errorf("RedactDisplayText(%q) = %q, want a redaction marker", in, got)
		}
	}
	// Consumption still stops at end of line, including when
	// the separator itself is on the next line.
	got := RedactDisplayText("token\n: " + secret + "\nnext line stays")
	if strings.Contains(got, secret) || !strings.Contains(got, "next line stays") {
		t.Errorf("RedactDisplayText multiline = %q, want secret gone, next line kept", got)
	}
	// A bracketed value is the value, not an index: it is
	// consumed on its own line and the next line survives.
	got = RedactDisplayText("token: [" + secret + "]\nnext line stays")
	if strings.Contains(got, secret) || !strings.Contains(got, "next line stays") {
		t.Errorf("RedactDisplayText bracketed value = %q, want secret gone, next line kept", got)
	}
}

// Prose passthrough pins that MUST stay (verdict): the fused
// prose guard (monkey/turkey/hotkey/turnkey — passkey is the
// pinned exception above), plural/count identifiers, digit
// suffixes on non-credential words, and wrappers or whitespace
// around a non-credential name.
func TestCardFix6ProsePassthrough(t *testing.T) {
	for _, in := range []string{
		// Fused prose guard, plain, camel, prefixed, wrapped,
		// digit-suffixed, and NBSP-separated.
		"monkey: banana",
		"turkey: dinner",
		"hotkey: Ctrl+S",
		"turnkey: solution",
		"hotKey: Ctrl+S",
		"turnKey: solution",
		"my_hotkey: Ctrl+S",
		"app_monkey: banana",
		"**hotkey**: Ctrl+S",
		"hotkey\u00a0: Ctrl+S",
		"monkey2: banana",
		"hotkey_v2: Ctrl+S",
		// Plural / count identifiers are not assignments of a
		// credential value.
		"tokens: 5 remaining",
		"api_keys: 3 configured",
		"passwords: 2 configured",
		"cookies: 3 in the jar",
		"keys: 3 on the ring",
		"passkeys: 2 configured",
		"auth_tokens: 5 issued today",
		"cookie_count: 3",
		"access_token_expiry: tomorrow",
		"authorization_url: https://example.com/oauth",
		"cookie_recipe: chocolate chip",
		// Digit/version suffix on a non-credential word, and a
		// credential word that is not final.
		"version2: current",
		"item2: second",
		"step_v2: current",
		"oauth2: flow",
		"sha256: abc123",
		"base64: encoding",
		"token_count: 2",
		"token_count2: 2",
		"key_id: abc123",
		"token_2fa: enabled",
		"secretary: Alice",
		"tokenizer: enabled",
		"author: Irfan",
		// Wrappers / whitespace around a non-credential name.
		"**note**: hello",
		"config[\"username\"]=alice",
		"[note]: hello",
		`\"note\": \"hello\"`,
		"note\u00a0: hello",
		"the token\ncount: 5",
	} {
		if got := RedactDisplayText(in); got != in {
			t.Errorf("RedactDisplayText(%q) = %q, want unchanged", in, got)
		}
	}
}
