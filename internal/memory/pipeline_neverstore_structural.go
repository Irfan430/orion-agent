package memory

// Structural generalization layer (fix rounds 27-28,
// P1-1AS/P1-1AU): the lexical families are open-ended,
// so these rules key on SHAPE, not verb/noun identity,
// with no length bounds — bare value complements,
// subjects and labels of any length refuse, fragment
// labels refuse with any separator or bare
// juxtaposition (value-first too), weak innocent room
// (proper name, country code, username shape,
// innocent-head noun, favourite modifier, determiner
// NP) needs a known head, any subject+verb+value+
// to-me and value+purpose tail refuse, and a value +
// that's-the-X tail refuses standalone or after any
// question:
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
	"note": true, "notes": true, "details": true,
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
	"drinks": true, "eat": true, "eats": true,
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

// stripValueTail drops grammar tails after a bare
// value (fix round 28, P1-1AU): trailing adverbs
// ("is sunshine today / in quickly" residue) and a
// possessive/recipient tail ("is sunshine of mine /
// for you", "zorblaxed sunshine to me"). The value
// itself is judged, however long it is.
func stripValueTail(words []scanToken) []scanToken {
	for len(words) > 1 {
		last := words[len(words)-1].lower
		if adverbWords[last] ||
			(len(last) > 3 && last[len(last)-2:] == "ly") {
			words = words[:len(words)-1]
			continue
		}
		if len(words) > 2 {
			prep := words[len(words)-2].lower
			if (prep == "of" && (last == "mine" ||
				last == "yours" || last == "his" ||
				last == "hers" || last == "ours" ||
				last == "theirs")) ||
				((prep == "for" || prep == "to") &&
					(last == "me" || last == "you" ||
						last == "him" || last == "her" ||
						last == "us" || last == "them")) {
				words = words[:len(words)-2]
				continue
			}
		}
		break
	}
	return words
}

// bareValueComplement reports whether words are a bare
// value complement: content words of ANY length (fix
// round 28, P1-1AU — no word-count cap; a grammar-free
// complement refuses unless descriptive/proper/known-
// head room applies), no grammar, not innocent/
// descriptive.
func bareValueComplement(words []scanToken) bool {
	words = stripValueTail(words)
	if len(words) < 1 {
		return false
	}
	if complementInnocent(words) {
		return false
	}
	for i, t := range words {
		w := t.lower
		if i == 0 && determiners[w] {
			continue
		}
		if functionWords[w] || pronouns[w] ||
			connectorWords[w] || modalAuxWords[w] ||
			adverbWords[w] || determiners[w] {
			return false
		}
		if !isValueLike(t) && !hasDigit(t.text) {
			return false
		}
	}
	return true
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

// purposeRefuses: "VALUE to/for VERB-PHRASE in/inside"
// (fix round 28, P1-1AU): the verb phrase is any
// content verb, a gerund ("for zorblaxing in") or
// get/be + participle ("to get zorblaxed in"), with
// optional trailing adverbs ("in quickly"). The
// value is a bare complement of any length.
func purposeRefuses(words []scanToken) bool {
	words = stripDiscourseLead(words)
	// Strip trailing adverbs after in/inside.
	for len(words) > 4 {
		last := words[len(words)-1].lower
		prev := words[len(words)-2].lower
		if (adverbWords[last] ||
			(len(last) > 3 && last[len(last)-2:] == "ly")) &&
			(prev == "in" || prev == "inside" ||
				adverbWords[prev] ||
				(len(prev) > 3 && prev[len(prev)-2:] == "ly")) {
			words = words[:len(words)-1]
			continue
		}
		break
	}
	if len(words) < 4 {
		return false
	}
	tail := words[len(words)-1].lower
	if tail != "in" && tail != "inside" {
		return false
	}
	body := words[:len(words)-1]
	// Find the to/for introducing the verb phrase:
	// the last one, with 1-3 verb-phrase tokens
	// after it.
	for i := len(body) - 2; i >= 1; i-- {
		if body[i].lower != "to" && body[i].lower != "for" {
			continue
		}
		verbPhrase := body[i+1:]
		if len(verbPhrase) < 1 || len(verbPhrase) > 3 {
			return false
		}
		for k, t := range verbPhrase {
			if functionWords[t.lower] ||
				determiners[t.lower] ||
				pronouns[t.lower] ||
				(copulaWords[t.lower] && k > 0) {
				return false
			}
		}
		value := body[:i]
		// "enter sunshine to log in" is judged by
		// the entry-verb layers; a verb-led value
		// phrase here is ordinary instruction
		// prose.
		if accessVerbLemma(value[0].lower) != "" {
			return false
		}
		return bareValueComplement(value)
	}
	return false
}

// thatsTailRefuses: a bare value + "that's the X"
// refuses standalone and after ANY question (fix
// round 28, P1-1AU — no access-question context
// needed). A bare "that's the X" tail with no value
// carries nothing and allows; an innocent value
// ("coffee, that's the drink") is ordinary prose.
func thatsTailRefuses(words []scanToken) bool {
	words = stripDiscourseLead(words)
	// Find "that s the" / "that is the".
	for i := 0; i+2 < len(words); i++ {
		if words[i].lower != "that" {
			continue
		}
		j := i + 1
		if words[j].lower == "s" || words[j].lower == "is" {
			j++
		}
		if j >= len(words) || words[j].lower != "the" {
			continue
		}
		if j+1 >= len(words) {
			return false
		}
		value := words[:i]
		if len(value) == 0 {
			return false
		}
		return bareValueComplement(value)
	}
	return false
}

// labelLikePhrase reports whether words are a
// label-like fragment phrase: optional determiner,
// then content tokens with at least one unknown
// label-like token, no grammar/verb/descriptive/
// innocent/meta tokens, and no known innocent head
// (fix round 28, P1-1AU).
func labelLikePhrase(words []scanToken) bool {
	words = stripDiscourseLead(words)
	if len(words) > 1 && determiners[words[0].lower] {
		words = words[1:]
	}
	if len(words) == 0 || subjectInnocent(words) {
		return false
	}
	// An access-object/context head is a thing in
	// ordinary prose ("sunshine warms my room"),
	// not an unknown label.
	head := words[len(words)-1].lower
	if isAccessObjectWord(head) ||
		isAccessContextWord(head) ||
		isInnocentValueWord(head) {
		return false
	}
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
			determiners[w] || adverbWords[w] ||
			copulaWords[w] {
			return false
		}
		if isDescriptiveComplement(w) ||
			isInnocentValueWord(w) ||
			w == "favourite" || w == "favorite" {
			continue
		}
		if !isValueLike(t) && !hasDigit(t.text) {
			continue
		}
		labelLike = true
	}
	return labelLike
}

