package security

// Display redaction for user-visible text (Telegram terminal card,
// max-steps partial findings, Discord replies).
//
// Orion must never echo secrets into a chat, even when the model itself
// produced them: the Orion Core screenshots show a Shell block echoing
// $(cat ~/.hermes/tokens/n8n-api.key). RedactDisplayText is applied to
// every piece of model/tool-derived text before it is shown, on top of
// RedactSecrets (which catches API-key-shaped values). It additionally
// redacts credential-file paths and credential assignments that
// RedactSecrets cannot know are secrets.
//
// It lives in this leaf package (moved from messaging, card-UX fix
// round 1) so every layer that renders model text for the user —
// messaging's card, core's PartialSummary — applies the SAME full
// redaction; PartialSummary previously used RedactSecrets alone and
// leaked non-Bearer Authorization values and ~/.ssh paths.
//
// Accepted residual (card-UX freeze at 5a169d4, review verdict
// 2026-12-15; documented in docs/security.md): the assignment
// scanner is structural — it redacts when an identifier's FINAL
// segment (after digit/version-suffix stripping, fused suffixes
// included) is a credential word and an assignment separator
// follows. Spellings outside that shape can still leak a value
// that is not itself secret-shaped (RedactSecrets still catches
// API-key-shaped values wherever they appear): a credential word
// that is not the final segment (token_value:, secret_data:,
// password_hash:), a synonym outside the credential-segment set
// (pwd:, credential:, auth:, bearer:, otp:, dsn:), prose with no
// assignment separator ("the token is …", "token -> …"), and
// split/obfuscated spellings of the name itself (tok en:,
// t.o.k.e.n:). Six fix rounds each found new spellings; that
// family is unbounded free-form text, so enumeration is frozen —
// no further spelling rounds without a genuinely new mechanism.

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// credentialExtensions are file extensions that mark a path as a
// credential file, whatever directory it lives in.
var credentialExtensions = []string{".pem", ".key", ".p12", ".pfx"}

// credentialDirSegments are directory names that mark any path under
// them as credential-bearing.
var credentialDirSegments = map[string]bool{
	"tokens": true,
}

// credentialDotDirs are dot-directories under $HOME whose contents are
// credentials (private keys, cloud credentials, GPG keys).
var credentialDotDirs = []string{".ssh", ".gnupg", ".aws"}

// isCredentialPath reports whether p looks like a path to credential
// material: under ~/.ssh / ~/.gnupg / ~/.aws, under any directory named
// "tokens", or a file with a credential extension. Ordinary work paths
// (~/bin/pulse.sh, /home/irfan/Desktop/orion) return false.
func isCredentialPath(p string) bool {
	p = strings.Trim(p, `"'`+"`")
	p = strings.TrimRight(p, ",;:!?)")
	if p == "" {
		return false
	}
	for _, ext := range credentialExtensions {
		if strings.HasSuffix(p, ext) {
			return true
		}
	}
	// Normalise a leading $HOME so the segment checks below apply.
	norm := p
	norm = strings.TrimPrefix(norm, "$HOME")
	norm = strings.TrimPrefix(norm, "${HOME}")
	for _, seg := range strings.Split(norm, "/") {
		if credentialDirSegments[seg] {
			return true
		}
	}
	for _, d := range credentialDotDirs {
		if norm == "~"+"/"+d || strings.HasPrefix(norm, "~/"+d+"/") ||
			norm == "/"+d || strings.HasPrefix(norm, "/"+d+"/") ||
			strings.Contains(norm, "/"+d+"/") || strings.HasSuffix(norm, "/"+d) {
			return true
		}
	}
	return false
}

// pathRe matches path-like tokens: ~/..., /abs/..., and $HOME/....
// The match may carry trailing punctuation, which callers trim before
// deciding whether the path is a credential path.
var pathRe = regexp.MustCompile(`(?:~|\$HOME|\$\{HOME\})(?:/[A-Za-z0-9_.\-]+)+|/(?:[A-Za-z0-9_.\-]+/)*[A-Za-z0-9_.\-]+`)

