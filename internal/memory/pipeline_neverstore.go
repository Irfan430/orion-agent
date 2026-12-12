package memory

import (
	"strings"
	"unicode"
)

// Prose label scan (fix round 3, P1-1S): structural, not a phrasing
// enumeration. If a credential/ID label appears, the scan looks at
// a bounded window of word tokens after the label and refuses when
// ANY value-like token appears there — a non-function word, a
// digit-bearing token, or a quoted value — regardless of the
// introducer words in between ("is set to", "is now", "is the",
// "becomes", "হলো", "হবে", Bengali টি/টা suffixes on the label).
// Introducers/connectors/function words are skipped, never judged,
// so no introducer phrasing can walk a value past the scan.
//
// Innocent only when clearly no value is stated: the label is a
// modifier/topic ("password manager/policy", "secret recipe"), a
// topic phrase ("password for the wifi is hard…"), a location/agent
// phrase ("cvv is on the back of the card", "set by the admin"), a
// length description ("PIN is 4 digits long"), or a predicate
// mention ("password is hard to remember", "pin is required",
// "passport expires in 2028", "otp is sent to my phone") — and even
// a predicate mention refuses if a connector+value follows in the
// same clause ("otp sent to my phone is 918273") or the predicate
// is directly followed by a noun, which is a multiword value
// ("password is set to hard sunshine"). Ambiguous shapes refuse:
// a false refusal costs one rephrasing, a false store puts a
// credential in memory forever.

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
	labelCred labelKind = iota // password/credentials/key: word or passphrase value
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
	{[]string{"access", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"login", "code"}, labelOTP, "credential", 0, 0},
	{[]string{"login", "credentials"}, labelCred, "credential", 0, 0},
	{[]string{"api", "key"}, labelCred, "credential", 0, 0},
	{[]string{"access", "token"}, labelCred, "credential", 0, 0},
	{[]string{"access", "key"}, labelCred, "credential", 0, 0},
	{[]string{"auth", "token"}, labelCred, "credential", 0, 0},
	{[]string{"secret", "key"}, labelCred, "credential", 0, 0},
	{[]string{"private", "key"}, labelCred, "credential", 0, 0},
	{[]string{"recovery", "key"}, labelCred, "credential", 0, 0},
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
	{[]string{"credentials"}, labelCred, "credential", 0, 0},
	{[]string{"credential"}, labelCred, "credential", 0, 0},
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
// names ("password manager/policy/field", "passport office/photo"):
// the following value is about that thing, not the secret itself.
var labelModifiers = map[string]bool{
	"manager": true, "policy": true, "field": true, "strength": true,
	"length": true, "requirement": true, "requirements": true,
	"hint": true, "question": true, "office": true, "expiry": true,
	"expiration": true, "form": true, "page": true, "screen": true,
	"photo": true, "holder": true, "cover": true, "gesture": true,
	"board": true, "economy": true, "recovery": true,
}

// secretModifiers: adjectival "secret" before an ordinary noun is
// prose, not a credential ("secret recipe/ingredient/santa").
var secretModifiers = map[string]bool{
	"recipe": true, "ingredient": true, "santa": true, "garden": true,
	"sauce": true, "menu": true, "weapon": true, "society": true,
	"admirer": true, "agent": true, "service": true, "police": true,
}

// connectorWords join a label to its value; they are skipped, and
// whatever value-like token follows them is judged.
var connectorWords = map[string]bool{
	"is": true, "are": true, "was": true, "were": true,
	"becomes": true, "became": true, "becoming": true,
	"হলো": true, "হবে": true, "হয়": true, "হচ্ছে": true,
	"হল": true, "আছে": true,
}

// functionWords / introducerWords / determiners / pronouns are
// never a value themselves and never shield one: the scan skips
// them all and judges the first value-like token after them,
// however many intervene ("has been set to", "is now the").
var functionWords = map[string]bool{
	"to": true, "in": true, "for": true, "at": true, "on": true,
	"with": true, "from": true, "by": true, "of": true,
	"until": true, "and": true, "or": true, "as": true,
	"into": true, "under": true, "inside": true, "behind": true,
	"জন্য": true, "এর": true,
}

var introducerWords = map[string]bool{
	"set": true, "now": true, "currently": true, "presently": true,
	"has": true, "have": true, "had": true, "will": true,
	"would": true, "should": true, "must": true, "can": true,
	"could": true, "may": true, "might": true, "been": true,
	"being": true, "be": true, "not": true, "never": true,
	"no": true, "very": true, "really": true, "quite": true,
	"so": true, "too": true, "just": true, "please": true,
	"এখন": true, "বর্তমানে": true, "আর": true,
}

