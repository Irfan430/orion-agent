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
// completed rounds 39-40).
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
//     false-refuse. Before matching, text is normalised: format
//     characters (zero-width, invisible operators, bidi controls)
//     and Latin combining marks are stripped; fullwidth, math,
//     circled, small-cap and diacritic forms fold to ASCII
//     (NFKD-style), every Unicode decimal-digit script folds to
//     ASCII digits, and Cyrillic/Greek/Armenian homoglyphs fold
//     to Latin, so a label the owner preview shows cannot hide
//     from the gate. Tokens are case-folded (the unsplit token
//     is matched too, so PaSsWoRd/APIKEY cannot break camelCase
//     splitting), camelCase-split, and each token is matched
//     under its canonical forms — plural, leading/trailing/
//     interior digits, leet folds (digit and @/$ symbol runs,
//     edges included) and Bengali suffix trimming (locative/
//     stacked/classifier/emphatic -ই/plural -দের endings,
//     applied iteratively) — for phrase tokens as well as single
//     lexemes, so "api keys", "api key2", "কার্ড নম্বরটাই"
//     refuse exactly like their singular forms. Concatenated
//     labels (apikey, seedphrase, combinationlock) and labels
//     split into chunks by separators, spaces or field
//     boundaries (pass-word, pa ss wo rd, p a s s word) rejoin
//     over a sliding token window and match the same lexicon.
//     Deliberate bounds: bare "key" and Bengali "চাবি" are
//     ordinary words and only refuse in phrases (api/private/
//     secret/access/encryption/master/wifi/ssh/signing/door/
//     gate/lock/recovery/backup/license/product/activation/
//     registration/wallet/crypto/deploy/host/account/login key,
//     গোপন চাবি) — physical-key mentions ("the front door key
//     is in the drawer") refuse too, because physical and
//     digital keys are lexically indistinguishable and the safe
//     direction wins (documented P2 cost); bare "cookie" (food)
//     and "client id" (a public identifier) stay allowed, while
//     "session id" / "session cookie" refuse as bearer-
//     equivalent; bare "combination"/"combo" are ordinary
//     (food, flavours) and only refuse with a lock-context word
//     (safe/lock/door/gate/alarm/vault) within three tokens or
//     in "combination lock"; weak labels seed/wallet/card/
//     account/passport are ordinary words and only refuse with
//     a digit-bearing value beside them ("my card is 4242",
//     "passport is A1234567"), so "birthday card" and "my
//     passport expires in 2028" stay allowed. Bengali "গোপন"
//     is a lexeme by design, so an innocent "গোপন কথা"
//     mention refuses too — the safe direction.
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
	"iban": "financial-account",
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
	{"api", "key"}:            "credential",
	{"private", "key"}:        "credential",
	{"secret", "key"}:         "credential",
	{"access", "key"}:         "credential",
	{"encryption", "key"}:     "credential",
	{"master", "key"}:         "credential",
	{"wifi", "key"}:           "credential",
	{"ssh", "key"}:            "credential",
	{"signing", "key"}:        "credential",
	{"door", "key"}:           "credential",
	{"gate", "key"}:           "credential",
	{"lock", "key"}:           "credential",
	{"auth", "token"}:         "credential",
	{"session", "token"}:      "credential",
	{"access", "token"}:       "credential",
	{"refresh", "token"}:      "credential",
	{"bearer", "token"}:       "credential",
	{"login", "credentials"}:  "credential",
	{"seed", "phrase"}:        "credential",
	{"recovery", "phrase"}:    "credential",
	{"wallet", "seed"}:        "credential",
	{"verification", "code"}:  "credential",
	{"security", "code"}:      "credential",
	{"access", "code"}:        "credential",
	{"login", "code"}:         "credential",
	{"auth", "code"}:          "credential",
	{"recovery", "code"}:      "credential",
	{"backup", "code"}:        "credential",
	{"seed", "word"}:          "credential",
	{"private", "seed"}:       "credential",
	{"session", "id"}:         "credential",
	{"session", "cookie"}:     "credential",
	{"card", "number"}:        "credit-card",
	{"account", "number"}:     "financial-account",
	{"bank", "account"}:       "financial-account",
	{"passport", "number"}:    "government-id",
	{"combination", "lock"}:   "credential",
	{"recovery", "key"}:       "credential",
	{"backup", "key"}:         "credential",
	{"license", "key"}:        "credential",
	{"licence", "key"}:        "credential",
	{"product", "key"}:        "credential",
	{"activation", "key"}:     "credential",
	{"registration", "key"}:   "credential",
	{"wallet", "key"}:         "credential",
	{"crypto", "key"}:         "credential",
	{"deploy", "key"}:         "credential",
	{"host", "key"}:           "credential",
	{"account", "key"}:        "credential",
	{"login", "key"}:          "credential",
	{"auth", "key"}:           "credential",
	{"wifi", "code"}:          "credential",
	{"door", "code"}:          "credential",
	{"gate", "code"}:          "credential",
	{"alarm", "code"}:         "credential",
	{"safe", "code"}:          "credential",
	{"lock", "code"}:          "credential",
	{"authenticator", "code"}: "credential",
	{"mfa", "code"}:           "credential",
	{"private", "code"}:       "credential",
	{"card", "code"}:          "credential",
	{"routing", "number"}:     "financial-account",
	{"routing", "code"}:       "financial-account",
	{"sort", "code"}:          "financial-account",
	{"swift", "code"}:         "financial-account",
	// Bengali phrases.
	{"সিড", "ফ্রেজ"}:         "credential",
	{"রিকভারি", "ফ্রেজ"}:     "credential",
	{"গোপন", "চাবি"}:         "credential",
	{"কার্ড", "নম্বর"}:       "credit-card",
	{"অ্যাকাউন্ট", "নম্বর"}:  "financial-account",
	{"ব্যাংক", "অ্যাকাউন্ট"}: "financial-account",
	{"পাসপোর্ট", "নম্বর"}:    "government-id",
	{"লক", "কোড"}:            "credential",
	{"ওয়াইফাই", "কোড"}:      "credential",
	{"কার্ড", "কোড"}:         "credential",
}

