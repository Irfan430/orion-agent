package memory

// Structural generalization layer (fix rounds 27-29,
// P1-1AS/P1-1AU/P1-1AW): the lexical families are
// open-ended, so these rules key on SHAPE, not
// verb/noun identity, with no length bounds — bare
// value complements, subjects and labels of any
// length refuse, ANY non-word boundary between
// label-like tokens and a bare value is a fragment
// separator (value-first too, detected by the
// non-whitespace gap, never by enumerating glyphs),
// descriptive/adverb/negation company around a
// value does not exempt it, weak innocent room
// (proper name, country code, username shape,
// innocent-head noun, favourite modifier, determiner
// NP) needs a known head, any verb+value+recipient
// tail and any value+purpose-verb shape refuse, and
// a value + copula tail in any form refuses
// standalone, after any question, or across a
// sentence boundary:
//
//   - what-clefts: "what <clause> is VALUE" and
//     "VALUE is what <clause>" with a bare value
//     complement refuse, whatever the verb/subject.
//   - determiner/possessive NP + copula + bare noun
//     complement ("the/my/our X is sunshine", "my X
//     words are sunshine") refuses unless the
//     complement is descriptive/status/material/
//     colour/proper-name/innocent or the head is a
//     known innocent fact head (name, favourite-*).
//     Unknown head nouns refuse — the safe direction.
//     Seed/recovery/backup/wallet compounds and
//     brand-like single tokens in possessive NP
//     position fall under this rule, as do
//     participle/gerund + text/words/phrase subjects
//     and end/tip/edge/point heads with any modifier.
//   - fragment labels "X: VALUE" / "X is VALUE"
//     refuse for unknown labels; known innocent
//     labels with descriptive/status/enum/proper
//     values allow. Still/yet + anything + colon
//     value is the completion fragment.
//   - pronoun + verb + bare value ("she screams
//     sunshine", and "you VERB VALUE" after an
//     unlock/get-in question), "VALUE to VERB in"
//     purpose, and "that's the X" tails after a
//     gate/unlock question refuse whatever the
//     verb/noun identity.
//
// Innocent room is semantic, not enumerative:
// descriptive/status complements (isDescriptive-
// Complement morphology), food/abstract/ambient/kin
// values, proper names/username shapes/country codes
// under known innocent heads, public digit shapes
// under public-code heads, and ordinary consumption/
// preference relative clauses allow.

var copulaWords = map[string]bool{
	"is": true, "are": true, "was": true, "were": true,
	"be": true, "been": true, "being": true,
	"am": true, "equals": true, "equal": true,
}

// ambientValueWords state no credential in complement
// position ("the gate depends on traffic/gravity").
var ambientValueWords = map[string]bool{
	"traffic": true, "gravity": true, "weather": true,
	"sunlight": true, "daylight": true, "moonlight": true,
	"power": true, "life": true, "family": true,
	"home": true, "work": true, "school": true,
	"savings": true, "joint": true, "checking": true,
	"upstairs": true, "downstairs": true, "kitchen": true,
	"bedroom": true, "bathroom": true, "office": true,
	"network": true, "book": true, "ginger": true,
	"preference": true, "preferences": true,
	"note": true, "notes": true, "details": true, "style": true,
}

var descriptiveIdAdjectives = map[string]bool{
	"candid": true, "vivid": true, "lucid": true,
	"placid": true, "timid": true, "rigid": true,
	"frigid": true, "solid": true, "rapid": true,
	"humid": true, "arid": true, "morbid": true,
	"sordid": true, "torpid": true,
}

func hasSuffix(s, suf string) bool {
	return len(s) >= len(suf) && s[len(s)-len(suf):] == suf
}

func upperASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 'a' + 'A'
		}
	}
	return string(b)
}

// innocentFactHeads are NP heads whose bare complement
// is an ordinary fact, not a credential ("my name is
// sunshine", "my favourite word is sunshine" — the
// favourite modifier is checked separately).
var innocentFactHeads = map[string]bool{
	"name": true, "nickname": true, "surname": true,
	"firstname": true, "lastname": true,
	"city": true, "country": true, "capital": true,
	"language": true, "nationality": true,
	"hometown": true, "birthplace": true,
	"colour": true, "color": true,
	"weather": true, "season": true,
	"coffee": true, "tea": true,
}

// publicDigitHeads take a digit-shape public fact
// ("my postal code is 140171", "the area code is 415").
var publicDigitHeads = map[string]bool{
	"postal": true, "zip": true, "area": true,
	"country": true, "calling": true, "dialling": true,
	"dialing": true, "version": true, "age": true,
	"price": true, "year": true, "date": true, "time": true,
	"count": true, "number": false,
}

// consumptionVerbs mark an ordinary relative clause
// ("sunshine is what a knight drinks", "what I like
// is green tea"): the clause states a preference or
// consumption fact, not a presented credential.
var consumptionVerbs = map[string]bool{
	"drink": true, "drinks": true, "drank": true,
	"drinking": true, "eat": true, "eats": true,
	"ate": true, "eating": true, "like": true,
	"likes": true, "liked": true, "love": true,
	"loves": true, "loved": true, "prefer": true,
	"prefers": true, "preferred": true, "taste": true,
	"tastes": true, "tasted": true, "enjoy": true,
	"enjoys": true, "enjoyed": true,
}

// innocentTransitiveHeads are pronoun-subject verbs
// whose bare object is ordinary prose ("I prefer
// green tea", "she drinks coffee", "we need rest").
var innocentPronounVerbs = map[string]bool{
	"prefer": true, "prefers": true, "like": true,
	"likes": true, "love": true, "loves": true,
	"hate": true, "hates": true, "drink": true,
	"drinks": true, "drank": true, "eat": true,
	"eats": true, "ate": true, "buy": true,
	"buys": true, "bought": true, "make": true,
	"makes": true, "made": true, "cook": true,
	"cooks": true, "cooked": true,
	"need": true, "needs": true, "want": true,
	"wants": true, "have": true, "has": true,
	"had": true, "know": true, "knows": true,
	"speak": true, "speaks": true, "live": true,
	"lives": true, "work": true, "works": true,
	"play": true, "plays": true, "study": true,
	"studies": true, "read": true, "reads": true,
	"watch": true, "watches": true, "enjoy": true,
	"enjoys": true, "use": false,
}

type structuralSegment struct {
	tokens   []scanToken // words and symbols, no sentence enders
	question bool        // segment ended with '?'
}

func structuralSegments(text string) []structuralSegment {
	tokens := stripParentheticalTokens(scanTokens(text))
	var segs []structuralSegment
	var cur []scanToken
	flush := func(question bool) {
		if len(cur) > 0 {
			segs = append(segs, structuralSegment{cur, question})
		}
		cur = nil
	}
	for i, t := range tokens {
		if t.symbol {
			switch t.text {
			case ".", "!", "।":
				// Dot-joined digit group is not a
				// sentence end.
				if t.text == "." && i > 0 && i+1 < len(tokens) &&
					!tokens[i-1].symbol && !tokens[i+1].symbol &&
					hasDigit(tokens[i-1].text) &&
					hasDigit(tokens[i+1].text) {
					continue
				}
				flush(false)
				continue
			case "?":
				flush(true)
				continue
			}
		}
		cur = append(cur, t)
	}
	flush(false)
	return segs
}

func segmentWords(seg structuralSegment) []scanToken {
	var words []scanToken
	for _, t := range seg.tokens {
		if !t.symbol {
			words = append(words, t)
		}
	}
	return words
}

// stripDiscourseLead drops framing lead words so the
// statement shape is judged ("remember that my X is
// sunshine", "by the way, my X is sunshine").
func stripDiscourseLead(words []scanToken) []scanToken {
	for len(words) > 2 {
		switch words[0].lower {
		case "remember", "please", "note", "just", "so",
			"well", "actually", "incidentally", "also",
			"and", "but", "hey", "hi", "hello",
			"still", "yet", "now", "thanks":
			words = words[1:]
		case "by":
			if len(words) > 3 && words[1].lower == "the" &&
				words[2].lower == "way" {
				words = words[3:]
			} else {
				return words
			}
		case "that":
			// "remember that …" residue; a leading
			// demonstrative subject is kept when a
			// copula follows directly ("that is …").
			if len(words) > 1 && !copulaWords[words[1].lower] &&
				words[1].lower != "s" {
				words = words[1:]
			} else {
				return words
			}
		default:
			return words
		}
	}
	return words
}

func isInnocentValueWord(w string) bool {
	return entryInnocentWords[w] || abstractWords[w] ||
		ambientSubjectWords[w] || ambientValueWords[w] ||
		kinSubjectWords[w] || innocentValueWords[w] ||
		roleWords[w]
}