// redactCredentialPaths replaces every credential-file path in s with
// "[redacted]", leaving ordinary paths untouched. A trailing
// punctuation character (comma, closing paren, ...) is preserved.
func redactCredentialPaths(s string) string {
	return pathRe.ReplaceAllStringFunc(s, func(m string) string {
		trimmed := strings.TrimRight(m, ",;:!?)]}")
		trail := m[len(trimmed):]
		if trimmed == "" {
			return m
		}
		if isCredentialPath(trimmed) {
			return "[redacted]" + trail
		}
		return m
	})
}

// catSubstRe matches $(cat <path>) command substitutions.
var catSubstRe = regexp.MustCompile(`\$\(\s*cat\s+([^)]+)\)`)

// backtickCatRe matches `cat <path>` backtick substitutions.
var backtickCatRe = regexp.MustCompile("`\\s*cat\\s+([^`]+)`")

// redactCatSubstitutions replaces $(cat <cred-path>) with
// "$(cat [redacted])" (and the backtick form likewise). A cat of an
// ordinary path is left alone; the general path rule below would only
// redact it if it were a credential path anyway.
func redactCatSubstitutions(s string) string {
	s = catSubstRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := catSubstRe.FindStringSubmatch(m)
		if len(sub) != 2 {
			return m
		}
		inner := strings.TrimSpace(sub[1])
		inner = strings.Trim(inner, `"'`)
		if isCredentialPath(inner) {
			return "$(cat [redacted])"
		}
		return m
	})
	s = backtickCatRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := backtickCatRe.FindStringSubmatch(m)
		if len(sub) != 2 {
			return m
		}
		inner := strings.TrimSpace(sub[1])
		inner = strings.Trim(inner, `"'`)
		if isCredentialPath(inner) {
			return "`cat [redacted]`"
		}
		return m
	})
	return s
}

// credentialSegments are the final identifier segments that mark
// an assignment as credential-bearing, whatever prefix segments
// precede them: OPENAI_API_KEY, telegram_bot_token, app_cookie,
// client_secret, private_key, session_token, secret_access_key.
// The rule is structural (card-UX fix round 5): earlier rounds
// enumerated spellings (round 3) then prefix vocabulary —
// Api/Auth/Access/Refresh/X/HTTP/Set (round 4) — and each time
// a compound outside the list leaked. Here only the FINAL
// segment matters, so arbitrary [_-] prefix segments, provider
// names included, are covered by construction. A credential
// segment that is not final is prose, not a credential:
// auth_tokens: 5, cookie_count: 3, access_token_expiry:,
// authorization_url:, cookie_recipe: pass through unchanged.
// Round 6 completes the shape: the final segment may carry a
// digit/version suffix (token2, api_key_v2, OPENAI_API_KEY_2),
// and a boundary-less fused identifier ending in a credential
// word is a credential name whatever its fused prefix
// (encryptionkey, githubtoken, loginpassword) — the round-5
// fused-qualifier vocabulary was the same enumeration bug one
// level down.
var credentialSegments = map[string]bool{
	"token":         true,
	"key":           true,
	"secret":        true,
	"cookie":        true,
	"password":      true,
	"authorization": true,
}

// fusedProseGuard is the small prose guard for the fused
// suffix rule: English words that merely end in the letters
// "key" without naming a credential. The guard applies to the
// final segment after digit/version suffix stripping, so
// hotkey:, hotKey:, my_hotkey:, **hotkey**:, and hotkey_v2:
// all stay prose. passkey is deliberately NOT guarded: a
// passkey is credential material, so passkey: <value> redacts
// (decision pinned in card_ux_fix6_test.go).
var fusedProseGuard = map[string]bool{
	"monkey":  true,
	"turkey":  true,
	"hotkey":  true,
	"turnkey": true,
}

// credentialSegmentWords lists credentialSegments longest-first
// for fused suffix matching.
var credentialSegmentWords = []string{
	"authorization", "password", "cookie", "secret", "token", "key",
}

