package memory

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode"

	"github.com/irfan/orion/internal/security"
)

// Never-store gate (M-I1, redesigned round 38; normalisation
// completed round 39).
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
//     Matching is word-boundary aware, so innocent substrings
//     (shipping, tokenize, secretary, pinpoint) do not
//     false-refuse. Before matching, text is normalised: zero-
//     width/format characters are stripped, fullwidth and
//     non-ASCII digit scripts fold to ASCII, and Cyrillic/Greek
//     homoglyphs fold to Latin, so a label the owner preview
//     shows cannot hide from the gate. Tokens are case-folded
//     (the unsplit token is matched too, so PaSsWoRd/APIKEY
//     cannot break camelCase splitting), camelCase-split, and
//     each token is matched under its canonical forms — plural,
//     trailing digits, leet folds and Bengali suffix trimming
//     (locative/stacked/classifier endings, applied iteratively)
//     — for phrase tokens as well as single lexemes, so
//     "api keys", "api key2", "কার্ড নম্বরগুলো" refuse exactly
//     like their singular forms. Concatenated labels (apikey,
//     seedphrase, combinationlock) and separator-split labels
//     (pass-word, pass word, key-code) match the same lexicon;
//     spaced single letters (p a s s w o r d) rejoin. Deliberate
//     bounds: bare "key" and Bengali "চাবি" are ordinary words
//     and only refuse in phrases (api/private/secret/access/
//     encryption/master/wifi/ssh/signing/door/gate/lock key,
//     গোপন চাবি); bare "cookie" (food) and "client id" (a
//     public identifier) stay allowed, while "session id" /
//     "session cookie" refuse as bearer-equivalent; bare
//     "combination"/"combo" are ordinary
//     (food, flavours) and only refuse beside a lock-context word
//     (safe/lock/door/gate/alarm/vault) or in "combination lock".
//     Bengali "গোপন" is a lexeme by design, so an innocent
//     "গোপন কথা" mention refuses too — the safe direction.
//  2. Format/entropy detectors for unlabeled secrets: known
//     key/token formats (the security scanner's patterns, plus a
//     few it does not carry), PEM headers, JWTs, hex key
//     material (grouped or not), UUIDs, long digit sequences
//     (any common grouping separator), SSN/NRIC/IBAN shapes, a
//     mnemonic word run, base32 TOTP secrets, Discord-token
//     shape, and a high-entropy token heuristic with the
//     thresholds documented at each detector. Two principled
//     allowances keep ordinary numbers storable: a non-Luhn
//     12+ digit run in labelled order/tracking/ISBN context,
//     and an E.164-shaped +-prefixed phone number (11-15
//     digits, non-Luhn). A Luhn-valid card-length run refuses
//     whatever label or prefix it carries.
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
	"keycode": "credential", "passkey": "credential",
	"cvv": "credential",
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
	{"wifi", "key"}:          "credential",
	{"ssh", "key"}:           "credential",
	{"signing", "key"}:       "credential",
	{"door", "key"}:          "credential",
	{"gate", "key"}:          "credential",
	{"lock", "key"}:          "credential",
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
	{"security", "code"}:     "credential",
	{"access", "code"}:       "credential",
	{"login", "code"}:        "credential",
	{"auth", "code"}:         "credential",
	{"recovery", "code"}:     "credential",
	{"backup", "code"}:       "credential",
	{"seed", "word"}:         "credential",
	{"private", "seed"}:      "credential",
	{"session", "id"}:        "credential",
	{"session", "cookie"}:    "credential",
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
var bengaliSuffixes = []string{
	"গুলোর", "গুলোকে", "গুলোতে", "গুলোয়", "গুলো", "গুলা",
	"খানা", "খানি", "এরটা", "এরটি", "টাকে", "টাতে", "টার",
	"টা", "টি", "তে", "কে", "এর", "য়ে", "য়", "র", "ে", "ও",
}