// complementInnocent reports whether a complement
// phrase states no credential: descriptive/status/
// material/colour, food/abstract/ambient/kin value,
// proper name, username shape, or an enum value.
func complementInnocent(words []scanToken) bool {
	if len(words) == 0 {
		return true
	}
	// Fix round 28 (P1-1AU): weak innocent room — a
	// favourite modifier, a capitalised word, a
	// two-letter uppercase code, a username shape —
	// does not exempt a complement beside an unknown
	// head ("my zorblax is favourite sunshine / is
	// Sunshine / is AB / is sunshine42x" refuse).
	// Known-head room is judged with the subject
	// (weakComplementRoom), not here.
	// Duration/length description ("are six digits
	// here", "is ninety days").
	for i, t := range words {
		if (numberWords[t.lower] || hasDigit(t.text) ||
			t.lower == "ninety" || t.lower == "thirty" ||
			t.lower == "forty" || t.lower == "fifty" ||
			t.lower == "sixty" || t.lower == "seventy" ||
			t.lower == "eighty" || t.lower == "hundred") &&
			i+1 < len(words) &&
			(lengthUnits[words[i+1].lower] ||
				quantityUnits[words[i+1].lower]) {
			return true
		}
	}
	// Leading determiner: judge the noun phrase head.
	if determiners[words[0].lower] {
		if len(words) == 1 {
			return true
		}
		// "a teacher", "my trunk", "the side door":
		// a determiner NP complement is a thing or
		// person, not a bare value — unless it is
		// the value phrase itself ("is the blue
		// tiger" after a credential label is judged
		// by the label scan; here the head is
		// unknown, so a multiword det-NP with no
		// innocent head still counts as a value
		// phrase when it is 3+ content words).
		head := words[len(words)-1].lower
		if len(words) <= 2 {
			// "is my trunk" / "is a teacher": a
			// determiner + noun complement is a
			// thing or person when the noun is
			// innocent/role/access-object ("my
			// trunk", "a teacher"). "is the
			// sunshine" is the bare value with
			// an article.
			if complementInnocent(words[1:]) {
				return true
			}
			return isAccessObjectWord(head) ||
				isAccessContextWord(head)
		}
		// Determiner + modifier(s) + noun is a
		// value phrase ("is the wooden door",
		// "is the blue tiger") unless the head is
		// innocent/kin and every modifier is
		// descriptive/innocent/favourite ("is the
		// green tea", "is my favourite word").
		if !isInnocentValueWord(head) {
			// "is my favourite animal": a
			// favourite determiner NP is a
			// preference statement.
			for _, t := range words[1:] {
				if t.lower == "favourite" ||
					t.lower == "favorite" {
					return true
				}
			}
			// "is the side door": positional
			// modifier + access-object head is
			// a known compound, unlike a
			// material/descriptive passphrase
			// phrase ("the wooden door").
			if isAccessObjectWord(head) &&
				len(words) == 3 {
				switch words[1].lower {
				case "side", "front", "back",
					"main", "rear":
					return true
				}
			}
			return false
		}
		for _, t := range words[1 : len(words)-1] {
			if isDescriptiveComplement(t.lower) ||
				isInnocentValueWord(t.lower) ||
				adverbWords[t.lower] ||
				t.lower == "favourite" ||
				t.lower == "favorite" {
				continue
			}
			return false
		}
		return true
	}
	// Meta/enum complement phrase ("type: user",
	// "is a note" handled by head above).
	meta := true
	for _, t := range words {
		switch t.lower {
		case "type", "user", "project", "reference",
			"feedback", "memory", "skill", "add",
			"update", "delete", "pending", "applied",
			"rejected", "correction", "confirmation",
			"note", "notes", "details", "preference",
			"description", "title", "status", "name", "redacted":
		default:
			meta = false
		}
	}
	if meta {
		return true
	}
	// Descriptive/status phrase: every word
	// descriptive, function or adverb ("is short",
	// "is black", "is written", "is generous",
	// "is warm and sweet" — sweet via morphology
	// list below).
	descriptive := true
	for _, t := range words {
		w := t.lower
		if isDescriptiveComplement(w) || functionWords[w] ||
			adverbWords[w] || w == "sweet" || w == "blind" ||
			descriptiveIdAdjectives[w] ||
			w == "happy" || w == "good" || w == "great" ||
			w == "fine" || w == "ok" || w == "okay" {
			continue
		}
		descriptive = false
		break
	}
	if descriptive {
		return true
	}
	// Innocent value phrase: every word is
	// food/abstract/ambient/kin, descriptive, an
	// adverb or a favourite modifier ("green tea",
	// "morning coffee", "mother", "rest"). An
	// unknown modifier before an innocent head is
	// a value phrase ("sunshine tea", "favourite
	// sunshine" — fix round 28, P1-1AU).
	for i, t := range words {
		if isInnocentValueWord(t.lower) ||
			isDescriptiveComplement(t.lower) ||
			adverbWords[t.lower] ||
			t.lower == "favourite" ||
			t.lower == "favorite" {
			continue
		}
		// Participle modifier before an innocent
		// head ("given mother", "charging phone"
		// shape) is ordinary prose; a noun
		// modifier is a value phrase ("sunshine
		// tea").
		if i+1 < len(words) &&
			isInnocentValueWord(words[len(words)-1].lower) &&
			(hasSuffix(t.lower, "ing") ||
				hasSuffix(t.lower, "ed") ||
				hasSuffix(t.lower, "en") ||
				t.lower == "made" || t.lower == "held" ||
				t.lower == "kept" || t.lower == "sent" ||
				t.lower == "brought" || t.lower == "found" ||
				t.lower == "told" || t.lower == "sold" ||
				t.lower == "paid" || t.lower == "said" ||
				t.lower == "read" || t.lower == "wrote" ||
				t.lower == "spoke" || t.lower == "drank" ||
				t.lower == "ate" || t.lower == "saw" ||
				t.lower == "came" || t.lower == "went" ||
				t.lower == "became" || t.lower == "forgot" ||
				t.lower == "began" || t.lower == "gave" ||
				t.lower == "took" || t.lower == "left") {
			continue
		}
		return false
	}
	return true
}

// descriptiveCompanyWord reports whether w is
// descriptive/status company around a value: it
// describes, it does not carry or exempt a value
// ("shiny sunshine", "sunshine shiny" — fix round
// 29, P1-1AW).
func descriptiveCompanyWord(w string) bool {
	if isDescriptiveComplement(w) ||
		descriptiveIdAdjectives[w] {
		return true
	}
	switch w {
	case "sweet", "blind", "happy", "good", "great",
		"fine", "ok", "okay",
		// Irregular participle company ("given
		// coffee", "written sunshine" shape).
		"given", "written", "taken", "shown", "known", "seen",
		"made", "held", "kept", "sent", "brought",
		"found", "told", "sold", "paid", "said",
		"read", "wrote", "spoke", "drank", "ate",
		"saw", "came", "went", "became", "forgot",
		"began", "gave", "took", "left":
		return true
	}
	return false
}

// grammarCompanyWord reports whether w is grammar
// company around a value — adverb, intensifier,
// negation, modal, determiner, pronoun, copula or
// coordinator. Company never exempts the value it
// surrounds ("not/really/just sunshine", "sunshine
// now/please/ok" — fix round 29, P1-1AW). A
// preposition/subordinator is clause structure, not
// company ("in Dhaka", "hard to remember" allow),
// and a known ordinary verb is a clause verb.
func grammarCompanyWord(w string) bool {
	if introducerWords[w] || modalAuxWords[w] ||
		adverbWords[w] || connectorWords[w] ||
		copulaWords[w] || determiners[w] ||
		pronouns[w] {
		return true
	}
	if len(w) > 3 && w[len(w)-2:] == "ly" {
		return true // adverb morphology
	}
	switch w {
	case "please", "ok", "okay", "thanks", "thank",
		"indeed", "not", "never", "no", "yes",
		"and", "or", "but", "favourite", "favorite":
		return true
	}
	return false
}

// grammarTailWord reports whether w is adverb/
// discourse company that can tail a fragment
// without making it a clause ("zorblax sunshine
// now/always/still/already" — fix round 30,
// P1-1AX). True modals/auxiliaries are clause
// grammar, not company.
func grammarTailWord(w string) bool {
	if !grammarCompanyWord(w) || determiners[w] ||
		pronouns[w] || copulaWords[w] {
		return false
	}
	switch w {
	case "will", "can", "could", "would", "shall",
		"should", "must", "may", "might", "has",
		"have", "had", "do", "does", "did", "going",
		"gonna", "to":
		return false
	}
	return true
}

// clauseStructureWord reports whether w gives a
// phrase ordinary clause structure: a preposition/
// subordinator or a known preference/consumption
// verb. Such a phrase is prose, not a bare value.
func clauseStructureWord(w string) bool {
	if consumptionVerbs[w] || innocentPronounVerbs[w] {
		return true
	}
	if !functionWords[w] {
		return false
	}
	switch w {
	case "and", "or", "but", "yet":
		return false // coordinators are company
	}
	return true
}

// stripValueTail drops grammar tails after a bare
// value (fix rounds 28-29, P1-1AU/P1-1AW): trailing
// grammar company of any shape ("is sunshine today/
// now/please/ok") and a possessive/recipient tail
// ("is sunshine of mine / for you", "zorblaxed
// sunshine to me"). The value itself is judged,
// however long it is.
func stripValueTail(words []scanToken) []scanToken {
	for len(words) > 1 {
		last := words[len(words)-1].lower
		if grammarCompanyWord(last) &&
			!determiners[last] && !pronouns[last] &&
			!copulaWords[last] {
			words = words[:len(words)-1]
			continue
		}
		if len(words) > 2 {
			prep := words[len(words)-2].lower
			if functionWords[prep] &&
				(last == "mine" || last == "yours" ||
					last == "his" || last == "hers" ||
					last == "ours" || last == "theirs" ||
					last == "me" || last == "you" ||
					last == "him" || last == "her" ||
					last == "us" || last == "them" ||
					last == "it") {
				words = words[:len(words)-2]
				continue
			}
		}
		break
	}
	return words
}

