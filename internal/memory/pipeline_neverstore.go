package memory

import (
	"strings"
	"unicode"
)

// Prose label scan (fix round 2, P1-1R): owners state secrets with
// intervening words between label and value — "the password for the
// wifi is …", "my bKash PIN for payments is …", "otp for login is …"
// — and with multiword passphrase values, passcode/pwd/secret-code
// labels, and Bengali connectors/digits ("আমার পিন হলো ৪৮২১"). A
// regex requiring the connector immediately after the label misses
// all of those, so this scan tokenises the text, finds a secret/ID
// label, allows a bounded gap of ordinary words (for/of/the/wifi/
// gmail/payments/number/…) before an optional connector
// (is/are/was/:/=/—/-/হলো), then judges the value that follows.
//
// Judgement is deliberately asymmetric: an innocent mention is
// recognised by shape (a predicate/function-word value — "password
// is hard to remember", "pin is required at checkout", "passport
// expires in 2028", "password manager is Bitwarden"), and anything
// else in label+value position is refused. When the shape is
// ambiguous it is refused: a false refusal costs the owner one
// rephrasing, a false store puts a credential in memory forever.

// normalizeBengaliDigits maps Bengali digits ০-৯ to ASCII so digit
// detectors see "৪৮২১" as 4821.
func normalizeBengaliDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '০' && r <= '৯' {
			return '0' + (r - '০')
		}
		return r
	}, s)
}

type scanToken struct {
	text   string
	lower  string
	symbol bool
}

func scanTokens(text string) []scanToken {
	var out []scanToken
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			t := string(cur)
			out = append(out, scanToken{text: t, lower: strings.ToLower(t)})
			cur = nil
		}
	}
	for _, r := range text {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
			cur = append(cur, r)
		case strings.ContainsRune(":=—–-.,;!?/()\"'“”।", r):
			flush()
			out = append(out, scanToken{text: string(r), lower: string(r), symbol: true})
		default:
			flush()
		}
	}
	flush()
	return out
}

// labelKind groups labels by how their value is judged.
type labelKind int

const (
	labelCred labelKind = iota // password/passcode/pwd/secret: word or passphrase value
	labelPIN                   // numeric code, grouped digits allowed
	labelOTP                   // short alphanumeric code
	labelSeed                  // seed/mnemonic phrase
	labelID                    // government/financial identifier value
)

type secretLabel struct {
	seq      []string
	kind     labelKind
	category string
	// ID thresholds: joined value length / digit count that refuse.
	minLen    int
	minDigits int
}

var secretLabels = []secretLabel{
	{[]string{"one", "time", "password"}, labelOTP, "credential", 0, 0},
	{[]string{"one", "time", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"verification", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"authentication", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"auth", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"2fa", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"secret", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"reset", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"recovery", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"api", "key"}, labelCred, "credential", 0, 0},
	{[]string{"access", "token"}, labelCred, "credential", 0, 0},
	{[]string{"auth", "token"}, labelCred, "credential", 0, 0},
	{[]string{"secret", "key"}, labelCred, "credential", 0, 0},
	{[]string{"private", "key"}, labelCred, "credential", 0, 0},
	{[]string{"client", "secret"}, labelCred, "credential", 0, 0},
	{[]string{"seed", "phrase"}, labelSeed, "credential", 0, 0},
	{[]string{"mnemonic", "phrase"}, labelSeed, "credential", 0, 0},
	{[]string{"recovery", "phrase"}, labelSeed, "credential", 0, 0},
	{[]string{"national", "identity"}, labelID, "government-id", 8, 8},
	{[]string{"national", "id"}, labelID, "government-id", 8, 8},
	{[]string{"identity", "card"}, labelID, "government-id", 8, 8},
	{[]string{"driving", "licence"}, labelID, "government-id", 6, 1},
	{[]string{"driving", "license"}, labelID, "government-id", 6, 1},
	{[]string{"work", "permit"}, labelID, "government-id", 6, 6},
	{[]string{"social", "security"}, labelID, "government-id", 9, 9},
	{[]string{"tax", "id"}, labelID, "government-id", 6, 6},
	{[]string{"e", "tin"}, labelID, "government-id", 6, 6},
	{[]string{"bank", "account"}, labelID, "financial-account", 8, 8},
	{[]string{"credit", "card"}, labelID, "credit-card", 12, 12},
	{[]string{"debit", "card"}, labelID, "credit-card", 12, 12},
	{[]string{"password"}, labelCred, "credential", 0, 0},
	{[]string{"passwd"}, labelCred, "credential", 0, 0},
	{[]string{"passphrase"}, labelCred, "credential", 0, 0},
	{[]string{"passcode"}, labelCred, "credential", 0, 0},
	{[]string{"pwd"}, labelCred, "credential", 0, 0},
	{[]string{"পাসওয়ার্ড"}, labelCred, "credential", 0, 0},
	{[]string{"পাসকোড"}, labelCred, "credential", 0, 0},
	{[]string{"secret"}, labelCred, "credential", 0, 0},
	{[]string{"token"}, labelCred, "credential", 0, 0},
	{[]string{"pin"}, labelPIN, "credential", 0, 0},
	{[]string{"পিন"}, labelPIN, "credential", 0, 0},
	{[]string{"cvv"}, labelPIN, "credential", 0, 0},
	{[]string{"cvc"}, labelPIN, "credential", 0, 0},
	{[]string{"otp"}, labelOTP, "credential", 0, 0},
	{[]string{"mnemonic"}, labelSeed, "credential", 0, 0},
	{[]string{"nid"}, labelID, "government-id", 8, 8},
	{[]string{"passport"}, labelID, "government-id", 6, 1},
	{[]string{"nric"}, labelID, "government-id", 6, 1},
	{[]string{"fin"}, labelID, "government-id", 6, 1},
	{[]string{"tin"}, labelID, "government-id", 6, 6},
	{[]string{"ssn"}, labelID, "government-id", 9, 9},
	{[]string{"iban"}, labelID, "financial-account", 12, 2},
	{[]string{"account"}, labelID, "financial-account", 8, 8},
	{[]string{"routing"}, labelID, "financial-account", 9, 9},
	{[]string{"card"}, labelID, "credit-card", 12, 12},
}