// fragmentBareValue is bareValueComplement for
// fragment shapes, with ordinary-clause guards: an
// innocent/abstract/kin token in modifier position
// ("coffee fills my cup", "hope releases the
// prisoner"), a meta token ("order number 1234 …
// shipped", "removal statement matches existing
// memory"), or a verb-form first token with an
// innocent tail ("irfan drinks tea", "sunshine
// connects people") is a clause, not a fragment
// value. An innocent head with an unknown noun
// modifier ("zorblax sunshine tea") still refuses.
func fragmentBareValue(words []scanToken) bool {
	if !bareValueComplement(words) {
		return false
	}
	words = stripValueTail(words)
	for i, t := range words {
		if determiners[t.lower] {
			return false
		}
		switch t.lower {
		case "statement", "memory", "number", "name",
			"id", "note", "notes", "preference",
			"removal", "existing", "description",
			"title", "status", "type", "detail",
			"details", "fact", "facts":
			return false
		}
		if i+1 < len(words) && isInnocentValueWord(t.lower) {
			return false
		}
	}
	if len(words) > 1 {
		first := words[0].lower
		if hasSuffix(first, "ing") {
			return false // gerund subject clause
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
	if labelLikePhrase(left) &&
		fragmentBareValue(right) &&
		!weakComplementRoom(left, right) {
		return true
	}
	// Value-first: VALUE <sep> (determiner) LABEL.
	if fragmentBareValue(left) &&
		labelLikePhrase(right) {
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
		if pronouns[t.lower] || functionWords[t.lower] ||
			connectorWords[t.lower] || modalAuxWords[t.lower] {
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
			labelLikePhrase(words[i:]) {
			return true
		}
	}
	// Label-first: one label token (optional
	// determiner) + VALUE. A multi-token unknown
	// phrase still refuses through this split
	// ("zorblax widget sunshine": label zorblax,
	// value widget sunshine); an ordinary subject
	// noun is innocent/abstract/kin/proper and not
	// label-like ("hope unlocks potential",
	// "music opens hearts" allow), and the value
	// side carries no determiner.
	labelEnd := 1
	if determiners[words[0].lower] {
		if len(words) < 3 {
			return false
		}
		labelEnd = 2
	}
	value := words[labelEnd:]
	for _, t := range value {
		if determiners[t.lower] {
			return false
		}
	}
	return labelLikePhrase(words[:labelEnd]) &&
		fragmentBareValue(value) &&
		!weakComplementRoom(words[:labelEnd], value)
}

// transferTailRefuses: any subject + verb + bare
// value + to/for + recipient pronoun ("the keeper
// zorblaxed sunshine to me", "Maria zorblaxed blue
// tiger to us" — fix round 28, P1-1AU). Innocent
// verbs and innocent values allow ("she gave
// coffee to me", "she prefers sunshine" has no
// recipient tail).
func transferTailRefuses(words []scanToken) bool {
	words = stripDiscourseLead(words)
	if len(words) < 5 {
		return false
	}
	last := words[len(words)-1].lower
	prep := words[len(words)-2].lower
	if prep != "to" && prep != "for" {
		return false
	}
	switch last {
	case "me", "us", "him", "her", "them", "you":
	default:
		return false
	}
	body := words[:len(words)-2]
	// Try every verb position: subject before it,
	// bare value after it.
	for v := 1; v+1 < len(body); v++ {
		verb := body[v].lower
		if copulaWords[verb] || modalAuxWords[verb] ||
			functionWords[verb] || determiners[verb] ||
			pronouns[verb] || adverbWords[verb] ||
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

// structuralGeneralRefuses is the round-27 shape
// layer, run over every sentence segment.
func structuralGeneralRefuses(text string) bool {
	segs := structuralSegments(text)
	answerContext := false
	numberedItem := false
	for _, seg := range segs {
		words := segmentWords(seg)
		if len(words) == 0 {
			continue
		}
		if thatsTailRefuses(words) {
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