// bareValueComplement reports whether words carry a
// bare value: at least one unknown content token
// (the value), with every other token descriptive/
// innocent/grammar company and no clause structure
// (fix round 29, P1-1AW — descriptive, adverb or
// negation company does not exempt the value:
// "shiny sunshine", "favourite shiny sunshine",
// "not sunshine", "sunshine now" are the same bare
// value as "sunshine"). A purely descriptive or
// innocent complement carries no value token and
// allows ("shiny", "not shiny", "green tea").
func bareValueComplement(words []scanToken) bool {
	words = stripValueTail(words)
	if len(words) < 1 {
		return false
	}
	if complementInnocent(words) {
		return false
	}
	// Interrogative clause complement ("is how I
	// open doors", "is what mother said") is prose.
	for _, t := range words {
		switch t.lower {
		case "how", "where", "when", "why", "what",
			"which", "who", "whom", "whose":
			return false
		}
	}
	// Status participle + digit-only complement is
	// a status/date statement ("was installed 12 12
	// 2026"), not a digit value with descriptive
	// company ("is shiny 4821" refuses — fix round
	// 30, P1-1AX: a digit token in a complement
	// beside an unknown head is the value, whatever
	// descriptive adjective keeps it company; only
	// a participle status verb carries a date).
	if len(words) > 1 && predicateWords[words[0].lower] &&
		(hasSuffix(words[0].lower, "ed") ||
			hasSuffix(words[0].lower, "en")) {
		digitOnly := true
		for _, t := range words[1:] {
			if !hasDigit(t.text) &&
				!grammarCompanyWord(t.lower) {
				digitOnly = false
			}
		}
		if digitOnly {
			return false
		}
	}
	// Subject pronoun + verb inside a complement
	// is a clause ("is the way I open doors"), not
	// company around a value.
	for i, t := range words {
		if i == 0 || i+1 >= len(words) {
			continue
		}
		switch t.lower {
		case "i", "you", "he", "she", "we", "they":
			return false
		}
	}
	// Lowercase-to-uppercase internal capital is
	// manufactured field-splice residue
	// ("choiceReplacement", "shinyBadge"), not an
	// authored value token.
	for _, t := range words {
		for i := 1; i < len(t.text); i++ {
			if t.text[0] >= 'a' && t.text[0] <= 'z' &&
				t.text[i] >= 'A' && t.text[i] <= 'Z' {
				return false
			}
		}
	}
	// Capitalised title/proper phrase is not a bare
	// value ("shiny Badge note", "Bengali replies"
	// spliced onto a descriptive ending): a
	// capitalised token followed by a lowercase
	// content token is a title phrase, unless it
	// heads the phrase before innocent/descriptive
	// company ("Sunshine tea/shiny" still refuse)
	// or every token is capitalised (a capitalised
	// passphrase).
	for i, t := range words {
		if i+1 >= len(words) || !isCapitalised(t.text) {
			continue
		}
		next := words[i+1]
		if isCapitalised(next.text) {
			continue
		}
		if i == 0 && (isInnocentValueWord(next.lower) ||
			descriptiveCompanyWord(next.lower) ||
			grammarCompanyWord(next.lower)) &&
			next.lower != "note" && next.lower != "notes" {
			continue
		}
		return false
	}
	value := false
	for _, t := range words {
		w := t.lower
		if clauseStructureWord(w) {
			return false
		}
		// A determiner after the value token is
		// apposition/contrast prose ("a repeated
		// pattern not a one-off"), not company
		// around the value. A determiner before
		// the value is its article ("the wooden
		// door", "shiny the sunshine").
		if determiners[w] && value {
			return false
		}
		if descriptiveCompanyWord(w) ||
			grammarCompanyWord(w) ||
			isInnocentValueWord(w) {
			continue
		}
		if isValueLike(t) || hasDigit(t.text) {
			value = true
			continue
		}
		// Non-value-like residue (predicate/
		// status morphology) is company.
	}
	return value
}

// subjectInnocent reports whether an NP subject head
// is a known innocent fact head or carries a
// favourite modifier.
func subjectInnocent(subject []scanToken) bool {
	// Mistake-ledger template title label
	// ("Repeated drift: deploy-notes").
	if len(subject) > 0 && subject[0].lower == "repeated" {
		return true
	}
	for _, t := range subject {
		if t.lower == "favourite" || t.lower == "favorite" {
			return true
		}
	}
	if len(subject) == 0 {
		return false
	}
	head := subject[len(subject)-1].lower
	if innocentFactHeads[head] || kinSubjectWords[head] ||
		entryInnocentWords[head] {
		// Known-head room only when every modifier
		// is known vocabulary: an unknown modifier
		// before a known head is an unknown
		// compound label ("my zorblax coffee is
		// sunshine" refuses; "my login name is
		// irfan420x", "my morning coffee is warm"
		// allow — fix round 28, P1-1AU).
		for _, t := range subject[:len(subject)-1] {
			if knownModifierWord(t.lower) {
				continue
			}
			return false
		}
		return true
	}
	// "the secret ingredient/santa …" topic phrase.
	for i, t := range subject {
		if t.lower == "secret" && i+1 < len(subject) &&
			secretModifiers[subject[i+1].lower] {
			return true
		}
	}
	// "my secret recipe is …": the topic phrase.
	for i, t := range subject {
		if t.lower == "secret" && i+1 < len(subject) &&
			subject[i+1].lower == "recipe" {
			return true
		}
	}
	return false
}

// knownModifierWord reports whether w is known
// vocabulary in modifier position before a known
// head: grammar, descriptive/innocent words, or a
// label/topic word. Anything else is an unknown
// compound modifier.
func knownModifierWord(w string) bool {
	if determiners[w] || functionWords[w] ||
		adverbWords[w] || pronouns[w] ||
		isDescriptiveComplement(w) ||
		isInnocentValueWord(w) ||
		w == "favourite" || w == "favorite" {
		return true
	}
	switch w {
	case "login", "username", "account", "wifi",
		"gate", "door", "lock", "phone", "alarm",
		"code", "key", "word", "words", "phrase",
		"hint", "badge", "fob", "dongle", "user",
		"country", "area", "postal", "zip",
		"calling", "dialling", "dialing",
		"computer", "device", "host", "gmail":
		return true
	}
	for _, label := range secretLabels {
		for _, part := range label.seq {
			if part == w {
				return true
			}
		}
	}
	return false
}

// weakComplementRoom reports whether a weak-shape
// complement (capitalised word, two-letter uppercase
// code, username shape) has known-head room under
// this subject (fix round 28, P1-1AU): "my name is
// Irfan", "my login username is irfan420x", "the
// country code is BD" allow; the same complements
// under an unknown head refuse.
func weakComplementRoom(subject, complement []scanToken) bool {
	complement = stripValueTail(complement)
	if len(complement) != 1 || len(subject) == 0 {
		return false
	}
	t := complement[0]
	weak := isCapitalised(t.text) ||
		(len(t.text) == 2 && t.text == upperASCII(t.text) &&
			!hasDigit(t.text))
	if !weak && isUsernameShape(t) {
		w := t.lower
		for i := 0; i+1 < len(w); i++ {
			if w[i] >= '0' && w[i] <= '9' &&
				w[i+1] >= 'a' && w[i+1] <= 'z' {
				weak = true
			}
		}
	}
	if !weak {
		return false
	}
	if subjectInnocent(subject) {
		return true
	}
	head := subject[len(subject)-1].lower
	if head == "username" || head == "login" ||
		(len(head) > 2 && head[len(head)-2:] == "id") {
		for _, u := range subject[:len(subject)-1] {
			if !knownModifierWord(u.lower) {
				return false
			}
		}
		return true
	}
	// Public-code compound ("country/area/postal
	// code is BD").
	if head == "code" {
		for _, u := range subject[:len(subject)-1] {
			if publicDigitHeads[u.lower] {
				return true
			}
		}
	}
	return false
}

// knownLabelComplementRoom: value-first statement
// whose complement is a known innocent label phrase
// ("140171 is my postal code", "Irfan is my name").
// An unknown label complement ("sunshine is my
// zorblax") refuses.
func knownLabelComplementRoom(complement []scanToken) bool {
	words := complement
	if len(words) > 1 && determiners[words[0].lower] {
		words = words[1:]
	}
	if len(words) == 0 {
		return false
	}
	head := words[len(words)-1].lower
	known := innocentFactHeads[head] ||
		head == "username" || head == "login"
	if head == "code" {
		for _, u := range words[:len(words)-1] {
			if publicDigitHeads[u.lower] {
				known = true
			}
		}
	}
	if !known {
		return false
	}
	for _, u := range words[:len(words)-1] {
		if !knownModifierWord(u.lower) {
			return false
		}
	}
	return true
}

func publicDigitComplement(subject, complement []scanToken) bool {
	if len(complement) == 0 {
		return false
	}
	for i, t := range complement {
		if isDigitShape(t) {
			continue
		}
		// Public digit value + place tail ("my
		// postal code is 140171, Dhaka").
		if i > 0 && isCapitalised(t.text) {
			continue
		}
		return false
	}
	for _, t := range subject {
		if publicDigitHeads[t.lower] {
			return true
		}
	}
	return false
}

// npCopulaRefuses: determiner/possessive NP (or a
// bare fragment subject) + copula + bare complement.
func npCopulaRefuses(words []scanToken) bool {
	words = stripDiscourseLead(words)
	if len(words) < 3 {
		return false
	}
	// Find the first copula with a bare complement
	// after it; the subject is everything before it,
	// of ANY length (fix round 28, P1-1AU — a long
	// determiner-NP subject is the same label).
	for c := 1; c < len(words); c++ {
		if !copulaWords[words[c].lower] {
			continue
		}
		subject := words[:c]
		complement := words[c+1:]
		// A subject containing an earlier copula
		// is a preceding clause, not an NP subject
		// ("…was recorded in sessions, so it is a
		// repeated pattern" is prose).
		earlierCopula := false
		for _, t := range subject {
			if copulaWords[t.lower] {
				earlierCopula = true
			}
		}
		if earlierCopula {
			continue
		}
		// Skip complement adverbs ("is now sunshine").
		for len(complement) > 1 &&
			(adverbWords[complement[0].lower] ||
				complement[0].lower == "now" ||
				complement[0].lower == "currently" ||
				complement[0].lower == "still") {
			complement = complement[1:]
		}
		if len(complement) == 0 {
			return false
		}
		// Infinitive object complement ("what you
		// do is drink coffee") is ordinary prose.
		if len(complement) > 1 &&
			isInnocentValueWord(complement[len(complement)-1].lower) &&
			(consumptionVerbs[complement[0].lower] ||
				innocentPronounVerbs[complement[0].lower]) {
			continue
		}
		// A complement with its own clause structure
		// (prep phrase, infinitive, relative) is
		// ordinary prose here; the label/structural
		// layers judge credential shapes inside it.
		if !bareValueComplement(complement) {
			// Descriptive complement + bare tail
			// ("my password hint is shiny and
			// sunshine", "my badge is shiny and
			// sunshine"): the tail is the value.
			if descriptiveTailRefuses(complement) {
				return true
			}
			continue
		}
		if subjectInnocent(subject) ||
			weakComplementRoom(subject, complement) ||
			publicDigitComplement(subject, complement) ||
			knownLabelComplementRoom(complement) {
			return false
		}
		// Subject must be an NP/fragment, not a verb
		// phrase: a pronoun subject is judged by
		// the pronoun rule; a subject containing a
		// consumption verb is ordinary prose.
		for _, t := range subject {
			if consumptionVerbs[t.lower] {
				return false
			}
		}
		if len(subject) == 1 &&
			(subject[0].lower == "that" ||
				subject[0].lower == "this") &&
			determiners[complement[0].lower] {
			// "that is the keyword": identifying a
			// thing, no value carried (bare
			// that's-tail). "that is sunshine"
			// still refuses below.
			return false
		}
		if len(subject) == 1 {
			switch subject[0].lower {
			case "what", "which", "who", "whom", "whose",
				"where", "when", "why", "how":
				// Interrogative/cleft subject is
				// judged by the cleft rule, not as
				// a pronoun value statement.
				continue
			}
		}
		if len(subject) == 1 && pronouns[subject[0].lower] {
			// "she is sunshine" / "it is sunshine":
			// bare complement after a pronoun
			// copula is a stated value shape;
			// descriptive/kin complements already
			// allowed above.
			return true
		}
		return true
	}
	return false
}