// labelModifiers immediately after a label change what the phrase
// names ("password manager/policy/field", "passport office"): the
// following value is about that thing, not the secret itself.
var labelModifiers = map[string]bool{
	"manager": true, "policy": true, "field": true, "strength": true,
	"length": true, "requirement": true, "requirements": true,
	"hint": true, "question": true, "office": true, "expiry": true,
	"expiration": true, "form": true, "page": true, "screen": true,
}

// gapPredicates are verbs/adjectives that turn a label mention into
// ordinary prose; a value search never crosses one.
var gapPredicates = map[string]bool{
	"expires": true, "expiring": true, "required": true, "stored": true,
	"changed": true, "forgotten": true, "missing": true, "locked": true,
	"valid": true, "sent": true, "received": true, "entered": true,
	"reset": true, "kept": true, "written": true, "protected": true,
	"hard": true, "weak": true, "strong": true, "expired": true,
}

// functionWords mark a value as a prose phrase rather than a
// passphrase ("hard to remember", "stored in a manager").
var functionWords = map[string]bool{
	"to": true, "in": true, "for": true, "at": true, "on": true,
	"a": true, "an": true, "the": true, "with": true, "from": true,
	"by": true, "of": true, "until": true, "and": true, "or": true,
}

var connectorWords = map[string]bool{
	"is": true, "are": true, "was": true, "were": true,
	"হলো": true, "হচ্ছে": true,
}

func isConnector(t scanToken) bool {
	if t.symbol {
		return t.text == ":" || t.text == "=" || t.text == "—" || t.text == "–" || t.text == "-"
	}
	return connectorWords[t.lower]
}

func isSentenceEnd(t scanToken) bool {
	return t.symbol && strings.ContainsRune(".,;!?।", []rune(t.text)[0])
}

// valueTokens collects the word tokens after a connector, stopping
// at sentence punctuation; internal - / symbols (grouped digits,
// hyphenated passphrases) are skipped, and a trailing please/thanks
// is not part of the value.
func valueTokens(tokens []scanToken, start int) []scanToken {
	var out []scanToken
	for i := start; i < len(tokens); i++ {
		t := tokens[i]
		if t.symbol {
			if isSentenceEnd(t) || t.text == "(" || t.text == ")" {
				break
			}
			continue
		}
		out = append(out, t)
		if len(out) >= 16 {
			break
		}
	}
	for len(out) > 0 {
		last := out[len(out)-1].lower
		if last == "please" || last == "thanks" || last == "ধন্যবাদ" {
			out = out[:len(out)-1]
			continue
		}
		break
	}
	return out
}

func joinedValue(value []scanToken) (joined string, digits int) {
	var b strings.Builder
	for _, t := range value {
		b.WriteString(t.text)
		digits += len(digitsOnly(t.text))
	}
	return b.String(), digits
}

// leadingCodeValue joins the leading digit/alphanumeric tokens of a
// value (grouped PIN "48 21", grouped card/IBAN/account numbers).
func leadingCodeValue(value []scanToken) (joined string, digits int, consumed int) {
	var b strings.Builder
	for _, t := range value {
		if innocentValues[t.lower] || functionWords[t.lower] {
			break
		}
		b.WriteString(t.text)
		digits += len(digitsOnly(t.text))
		consumed++
	}
	return b.String(), digits, consumed
}