var determiners = map[string]bool{
	"the": true, "a": true, "an": true, "my": true, "your": true,
	"his": true, "her": true, "their": true, "our": true,
	"this": true, "that": true, "these": true, "those": true,
	"its": true, "আমার": true, "তোমার": true, "তার": true,
}

var pronouns = map[string]bool{
	"i": true, "you": true, "he": true, "she": true, "it": true,
	"we": true, "they": true, "me": true, "him": true,
	"us": true, "them": true,
}

// predicateWords turn a label mention into ordinary prose when no
// value follows them ("hard to remember", "required for login",
// "expires in 2028", "sent to my phone", "valid until Friday").
// A predicate directly followed by a noun is a multiword value
// instead ("set to hard sunshine", "correct horse…").
var predicateWords = map[string]bool{
	"hard": true, "easy": true, "simple": true, "difficult": true,
	"memorable": true, "weak": true, "strong": true, "short": true,
	"long": true, "personal": true, "unique": true,
	"temporary": true, "permanent": true, "required": true,
	"expires": true, "expiring": true, "expired": true,
	"valid": true, "invalid": true, "stored": true, "kept": true,
	"written": true, "sent": true, "received": true,
	"entered": true, "saved": true, "changed": true, "reset": true,
	"updated": true, "switched": true, "rotated": true,
	"forgotten": true, "missing": true, "locked": true,
	"protected": true, "visible": true, "hidden": true,
	"shown": true, "withheld": true, "retained": true,
	"issued": true, "generated": true, "created": true,
	"enabled": true, "disabled": true, "active": true,
	"inactive": true, "configured": true, "unset": true,
	"strict": true, "safe": true, "correct": true,
	"incorrect": true, "wrong": true, "right": true,
	"same": true, "different": true, "new": true, "old": true,
	"accepted": true, "rejected": true, "reused": true,
	"shared": true, "কঠিন": true, "সহজ": true, "নিরাপদ": true,
	"শক্তিশালী": true, "দুর্বল": true, "মনে": true, "নেই": true,
	"ভুলে": true, "গেছি": true, "গেছে": true,
}

// changePredicates + "to" + value states the NEW value
// ("password was changed to sunshine").
var changePredicates = map[string]bool{
	"changed": true, "reset": true, "updated": true,
	"switched": true, "rotated": true,
}

// adverbWords are skipped like function words: they are never the
// value, and a value after them is still caught.
var adverbWords = map[string]bool{
	"yesterday": true, "today": true, "tomorrow": true,
	"recently": true, "regularly": true, "often": true,
	"always": true, "every": true, "month": true, "week": true,
	"year": true, "day": true, "time": true, "offline": true,
	"online": true, "enough": true, "again": true, "soon": true,
	"already": true, "still": true, "also": true, "only": true,
	"monday": true, "tuesday": true, "wednesday": true,
	"thursday": true, "friday": true, "saturday": true,
	"sunday": true, "january": true, "february": true,
	"march": true, "april": true, "may": true, "june": true,
	"july": true, "august": true, "september": true,
	"october": true, "november": true, "december": true,
	"morning": true, "evening": true, "night": true,
	"noon": true, "midnight": true, "thanks": true,
	"ধন্যবাদ": true,
}

// labelExtensions extend the label itself ("passport number is…",
// "otp code is…", "account details…").
var labelExtensions = map[string]bool{
	"number": true, "no": true, "code": true, "id": true,
	"details": true, "detail": true, "info": true,
	"information": true, "value": true,
}

// lengthUnits make a preceding digit a length description, not a
// value ("PIN is 4 digits long", "password is 12 characters").
var lengthUnits = map[string]bool{
	"digits": true, "digit": true, "characters": true,
	"character": true, "chars": true, "letters": true,
	"letter": true, "long": true, "symbols": true,
}

func isClauseEnd(t scanToken) bool {
	return t.symbol && strings.ContainsRune(".,;!?।", []rune(t.text)[0])
}

func isConnectorSymbol(t scanToken) bool {
	return t.symbol && (t.text == ":" || t.text == "=" ||
		t.text == "—" || t.text == "–" || t.text == "-")
}

func isQuoteSymbol(t scanToken) bool {
	return t.symbol && strings.ContainsRune("\"'“”", []rune(t.text)[0])
}

// nextWordInClause returns the next word token at or after start,
// stopping at clause punctuation (comma included): a predicate at
// a clause end has no direct-noun complement.
func nextWordInClause(tokens []scanToken, start int) (scanToken, int, bool) {
	for i := start; i < len(tokens); i++ {
		t := tokens[i]
		if t.symbol {
			if isClauseEnd(t) {
				return scanToken{}, i, false
			}
			continue
		}
		return t, i, true
	}
	return scanToken{}, len(tokens), false
}