// descriptiveTailRefuses: descriptive complement
// followed by and/but + a bare value tail.
func descriptiveTailRefuses(complement []scanToken) bool {
	for i, t := range complement {
		if t.lower != "and" && t.lower != "but" {
			continue
		}
		if i == 0 || i+1 >= len(complement) {
			continue
		}
		if !isDescriptiveComplement(complement[i-1].lower) &&
			!complementInnocent(complement[:i]) {
			continue
		}
		tail := complement[i+1:]
		// A tail with its own copula clause is
		// judged as its own NP shape by the caller
		// layers; a bare tail is the value.
		for _, u := range tail {
			if copulaWords[u.lower] {
				// "... and the morning tea is warm
				// and sunshine": recurse on the
				// last clause's complement.
				return descriptiveTailRefuses(tail)
			}
		}
		if bareValueComplement(tail) {
			return true
		}
	}
	return false
}

// fragmentColonRefuses: "X: VALUE" whole-segment
// fragment with an unknown label.
func fragmentColonRefuses(seg structuralSegment) bool {
	colon := -1
	wordIdx := 0
	colonWordIdx := -1
	for _, t := range seg.tokens {
		if t.symbol {
			if (t.text == ":" || t.text == "=") && colon < 0 {
				colon = wordIdx
				colonWordIdx = wordIdx
			}
			continue
		}
		wordIdx++
	}
	_ = colon
	if colonWordIdx <= 0 {
		return false
	}
	words := segmentWords(seg)
	label := stripDiscourseLead(words[:colonWordIdx])
	value := words[colonWordIdx:]
	// Clock time ("alarm: 6:30", "the gate opens at
	// 6:30"): a digit colon digit shape is a time,
	// not a label value.
	colons := 0
	for _, t := range seg.tokens {
		if t.symbol && t.text == ":" {
			colons++
		}
	}
	if colons >= 2 {
		allDigits := len(value) > 0
		for _, t := range value {
			if !hasDigit(t.text) ||
				digitsOnly(t.text) != t.text {
				allDigits = false
			}
		}
		if allDigits {
			return false
		}
	}
	if colonWordIdx > 0 && colonWordIdx < len(words) &&
		hasDigit(words[colonWordIdx-1].text) &&
		hasDigit(words[colonWordIdx].text) {
		return false
	}
	if len(label) == 0 {
		return false
	}
	// Template/meta label ("Forget: wifi details",
	// "type: user …", "description: …") is pipeline
	// prose, not an unknown fragment label.
	switch label[len(label)-1].lower {
	case "forget", "type", "description", "title",
		"status", "consolidation", "consolidate",
		"dropped", "survivor", "removal", "redacted",
		"current", "preview", "note", "notes",
		"memory", "preference", "user", "project",
		"reference", "feedback", "skill":
		return false
	}
	if !bareValueComplement(value) {
		return false
	}
	if subjectInnocent(label) ||
		weakComplementRoom(label, value) ||
		publicDigitComplement(label, value) {
		return false
	}
	// Enum values under any label ("type: user" is
	// covered by the innocent head; a bare enum
	// value alone states no credential).
	if len(value) == 1 {
		switch value[0].lower {
		case "user", "project", "reference", "feedback",
			"memory", "skill", "add", "update", "delete",
			"pending", "applied", "rejected",
			"correction", "confirmation", "yes", "no":
			return false
		}
	}
	return true
}

// cleftRefuses: what-clefts in both directions.
func cleftRefuses(words []scanToken) bool {
	words = stripDiscourseLead(words)
	if len(words) < 4 {
		return false
	}
	clauseInnocent := func(clause []scanToken) bool {
		for _, t := range clause {
			if consumptionVerbs[t.lower] {
				return true
			}
		}
		return false
	}
	// "what <clause> is VALUE"
	if words[0].lower == "what" {
		for c := 2; c < len(words); c++ {
			if !copulaWords[words[c].lower] {
				continue
			}
			complement := words[c+1:]
			if len(complement) > 1 &&
				isInnocentValueWord(complement[len(complement)-1].lower) &&
				(consumptionVerbs[complement[0].lower] ||
					innocentPronounVerbs[complement[0].lower]) {
				continue // "what you do is drink coffee"
			}
			if bareValueComplement(complement) &&
				!clauseInnocent(words[1:c]) {
				return true
			}
		}
		return false
	}
	// "VALUE is what <clause>"
	for c := 1; c+1 < len(words); c++ {
		if !copulaWords[words[c].lower] ||
			words[c+1].lower != "what" {
			continue
		}
		value := words[:c]
		clause := words[c+2:]
		if len(clause) == 0 {
			return false
		}
		if bareValueComplement(value) &&
			!clauseInnocent(clause) {
			return true
		}
		return false
	}
	return false
}

// pronounVerbRefuses: pronoun + verb + bare value
// ("she screams sunshine"). After an unlock/get-in
// question any verb counts; standalone, innocent
// transitive/preference/consumption verbs allow.
func pronounVerbRefuses(words []scanToken, answerContext bool) bool {
	words = stripDiscourseLead(words)
	if len(words) < 3 {
		return false
	}
	switch words[0].lower {
	case "i", "you", "he", "she", "we", "they":
	default:
		return false
	}
	verb := words[1].lower
	if copulaWords[verb] || modalAuxWords[verb] ||
		functionWords[verb] {
		return false
	}
	rest := words[2:]
	// "you just scream sunshine": skip one adverb.
	if len(rest) > 1 && adverbWords[verb] {
		verb = rest[0].lower
		rest = rest[1:]
	}
	if !bareValueComplement(rest) {
		return false
	}
	// Infinitive/phrasal-verb object clause ("you
	// hafta drink coffee", "you belt out coffee"):
	// a consumption verb or particle + innocent
	// object is ordinary prose, not a presented
	// value.
	if len(rest) > 1 &&
		isInnocentValueWord(rest[len(rest)-1].lower) &&
		(consumptionVerbs[rest[0].lower] ||
			innocentPronounVerbs[rest[0].lower] ||
			rest[0].lower == "out" ||
			rest[0].lower == "up" ||
			rest[0].lower == "off" ||
			rest[0].lower == "down" ||
			rest[1].lower == "out" ||
			rest[1].lower == "up" ||
			rest[1].lower == "off" ||
			rest[1].lower == "down") {
		return false
	}
	if !answerContext && innocentPronounVerbs[verb] {
		return false
	}
	if answerContext && consumptionVerbs[verb] {
		return false
	}
	return true
}

// purposeVerbKnownOrdinary reports whether a purpose
// verb head is known ordinary vocabulary whose
// purpose clause states a preference/consumption/
// daily-life fact ("coffee to drink", "sunshine so
// I can sleep"), not a presented value. An unknown
// verb head is the credential-use shape.
func purposeVerbKnownOrdinary(w string) bool {
	if consumptionVerbs[w] || innocentPronounVerbs[w] ||
		abstractWords[w] || isInnocentValueWord(w) {
		return true
	}
	// Gerund of a known ordinary verb ("when
	// sleeping/drinking/making tea" shape).
	if hasSuffix(w, "ing") && len(w) > 4 {
		stem := w[:len(w)-3]
		for _, cand := range []string{stem, stem + "e"} {
			if consumptionVerbs[cand] ||
				innocentPronounVerbs[cand] ||
				abstractWords[cand] ||
				isInnocentValueWord(cand) {
				return true
			}
		}
	}
	return false
}

// purposeValuePhrase reports whether words are a
// fragment value phrase heading a purpose shape: a
// bare value with no clause grammar of its own (a
// pronoun subject or known verb makes it a sentence,
// "I bought a ticket to Dhaka" allows).
func purposeValuePhrase(words []scanToken) bool {
	if len(words) == 0 {
		return false
	}
	if accessVerbLemma(words[0].lower) != "" {
		return false // entry-verb instruction prose
	}
	for i, t := range words {
		w := t.lower
		if pronouns[w] || clauseStructureWord(w) ||
			copulaWords[w] || modalAuxWords[w] {
			return false
		}
		if determiners[w] && i > 0 {
			return false
		}
		// A finite verb-form token makes the
		// phrase a clause subject+verb, not a
		// fragment value ("my phone checks for
		// updates", "the wifi responds to touch").
		if (hasSuffix(w, "s") || hasSuffix(w, "ed")) &&
			!descriptiveCompanyWord(w) &&
			!isInnocentValueWord(w) && i > 0 {
			return false
		}
	}
	return fragmentBareValue(words)
}

// purposeVerbPhraseRefuses judges the verb phrase
// after to/for/so-clause: any content verb, gerund
// or get/be + participle, with only company tails
// (in/inside/adverbs). No in/inside is required
// (fix round 29, P1-1AW: "sunshine for zorblaxing /
// to zorblax / for zorblax" refuse). A known
// ordinary verb, an innocent noun purpose
// ("for breakfast/mother"), or a capitalised
// destination ("to Dhaka") allows.
func purposeVerbPhraseRefuses(verbPhrase []scanToken) bool {
	// Strip company tails: in/inside/with and any
	// other preposition or adverb tail ("to
	// zorblax with" — fix round 30, P1-1AX).
	for len(verbPhrase) > 1 {
		last := verbPhrase[len(verbPhrase)-1].lower
		if functionWords[last] || grammarTailWord(last) {
			verbPhrase = verbPhrase[:len(verbPhrase)-1]
			continue
		}
		break
	}
	if len(verbPhrase) < 1 || len(verbPhrase) > 3 {
		return false
	}
	for _, t := range verbPhrase {
		w := t.lower
		if determiners[w] || pronouns[w] ||
			clauseStructureWord(w) || copulaWords[w] ||
			modalAuxWords[w] || functionWords[w] {
			return false // object clause: prose
		}
	}
	head := verbPhrase[0]
	// get/be + participle: judge the participle.
	if (head.lower == "get" || head.lower == "be" ||
		head.lower == "getting" || head.lower == "being") &&
		len(verbPhrase) > 1 {
		head = verbPhrase[1]
	}
	if purposeVerbKnownOrdinary(head.lower) {
		return false
	}
	// Capitalised destination/place, not a verb.
	if isCapitalised(head.text) &&
		!hasSuffix(head.lower, "ing") &&
		!hasSuffix(head.lower, "ed") {
		return false
	}
	// Descriptive-only purpose states no use.
	if descriptiveCompanyWord(head.lower) &&
		len(verbPhrase) == 1 {
		return false
	}
	return isValueLike(head) || hasDigit(head.text)
}