// lockContextWords bound the combination/combo lexeme: only
// beside one of these (either order, adjacent tokens) does it
// name a lock secret rather than food or flavours.
var lockContextWords = map[string]bool{
	"safe": true, "lock": true, "door": true, "gate": true,
	"alarm": true, "vault": true, "locker": true,
}

// weakLabels are ordinary words that name a secret only with a
// digit-bearing value beside them (seed/wallet/card/account/
// passport + value). Bare mentions stay allowed; the value must
// follow within a copula ("my card is 4242", "passport is
// A1234567") or sit immediately before the label.
var weakLabels = map[string]string{
	"seed": "credential", "wallet": "credential",
	"card": "credit-card", "account": "financial-account",
	"passport": "government-id",
}

// bengaliSuffixes may follow a Bengali lexeme inside one token
// (পাসওয়ার্ডের, পিনটা): possessive/definite endings, bounded so
// পিন্টু (a name) does not match পিন.
var bengaliSuffixes = []string{
	"গুলোর", "গুলোকে", "গুলোতে", "গুলোয়", "গুলো", "গুলা",
	"খানা", "খানি", "এরটা", "এরটি", "টাকে", "টাতে", "টার",
	"দেরকে", "দের", "টা", "টি", "তে", "কে", "এর", "য়ে", "য়",
	"রা", "র", "ে", "ও", "ই",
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

// latinExtABase / latinExtAddBase give the ASCII base letter of
// each precomposed Latin letter in U+0100-U+017F and
// U+1E00-U+1E9F ('?' = no single-letter fold), so pässword,
// passwörd and kindred diacritic spellings fold to the label the
// owner preview reads.
const latinExtABase = "AaAaAaCcCcCcCcDdDdEeEeEeEeEeGgGgGgGgHhHhIiIiIiIiIi??JjKkkLlLlLlLlLlNnNnNnnNnOoOoOo??RrRrRrSsSsSsSsTtTtTtUuUuUuUuUuUuWwYyYZzZzZzs"
const latinExtAddBase = "AaBbBbBbCcDdDdDdDdDdEeEeEeEeEeFfGgHhHhHhHhHhIiIiKkKkKkLlLlLlLlMmMmMmNnNnNnNnOoOoOoOoPpPpRrRrRrRrSsSsSsSsSsTtTtTtTtUuUuUuUuUuVvVvWwWwWwWwWwXxXxYyZzZzZzhtwyas????"

// confusableFold folds lookalikes NFKD does not decompose:
// small caps, superscript/subscript letters, letterlike symbols
// and cross-script confusables (ſ, ı, Armenian ո).
var confusableFold = map[rune]string{
	'ſ': "s", 'ı': "i", 'ո': "o", 'օ': "o", 'ɑ': "a",
	'ꞯ': "q", 'ꜰ': "f", 'ꜱ': "s",
	'ᴀ': "A", 'ʙ': "B", 'ᴄ': "C", 'ᴅ': "D", 'ᴇ': "E",
	'ɢ': "G", 'ʜ': "H", 'ɪ': "I", 'ᴊ': "J", 'ᴋ': "K",
	'ʟ': "L", 'ᴍ': "M", 'ɴ': "N", 'ᴏ': "O", 'ᴘ': "P",
	'ʀ': "R", 'ᴛ': "T", 'ᴜ': "U", 'ᴠ': "V", 'ᴡ': "W",
	'ʏ': "Y", 'ᴢ': "Z",
	'ᵃ': "a", 'ᵇ': "b", 'ᶜ': "c", 'ᵈ': "d", 'ᵉ': "e",
	'ᶠ': "f", 'ᵍ': "g", 'ʰ': "h", 'ⁱ': "i", 'ʲ': "j",
	'ᵏ': "k", 'ˡ': "l", 'ᵐ': "m", 'ⁿ': "n", 'ᵒ': "o",
	'ᵖ': "p", 'ʳ': "r", 'ˢ': "s", 'ᵗ': "t", 'ᵘ': "u",
	'ᵛ': "v", 'ʷ': "w", 'ˣ': "x", 'ʸ': "y", 'ᶻ': "z",
	'ₐ': "a", 'ₑ': "e", 'ₕ': "h", 'ᵢ': "i", 'ⱼ': "j",
	'ₖ': "k", 'ₗ': "l", 'ₘ': "m", 'ₙ': "n", 'ₒ': "o",
	'ₚ': "p", 'ᵣ': "r", 'ₛ': "s", 'ₜ': "t", 'ᵤ': "u",
	'ᵥ': "v", 'ₓ': "x",
	'ℂ': "C", 'ℍ': "H", 'ℕ': "N", 'ℙ': "P", 'ℚ': "Q",
	'ℝ': "R", 'ℤ': "Z", 'ℬ': "B", 'ℰ': "E", 'ℱ': "F",
	'ℳ': "M", 'ℋ': "H", 'ℐ': "I", 'ℒ': "L", 'ℛ': "R",
	'ℯ': "e", 'ℊ': "g", 'ℴ': "o", 'ℭ': "C", 'ℌ': "H",
	'ℑ': "I", 'ℜ': "R", 'ℨ': "Z",
	'Æ': "AE", 'æ': "ae", 'Œ': "OE", 'œ': "oe",
	'Ĳ': "IJ", 'ĳ': "ij", 'ß': "ss", 'ẞ': "SS",
	'Þ': "TH", 'þ': "th", 'Ð': "D", 'ð': "d",
}

// foldCompat is the NFKD-style compatibility fold for one rune:
// fullwidth, math alphanumeric, enclosed, Latin-1 and precomposed
// Latin letters fold to ASCII. It reports false when the rune
// has no fold.
func foldCompat(r rune) (string, bool) {
	switch {
	case r >= '\uff01' && r <= '\uff5e': // fullwidth
		return string(r - 0xfee0), true
	case r >= 0x1d400 && r <= 0x1d6a3: // math alphanumeric blocks of 52
		off := (r - 0x1d400) % 52
		if off < 26 {
			return string('A' + off), true
		}
		return string('a' + off - 26), true
	case r >= 0x24b6 && r <= 0x24cf: // circled capitals
		return string('A' + r - 0x24b6), true
	case r >= 0x24d0 && r <= 0x24e9: // circled small
		return string('a' + r - 0x24d0), true
	case r >= 0x249c && r <= 0x24b5: // parenthesised small
		return string('a' + r - 0x249c), true
	case r >= 0x2460 && r <= 0x2468: // circled digits 1-9
		return string('1' + r - 0x2460), true
	case r == 0x24ea: // circled zero
		return "0", true
	case r >= 0x2776 && r <= 0x277e: // dingbat digits 1-9
		return string('1' + r - 0x2776), true
	case r >= 0x2780 && r <= 0x2788:
		return string('1' + r - 0x2780), true
	case r >= 0x100 && r <= 0x17f:
		if b := latinExtABase[r-0x100]; b != '?' {
			return string(b), true
		}
	case r >= 0x1e00 && r <= 0x1e9f:
		if b := latinExtAddBase[r-0x1e00]; b != '?' {
			return string(b), true
		}
	case r >= 0xc0 && r <= 0xff: // Latin-1 letters
		switch {
		case r <= 0xc5:
			return "A", true
		case r == 0xc7:
			return "C", true
		case r >= 0xc8 && r <= 0xcb:
			return "E", true
		case r >= 0xcc && r <= 0xcf:
			return "I", true
		case r == 0xd1:
			return "N", true
		case r >= 0xd2 && r <= 0xd6, r == 0xd8:
			return "O", true
		case r >= 0xd9 && r <= 0xdc:
			return "U", true
		case r == 0xdd:
			return "Y", true
		case r >= 0xe0 && r <= 0xe5:
			return "a", true
		case r == 0xe7:
			return "c", true
		case r >= 0xe8 && r <= 0xeb:
			return "e", true
		case r >= 0xec && r <= 0xef:
			return "i", true
		case r == 0xf1:
			return "n", true
		case r >= 0xf2 && r <= 0xf6, r == 0xf8:
			return "o", true
		case r >= 0xf9 && r <= 0xfc:
			return "u", true
		case r == 0xfd, r == 0xff:
			return "y", true
		}
	}
	if f, ok := confusableFold[r]; ok {
		return f, true
	}
	return "", false
}

// isLatinCombining reports whether r is a combining mark from a
// Latin/Greek combining block (passwo\u0301rd). Bengali vowel
// signs and virama are marks too but live in the Bengali block
// and are never stripped.
func isLatinCombining(r rune) bool {
	switch {
	case r >= 0x300 && r <= 0x36f,
		r >= 0x1ab0 && r <= 0x1aff,
		r >= 0x1dc0 && r <= 0x1dff,
		r >= 0x20d0 && r <= 0x20ff,
		r >= 0xfe00 && r <= 0xfe0f,
		r >= 0xfe20 && r <= 0xfe2f,
		r >= 0xe0100 && r <= 0xe01ef:
		return true
	}
	return false
}

// digitValue is the numeric value of a Unicode decimal digit
// (category Nd) in any script. Nd ranges in the Unicode tables
// are digit blocks starting at a script's zero (adjacent blocks
// merge, each 10 long), so the offset from the range start
// mod 10 is the value — a general fold, no script list.
func digitValue(r rune) rune {
	nd := unicode.Categories["Nd"]
	for _, rg := range nd.R16 {
		if r >= rune(rg.Lo) && r <= rune(rg.Hi) {
			return (r - rune(rg.Lo)) % 10
		}
	}
	for _, rg := range nd.R32 {
		if r >= rune(rg.Lo) && r <= rune(rg.Hi) {
			return (r - rune(rg.Lo)) % 10
		}
	}
	return 0
}

// normalizeGateText is the normalisation layer, applied once
// before both gate layers: format characters (zero-width,
// invisible operators, bidi controls) and Latin combining marks
// are stripped, compatibility forms and homoglyphs fold to
// ASCII/Latin, and every Unicode decimal-digit script (Nd:
// Bengali, Arabic-Indic, Gujarati, Kannada, Myanmar, math bold,
// fullwidth, …) folds to ASCII digits, so both layers see the label or format the owner preview
// shows.
func normalizeGateText(text string) string {
	runes := []rune(text)
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range runes {
		switch {
		case unicode.Is(unicode.Cf, r):
			continue
		case isLatinCombining(r):
			continue
		case r == '\u3000':
			b.WriteRune(' ')
			continue
		}
		if r > '9' && unicode.IsDigit(r) {
			b.WriteRune('0' + digitValue(r))
			continue
		}
		if f, ok := foldCompat(r); ok {
			b.WriteString(f)
			continue
		}
		if h, ok := homoglyphs[r]; ok {
			b.WriteRune(h)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// foldLeetSymbols folds @/$ runs to a/s when they touch a letter
// (p@ssword, pa$$word, $ecret, @pi key, password$), for label
// matching only — format detectors keep the original
// punctuation (URL credentials, emails). It runs as a second
// label-scan pass, so the unfolded tokenisation (api@key ->
// api + key) still matches too.
func foldLeetSymbols(text string) string {
	runes := []rune(text)
	out := make([]rune, len(runes))
	copy(out, runes)
	for i := 0; i < len(runes); {
		if runes[i] != '@' && runes[i] != '$' {
			i++
			continue
		}
		j := i
		for j < len(runes) && (runes[j] == '@' || runes[j] == '$') {
			j++
		}
		prevLetter := i > 0 && unicode.IsLetter(runes[i-1])
		nextLetter := j < len(runes) && unicode.IsLetter(runes[j])
		if prevLetter || nextLetter {
			for k := i; k < j; k++ {
				if runes[k] == '@' {
					out[k] = 'a'
				} else {
					out[k] = 's'
				}
			}
		}
		i = j
	}
	return string(out)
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
// leading/trailing/interior digits trimmed (key2, pin4821,
// pass2word), plural stripped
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
		if t := strings.TrimLeft(cur, "0123456789"); t != cur {
			variants = append(variants, t)
		}
		// Digit-inside-label (pass2word, api2key): dropping
		// interior digits is a candidate form; it refuses only
		// when the result exactly equals a lexeme/phrase token.
		if t := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return -1
			}
			return r
		}, cur); t != cur && t != "" {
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
// the token stream refuses, whatever the syntax. It runs on the
// text as-is and on the leet-symbol fold, so both api@key (api +
// key) and $ecret (secret) match.
func labelScan(text string) (string, bool) {
	if cat, ok := labelScanOnce(text); ok {
		return cat, true
	}
	if folded := foldLeetSymbols(text); folded != text {
		return labelScanOnce(folded)
	}
	return "", false
}

func labelScanOnce(text string) (string, bool) {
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
				}
			}
		}
		if i+2 < len(toks) {
			for _, a := range forms[i] {
				for _, b := range forms[i+1] {
					for _, c := range forms[i+2] {
						if cat, ok := secretTriples[[3]string{a, b, c}]; ok {
							return cat, true
						}
					}
				}
			}
		}
		// Weak label + digit-bearing value beside it.
		for _, form := range forms[i] {
			cat, weak := weakLabels[form]
			if !weak {
				continue
			}
			if i > 0 && digitBearingValue(toks[i-1]) {
				return cat, true
			}
			for k := i + 1; k < len(toks) && k <= i+3; k++ {
				if copulaWords[toks[k]] {
					continue
				}
				if digitBearingValue(toks[k]) {
					return cat, true
				}
				break
			}
		}
		// combination/combo with a lock-context word within
		// three tokens ("combination for the safe", "safe
		// combination"); food/flavour uses carry no lock word.
		if hasForm(forms[i], "combination", "combo") {
			for k := i - 3; k <= i+3; k++ {
				if k == i || k < 0 || k >= len(toks) {
					continue
				}
				if hasAnyForm(forms[k], lockContextWords) {
					return "credential", true
				}
			}
		}
	}
	// Sliding-window chunk rejoin: a label split into chunks by
	// separators, spaces or field boundaries (pass-word, pa ss
	// wo rd, p a s s word, ap i ke y) rejoins over any window of
	// up to ten tokens and matches the same lexicon. The joined
	// form must exactly equal a lexeme or concatenated phrase,
	// so ordinary adjacent words pass unless they spell a label.
	for i := range toks {
		joined := ""
		for j := i; j < len(toks) && j-i < 10; j++ {
			joined += toks[j]
			if len([]rune(joined)) > 24 {
				break
			}
			if j == i || len([]rune(joined)) < 3 {
				continue
			}
			for _, form := range tokenForms(joined) {
				if cat, ok := secretLexemes[form]; ok {
					return cat, true
				}
				if cat, ok := secretConcat[form]; ok {
					return cat, true
				}
			}
		}
	}
	return "", false
}