// stripVersionSuffix removes trailing digit/version suffixes
// from an identifier, in every spelling: attached digits
// (token2), attached version (tokenv2, tokenV2), and [_-]
// suffix segments (token_2, api_key_v2, OPENAI_API_KEY_2),
// repeatedly (token2_v3). What remains is the name whose final
// segment decides. A suffix on a non-credential word strips
// just the same (version2, item_v2, oauth2) and stays prose;
// a name that is only a suffix (2, v2) strips to empty.
func stripVersionSuffix(name string) string {
	for {
		name = strings.TrimRight(name, "_-")
		if name == "" {
			return ""
		}
		// [_-] suffix segment that is purely digits or v+digits:
		// api_key_v2 -> api_key, OPENAI_API_KEY_2 -> OPENAI_API_KEY.
		if i := strings.LastIndexAny(name, "_-"); i >= 0 {
			if seg := name[i+1:]; isVersionSegment(seg) {
				name = name[:i]
				continue
			}
		}
		// Attached digits, optionally preceded by v/V:
		// token2 -> token, tokenV2 -> token, apiKey2 -> apiKey.
		j := len(name)
		for j > 0 && name[j-1] >= '0' && name[j-1] <= '9' {
			j--
		}
		if j == len(name) {
			return name
		}
		if j > 0 && (name[j-1] == 'v' || name[j-1] == 'V') {
			j--
		}
		name = name[:j]
	}
}

// isVersionSegment reports whether seg is digits or v+digits
// (2, 12, v2, V10) — a version/index suffix segment, never a
// credential segment itself.
func isVersionSegment(seg string) bool {
	if seg == "" {
		return false
	}
	if seg[0] == 'v' || seg[0] == 'V' {
		seg = seg[1:]
	}
	if seg == "" {
		return false
	}
	for i := 0; i < len(seg); i++ {
		if seg[i] < '0' || seg[i] > '9' {
			return false
		}
	}
	return true
}

// isCredentialName reports whether identifier name ends in a
// credential segment, after stripping any digit/version suffix
// (token2, api_key_v2). Segment boundaries are [_-], a
// camelCase transition (clientSecret, secretAccessKey, APIKey),
// or the start of the identifier (bare token:/key:/secret:/
// password:/cookie:/authorization: — a bare credential segment
// is itself a credential name, as cookie:/authorization:
// already were). A boundary-less fused final segment ending in
// a credential word is a credential name whatever its fused
// prefix (encryptionkey, githubtoken, loginpassword), except
// the small prose guard above. indexed reports a bracket index
// between name and separator (tokens[0]=): a plural credential
// name under an index is an element assignment, while the bare
// plural is a count (tokens: 5).
func isCredentialName(name string, indexed bool) bool {
	name = stripVersionSuffix(name)
	if name == "" {
		return false
	}
	// Only the final [_-] segment decides; prefix segments are
	// arbitrary and need no vocabulary.
	seg := name
	if i := strings.LastIndexAny(name, "_-"); i >= 0 {
		seg = name[i+1:]
	}
	if seg == "" {
		return false
	}
	lower := strings.ToLower(seg)
	if fusedProseGuard[lower] ||
		(indexed && fusedProseGuard[strings.TrimSuffix(lower, "s")]) {
		return false
	}
	if credentialSegments[lower] {
		return true
	}
	// CamelCase boundary inside the final segment: the last
	// camel word is the final segment (appToken, ApiKey).
	if word, ok := lastCamelWord(seg); ok && credentialSegments[strings.ToLower(word)] {
		return true
	}
	// Fused form: final segment ends in a credential word with
	// any fused prefix at all (encryptionkey, githubtoken).
	// Under a bracket index the plural fused form counts too
	// (githubtokens[0]=).
	fused := lower
	if indexed {
		fused = strings.TrimSuffix(fused, "s")
		if credentialSegments[fused] {
			return true
		}
	}
	for _, cred := range credentialSegmentWords {
		if len(fused) > len(cred) && strings.HasSuffix(fused, cred) {
			return true
		}
	}
	return false
}

// lastCamelWord returns the final camelCase word of seg and
// whether a boundary preceded it: a lower/digit→upper
// transition (api|Key, app|Token) or an acronym→word
// transition (API|Key, X|Auth). A single word (Monkey, Token)
// reports no boundary.
func lastCamelWord(seg string) (string, bool) {
	start := 0
	for i := 1; i < len(seg); i++ {
		if seg[i] < 'A' || seg[i] > 'Z' {
			continue
		}
		prev := seg[i-1]
		lowerOrDigit := (prev >= 'a' && prev <= 'z') || (prev >= '0' && prev <= '9')
		acronym := prev >= 'A' && prev <= 'Z' && i+1 < len(seg) &&
			seg[i+1] >= 'a' && seg[i+1] <= 'z'
		if lowerOrDigit || acronym {
			start = i
		}
	}
	if start == 0 {
		return seg, false
	}
	return seg[start:], true
}

