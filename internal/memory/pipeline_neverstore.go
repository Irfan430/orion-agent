package memory

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode"

	"github.com/irfan/orion/internal/security"
)

// Never-store gate (M-I1, redesigned round 38).
//
// The previous gate tried to decide from English syntax whether a
// sentence mentioning a secret actually carried one. Thirty-seven
// rounds of phrasing enumeration did not converge, so the shape is
// replaced entirely. The gate is now exactly two layers, and
// syntax never rescues anything:
//
//  1. Lexical trigger, default-deny. If the text contains a
//     secret-label lexeme (the bounded EN + Bengali lexicon below)
//     it is refused outright, whatever the syntax: assignment,
//     prose, question, negation, hint or bare mention all refuse.
//     Matching is word-boundary aware (token based, case-folded,
//     camelCase split, separator variants api-key / api_key /
//     password_hint all tokenise to the lexeme), so innocent
//     substrings (shipping, tokenize, secretary, pinpoint) do not
//     false-refuse. A lexeme token may carry a plural or trailing
//     digits (passwords, pin4821). Deliberate bounds: bare "key"
//     and Bengali "চাবি" are ordinary words and only refuse in
//     phrases (api/private/secret/access/encryption/master key,
//     গোপন চাবি); bare "combination"/"combo" are ordinary
//     (food, flavours) and only refuse beside a lock-context word
//     (safe/lock/door/gate/alarm/vault) or in "combination lock".
//     Bengali "গোপন" is a lexeme by design, so an innocent
//     "গোপন কথা" mention refuses too — the safe direction.
//  2. Format/entropy detectors for unlabeled secrets: known
//     key/token formats (the security scanner's patterns, plus a
//     few it does not carry), PEM headers, JWTs, hex key
//     material, UUIDs, long digit sequences, SSN/NRIC/IBAN
//     shapes, a mnemonic word run, and a high-entropy token
//     heuristic with the thresholds documented at each detector.
//
// Documented residual: a bare unlabeled low-entropy value with no
// label lexeme and no secret format (a lone "sunshine42") is out
// of scanner scope BY DESIGN. No syntax rule can catch it without
// refusing ordinary memory. The mitigation is the owner gate: the
// exact proposal preview the owner signs, the audit log, and
// forget. Do not re-add phrasing cases to chase the residual.
//
// Only the category is ever reported — never the matched content.

// secretLexemes maps a single token to its refusal category.
var secretLexemes = map[string]string{
	"password": "credential", "passwd": "credential",
	"pwd": "credential", "passcode": "credential",
	"passphrase": "credential", "pin": "credential",
	"otp": "credential", "totp": "credential",
	"2fa": "credential", "token": "credential",
	"secret": "credential", "credential": "credential",
	"credentials": "credential", "mnemonic": "credential",
	"keycode": "credential", "cvv": "credential",
	"cvc": "credential", "bearer": "credential",
	"ssn": "government-id", "nid": "government-id",
	// Bengali equivalents.
	"পাসওয়ার্ড": "credential", "পাসকোড": "credential",
	"পিন": "credential", "ওটিপি": "credential",
	"টোকেন": "credential", "গোপন": "credential",
	"এনআইডি": "government-id",
}

// secretPhrases maps an adjacent token pair to its category.
// Separators between the tokens (space, hyphen, underscore,
// slash, camelCase) do not matter: tokenisation erases them.
var secretPhrases = map[[2]string]string{
	{"api", "key"}:           "credential",
	{"private", "key"}:       "credential",
	{"secret", "key"}:        "credential",
	{"access", "key"}:        "credential",
	{"encryption", "key"}:    "credential",
	{"master", "key"}:        "credential",
	{"auth", "token"}:        "credential",
	{"session", "token"}:     "credential",
	{"access", "token"}:      "credential",
	{"refresh", "token"}:     "credential",
	{"bearer", "token"}:      "credential",
	{"login", "credentials"}: "credential",
	{"seed", "phrase"}:       "credential",
	{"recovery", "phrase"}:   "credential",
	{"wallet", "seed"}:       "credential",
	{"verification", "code"}: "credential",
	{"card", "number"}:       "credit-card",
	{"account", "number"}:    "financial-account",
	{"bank", "account"}:      "financial-account",
	{"passport", "number"}:   "government-id",
	{"combination", "lock"}:  "credential",
	// Bengali phrases.
	{"সিড", "ফ্রেজ"}:         "credential",
	{"রিকভারি", "ফ্রেজ"}:     "credential",
	{"গোপন", "চাবি"}:         "credential",
	{"কার্ড", "নম্বর"}:       "credit-card",
	{"অ্যাকাউন্ট", "নম্বর"}:  "financial-account",
	{"ব্যাংক", "অ্যাকাউন্ট"}: "financial-account",
	{"পাসপোর্ট", "নম্বর"}:    "government-id",
}