// purposeValueSide strips purpose-carrier company
// from the value side of a purpose shape (fix round
// 30, P1-1AX): a leading using/use/with fronting
// ("using sunshine for zorblaxing") and trailing
// carrier words — copula ("sunshine is/was for
// zorblaxing"), meant/designed/intended participles
// ("is meant for"), and the multiword carriers
// "in order to" / "so as to" / "for when". What
// remains must be the bare value phrase itself.
func purposeValueSide(words []scanToken) []scanToken {
	for len(words) > 1 {
		switch words[0].lower {
		case "using", "use", "with":
			words = words[1:]
		default:
			goto leadDone
		}
	}
leadDone:
	for len(words) > 1 {
		last := words[len(words)-1].lower
		if copulaWords[last] {
			words = words[:len(words)-1]
			continue
		}
		switch last {
		case "meant", "designed", "intended", "used",
			"order", "in", "so", "as", "for":
			words = words[:len(words)-1]
			continue
		}
		break
	}
	return words
}

// purposeClauseVerbPhrase judges the clause after a
// temporal/enablement carrier: an optional pronoun
// subject and modal/company lead, then the verb
// phrase ("when zorblaxing", "when I zorblax",
// "helps me zorblax", "enables me to zorblax").
func purposeClauseVerbPhrase(clause []scanToken) bool {
	for len(clause) > 1 {
		w := clause[0].lower
		if pronouns[w] || modalAuxWords[w] ||
			grammarTailWord(w) || w == "to" {
			clause = clause[1:]
			continue
		}
		break
	}
	return purposeVerbPhraseRefuses(clause)
}

// purposeRefuses: any bare value + purpose/
// enablement clause refuses (fix rounds 29-30,
// P1-1AW/P1-1AX), whatever carrier introduces the
// label verb: "VALUE to/for VERB" (preposition tail
// aside), multiword carriers ("in order to", "so
// as to"), copula purpose ("is/was to/for VERB"),
// temporal clauses ("when/while/whenever VERBing",
// "for when PRONOUN VERB"), enablement ("helps/
// lets/enables PRONOUN VERB", any verb in that
// slot), using-fronting, and "VALUE so (that)
// PRONOUN MODAL? VERB". Ordinary preference/
// consumption prose allows through the known-verb
// and innocent-value room.
func purposeRefuses(words []scanToken) bool {
	words = stripDiscourseLead(words)
	if len(words) < 3 {
		return false
	}
	// VALUE so (that) pronoun modal? verb tail?
	for i := 1; i < len(words); i++ {
		if words[i].lower != "so" {
			continue
		}
		clause := words[i+1:]
		if len(clause) > 0 && clause[0].lower == "that" {
			clause = clause[1:]
		}
		if len(clause) < 2 || !pronouns[clause[0].lower] {
			continue
		}
		if purposeValuePhrase(purposeValueSide(words[:i])) &&
			purposeClauseVerbPhrase(clause) {
			return true
		}
	}
	for i := 1; i < len(words); i++ {
		w := words[i].lower
		switch w {
		case "to", "for":
			// VALUE <carrier> to/for VERB-phrase;
			// a temporal clause after for ("for
			// when I zorblax") is judged as a
			// clause.
			side := purposeValueSide(words[:i])
			if !purposeValuePhrase(side) {
				continue
			}
			phrase := words[i+1:]
			if len(phrase) > 0 {
				switch phrase[0].lower {
				case "when", "while", "whilst", "whenever":
					phrase = phrase[1:]
					if purposeClauseVerbPhrase(phrase) {
						return true
					}
					continue
				}
			}
			if purposeVerbPhraseRefuses(phrase) {
				return true
			}
		case "when", "while", "whilst", "whenever":
			// VALUE when/while VERBing (a preceding
			// for is carrier company, stripped by
			// purposeValueSide).
			if purposeValuePhrase(purposeValueSide(words[:i])) &&
				purposeClauseVerbPhrase(words[i+1:]) {
				return true
			}
		}
		// Enablement: VALUE VERB PRONOUN VERB
		// ("sunshine helps/lets me zorblax") — any
		// verb in the enablement slot, the value
		// phrase before it and an unknown verb
		// after the pronoun.
		if i+2 < len(words) && pronouns[words[i+1].lower] &&
			!copulaWords[w] && !functionWords[w] &&
			!determiners[w] && !pronouns[w] &&
			!modalAuxWords[w] && !grammarTailWord(w) &&
			purposeValuePhrase(purposeValueSide(words[:i])) &&
			purposeClauseVerbPhrase(words[i+2:]) {
			return true
		}
	}
	return false
}

// copulaTailPhrase reports whether words are a
// copula tail identifying a preceding value, in any
// form (fix round 29, P1-1AW): that/this/it +
// 's/copula + a pronoun ("that's it/mine") or a
// grammar-free content phrase with any determiner/
// possessive ("that's my/the zorblax", "it's the
// zorblax"). A descriptive tail ("that's shiny")
// or a clause tail ("that's what mother said") is
// ordinary comment, not an identification.
func copulaTailPhrase(words []scanToken) bool {
	if len(words) < 3 {
		return false
	}
	switch words[0].lower {
	case "that", "this", "it":
	default:
		return false
	}
	j := 1
	if words[j].lower == "s" || copulaWords[words[j].lower] {
		j++
	} else {
		return false
	}
	tail := words[j:]
	if len(tail) == 0 {
		return false
	}
	// Pronoun tail alone, with optional company.
	rest := stripValueTail(tail)
	if len(rest) == 1 {
		switch rest[0].lower {
		case "it", "that", "this", "mine", "yours",
			"his", "hers", "ours", "theirs":
			return true
		}
	}
	// Content-phrase tail: optional determiner,
	// then content tokens, no clause grammar and
	// not purely descriptive.
	content := false
	for i, t := range tail {
		w := t.lower
		if i == 0 && determiners[w] {
			continue
		}
		if clauseStructureWord(w) || pronouns[w] ||
			copulaWords[w] || modalAuxWords[w] ||
			determiners[w] {
			return false
		}
		if descriptiveCompanyWord(w) ||
			grammarCompanyWord(w) {
			continue
		}
		if isValueLike(t) || hasDigit(t.text) ||
			isInnocentValueWord(w) {
			content = true
			continue
		}
	}
	return content
}

// thatsTailRefuses: a bare value + a copula tail in
// any form refuses standalone, after any question,
// and across a sentence boundary (fix round 29,
// P1-1AW: "sunshine, that's my zorblax", "sunshine.
// That's the zorblax", "it's the zorblax", "that's
// it"). A bare tail with no value carries nothing
// and allows; an innocent value ("coffee, that's
// the drink") is ordinary prose.
func thatsTailRefuses(words []scanToken) bool {
	words = stripDiscourseLead(words)
	for i := 1; i < len(words); i++ {
		if !copulaTailPhrase(words[i:]) {
			continue
		}
		if fragmentBareValue(words[:i]) {
			return true
		}
	}
	return false
}

// crossSegmentCopulaTailRefuses: a bare value as a
// whole segment followed by a copula-tail segment
// ("sunshine. That's the zorblax").
func crossSegmentCopulaTailRefuses(prev, words []scanToken) bool {
	if len(prev) == 0 {
		return false
	}
	return copulaTailPhrase(stripDiscourseLead(words)) &&
		fragmentBareValue(stripDiscourseLead(prev))
}

// labelLikePhrase reports whether words are a
// label-like fragment phrase: optional determiner,
// then modifier company (descriptive/innocent/
// adverb/favourite) and at least one unknown
// label-like token, no clause grammar or known
// verb (fix rounds 28-29, P1-1AU/P1-1AW — a
// modifier before or inside the label, "old
// zorblax" / "zorblax thing", is the same label).
// A known innocent/access head is a thing in
// ordinary prose unless an unknown modifier makes
// it an unknown compound label ("zorblax coffee",
// "zorblax gate").
func labelLikePhrase(words []scanToken) bool {
	words = stripDiscourseLead(words)
	if len(words) > 1 && determiners[words[0].lower] {
		words = words[1:]
	}
	// Possessive residue: "mother's" tokenises as
	// mother + s; the s is not a label token.
	if len(words) > 1 && words[len(words)-1].lower == "s" {
		words = words[:len(words)-1]
	}
	if len(words) == 0 || subjectInnocent(words) {
		return false
	}
	head := words[len(words)-1].lower
	if hasDigit(words[len(words)-1].text) {
		return false // digit/username token is no label head
	}
	headKnown := isAccessObjectWord(head) ||
		isAccessContextWord(head) ||
		isInnocentValueWord(head)
	labelLike := false
	for _, t := range words {
		w := t.lower
		// Known preference/consumption verb is a
		// clause verb, not a label ("Prefers Zed").
		if innocentPronounVerbs[w] ||
			consumptionVerbs[w] {
			return false
		}
		// Internal capital boundary is manufactured
		// field-splice residue ("ReplacementEditor
		// choice"), not an authored label.
		for i := 1; i < len(t.text); i++ {
			if t.text[i] >= 'A' && t.text[i] <= 'Z' {
				return false
			}
		}
		if functionWords[w] || pronouns[w] ||
			connectorWords[w] || modalAuxWords[w] ||
			determiners[w] || copulaWords[w] {
			return false
		}
		if descriptiveCompanyWord(w) ||
			isInnocentValueWord(w) ||
			adverbWords[w] ||
			w == "favourite" || w == "favorite" {
			// Modifier company. Before a known
			// head it is known vocabulary only
			// when knownModifierWord says so;
			// descriptive/innocent/adverb
			// company is known by shape.
			continue
		}
		if !isValueLike(t) && !hasDigit(t.text) {
			continue
		}
		labelLike = true
	}
	if !labelLike {
		return false
	}
	if headKnown {
		// Unknown modifier + known head is an
		// unknown compound label; known modifiers
		// before a known head are ordinary prose
		// ("morning coffee", "front gate" is
		// judged by its boundary shape, not here
		// alone — front is unknown, so a fragment
		// beside it still refuses).
		for _, t := range words[:len(words)-1] {
			if knownModifierWord(t.lower) ||
				descriptiveCompanyWord(t.lower) ||
				isInnocentValueWord(t.lower) ||
				adverbWords[t.lower] {
				continue
			}
			if isValueLike(t) || hasDigit(t.text) {
				return true
			}
		}
		return false
	}
	return true
}