func isIdentByte(c byte) bool {
	return c == '_' || c == '-' ||
		(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9')
}

func isQuoteByte(c byte) bool { return c == '"' || c == '\'' || c == '`' }

// isWrapperByte reports whether c is a wrapper character that
// may sit between a credential name and its separator (or
// between the separator and the value) without hiding the
// assignment: markdown emphasis (**token**:, ~~token~~:),
// brackets
// (config["client_secret"]=, [token]:), quotes and backtick
// ("token":, `token`:), and the backslash of an escaped quote
// or separator ({\"client_secret\": ...}, token\:). Wrapper
// characters are stripped as a run, in any order and
// combination, interleaved with whitespace.
func isWrapperByte(c byte) bool {
	switch c {
	case '*', '~', '[', ']', '"', '\'', '`', '\\':
		return true
	}
	return false
}

// scanBracketIndex scans a bracket index at s[k] == '[':
// [0], ["primary"], ['primary'], [primary], [] (append). It
// returns the offset just past the closing ']' and whether the
// bracket held an index at all. Prose brackets with spaces or
// punctuation ([see note]) are not an index.
func scanBracketIndex(s string, k int) (int, bool) {
	i := k + 1
	skipSpace := func() {
		for i < len(s) {
			r, size := utf8.DecodeRuneInString(s[i:])
			if !unicode.IsSpace(r) {
				return
			}
			i += size
		}
	}
	skipSpace()
	// Quoted index, optionally escaped: ["primary"], [\"primary\"].
	j := i
	if j < len(s) && s[j] == '\\' {
		j++
	}
	if j < len(s) && isQuoteByte(s[j]) {
		quote := s[j]
		i = j + 1
		for i < len(s) && s[i] != '\n' {
			if s[i] == quote {
				i++
				goto closed
			}
			if s[i] == '\\' && i+1 < len(s) && s[i+1] == quote {
				i += 2
				goto closed
			}
			i++
		}
		return 0, false
	closed:
	} else {
		for i < len(s) && isIdentByte(s[i]) {
			i++
		}
	}
	skipSpace()
	if i < len(s) && s[i] == ']' {
		return i + 1, true
	}
	return 0, false
}

// consumeAssignmentGap consumes the run between a name and its
// separator (or between the separator and the value): wrapper
// characters, bracket indexes, and whitespace in any order.
// Whitespace is the full class — space, tab, \n, \r, \f, \v,
// NBSP and the other unicode spaces, plus zero-width joiner
// characters that would otherwise invisibly split the name
// from its separator. Round 5 narrowed this to space/tab (and
// one quote), so token\n:, token\f:, token\v:, and
// token<NBSP>: all leaked. indexed reports whether a bracket
// index was consumed (tokens[0]=). Brackets are only stripped
// before the separator (allowIndex): after it, a bracketed
// word is the value itself — token: [REDACTED] must not have
// its value eaten as an "index" and the next line redacted
// instead.
func consumeAssignmentGap(s string, k int, allowIndex bool) (int, bool) {
	indexed := false
	for k < len(s) {
		if allowIndex && s[k] == '[' {
			if end, ok := scanBracketIndex(s, k); ok {
				indexed = true
				k = end
				continue
			}
		}
		if isWrapperByte(s[k]) && (allowIndex || (s[k] != '[' && s[k] != ']')) {
			k++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[k:])
		if unicode.IsSpace(r) || r == '\u200b' || r == '\u200c' ||
			r == '\u200d' || r == '\ufeff' {
			k += size
			continue
		}
		break
	}
	return k, indexed
}

// redactCredentialAssignments replaces the value of every
// credential-name assignment with "[redacted]", consuming the
// WHOLE value to end of line, quotes included: "Authorization:
// <scheme> <value>", "X-Api-Key: <value>", "auth_token=<value>",
// `{"client_secret": "<value>"}`, "`OPENAI_API_KEY`=<value>",
// "**token**: <value>", `config["client_secret"]=<value>`,
// `{\"client_secret\": \"<value>\"}`. Matching only the first
// token redacted the scheme ("Token") and leaked the
// credential after it (card-UX fix round 1); a value class
// terminating at a quote leaked `Authorization: Bearer
// "secret"` (fix round 3). Eating the rest of the line is the
// safe trade: display text never needs prose after a
// credential assignment. Between name and separator, wrapper
// characters (markdown emphasis, brackets, quotes, backtick,
// escaped quote) and full whitespace (\n, \f, \v, NBSP
// included) are stripped as a run (fix round 6; round 5
// allowed one quote and space/tab, and **token**:,
// config["client_secret"]=, and token<NBSP>: leaked). A bare
// mention with no assignment ("Authorization is required",
// "client secret rotation") and a longer identifier whose final
// segment is not a credential segment ("auth_tokens: 5",
// "cookie_recipe: ...") do not match — the separator must
// follow the name modulo only that wrapper/whitespace run.
func redactCredentialAssignments(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) {
		c := s[i]
		// Identifier start: not preceded by an identifier core
		// byte (the maximal name is parsed in one go, so a
		// credential segment buried mid-identifier is never
		// re-scanned). A preceding '-' does not block the start:
		// it is either part of a name already consumed whole
		// (foo-token) or a leading flag/prose hyphen
		// (--client-secret=, -token:), which must still match.
		if !isIdentByte(c) || c == '-' ||
			(i > 0 && isIdentByte(s[i-1]) && s[i-1] != '-') {
			b.WriteByte(c)
			i++
			continue
		}
		j := i
		for j < len(s) && isIdentByte(s[j]) {
			j++
		}
		name := s[i:j]
		// Assignment shape: name gap [:=] gap value-to-EOL,
		// where gap is wrapper characters, bracket indexes,
		// and full whitespace in any order. Whitespace after
		// the separator may cross a newline (value on the next
		// line), as the regex this replaced allowed.
		k, indexed := consumeAssignmentGap(s, j, true)
		if k >= len(s) || (s[k] != ':' && s[k] != '=') ||
			!isCredentialName(name, indexed) {
			b.WriteString(name)
			i = j
			continue
		}
		k++ // separator
		k, _ = consumeAssignmentGap(s, k, false)
		if k >= len(s) {
			// No value: nothing to leak.
			b.WriteString(name)
			i = j
			continue
		}
		// Keep everything through the separator and its gap,
		// redact the rest of the line.
		b.WriteString(s[i:k])
		b.WriteString("[redacted]")
		for k < len(s) && s[k] != '\n' {
			k++
		}
		i = k
	}
	return b.String()
}