// lockContextWords bound the combination/combo lexeme: only
// beside one of these (either order, adjacent tokens) does it
// name a lock secret rather than food or flavours.
var lockContextWords = map[string]bool{
	"safe": true, "lock": true, "door": true, "gate": true,
	"alarm": true, "vault": true, "locker": true,
}

// bengaliSuffixes may follow a Bengali lexeme inside one token
// (পাসওয়ার্ডের, পিনটা): possessive/definite endings, bounded so
// পিন্টু (a name) does not match পিন.
var bengaliSuffixes = []string{"গুলো", "গুলা", "ের", "টা", "টি", "তে", "কে", "য়", "র"}

// gateTokens tokenises text for lexeme matching: lowercase
// letter/digit/mark runs, camelCase split (apiKey -> api key),
// Bengali digits folded to ASCII.
func gateTokens(text string) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, string(cur))
			cur = nil
		}
	}
	var prev rune
	for _, r := range text {
		if r >= '০' && r <= '৯' {
			r = '0' + (r - '০')
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			if len(cur) > 0 && unicode.IsLower(prev) && unicode.IsUpper(r) {
				flush()
			}
			cur = append(cur, unicode.ToLower(r))
			prev = r
		} else {
			flush()
			prev = 0
		}
	}
	flush()
	return out
}

// lexemeCategory reports whether one token is a secret lexeme,
// allowing a plural or trailing digits (passwords, pin4821) and
// the bounded Bengali suffixes. Arbitrary suffixes do not match:
// tokenize, secretary and pinpoint stay innocent.
func lexemeCategory(tok string) (string, bool) {
	if cat, ok := secretLexemes[tok]; ok {
		return cat, true
	}
	trimmed := strings.TrimRight(tok, "0123456789")
	if trimmed != tok {
		if cat, ok := secretLexemes[trimmed]; ok {
			return cat, true
		}
	}
	for _, suffix := range []string{"es", "s"} {
		if strings.HasSuffix(trimmed, suffix) {
			if cat, ok := secretLexemes[strings.TrimSuffix(trimmed, suffix)]; ok {
				return cat, true
			}
		}
	}
	for _, suffix := range bengaliSuffixes {
		if strings.HasSuffix(tok, suffix) {
			if cat, ok := secretLexemes[strings.TrimSuffix(tok, suffix)]; ok {
				return cat, true
			}
		}
	}
	return "", false
}

// labelScan is layer 1: any lexeme or lexeme phrase anywhere in
// the token stream refuses, whatever the syntax.
func labelScan(text string) (string, bool) {
	toks := gateTokens(text)
	for i, tok := range toks {
		if cat, ok := lexemeCategory(tok); ok {
			return cat, true
		}
		if i+1 < len(toks) {
			if cat, ok := secretPhrases[[2]string{tok, toks[i+1]}]; ok {
				return cat, true
			}
			// "one-time code" tokenises to one/time/code.
			if tok == "one" && toks[i+1] == "time" &&
				i+2 < len(toks) && toks[i+2] == "code" {
				return "credential", true
			}
			if (tok == "combination" || tok == "combo") &&
				lockContextWords[toks[i+1]] {
				return "credential", true
			}
			if lockContextWords[tok] &&
				(toks[i+1] == "combination" || toks[i+1] == "combo") {
				return "credential", true
			}
		}
	}
	return "", false
}