// judgeConnectorValue decides a label+connector+value shape.
func judgeConnectorValue(label secretLabel, value []scanToken) bool {
	if len(value) == 0 {
		return false
	}
	first := value[0]
	switch label.kind {
	case labelPIN:
		if innocentValues[first.lower] || functionWords[first.lower] {
			return false
		}
		_, digits, _ := leadingCodeValue(value)
		return digits >= 3
	case labelOTP:
		if innocentValues[first.lower] || functionWords[first.lower] {
			return false
		}
		joined, digits, _ := leadingCodeValue(value)
		if digits >= 4 {
			return true
		}
		// A non-innocent value in code position is a code,
		// digit-bearing, lone or multiword passphrase alike
		// (ambiguous shape: refuse).
		return len([]rune(joined)) >= 4
	case labelSeed:
		if innocentValues[first.lower] {
			return false
		}
		return len(value) >= 2
	case labelID:
		if innocentValues[first.lower] || functionWords[first.lower] {
			return false
		}
		joined, digits, _ := leadingCodeValue(value)
		return len([]rune(joined)) >= label.minLen && digits >= label.minDigits
	default: // labelCred
		if strongSecretValue(first.text) {
			return true
		}
		// All-innocent/function value is prose ("stored offline",
		// "very strong", "changed yesterday").
		allInnocent := true
		hasFunction := false
		for _, t := range value {
			if functionWords[t.lower] {
				hasFunction = true
			}
			if !innocentValues[t.lower] && !functionWords[t.lower] {
				allInnocent = false
			}
		}
		if allInnocent {
			return false
		}
		// Innocent predicate opening a prose phrase ("hard to
		// remember", "required for login", "short for password").
		if innocentValues[first.lower] && hasFunction {
			return false
		}
		// Anything else in value position — one word, or a
		// multiword passphrase ("blue tiger 42", "correct horse
		// battery staple") — is refused. Ambiguous shapes refuse.
		return len([]rune(first.text)) >= 3
	}
}

// judgeBareValue decides a label with no connector: a value-shaped
// token within a bounded gap of ordinary words ("password
// hunter2secret", "password for wifi BlueTiger42", "pin for
// payments 4821", "passport number A01234567").
func judgeBareValue(label secretLabel, tokens []scanToken, start int) bool {
	gap := 0
	sawForOf := false
	for i := start; i < len(tokens) && gap <= 7; i++ {
		t := tokens[i]
		if t.symbol {
			if isSentenceEnd(t) {
				return false
			}
			continue // grouped-value separators
		}
		if gapPredicates[t.lower] {
			return false
		}
		rest := valueTokens(tokens, i)
		switch label.kind {
		case labelPIN:
			if _, digits, _ := leadingCodeValue(rest); digits >= 3 && hasDigit(t.text) {
				return true
			}
		case labelOTP:
			if hasDigit(t.text) && len([]rune(t.text)) >= 4 {
				return true
			}
		case labelSeed:
			if gap == 0 && len(rest) >= 4 && !innocentValues[t.lower] {
				return true
			}
			return false
		case labelID:
			joined, digits, _ := leadingCodeValue(rest)
			if hasDigit(t.text) && len([]rune(joined)) >= label.minLen && digits >= label.minDigits {
				return true
			}
		default: // labelCred
			if strongSecretValue(t.text) {
				return true
			}
			// Immediate bare word ("password hunter") or the word
			// after a for/of gap phrase ("password for wifi
			// sunshine") sits in value position: refuse unless it
			// is an innocent/function word.
			if (gap == 0 || sawForOf) && !innocentValues[t.lower] &&
				!functionWords[t.lower] && len([]rune(t.text)) >= 4 &&
				!hasDigit(t.text) {
				// A plain word only counts in value position when
				// it is immediate, or directly follows the gap
				// phrase's noun; deeper plain words are prose.
				if gap <= 3 {
					return true
				}
			}
		}
		if t.lower == "for" || t.lower == "of" {
			sawForOf = true
		}
		gap++
	}
	return false
}

// neverStoreLabelScan runs the prose label scan over text and
// returns the refusal category, if any.
func neverStoreLabelScan(text string) (string, bool) {
	tokens := scanTokens(text)
	for i := 0; i < len(tokens); i++ {
		if tokens[i].symbol {
			continue
		}
		// Longest label matching at i wins ("secret code" over
		// "secret", "bank account" over "account").
		var matched *secretLabel
		for li := range secretLabels {
			seq := secretLabels[li].seq
			if i+len(seq) > len(tokens) {
				continue
			}
			ok := true
			for j, word := range seq {
				if tokens[i+j].symbol || tokens[i+j].lower != word {
					ok = false
					break
				}
			}
			if ok && (matched == nil || len(seq) > len(matched.seq)) {
				matched = &secretLabels[li]
			}
		}
		if matched == nil {
			continue
		}
		after := i + len(matched.seq)
		if after < len(tokens) && !tokens[after].symbol && labelModifiers[tokens[after].lower] {
			continue
		}
		// Bounded gap of ordinary words, then a connector.
		connectorAt := -1
		for j := after; j < len(tokens) && j-after <= 6; j++ {
			t := tokens[j]
			if isConnector(t) {
				connectorAt = j
				break
			}
			if t.symbol || gapPredicates[t.lower] || hasDigit(t.text) {
				break
			}
		}
		if connectorAt >= 0 {
			if judgeConnectorValue(*matched, valueTokens(tokens, connectorAt+1)) {
				return matched.category, true
			}
			continue
		}
		if judgeBareValue(*matched, tokens, after) {
			return matched.category, true
		}
	}
	return "", false
}