// isValueLike reports whether a word token can be a stated value:
// anything that is not grammar, a predicate, or an adverb.
func isValueLike(t scanToken) bool {
	w := t.lower
	return !connectorWords[w] && !functionWords[w] &&
		!introducerWords[w] && !determiners[w] && !pronouns[w] &&
		!predicateWords[w] && !adverbWords[w]
}

// idGroupRefuses joins the digit-bearing token at i with following
// grouped tokens (card/IBAN/account groups) and applies the ID
// label's length/digit thresholds.
func idGroupRefuses(label secretLabel, tokens []scanToken, i int) bool {
	joined := ""
	digits := 0
	words := 0
	for j := i; j < len(tokens) && words < 8; j++ {
		t := tokens[j]
		if t.symbol {
			if isClauseEnd(t) {
				break
			}
			continue
		}
		if words > 0 && !hasDigit(t.text) && len([]rune(t.text)) > 4 {
			break
		}
		joined += t.text
		digits += len(digitsOnly(t.text))
		words++
		if words > 1 && !hasDigit(t.text) {
			break
		}
	}
	return len([]rune(joined)) >= label.minLen && digits >= label.minDigits
}

// digitAheadRefuses scans the rest of the clause for a digit value
// that would refuse even after a location/topic phrase
// ("cvv is on the card 123").
func digitAheadRefuses(label secretLabel, tokens []scanToken, start int) bool {
	words := 0
	for i := start; i < len(tokens) && words < 12; i++ {
		t := tokens[i]
		if t.symbol {
			if isClauseEnd(t) {
				return false
			}
			continue
		}
		words++
		if !hasDigit(t.text) {
			continue
		}
		if next, _, ok := nextWordInClause(tokens, i+1); ok && lengthUnits[next.lower] {
			continue
		}
		if label.kind == labelID {
			if idGroupRefuses(label, tokens, i) {
				return true
			}
			continue
		}
		if len(digitsOnly(t.text)) >= 3 {
			return true
		}
	}
	return false
}

// connectorValueAheadRefuses implements the predicate-mention
// guard: a predicate phrase is innocent only if no connector+value
// follows it in the same clause ("otp sent to my phone is 918273"
// refuses; "otp is sent to my phone" allows).
func connectorValueAheadRefuses(label secretLabel, tokens []scanToken, start int) bool {
	words := 0
	for i := start; i < len(tokens) && words < 12; i++ {
		t := tokens[i]
		if t.symbol {
			if isClauseEnd(t) {
				return false
			}
			if isConnectorSymbol(t) {
				return judgeAfterConnector(label, tokens, i+1)
			}
			continue
		}
		words++
		if connectorWords[t.lower] {
			return judgeAfterConnector(label, tokens, i+1)
		}
	}
	return false
}

// judgeAfterConnector judges the first value-like token after a
// connector, skipping every introducer/function word.
func judgeAfterConnector(label secretLabel, tokens []scanToken, start int) bool {
	words := 0
	quoted := false
	for i := start; i < len(tokens) && words < 8; i++ {
		t := tokens[i]
		if t.symbol {
			if isClauseEnd(t) {
				return false
			}
			if isQuoteSymbol(t) {
				quoted = true
			}
			continue
		}
		words++
		if quoted && !functionWords[t.lower] && !introducerWords[t.lower] &&
			!determiners[t.lower] && !pronouns[t.lower] {
			return true
		}
		quoted = false
		if !isValueLike(t) {
			if predicateWords[t.lower] {
				return false
			}
			continue
		}
		if hasDigit(t.text) {
			if next, _, ok := nextWordInClause(tokens, i+1); ok && lengthUnits[next.lower] {
				return false
			}
			if label.kind == labelID {
				return idGroupRefuses(label, tokens, i)
			}
			return true
		}
		return label.kind != labelID
	}
	return false
}