// credentialAssignRe is a second layer for equals assignments
// whose name redactCredentialAssignments does not claim, kept
// as defence in depth behind the structural scanner. Its
// whitespace class includes NBSP alongside \s, matching the
// scanner's gap.
var credentialAssignRe = regexp.MustCompile(`(?i)((?:api[_-]?key|access[_-]?token|auth[_-]?token|token|secret|password)[\s\x{00a0}]*=[\s\x{00a0}]*)([^\s&"'` + "`" + `]+)`)

// RedactDisplayText redacts secrets and credential paths from text
// about to be shown to the user. It applies
// RedactSecrets first, then credential-path redaction
// (including $(cat ...) of such paths), then credential-name
// assignments (structural rule: any identifier whose final
// [_-]/camelCase segment is token, key, secret, cookie,
// password, or authorization — optionally digit/version
// suffixed (token2, api_key_v2), or fused onto any prefix
// (githubtoken) — with arbitrary prefix segments, in colon,
// equals, JSON, markdown-bold, bracket-index, and escaped-quote
// forms, full whitespace around the separator, consumed to end
// of line). Ordinary paths and prose pass through unchanged.
func RedactDisplayText(s string) string {
	s = RedactSecrets(s)
	s = redactCatSubstitutions(s)
	s = redactCredentialPaths(s)
	s = redactCredentialAssignments(s)
	s = credentialAssignRe.ReplaceAllString(s, "${1}[redacted]")
	return s
}