// Format detectors (layer 2). Thresholds are the standard ones:
// a 32-char hex string is 128 bits of key material; a digit run
// of 12+ is card/account-like (a phone number is at most 11
// digits with country code in the owner's locales, and stays
// allowed); the entropy heuristic needs length, mixed classes
// and Shannon entropy together, so ordinary long words and
// hyphenated slugs pass.
var (
	// A PEM header alone is enough: the block that follows is
	// key material whether or not the END line came along.
	pemHeaderRe = regexp.MustCompile(`(?i)-----BEGIN [A-Z ]*PRIVATE KEY-----|\bBEGIN (?:RSA |EC |OPENSSH |PGP |ENCRYPTED )?PRIVATE KEY\b`)
	// Formats the security scanner does not carry.
	extraFormatRe = regexp.MustCompile(
		`AIza[0-9A-Za-z_-]{35}` + // Google API key
			`|glpat-[0-9A-Za-z_-]{20,}` + // GitLab PAT
			`|npm_[0-9A-Za-z]{36}` + // npm token
			`|hf_[0-9A-Za-z]{30,}` + // Hugging Face token
			`|whsec_[0-9A-Za-z]{24,}` + // webhook signing secret
			`|AGE-SECRET-KEY-1[0-9A-Z]{58}` + // age identity
			`|ssh-(?:rsa|ed25519) [A-Za-z0-9+/=]{40,}`) // SSH public key blob
	hexKeyRe = regexp.MustCompile(`\b(?:0x)?[0-9a-fA-F]{32,}\b`)
	uuidRe   = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	ssnRe    = regexp.MustCompile(`\b\d{3}[ .-]\d{2}[ .-]\d{4}\b`)
	nricRe   = regexp.MustCompile(`\b[STFGM]\d{7}[A-Z]\b`)
	ibanRe   = regexp.MustCompile(`(?i)\b[A-Z]{2}\d{2}(?:[ ]?[A-Z0-9]{4}){2,7}(?:[ ]?[A-Z0-9]{1,3})?\b`)
	// Digit runs with space/dash/dot/slash grouping; the total
	// digit count decides (see formatScan).
	digitRunRe = regexp.MustCompile(`\d(?:[ ./-]?\d)+`)
	entropyRe  = regexp.MustCompile(`[A-Za-z0-9+/=_-]{20,}`)
)

// formatScan is layer 2: secret formats with no label present.
func formatScan(text string) (string, bool) {
	if pemHeaderRe.MatchString(text) || extraFormatRe.MatchString(text) ||
		hexKeyRe.MatchString(text) || uuidRe.MatchString(text) {
		return "credential", true
	}
	if len(security.ScanSecrets(text)) > 0 {
		return "credential", true
	}
	if ssnRe.MatchString(text) || nricRe.MatchString(text) {
		return "government-id", true
	}
	for _, m := range ibanRe.FindAllString(text, -1) {
		if ibanValid(m) {
			return "financial-account", true
		}
	}
	for _, m := range digitRunRe.FindAllString(text, -1) {
		digits := digitsOnly(m)
		switch {
		case len(digits) >= 13 && len(digits) <= 19 && luhnValid(digits):
			return "credit-card", true
		case len(digits) >= 12:
			// Card/account-like run. Dates (8 digits),
			// times and phone numbers (<=11) stay allowed;
			// a 12+ digit order/tracking number refuses —
			// the safe direction, documented.
			return "financial-account", true
		}
	}
	if mnemonicLike(text) {
		return "credential", true
	}
	for _, tok := range entropyRe.FindAllString(text, -1) {
		if highEntropyToken(tok) {
			return "credential", true
		}
	}
	return "", false
}

// highEntropyToken: 20+ chars, at least three character classes
// (lower/upper/digit/symbol), Shannon entropy >= 4.3 bits/char.
// Random base64 sits near 5.5-6; English compounds and slugs sit
// well under 4.3 or lack the class mix.
func highEntropyToken(tok string) bool {
	var lower, upper, digit, symbol bool
	counts := map[rune]int{}
	for _, r := range tok {
		counts[r]++
		switch {
		case r >= 'a' && r <= 'z':
			lower = true
		case r >= 'A' && r <= 'Z':
			upper = true
		case r >= '0' && r <= '9':
			digit = true
		default:
			symbol = true
		}
	}
	classes := 0
	for _, b := range []bool{lower, upper, digit, symbol} {
		if b {
			classes++
		}
	}
	if classes < 3 || !digit {
		return false
	}
	n := float64(len([]rune(tok)))
	entropy := 0.0
	for _, c := range counts {
		p := float64(c) / n
		entropy -= p * math.Log2(p)
	}
	return entropy >= 4.3
}

// mnemonicLike reports whether text contains a run of 12+ short
// lowercase words with no stopwords whose last-12 window holds
// at least 11 distinct words — the shape of a BIP39 seed phrase.
// Ordinary prose breaks the run with stopwords and longer words;
// a bare list of 12+ short distinct nouns refuses too, the safe
// direction for seed material.
func mnemonicLike(text string) bool {
	var run []string
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r)
	}) {
		if len(w) < 3 || len(w) > 8 || stopwords[w] {
			run = nil
			continue
		}
		run = append(run, w)
		if len(run) >= 12 {
			distinct := map[string]bool{}
			for _, x := range run[len(run)-12:] {
				distinct[x] = true
			}
			if len(distinct) >= 11 {
				return true
			}
		}
	}
	return false
}