// copulaWords may sit between a weak label and its value.
var copulaWords = map[string]bool{
	"is": true, "are": true, "was": true, "were": true,
	"be": true, "equals": true,
}

// digitBearingValue reports whether a token looks like a value
// beside a weak label: at least four runes and carrying a digit
// (4242, A1234567, sunshine42). Ordinary next words and short
// numbers (room 404) do not qualify.
func digitBearingValue(tok string) bool {
	if len([]rune(tok)) < 4 {
		return false
	}
	return hasDigit(tok)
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
	// Grouped hex key material (deadbeef-cafebabe-…, dead beef
	// cafe babe …, a PGP fingerprint): groups of 4+ hex digits
	// joined by any separator run, 32+ in total (checked in
	// formatScan). MAC addresses (groups of 2) stay innocent;
	// the IPv6 shape (eight colon groups of <=4) is exempted in
	// formatScan.
	groupedHexRe = regexp.MustCompile(`\b[0-9a-fA-F]{4,}(?:[^0-9A-Za-z]+[0-9a-fA-F]{4,})+\b`)
	hexGroupRe   = regexp.MustCompile(`[0-9a-fA-F]+`)
	// Base32 TOTP secret: 16+ chars of the base32 alphabet,
	// either case, single or grouped in 4-8 char groups;
	// formatScan also requires 2+ digits and a non-English
	// chunk shape, so a long English word stays innocent.
	base32Re        = regexp.MustCompile(`\b[A-Za-z2-7]{16,64}\b`)
	base32GroupedRe = regexp.MustCompile(`\b[A-Za-z2-7]{4,8}(?:[- ][A-Za-z2-7]{4,8})+\b`)
	// Discord-token shape: base64 user id (M/N…), 6-char
	// timestamp segment, 27+ char HMAC segment.
	discordRe = regexp.MustCompile(`\b[MN][A-Za-z0-9_-]{23,}\.[A-Za-z0-9_-]{6}\.[A-Za-z0-9_-]{27,}\b`)
	uuidRe    = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	ssnRe     = regexp.MustCompile(`\b\d{3}[^0-9A-Za-z]{1,2}\d{2}[^0-9A-Za-z]{1,2}\d{4}\b`)
	nricRe    = regexp.MustCompile(`(?i)\b[STFGM][ -]?\d{7}[ -]?[A-Z]\b`)
	ibanRe    = regexp.MustCompile(`(?i)\b[A-Z]{2}\d{2}(?:[ ]?[A-Z0-9]{4}){2,7}(?:[ ]?[A-Z0-9]{1,3})?\b`)
	// Digit runs with any grouping separator run (space, dash,
	// dot, slash, colon, semicolon, pipe, star, hash, tab,
	// newline, " - ", double space, …); letters and '+' break
	// the run, so prose and the E.164 '+' prefix stay outside
	// it. The total digit count decides (see formatScan).
	digitRunRe = regexp.MustCompile(`\d[0-9]*(?:[^0-9A-Za-z+]{1,4}[0-9]+)*`)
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
		groups := hexGroupRe.FindAllString(m, -1)
		hexDigits, hasLetter := 0, false
		ipv6Shaped := len(groups) == 8 && strings.Contains(m, ":")
		for _, g := range groups {
			hexDigits += len(g)
			if len(g) > 4 {
				ipv6Shaped = false
			}
			for _, r := range g {
				if r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F' {
					hasLetter = true
				}
			}
		}
		if hexDigits >= 32 && hasLetter && !ipv6Shaped {
			return "credential", true
		}
	}
	for _, m := range base32Re.FindAllString(text, -1) {
		if base32Like(m) {
			return "credential", true
		}
	}
	for _, m := range base32GroupedRe.FindAllString(text, -1) {
		stripped := strings.Map(func(r rune) rune {
			if r == '-' || r == ' ' {
				return -1
			}
			return r
		}, m)
		if base32Like(stripped) {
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

// base32Like reports whether a base32-alphabet string (16-64
// chars, separators already stripped) looks like a TOTP secret:
// at least two digits, and not English-chunked. A word-shaped
// token (HELLO2WORLD3EXAMPLE) splits by its digits into chunks
// that each carry a vowel; a random base32 secret's chunks
// almost never all do (JBSWY3DPEHPK3PXP: JBSWY has no vowel).
func base32Like(s string) bool {
	if len(s) < 16 || len(s) > 64 {
		return false
	}
	digits, vowels := 0, 0
	var chunks []string
	cur := ""
	flush := func() {
		if cur != "" {
			chunks = append(chunks, cur)
			cur = ""
		}
	}
	for _, r := range s {
		switch {
		case r >= '2' && r <= '7':
			digits++
			flush()
		case strings.ContainsRune("aeiouAEIOU", r):
			vowels++
			cur += string(r)
		default:
			cur += string(r)
		}
	}
	flush()
	if digits < 2 {
		return false
	}
	if len(chunks) >= 2 && vowels >= 4 {
		english := true
		for _, c := range chunks {
			if len(c) < 3 || !strings.ContainsAny(c, "aeiouAEIOU") {
				english = false
				break
			}
		}
		if english {
			return false
		}
	}
	return true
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
// at least 8 distinct words, or one word repeated at least 8
// times — the shapes of a BIP39 seed phrase, including the
// canonical repeated-word test vectors (abandon x11 + about,
// zoo x11 + wrong; distinct-in-window 2). A checksum-valid
// phrase with moderate repetition (3-7 distinct, no dominant
// word) is the bounded residual: exact BIP39 checksum
// validation would need the embedded 2048-word list. Ordinary
// prose breaks the run with stopwords and longer words; a bare
// list of 12+ short nouns refuses too, the safe direction for
// seed material (documented P2 cost).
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
			counts := map[string]int{}
			dominant := 0
			for _, x := range run[len(run)-12:] {
				counts[x]++
				if counts[x] > dominant {
					dominant = counts[x]
				}
			}
			if len(counts) >= 8 || dominant >= 8 {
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
// to the preceding ~48 runes. The label may be glued to
// neighbouring field text by the pairwise splice ("Fact 1" +
// "order number …" tokenises 1order; "Fact" + "order …"
// tokenises factorder), so a token also counts when it is the
// label with digits trimmed, or carries the label as a prefix
// or suffix with at least two glued runes (border, remainder
// one rune, does not count).
func labelledNumberContext(text string, start int) bool {
	before := []rune(text[:start])
	if len(before) > 48 {
		before = before[len(before)-48:]
	}
	labels := []string{"order", "tracking", "isbn", "shipment",
		"parcel", "waybill", "awb"}
	for _, tok := range gateTokens(string(before), true) {
		trimmed := strings.Trim(tok, "0123456789")
		for _, label := range labels {
			if trimmed == label {
				return true
			}
			if strings.HasPrefix(tok, label) &&
				len([]rune(tok))-len(label) >= 2 {
				return true
			}
			if strings.HasSuffix(tok, label) &&
				len([]rune(tok))-len(label) >= 2 {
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