// judgeLabelWindow is the structural scan: bounded window after
// the label, any value-like token refuses (ID labels require a
// digit-bearing group meeting their thresholds, or a quoted
// value). See the file comment for the innocent shapes.
func judgeLabelWindow(label secretLabel, tokens []scanToken, start int) bool {
	connectorSeen := false
	topicRemaining := 0 // topic nouns to skip after for/of, pre-connector
	quotedNext := false
	words := 0
	for i := start; i < len(tokens) && words < 16; i++ {
		t := tokens[i]
		if t.symbol {
			if t.text != "," && isClauseEnd(t) {
				return false
			}
			if isQuoteSymbol(t) {
				quotedNext = true
			}
			if isConnectorSymbol(t) {
				connectorSeen = true
				topicRemaining = 0
			}
			continue
		}
		words++
		w := t.lower
		if !connectorSeen && words <= 3 && labelExtensions[w] {
			quotedNext = false
			continue
		}
		if connectorWords[w] {
			connectorSeen = true
			topicRemaining = 0
			quotedNext = false
			continue
		}
		if quotedNext && !functionWords[w] && !introducerWords[w] &&
			!determiners[w] && !pronouns[w] {
			if topicRemaining > 0 && !connectorSeen {
				topicRemaining--
				quotedNext = false
				continue
			}
			return true // a quoted value is a stated value
		}
		quotedNext = false
		if topicRemaining > 0 && !connectorSeen {
			if functionWords[w] || determiners[w] || pronouns[w] {
				continue
			}
			if hasDigit(t.text) {
				if label.kind == labelID {
					if idGroupRefuses(label, tokens, i) {
						return true
					}
					topicRemaining--
					continue
				}
				return true
			}
			topicRemaining--
			continue
		}
		if w == "for" || w == "of" {
			if !connectorSeen {
				topicRemaining = 2
				continue
			}
			// "password is for wifi": topic phrase, no value
			// unless a digit value follows in the clause.
			return digitAheadRefuses(label, tokens, i+1)
		}
		if connectorSeen && (w == "in" || w == "on" || w == "at" ||
			w == "with" || w == "from" || w == "by" ||
			w == "under" || w == "inside" || w == "behind") {
			// Location/agent phrase ("on the back of the card",
			// "in my wallet", "set by the admin"): clearly no
			// value, unless a digit value follows.
			if next, _, ok := nextWordInClause(tokens, i+1); ok && determiners[next.lower] {
				return digitAheadRefuses(label, tokens, i+1)
			}
			if label.kind == labelID && (w == "with" || w == "from" || w == "by") {
				return digitAheadRefuses(label, tokens, i+1)
			}
			continue // bare noun after the preposition is judged
		}
		if functionWords[w] || introducerWords[w] || determiners[w] || pronouns[w] {
			continue
		}
		if adverbWords[w] {
			continue
		}
		if predicateWords[w] {
			next, nextIdx, hasNext := nextWordInClause(tokens, i+1)
			if changePredicates[w] && hasNext && next.lower == "to" {
				// "changed/reset to <value>" states the new value.
				if v, _, ok := nextWordInClause(tokens, nextIdx+1); ok && isValueLike(v) {
					return true
				}
				return false
			}
			if !hasNext {
				return false
			}
			nw := next.lower
			switch {
			case functionWords[nw] || introducerWords[nw] ||
				predicateWords[nw] || adverbWords[nw] || pronouns[nw]:
				// Predicate phrase ("hard to remember",
				// "required for login", "expires in 2028"):
				// innocent unless connector+value follows.
				return connectorValueAheadRefuses(label, tokens, i+1)
			case determiners[nw]:
				if v, _, ok := nextWordInClause(tokens, nextIdx+1); ok && isValueLike(v) {
					return true
				}
				return false
			case hasDigit(next.text):
				// "expires/valid 2028" is a year; any other
				// predicate + digit states a value.
				if (w == "expires" || w == "expiring" || w == "valid" || w == "expired") &&
					len(digitsOnly(next.text)) <= 4 {
					return false
				}
				return true
			default:
				// Predicate + direct noun is a multiword value
				// ("hard sunshine", "correct horse…").
				return true
			}
		}
		// Value-like token in the window: refuse, whatever
		// introducers preceded it.
		if hasDigit(t.text) {
			if next, _, ok := nextWordInClause(tokens, i+1); ok && lengthUnits[next.lower] {
				return false // length description, not a value
			}
			if label.kind == labelID {
				if idGroupRefuses(label, tokens, i) {
					return true
				}
				continue
			}
			return true
		}
		if label.kind == labelID {
			continue // pure-letter words are not ID values; keep scanning for digits
		}
		return true
	}
	return false
}

// labelWordMatches matches one label word against a token,
// tolerating Bengali definite/possessive suffixes on the label
// itself ("পাসওয়ার্ডটি", "পিনটা", "পাসওয়ার্ডের").
func labelWordMatches(token, word string) bool {
	if token == word {
		return true
	}
	if !strings.HasPrefix(token, word) {
		return false
	}
	switch strings.TrimPrefix(token, word) {
	case "টি", "টা", "টার", "গুলো", "গুলি", "এর", "কে", "তে":
		return true
	}
	return false
}

// neverStoreLabelScan runs the structural label scan over text
// and returns the refusal category, if any.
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
				if tokens[i+j].symbol || !labelWordMatches(tokens[i+j].lower, word) {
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
		if after < len(tokens) && !tokens[after].symbol {
			next := tokens[after].lower
			if labelModifiers[next] {
				continue
			}
			if len(matched.seq) == 1 && matched.seq[0] == "secret" && secretModifiers[next] {
				continue // adjectival secret: ordinary prose
			}
		}
		if judgeLabelWindow(*matched, tokens, after) {
			return matched.category, true
		}
	}
	return "", false
}