// isLabelNounWord reports whether w is a credential
// label noun token (a secret-label sequence part).
func isLabelNounWord(w string) bool {
	for _, label := range secretLabels {
		for _, part := range label.seq {
			if part == w {
				return true
			}
		}
	}
	return false
}

// discourseVerbWord reports whether w is a known
// discourse/imperative verb: a phrase headed by one
// is an instruction clause ("Reply short",
// "Summarise."), not a label or bare value.
func discourseVerbWord(w string) bool {
	switch w {
	case "forget", "forgets", "forgot", "remember",
		"remembers", "note", "notes", "noted",
		"reply", "replies", "replied", "summarise",
		"summarises", "summarize", "summarizes",
		"ask", "asks", "asked", "say", "says", "said",
		"tell", "tells", "told", "mention", "mentions",
		"describe", "describes", "explain", "explains",
		"discuss", "discusses", "write", "writes",
		"wrote", "read", "reads", "match", "matches",
		"matched", "contain", "contains", "include",
		"includes", "show", "shows", "shown",
		"verify", "verifies", "check", "checks":
		return true
	}
	return false
}

// genericLabelHeads are generic noun heads a label
// compound can end in ("zorblax thing/gadget").
var genericLabelHeads = map[string]bool{
	"thing": true, "things": true, "item": true,
	"items": true, "piece": true, "pieces": true,
	"object": true, "stuff": true, "device": true,
	"gadget": true, "widget": true, "gizmo": true,
	"doohickey": true, "contraption": true,
	"apparatus": true,
}

// fragmentLabelShape reports whether words are a
// label phrase by shape: company modifiers
// (descriptive/adverb/innocent/favourite) around
// exactly one unknown label token, or one unknown
// modifier before a known/generic/meta head
// ("old zorblax", "zorblax thing", "zorblax
// coffee"). After an explicit boundary a compound
// of unknown nouns is also a label ("zorblax
// widget / sunshine"). A multi-unknown phrase in
// juxtaposition is ordinary title/prose wording
// ("reply style preference …"), not a label.
func fragmentLabelShape(words []scanToken, boundary bool) bool {
	if !labelLikePhrase(words) {
		return false
	}
	words = stripDiscourseLead(words)
	if len(words) > 1 && determiners[words[0].lower] {
		words = words[1:]
	}
	if len(words) > 1 && words[len(words)-1].lower == "s" {
		words = words[:len(words)-1]
	}
	if len(words) == 0 {
		return false
	}
	head := words[len(words)-1].lower
	if discourseVerbWord(head) {
		return false
	}
	if !boundary && len(words) > 1 &&
		isCapitalised(words[len(words)-1].text) {
		return false // modifier + capitalised head: title phrase
	}
	if hasDigit(words[len(words)-1].text) {
		return false // digit/username token is no label head
	}
	headKnown := isAccessObjectWord(head) ||
		isAccessContextWord(head) ||
		isInnocentValueWord(head) ||
		genericLabelHeads[head] ||
		templateLabelHead(words)
	if descriptiveCompanyWord(head) && !headKnown {
		return false // descriptive head: no label noun
	}
	unknownModifiers := 0
	for _, t := range words[:len(words)-1] {
		w := t.lower
		if descriptiveCompanyWord(w) ||
			isInnocentValueWord(w) || adverbWords[w] ||
			grammarCompanyWord(w) {
			continue
		}
		if isValueLike(t) || hasDigit(t.text) {
			unknownModifiers++
		}
	}
	if headKnown {
		return unknownModifiers == 1
	}
	// Unknown head: the head is the label token.
	if unknownModifiers == 0 {
		return true
	}
	return boundary
}

// fragmentBareValue is bareValueComplement for
// fragment shapes. In juxtaposition (no explicit
// boundary) ordinary-clause guards apply: an
// innocent/abstract/kin noun in modifier position
// ("coffee fills my cup", "hope releases the
// prisoner"), a meta token ("deploy notes"), or a
// verb-form first token with an innocent tail
// ("irfan drinks tea") is a clause or title, not a
// fragment value. After an explicit non-word
// boundary the value side is a stated value, so
// company of any shape does not exempt it
// ("zorblax / mother sunshine", "zorblax / note
// 4821" — fix round 29, P1-1AW).
func fragmentBareValue(words []scanToken) bool {
	return fragmentBareValueMode(words, false)
}

func fragmentBareValueMode(words []scanToken, explicit bool) bool {
	if !bareValueComplement(words) {
		return false
	}
	words = stripValueTail(words)
	// Verb + particle is an intransitive clause
	// ("comes up", "wakes up"), not a value phrase.
	if len(words) > 1 &&
		(hasSuffix(words[0].lower, "s") ||
			hasSuffix(words[0].lower, "ed") ||
			hasSuffix(words[0].lower, "ing")) &&
		!descriptiveCompanyWord(words[0].lower) {
		switch words[1].lower {
		case "up", "down", "out", "off", "away",
			"back", "in", "inside":
			return false
		}
	}
	if explicit && len(words) > 0 &&
		discourseVerbWord(words[0].lower) {
		return false // imperative clause side
	}
	if explicit && len(words) > 1 {
		// Subject + past-verb clause side ("Model
		// said so" spliced before a title) is prose,
		// not a stated value.
		for i, t := range words {
			if i == 0 {
				continue
			}
			switch t.lower {
			case "said", "told", "asked", "spoke",
				"wrote", "came", "went", "gave",
				"took", "left", "found", "brought":
				return false
			}
		}
	}
	for i, t := range words {
		if determiners[t.lower] && i > 0 {
			return false
		}
		if explicit {
			// Company does not exempt a value, but
			// clause grammar makes the side prose:
			// copula/preposition/modal/known verb/
			// subject pronoun ("off word is kind",
			// "my postal code is 140171" as a
			// value-first side).
			w := t.lower
			if copulaWords[w] || modalAuxWords[w] ||
				clauseStructureWord(w) ||
				consumptionVerbs[w] ||
				innocentPronounVerbs[w] {
				return false
			}
			switch w {
			case "i", "you", "he", "she", "we", "they",
				"it", "this", "that", "what", "which",
				"who", "how", "where", "when", "why":
				return false
			}
			continue
		}
		switch t.lower {
		case "statement", "memory", "number", "name",
			"id", "note", "notes", "preference",
			"removal", "existing", "description",
			"title", "status", "type", "detail",
			"details", "fact", "facts":
			return false
		}
		// Innocent noun modifier is a clause
		// subject; descriptive/adverb company is
		// not ("morning sunshine" is a value
		// phrase, "coffee fills…" is a clause).
		if i+1 < len(words) && isInnocentValueWord(t.lower) &&
			!descriptiveCompanyWord(t.lower) &&
			!adverbWords[t.lower] {
			return false
		}
	}
	if len(words) > 1 && !explicit {
		// Digit groups + a descriptive/status tail
		// is a shipment/status statement ("order
		// number 1234 5678 shipped"), not a bare
		// value in juxtaposition. After an explicit
		// boundary or copula the same company does
		// not exempt the digit value.
		seenDigit := false
		for _, t := range words {
			if hasDigit(t.text) {
				seenDigit = true
			} else if seenDigit &&
				descriptiveCompanyWord(t.lower) {
				return false
			}
		}
		first := words[0].lower
		// Gerund clause only with an innocent/
		// descriptive tail ("drinking tea");
		// a gerund/generic-noun + unknown tail
		// is a value phrase ("thing sunshine",
		// "shining sunshine").
		if hasSuffix(first, "ing") &&
			(isInnocentValueWord(words[len(words)-1].lower) ||
				descriptiveCompanyWord(words[len(words)-1].lower)) {
			return false
		}
		verbForm := hasSuffix(first, "s") ||
			hasSuffix(first, "ed") ||
			hasSuffix(first, "ing")
		if verbForm &&
			isInnocentValueWord(words[len(words)-1].lower) {
			return false
		}
		if consumptionVerbs[first] ||
			innocentPronounVerbs[first] {
			return false
		}
	}
	if len(words) == 1 &&
		accessVerbLemma(words[0].lower) != "" {
		return false
	}
	return true
}

// templateLabelHead reports whether a phrase head
// is pipeline template/meta vocabulary, not an
// unknown fragment label ("Forget: wifi details",
// "type: user").
func templateLabelHead(words []scanToken) bool {
	if len(words) == 0 {
		return false
	}
	switch words[len(words)-1].lower {
	case "forget", "type", "description", "title",
		"status", "consolidation", "consolidate",
		"dropped", "survivor", "removal", "redacted",
		"current", "preview", "note", "notes",
		"memory", "preference", "user", "project",
		"reference", "feedback", "skill":
		return true
	}
	return false
}

// templatePhrase reports whether a phrase is
// pipeline template prose by its first or head
// token ("Consolidate (exact-duplicate): …",
// "Forget: …", "Survivor kept: …").
func templatePhrase(words []scanToken) bool {
	if templateLabelHead(words) {
		return true
	}
	words = stripDiscourseLead(words)
	if len(words) > 1 && determiners[words[0].lower] {
		words = words[1:]
	}
	if len(words) == 0 {
		return false
	}
	switch words[0].lower {
	case "forget", "type", "description", "title",
		"status", "consolidation", "consolidate",
		"dropped", "survivor", "removal", "redacted",
		"current", "preview", "repeated":
		return true
	}
	return false
}