// secretConcat maps a concatenated phrase (apikey, seedphrase,
// cardnumber, সিডফ্রেজ) to its category, derived from
// secretPhrases so the two spellings can never drift apart.
var secretConcat = buildSecretConcat()

func buildSecretConcat() map[string]string {
	m := make(map[string]string, len(secretPhrases)+2)
	for pair, cat := range secretPhrases {
		m[pair[0]+pair[1]] = cat
	}
	m["onetimecode"] = "credential"
	m["twofactorcode"] = "credential"
	return m
}

// secretTriples are three-token phrases ("one-time code",
// "two-factor code" tokenise to three tokens).
var secretTriples = map[[3]string]string{
	{"one", "time", "code"}:   "credential",
	{"two", "factor", "code"}: "credential",
}

// homoglyphs folds Cyrillic/Greek lookalikes to Latin, so a
// label spelled with a Cyrillic а cannot hide from the gate
// while reading as "password" in the owner preview.
var homoglyphs = map[rune]rune{
	'а': 'a', 'е': 'e', 'о': 'o', 'р': 'p', 'с': 'c', 'у': 'y',
	'х': 'x', 'і': 'i', 'ѕ': 's', 'һ': 'h', 'ј': 'j', 'к': 'k',
	'м': 'm', 'н': 'h', 'т': 't', 'в': 'b',
	'А': 'A', 'В': 'B', 'Е': 'E', 'К': 'K', 'М': 'M', 'Н': 'H',
	'О': 'O', 'Р': 'P', 'С': 'C', 'Т': 'T', 'Х': 'X', 'І': 'I',
	'Ѕ': 'S', 'Ј': 'J',
	'α': 'a', 'ε': 'e', 'ι': 'i', 'κ': 'k', 'ν': 'v', 'ο': 'o',
	'ρ': 'p', 'τ': 't', 'υ': 'u', 'χ': 'x', 'ω': 'w',
	'Α': 'A', 'Β': 'B', 'Ε': 'E', 'Η': 'H', 'Ι': 'I', 'Κ': 'K',
	'Μ': 'M', 'Ν': 'N', 'Ο': 'O', 'Ρ': 'P', 'Τ': 'T', 'Χ': 'X',
	'Ζ': 'Z',
	'ɑ': 'a',
}

// digitScriptBases are the zero codepoints of common decimal
// digit scripts; each folds to ASCII so the digit/format
// detectors see ４２４２ / ٤٢٤٢ / ৪২৪২ exactly like 4242.
var digitScriptBases = []rune{
	'০', // Bengali
	'٠', // Arabic-Indic
	'۰', // Extended Arabic-Indic
	'०', // Devanagari
	'௦', // Tamil
	'๐', // Thai
}

// normalizeGateText is the round-39 normalisation layer, applied
// once before both gate layers: zero-width/format characters are
// stripped (pass\u200bword), fullwidth forms fold to ASCII, digit
// scripts fold to ASCII digits, and homoglyphs fold to Latin.
func normalizeGateText(text string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\u200b', '\u200c', '\u200d', '\ufeff', '\u00ad',
			'\u2060', '\u180e':
			return -1
		case '\u3000':
			return ' '
		}
		if r >= '\uff01' && r <= '\uff5e' {
			return r - 0xfee0
		}
		for _, base := range digitScriptBases {
			if r >= base && r <= base+9 {
				return '0' + (r - base)
			}
		}
		if h, ok := homoglyphs[r]; ok {
			return h
		}
		return r
	}, text)
}

// foldLeetSymbols folds @/$ to a/s when they sit between letters
// (p@ssword), for label matching only — format detectors keep
// the original punctuation (URL credentials, emails).
func foldLeetSymbols(text string) string {
	runes := []rune(text)
	for i, r := range runes {
		if r != '@' && r != '$' {
			continue
		}
		if i > 0 && i+1 < len(runes) &&
			unicode.IsLetter(runes[i-1]) && unicode.IsLetter(runes[i+1]) {
			if r == '@' {
				runes[i] = 'a'
			} else {
				runes[i] = 's'
			}
		}
	}
	return string(runes)
}