func digitsOnly(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// ibanValid is the IBAN mod-97 check, so ordinary words with a
// country-code prefix are not refused.
func ibanValid(s string) bool {
	s = strings.ReplaceAll(strings.ToUpper(s), " ", "")
	if len(s) < 15 || len(s) > 34 {
		return false
	}
	rearranged := s[4:] + s[:4]
	rem := 0
	for _, r := range rearranged {
		switch {
		case r >= '0' && r <= '9':
			rem = (rem*10 + int(r-'0')) % 97
		case r >= 'A' && r <= 'Z':
			v := int(r-'A') + 10
			rem = (rem*10 + v/10) % 97
			rem = (rem*10 + v%10) % 97
		default:
			return false
		}
	}
	return rem == 1
}

// luhnValid is the card-number checksum.
func luhnValid(digits string) bool {
	sum := 0
	double := false
	for i := len(digits) - 1; i >= 0; i-- {
		d := int(digits[i] - '0')
		if double {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return sum%10 == 0
}

// NeverStoreCategory reports whether text matches the never-store
// gate (label lexeme present, or a secret format) and if so the
// category only. The matched content is never returned, logged
// or stored: a refusal is auditable by category and count.
func NeverStoreCategory(text string) (category string, refused bool) {
	// Bengali digits fold to ASCII so the digit/format
	// detectors see ৪২৪২… exactly like 4242….
	text = strings.Map(func(r rune) rune {
		if r >= '০' && r <= '৯' {
			return '0' + (r - '০')
		}
		return r
	}, text)
	if category, refused := labelScan(text); refused {
		return category, true
	}
	return formatScan(text)
}

// NeverStoreCategoryFields is the gate over a candidate/proposal
// field set: every field alone, all fields joined, and every
// ordered pairwise splice (a+b with no separator). A label in one
// field refuses whatever the other fields hold; a lexeme or
// format split across a field boundary is caught by the splice.
func NeverStoreCategoryFields(fields ...string) (category string, refused bool) {
	for _, f := range fields {
		if category, refused := NeverStoreCategory(f); refused {
			return category, true
		}
	}
	if category, refused := NeverStoreCategory(strings.Join(fields, "\n")); refused {
		return category, true
	}
	for i, a := range fields {
		for j, b := range fields {
			if i == j || a == "" || b == "" {
				continue
			}
			if category, refused := NeverStoreCategory(a + b); refused {
				return category, true
			}
		}
	}
	return "", false
}

// displayCategory renders a category for owner-facing redaction
// notes without using a label lexeme, so the note itself never
// trips the gate when the proposal carrying it is validated.
func displayCategory(category string) string {
	switch category {
	case "credential":
		return "authentication material"
	case "credit-card":
		return "payment card"
	case "financial-account":
		return "financial account"
	case "government-id":
		return "government id"
	default:
		return category
	}
}

// RedactedPreview renders existing memory content for an owner
// proposal preview without ever copying a secret into the
// proposal: clean content is shown (truncated with a marker),
// secret-bearing content is replaced by a category-only
// redaction note. The owner still sees which memory, its type
// and that content is withheld.
func RedactedPreview(m TypedMemory) string {
	joined := m.Name + "\n" + m.Description + "\n" + m.Body
	if category, refused := NeverStoreCategory(joined); refused {
		// No slug here: when the name itself is the secret, its
		// slug is the secret with hyphens. Type and category are
		// enough for the owner to know what applying acts on;
		// the proposal id addresses the decision. The wording
		// avoids label lexemes and long mnemonic-shaped runs,
		// so the note itself passes the gate.
		return fmt.Sprintf("[redacted: type %s; the current content matches the never-store list (%s) and is withheld from this proposal; applying acts on this memory without copying it]",
			m.Type, displayCategory(category))
	}
	preview := "type: " + string(m.Type) + "\ndescription: " + m.Description + "\n" + strings.TrimSpace(m.Body)
	if r := []rune(preview); len(r) > 1500 {
		preview = string(r[:1500]) + "\n[…truncated in preview; full current content is in the memory file]"
	}
	return preview
}

// SafeSlugLabel renders a memory slug for proposal text, audit
// logs and CLI warnings without embedding a secret-shaped name
// or slug: when either matches the never-store gate the label is
// redacted. Addressing still uses the real slug in structured
// fields; only human/log rendering goes through here.
func SafeSlugLabel(name, slug string) string {
	if _, refused := NeverStoreCategory(name); refused {
		return "[redacted slug]"
	}
	if _, refused := NeverStoreCategory(slug); refused {
		return "[redacted slug]"
	}
	return slug
}

func hasDigit(s string) bool {
	for _, r := range s {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}