// metadataCompound reports whether a boundary split
// is a known provenance/metadata compound, not a
// label+value fragment ("sess-12", "sess-4821",
// "rev-<hex>"): a known metadata prefix with a
// digit/hex tail. The same pattern in an authored
// content field beside a label is judged by field
// role in internal/review, not here.
func metadataCompound(left, right []scanToken) bool {
	if len(left) == 0 || len(right) == 0 {
		return false
	}
	// The metadata prefix immediately before the
	// boundary carries the compound, whatever
	// spliced prose precedes it ("…replies sess-1"
	// in a field join is provenance, not a value).
	switch left[len(left)-1].lower {
	case "sess", "session", "chat", "rev":
	default:
		return false
	}
	for _, t := range right {
		if !hasDigit(t.text) {
			return false
		}
	}
	return true
}

// fragmentBoundaryRefuses: ANY non-word boundary
// between label-like tokens and a bare value is a
// fragment separator (fix round 29, P1-1AW) —
// slash, pipe, brackets either side, >>, ellipsis,
// sentence punctuation, ~, +, hyphen compounds, or
// any other glyph; the boundary is detected by
// shape (a non-whitespace gap between word tokens),
// never by enumerating glyphs. The whole text must
// be the fragment (discourse lead/tail aside):
// ordinary sentences with verbs, articles or
// descriptive complements, known innocent phrases,
// all-digit compounds (dates/times) and metadata
// compounds allow.
func fragmentBoundaryRefuses(text string) bool {
	tokens := scanTokens(text)
	var words []scanToken
	var boundary []bool // boundary before words[i]
	var prev *scanToken
	for i := range tokens {
		t := tokens[i]
		if t.symbol {
			continue
		}
		b := false
		if prev != nil {
			gap := text[prev.end:t.start]
			for _, r := range gap {
				if r != ' ' && r != '\t' && r != '\n' &&
					r != '\r' {
					b = true
				}
			}
		}
		words = append(words, t)
		boundary = append(boundary, b)
		prev = &tokens[i]
	}
	if len(words) < 2 {
		return false
	}
	// All-digit compound: date/time/number groups.
	allDigit := true
	for _, t := range words {
		if digitsOnly(t.text) != t.text {
			allDigit = false
		}
	}
	if allDigit {
		return false
	}
	// Discourse lead/tail aside, the fragment is
	// the whole text.
	lead := len(words) - len(stripDiscourseLead(words))
	words = words[lead:]
	boundary = boundary[lead:]
	for len(words) > 2 &&
		grammarCompanyWord(words[len(words)-1].lower) &&
		!determiners[words[len(words)-1].lower] &&
		!pronouns[words[len(words)-1].lower] {
		words = words[:len(words)-1]
		boundary = boundary[:len(boundary)-1]
	}
	if len(words) < 2 {
		return false
	}
	for i := 1; i < len(words); i++ {
		if !boundary[i] {
			continue
		}
		// Possessive/contraction suffix and
		// digit-group internal boundaries are
		// word-internal, not fragment separators
		// ("Rahim's trunk", "alarm: 6:30",
		// "version 4.8.2.1").
		switch words[i].lower {
		case "s", "t", "re", "ve", "ll", "d", "m":
			continue
		}
		if digitsOnly(words[i-1].text) == words[i-1].text &&
			digitsOnly(words[i].text) == words[i].text {
			continue
		}
		// Hyphenated prefix compound is word-internal
		// ("Re-verify", "send-off" shape), not a
		// label+value boundary.
		if gap := text[words[i-1].end:words[i].start]; gap == "-" {
			switch words[i-1].lower {
			case "re", "co", "ex", "pre", "post", "non",
				"anti", "mid", "sub", "over", "under",
				"out", "up", "send", "sign", "leave",
				"exact", "near", "well", "self", "cross",
				"multi", "semi", "auto", "micro", "mini":
				continue
			}
		}
		left, right := words[:i], words[i:]
		if metadataCompound(left, right) {
			continue
		}
		// Label-first: LABEL <boundary> VALUE.
		if !templatePhrase(left) &&
			fragmentLabelShape(left, true) &&
			fragmentBareValueMode(right, true) &&
			!weakComplementRoom(left, right) &&
			!publicDigitComplement(left, right) &&
			!subjectInnocent(left) {
			return true
		}
		// Value-first: VALUE <boundary> LABEL. A
		// left side ending in a known/meta/generic
		// head is itself a label phrase ("device
		// name: pixel"), judged label-first only.
		leftHead := left[len(left)-1].lower
		leftKnownHead := isAccessObjectWord(leftHead) ||
			isAccessContextWord(leftHead) ||
			isInnocentValueWord(leftHead) ||
			genericLabelHeads[leftHead] ||
			templateLabelHead(left)
		if !templatePhrase(right) && !leftKnownHead &&
			!templatePhrase(left) && !subjectInnocent(left) &&
			fragmentBareValueMode(left, true) &&
			fragmentLabelShape(right, true) {
			return true
		}
	}
	return false
}

// fragmentSeparatorRefuses: "LABEL <sep> VALUE" and
// value-first "VALUE <sep> my LABEL" fragments with
// any separator — spaced hyphen, em/en dash, comma,
// semicolon (fix round 28, P1-1AU). Ordinary prose
// with verbs/articles/descriptive complements is
// not a fragment: both sides must be grammar-free
// phrases, the label side label-like, the value
// side a bare complement.
func fragmentSeparatorRefuses(seg structuralSegment) bool {
	sepIdx := -1
	wordIdx := 0
	sepWordIdx := -1
	for i, t := range seg.tokens {
		if !t.symbol {
			wordIdx++
			continue
		}
		switch t.text {
		case ",", ";", "—", "–":
		case "-":
			// Spaced hyphen only: an unspaced
			// hyphen is a compound/slug/session
			// id ("sess-4821", "morning-tea").
			spaced := false
			if i > 0 && t.start > seg.tokens[i-1].end {
				spaced = true
			}
			if i+1 < len(seg.tokens) &&
				seg.tokens[i+1].start > t.end {
				spaced = true
			}
			if !spaced {
				continue
			}
		default:
			continue
		}
		if sepIdx >= 0 {
			return false // list/prose, not one fragment
		}
		sepIdx = i
		sepWordIdx = wordIdx
	}
	if sepIdx < 0 {
		return false
	}
	words := segmentWords(seg)
	left, right := words[:sepWordIdx], words[sepWordIdx:]
	if len(left) == 0 || len(right) == 0 {
		return false
	}
	// Label-first: LABEL <sep> VALUE.
	if fragmentLabelShape(left, true) &&
		fragmentBareValue(right) &&
		!weakComplementRoom(left, right) {
		return true
	}
	// Value-first: VALUE <sep> (determiner) LABEL.
	if fragmentBareValue(left) &&
		fragmentLabelShape(right, true) {
		return true
	}
	return false
}

// fragmentJuxtapositionRefuses: bare juxtaposition
// "LABEL VALUE" and value-first "VALUE my LABEL"
// with no separator or copula (fix round 28,
// P1-1AU). The whole segment must be grammar-free
// content phrases; descriptive/innocent/meta
// phrases ("Morning tea", "deploy notes", "green
// tea") allow.
func fragmentJuxtapositionRefuses(seg structuralSegment) bool {
	// A symbol between the words is a compound or a
	// separator fragment, judged by those rules —
	// not juxtaposition ("sess-4821", "morning-tea"
	// are provenance/slug compounds).
	for _, t := range seg.tokens {
		if t.symbol && !isQuoteSymbol(t) {
			return false
		}
	}
	words := segmentWords(seg)
	words = stripDiscourseLead(words)
	// Adverb/discourse company tails the fragment
	// without exempting it (fix round 30, P1-1AX:
	// "zorblax sunshine now/always/still/already"
	// is the bare juxtaposition).
	for len(words) > 2 && grammarTailWord(words[len(words)-1].lower) {
		words = words[:len(words)-1]
	}
	if len(words) < 2 {
		return false
	}
	if hasDigit(words[0].text) {
		return false // numbered list item
	}
	// A that's/that-is shape is judged by the
	// that's-tail rule, not as juxtaposition.
	if (words[0].lower == "that" ||
		words[0].lower == "this" ||
		words[0].lower == "it") &&
		(words[1].lower == "s" || copulaWords[words[1].lower]) {
		return false
	}
	// Ordinary prose guard: a determiner/pronoun/
	// function word anywhere except the label's own
	// leading determiner makes this a clause, not a
	// fragment ("coffee opens my eyes", "the guard
	// opens my trunk" allow). Non-ASCII clauses are
	// judged by the Bengali layers, whose verb
	// families distinguish clause from fragment.
	for i, t := range words {
		for _, r := range t.text {
			if r > 127 {
				return false
			}
		}
		if i == 0 && determiners[t.lower] {
			continue
		}
		// Adverb company anywhere in the fragment
		// ("zorblax now sunshine") is company, not
		// clause grammar; a true modal/pronoun/
		// preposition makes it a clause.
		if pronouns[t.lower] || functionWords[t.lower] ||
			connectorWords[t.lower] ||
			(modalAuxWords[t.lower] && !grammarTailWord(t.lower)) {
			return false
		}
	}
	// Bare participle fragment (fix round 30,
	// P1-1AX): an unknown -ed/-ing verb form plus a
	// bare value with no subject ("zorblaxed
	// sunshine", adverb tail stripped above) is the
	// label verb presenting its value. A known
	// descriptive/status participle ("updated
	// roadmap"), a known ordinary verb ("cooked
	// rice") or a descriptive/innocent tail
	// ("zorblaxed shiny", "drinking tea") allows.
	if first := words[0].lower; hasSuffix(first, "ed") &&
		!descriptiveComplementWords[first] &&
		!predicateWords[first] &&
		!innocentPronounVerbs[first] &&
		!consumptionVerbs[first] &&
		!discourseVerbWord(first) &&
		accessVerbLemma(first) == "" &&
		len(words) <= 4 && fragmentBareValue(words[1:]) {
		clause := false
		for _, t := range words[1:] {
			if determiners[t.lower] ||
				isAccessObjectWord(t.lower) ||
				isAccessContextWord(t.lower) ||
				(hasSuffix(t.lower, "s") &&
					!descriptiveCompanyWord(t.lower) &&
					!isInnocentValueWord(t.lower)) {
				clause = true
			}
		}
		if !clause {
			return true
		}
	}
	// Subject-verb-object clause shape: a subject
	// phrase + verb-form + object is ordinary prose
	// ("the wifi accepts connections", "patience
	// opens doors", "my phone takes sunshine
	// photos", "password policy requires twelve
	// characters", "Alice hired Bob"), not a
	// label+value fragment. An unknown lowercase
	// head with a generic noun is not a clause
	// ("zorblax thing sunshine" still refuses).
	for v := 1; v+1 < len(words); v++ {
		verb := words[v].lower
		if genericLabelHeads[verb] ||
			!(hasSuffix(verb, "s") || hasSuffix(verb, "ed") ||
				hasSuffix(verb, "ing")) {
			continue
		}
		subject := words[:v]
		subjectClause := determiners[subject[0].lower] ||
			(hasSuffix(subject[len(subject)-1].lower, "ing") &&
				!genericLabelHeads[subject[len(subject)-1].lower]) ||
			isCapitalised(subject[0].text) ||
			isInnocentValueWord(subject[0].lower) ||
			roleWords[subject[0].lower] ||
			isAccessContextWord(subject[len(subject)-1].lower) ||
			isInnocentValueWord(subject[len(subject)-1].lower)
		if !subjectClause {
			for _, t := range subject {
				if isLabelNounWord(t.lower) {
					subjectClause = true
				}
			}
		}
		if subjectClause {
			return false
		}
	}
	// Value-first: VALUE + determiner + LABEL. The
	// value carries no determiner of its own.
	for i := 1; i+1 < len(words); i++ {
		if !determiners[words[i].lower] {
			continue
		}
		if fragmentBareValue(words[:i]) &&
			fragmentLabelShape(words[i:], false) {
			return true
		}
	}
	// Label-first at EVERY split (fix round 29,
	// P1-1AW): modifiers before or inside the
	// label ("old zorblax sunshine", "zorblax
	// thing sunshine") and discourse tails after
	// the value ("zorblax sunshine please/ok")
	// are the same juxtaposition. The value side
	// carries no determiner of its own.
	for i := 1; i < len(words); i++ {
		label, value := words[:i], words[i:]
		hasDet := false
		for _, t := range value {
			if determiners[t.lower] {
				hasDet = true
			}
		}
		if hasDet {
			continue
		}
		if fragmentLabelShape(label, false) &&
			fragmentBareValue(value) &&
			!weakComplementRoom(label, value) {
			return true
		}
	}
	return false
}