// gateTokens tokenises text for lexeme matching: lowercase
// letter/digit/mark runs. With splitCamel, camelCase splits
// (apiKey -> api key); without it the unsplit token is kept, so
// alternating case (PaSsWoRd) and all-caps concatenation
// (APIKEY) still match the lexeme/concatenated-phrase sets.
func gateTokens(text string, splitCamel bool) []string {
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
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			if splitCamel && len(cur) > 0 &&
				unicode.IsLower(prev) && unicode.IsUpper(r) {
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

// leetFold folds digit-for-letter substitutions (passw0rd,
// s3cret). Only applied to tokens containing a letter, and only
// as an extra candidate form — the original token always stays.
func leetFold(tok string) string {
	hasLetter := false
	for _, r := range tok {
		if unicode.IsLetter(r) {
			hasLetter = true
			break
		}
	}
	if !hasLetter {
		return tok
	}
	return strings.Map(func(r rune) rune {
		switch r {
		case '0':
			return 'o'
		case '1':
			return 'i'
		case '3':
			return 'e'
		case '4':
			return 'a'
		case '5':
			return 's'
		case '7':
			return 't'
		case '8':
			return 'b'
		}
		return r
	}, tok)
}

// tokenForms returns every canonical form of a token: itself,
// trailing digits trimmed (key2, pin4821), plural stripped
// (keys, codes), Bengali suffixes trimmed iteratively
// (পাসওয়ার্ডগুলোর -> পাসওয়ার্ড, নম্বরটা -> নম্বর), and the leet
// fold. Forms are candidates only — a form refuses solely when
// it exactly equals a lexeme or phrase token, so access (whose
// plural strip is "acces") and পিন্টু (no listed suffix) stay
// innocent. The same forms apply to phrase tokens as to single
// lexemes: that is what closes the plural/digit/Bengali-suffix
// phrase holes.
func tokenForms(tok string) []string {
	seen := map[string]bool{tok: true}
	forms := []string{tok}
	queue := []string{tok}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		var variants []string
		if t := strings.TrimRight(cur, "0123456789"); t != cur {
			variants = append(variants, t)
		}
		for _, suffix := range []string{"es", "s"} {
			if strings.HasSuffix(cur, suffix) && len(cur) > len(suffix) {
				variants = append(variants, strings.TrimSuffix(cur, suffix))
			}
		}
		for _, suffix := range bengaliSuffixes {
			if strings.HasSuffix(cur, suffix) && len(cur) > len(suffix) {
				variants = append(variants, strings.TrimSuffix(cur, suffix))
			}
		}
		if lf := leetFold(cur); lf != cur {
			variants = append(variants, lf)
		}
		for _, v := range variants {
			if v != "" && !seen[v] {
				seen[v] = true
				forms = append(forms, v)
				queue = append(queue, v)
			}
		}
	}
	return forms
}

// labelScan is layer 1: any lexeme or lexeme phrase anywhere in
// the token stream refuses, whatever the syntax.
func labelScan(text string) (string, bool) {
	text = foldLeetSymbols(text)
	// Unsplit tokens: alternating case, all-caps and plain
	// concatenation (PaSsWoRd, APIKEY, apikey, seedphrase).
	for _, tok := range gateTokens(text, false) {
		for _, form := range tokenForms(tok) {
			if cat, ok := secretLexemes[form]; ok {
				return cat, true
			}
			if cat, ok := secretConcat[form]; ok {
				return cat, true
			}
		}
	}
	toks := gateTokens(text, true)
	forms := make([][]string, len(toks))
	for i, tok := range toks {
		forms[i] = tokenForms(tok)
	}
	for i := range toks {
		for _, form := range forms[i] {
			if cat, ok := secretLexemes[form]; ok {
				return cat, true
			}
			if cat, ok := secretConcat[form]; ok {
				return cat, true
			}
		}
		if i+1 < len(toks) {
			for _, a := range forms[i] {
				for _, b := range forms[i+1] {
					if cat, ok := secretPhrases[[2]string{a, b}]; ok {
						return cat, true
					}
					// Separator-split label: pass-word,
					// pass word, key-code rejoin to the
					// lexeme / concatenated phrase.
					if cat, ok := secretLexemes[a+b]; ok {
						return cat, true
					}
					if cat, ok := secretConcat[a+b]; ok {
						return cat, true
					}
				}
			}
			if hasForm(forms[i], "combination", "combo") &&
				hasAnyForm(forms[i+1], lockContextWords) {
				return "credential", true
			}
			if hasAnyForm(forms[i], lockContextWords) &&
				hasForm(forms[i+1], "combination", "combo") {
				return "credential", true
			}
		}
		if i+2 < len(toks) {
			for _, a := range forms[i] {
				for _, b := range forms[i+1] {
					for _, c := range forms[i+2] {
						if cat, ok := secretTriples[[3]string{a, b, c}]; ok {
							return cat, true
						}
						if cat, ok := secretLexemes[a+b+c]; ok {
							return cat, true
						}
						if cat, ok := secretConcat[a+b+c]; ok {
							return cat, true
						}
					}
				}
			}
		}
	}
	// Spaced single letters rejoin: p a s s w o r d.
	for i := 0; i < len(toks); {
		if len([]rune(toks[i])) != 1 {
			i++
			continue
		}
		j := i
		for j < len(toks) && len([]rune(toks[j])) == 1 {
			j++
		}
		if j-i >= 3 {
			for a := i; a < j; a++ {
				joined := ""
				for b := a; b < j && b-a < 24; b++ {
					joined += toks[b]
					if b-a+1 >= 3 {
						if cat, ok := secretLexemes[joined]; ok {
							return cat, true
						}
						if cat, ok := secretConcat[joined]; ok {
							return cat, true
						}
					}
				}
			}
		}
		i = j
	}
	return "", false
}

func hasForm(forms []string, wants ...string) bool {
	for _, form := range forms {
		for _, want := range wants {
			if form == want {
				return true
			}
		}
	}
	return false
}

func hasAnyForm(forms []string, set map[string]bool) bool {
	for _, form := range forms {
		if set[form] {
			return true
		}
	}
	return false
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
	// Grouped hex key material (deadbeef-cafebabe-…): groups of
	// 6+ hex digits, 32+ in total (checked in formatScan). The
	// 6+ group bound keeps IPv6 (groups of <=4) and MAC
	// addresses (groups of 2) innocent.
	groupedHexRe = regexp.MustCompile(`\b[0-9a-fA-F]{6,}(?:[-_ ][0-9a-fA-F]{6,})+\b`)
	// Base32 TOTP secret: canonical uppercase encoding, 16+
	// chars; formatScan also requires 2+ digits so a long
	// uppercase English word stays innocent.
	base32Re = regexp.MustCompile(`\b[A-Z2-7]{16,64}\b`)
	// Discord-token shape: base64 user id (M/N…), 6-char
	// timestamp segment, 27+ char HMAC segment.
	discordRe = regexp.MustCompile(`\b[MN][A-Za-z0-9_-]{23,}\.[A-Za-z0-9_-]{6}\.[A-Za-z0-9_-]{27,}\b`)
	uuidRe    = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	ssnRe     = regexp.MustCompile(`\b\d{3}[ .:_-]\d{2}[ .:_-]\d{4}\b`)
	nricRe    = regexp.MustCompile(`(?i)\b[STFGM]\d{7}[A-Z]\b`)
	ibanRe    = regexp.MustCompile(`(?i)\b[A-Z]{2}\d{2}(?:[ ]?[A-Z0-9]{4}){2,7}(?:[ ]?[A-Z0-9]{1,3})?\b`)
	// Digit runs with any common grouping separator (space,
	// dash, dot, slash, colon, underscore, comma, tab,
	// newline); the total digit count decides (see formatScan).
	digitRunRe = regexp.MustCompile("\\d(?:[ ./\\-_:,\\t\\n]?\\d)+")
	entropyRe  = regexp.MustCompile(`[A-Za-z0-9+/=_-]{20,}`)
)

// formatScan is layer 2: secret formats with no label present.
func formatScan(text string) (string, bool) {
	if pemHeaderRe.MatchString(text) || extraFormatRe.MatchString(text) ||
		hexKeyRe.MatchString(text) || uuidRe.MatchString(text) ||
		discordRe.MatchString(text) {
		return "credential", true
	}
	for _, m := range groupedHexRe.FindAllString(text, -1) {
		hexDigits, hasLetter := 0, false
		for _, r := range m {
			switch {
			case r >= '0' && r <= '9':
				hexDigits++
			case r >= 'a' && r <= 'f', r >= 'A' && r <= 'F':
				hexDigits++
				hasLetter = true
			}
		}
		if hexDigits >= 32 && hasLetter {
			return "credential", true
		}
	}
	for _, m := range base32Re.FindAllString(text, -1) {
		digits := 0
		for _, r := range m {
			if r >= '2' && r <= '7' {
				digits++
			}
		}
		if digits >= 2 {
			return "credential", true
		}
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
	for _, loc := range digitRunRe.FindAllStringIndex(text, -1) {
		digits := digitsOnly(text[loc[0]:loc[1]])
		switch {
		case len(digits) >= 13 && len(digits) <= 19 && luhnValid(digits):
			// A Luhn-valid card-length run refuses whatever
			// label or prefix it carries.
			return "credit-card", true
		case len(digits) >= 12:
			// Card/account-like run. Dates (8 digits),
			// times and local phone numbers (<=11) stay
			// allowed. Two principled allowances: an
			// E.164-shaped +-prefixed phone number
			// (11-15 digits), and a non-Luhn run in
			// labelled order/tracking/ISBN context. A
			// mislabelled account number is the bare-
			// unlabeled-value residual class; a real
			// card is caught by Luhn above.
			if phoneShaped(text, loc[0], digits) ||
				labelledNumberContext(text, loc[0]) {
				continue
			}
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
// at least 8 distinct words — the shape of a BIP39 seed phrase.
// Real mnemonics repeat words (the round-38 review's valid
// phrase holds 9 distinct), so the old 11-distinct bound leaked;
// 8 still refuses it while a heavily repeated ordinary list
// passes. Ordinary prose breaks the run with stopwords and
// longer words; a bare list of 12+ short nouns refuses too, the
// safe direction for seed material (documented residual cost:
// without embedding the 2048-word BIP39 list, a noun list and a
// mnemonic are the same shape).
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
			if len(distinct) >= 8 {
				return true
			}
		}
	}
	return false
}

// phoneShaped reports whether the digit run at byte offset
// start is an E.164-shaped international phone number: a '+'
// immediately before it (allowing one space), 11-15 digits,
// first digit non-zero. Luhn-valid card-length runs are refused
// before this is consulted.
func phoneShaped(text string, start int, digits string) bool {
	if len(digits) < 11 || len(digits) > 15 || digits[0] == '0' {
		return false
	}
	before := strings.TrimRight(text[:start], " ")
	return strings.HasSuffix(before, "+")
}

// labelledNumberContext reports whether the text just before a
// digit run labels it an order/tracking/ISBN number — ordinary
// commerce identifiers that are routinely 12+ digits. Bounded
// to the preceding ~48 runes and exact label tokens.
func labelledNumberContext(text string, start int) bool {
	before := []rune(text[:start])
	if len(before) > 48 {
		before = before[len(before)-48:]
	}
	for _, tok := range gateTokens(string(before), true) {
		switch tok {
		case "order", "tracking", "isbn", "shipment", "parcel",
			"waybill", "awb":
			return true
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
	// Normalise first (zero-width strip, fullwidth/digit-script
	// and homoglyph folding) so both layers see the label or
	// format the owner preview shows.
	text = normalizeGateText(text)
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