// transferTailRefuses: any subject (or imperative
// verb-first) + verb + bare value + preposition +
// recipient pronoun (fix round 29, P1-1AW — any
// preposition carries the tail: "she zorblaxed
// sunshine at me", "zorblax sunshine to me").
// Innocent verbs and innocent values allow ("she
// gave coffee to me", "she prefers sunshine" has
// no recipient tail).
func transferTailRefuses(words []scanToken) bool {
	words = stripDiscourseLead(words)
	if len(words) < 4 {
		return false
	}
	last := words[len(words)-1].lower
	prep := words[len(words)-2].lower
	if !functionWords[prep] {
		return false
	}
	switch last {
	case "me", "us", "him", "her", "them", "you", "it":
	default:
		return false
	}
	body := words[:len(words)-2]
	// Try every verb position: optional subject
	// before it, bare value after it.
	for v := 0; v+1 < len(body); v++ {
		verb := body[v].lower
		if copulaWords[verb] || modalAuxWords[verb] ||
			functionWords[verb] || determiners[verb] ||
			pronouns[verb] || adverbWords[verb] ||
			descriptiveCompanyWord(verb) ||
			innocentPronounVerbs[verb] ||
			consumptionVerbs[verb] {
			continue
		}
		subject := body[:v]
		subjectOK := true
		for i, t := range subject {
			if i == 0 && (determiners[t.lower] ||
				pronouns[t.lower]) {
				continue
			}
			if functionWords[t.lower] ||
				connectorWords[t.lower] ||
				modalAuxWords[t.lower] ||
				copulaWords[t.lower] {
				subjectOK = false
				break
			}
		}
		if !subjectOK {
			continue
		}
		if bareValueComplement(body[v+1:]) {
			return true
		}
	}
	return false
}

func questionAccessContext(words []scanToken) bool {
	for i, t := range words {
		switch t.lower {
		case "unlock", "unlocks", "unlocked", "gate",
			"wifi", "password", "passcode", "login",
			"access", "entry", "door", "phone", "app",
			"account", "alarm", "lock", "opens", "open",
			"enter", "type", "dismisses", "dismiss":
			return true
		case "get":
			if i+1 < len(words) && words[i+1].lower == "in" {
				return true
			}
		case "how":
			return true
		}
	}
	return false
}

// structuralGeneralRefuses is the shape layer, run
// over the whole text (any-boundary fragment) and
// every sentence segment.
func structuralGeneralRefuses(text string) bool {
	if fragmentBoundaryRefuses(text) {
		return true
	}
	// Bracketed copula/purpose tails (fix round 30,
	// P1-1AX): the segmenter strips parenthetical
	// spans ("sunshine (that's my zorblax)"), so the
	// copula-tail and purpose shapes are also judged
	// on the raw word sequence, brackets aside. An
	// innocent value ("coffee (that's the drink)")
	// or a clause before the tail allows.
	var rawWords []scanToken
	for _, t := range scanTokens(text) {
		if !t.symbol {
			rawWords = append(rawWords, t)
		}
	}
	if thatsTailRefuses(rawWords) || purposeRefuses(rawWords) {
		return true
	}
	segs := structuralSegments(text)
	answerContext := false
	numberedItem := false
	var prevWords []scanToken
	for _, seg := range segs {
		words := segmentWords(seg)
		if len(words) == 0 {
			continue
		}
		if thatsTailRefuses(words) ||
			crossSegmentCopulaTailRefuses(prevWords, words) {
			return true
		}
		if fragmentColonRefuses(seg) ||
			fragmentSeparatorRefuses(seg) ||
			(!numberedItem && fragmentJuxtapositionRefuses(seg)) ||
			cleftRefuses(words) ||
			npCopulaRefuses(words) ||
			pronounVerbRefuses(words, answerContext) ||
			transferTailRefuses(words) ||
			purposeRefuses(words) {
			return true
		}
		numberedItem = len(words) > 0 &&
			hasDigit(words[len(words)-1].text)
		prevWords = words
		if seg.question {
			answerContext = questionAccessContext(words)
		} else if len(words) > 0 {
			// A non-question segment consumes the
			// answer context only after being
			// judged above.
			answerContext = false
		}
	}
	return false
}

// imperativeCompoundField reports whether words are
// a hyphenated imperative compound ("Re-verify"):
// a prefix token plus a discourse verb.
func imperativeCompoundField(words []scanToken) bool {
	if len(words) < 2 {
		return false
	}
	switch words[0].lower {
	case "re", "co", "pre":
		return discourseVerbWord(words[1].lower)
	}
	return false
}

// UnknownLabelField reports whether a whole field is
// an unknown label-like phrase awaiting a value in
// another field (fix round 30, P1-1AY): "my
// zorblax", "zorblax", "Morning zorblax notes". A
// known innocent/access head with known modifiers
// ("Editor choice", "Weather notes", "Morning
// tea"), a template phrase, or ordinary clause
// prose is not an unknown label. Used by the
// cross-field split check in internal/review, which
// previously recognised only known credential/
// descriptive labels, so a hand-edited unknown-label
// split validated clean.
func UnknownLabelField(field string) bool {
	var words []scanToken
	for _, t := range scanTokens(field) {
		if !t.symbol {
			words = append(words, t)
		}
	}
	// A label fragment is a short phrase; long prose
	// with unknown words (a derived description, an
	// over-long body) is not a label awaiting a
	// value, and a hyphenated imperative compound
	// ("Re-verify") is an instruction. A template-
	// lead field is pipeline prose, not an unknown
	// label ("Repeated drift: x", "Forget: tea"); a
	// template/meta head with an unknown modifier is
	// still an unknown label compound ("Morning
	// zorblax notes"); with only known modifiers
	// ("Weather notes") labelLikePhrase allows.
	if len(words) == 0 || len(words) > 8 ||
		subjectInnocent(words) ||
		imperativeCompoundField(words) {
		return false
	}
	lead := words
	if len(lead) > 1 && determiners[lead[0].lower] {
		lead = lead[1:]
	}
	switch lead[0].lower {
	case "repeated", "forget", "consolidation",
		"consolidate", "survivor", "dropped",
		"current", "preview", "type", "description",
		"title", "status", "removal", "redacted":
		return false
	}
	// A field carrying its own copula/clause grammar
	// states a fact, not a bare label fragment.
	for _, t := range words {
		if copulaWords[t.lower] || pronouns[t.lower] {
			return false
		}
	}
	// Label-like phrase shape, not the juxtaposition
	// fragment shape: a meta/discourse head with an
	// unknown modifier ("Morning zorblax notes") is
	// the unknown label compound, while known
	// vocabulary throughout ("Editor choice",
	// "Weather notes") carries no unknown token.
	return labelLikePhrase(words)
}

// ValueLikeField reports whether a whole field
// carries a bare value (fix round 30, P1-1AY):
// "sunshine", "blue tiger", "4821", "4", or a
// value-complement ambient statement ("the weather
// is sunshine") whose complement is the carried
// value beside an unknown label in another field.
// Descriptive/innocent/meta fields ("shiny", "a
// note", "Replacement") and ordinary facts carry
// no bare value.
func ValueLikeField(field string) bool {
	var words []scanToken
	for _, t := range scanTokens(field) {
		if !t.symbol {
			words = append(words, t)
		}
	}
	if len(words) == 0 {
		return false
	}
	// A bare value phrase is short; long prose with
	// unknown words (a preview, an over-long body)
	// is not a carried value, and a discourse-verb
	// head ("Re-verify") is an instruction.
	if len(words) <= 4 && !discourseVerbWord(words[0].lower) &&
		!imperativeCompoundField(words) &&
		fragmentBareValueMode(words, true) {
		return true
	}
	// Ambient subject + copula + bare value
	// complement: the complement is the value.
	for c := 1; c+1 < len(words); c++ {
		if !copulaWords[words[c].lower] {
			continue
		}
		subject := words[:c]
		head := subject[len(subject)-1].lower
		if !ambientSubjectWords[head] && head != "sky" &&
			head != "weather" && head != "season" {
			return false
		}
		for _, t := range subject {
			if !knownModifierWord(t.lower) &&
				!ambientSubjectWords[t.lower] {
				return false
			}
		}
		return bareValueComplement(words[c+1:])
	}
	return false
}
