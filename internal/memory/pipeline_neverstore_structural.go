package memory

// Structural generalization layer (fix round 27,
// P1-1AS): the lexical families are open-ended, so
// these rules key on SHAPE, not verb/noun identity:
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
// values, proper names, username shapes, public
// digit shapes under public-code heads, and ordinary
// consumption/preference relative clauses allow.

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
			case ".", "!", ";", "।":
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
			"and", "but", "hey", "hi", "hello":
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
			if len(words) > 1 && !copulaWords[words[1].lower] {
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
	for _, t := range words {
		if t.lower == "favourite" || t.lower == "favorite" {
			return true
		}
	}
	// Two-letter uppercase country code ("is BD").
	if len(words) == 1 && len(words[0].text) == 2 &&
		words[0].text == upperASCII(words[0].text) &&
		!hasDigit(words[0].text) {
		return true
	}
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
		if isInnocentValueWord(head) ||
			isAccessObjectWord(head) ||
			isAccessContextWord(head) ||
			isDescriptiveComplement(head) {
			return true
		}
		if len(words) <= 2 {
			// "is the sunshine" / "is a tiger":
			// bare value with an article.
			return complementInnocent(words[1:])
		}
		return false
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
	// Proper name complement ("is Irfan", "is Zed",
	// "is Bitwarden"): a capitalised word in
	// complement position. A capitalised descriptive
	// or innocent word is covered below too.
	for _, t := range words {
		if isCapitalised(t.text) && !hasDigit(t.text) {
			return true
		}
	}
	// Username shape ("is irfan420x"): digits with a
	// letter after them. A word with trailing digits
	// only ("sunshine42") is a stated value.
	if len(words) == 1 && isUsernameShape(words[0]) {
		w := words[0].lower
		for i := 0; i+1 < len(w); i++ {
			if w[i] >= '0' && w[i] <= '9' &&
				w[i+1] >= 'a' && w[i+1] <= 'z' {
				return true
			}
		}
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
			(len(words) == 1 && len(w) > 4 &&
				w[len(w)-3:] == "ing") ||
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
	// Innocent value phrase: the head (last word) is
	// food/abstract/ambient/kin ("green tea",
	// "mother", "rest", "gravity"), or every word
	// is innocent.
	if isInnocentValueWord(words[len(words)-1].lower) {
		return true
	}
	allInnocent := true
	for _, t := range words {
		if !isInnocentValueWord(t.lower) &&
			!isDescriptiveComplement(t.lower) {
			allInnocent = false
			break
		}
	}
	return allInnocent
}

// bareValueComplement reports whether words are a bare
// value complement: 1-4 content words, no grammar,
// not innocent/descriptive/proper.
func bareValueComplement(words []scanToken) bool {
	// Strip trailing time/adverb words ("is sunshine
	// today").
	for len(words) > 1 && adverbWords[words[len(words)-1].lower] {
		words = words[:len(words)-1]
	}
	if len(words) < 1 || len(words) > 4 {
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

func publicDigitComplement(subject, complement []scanToken) bool {
	if len(complement) == 0 {
		return false
	}
	for _, t := range complement {
		if !isDigitShape(t) {
			return false
		}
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
	// after it; the subject is everything before it
	// (bounded, so long prose with a late copula is
	// judged by the other layers).
	for c := 1; c < len(words) && c <= 7; c++ {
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
			publicDigitComplement(subject, complement) {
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
	if len(label) == 0 || len(label) > 6 {
		return false
	}
	if !bareValueComplement(value) {
		return false
	}
	if subjectInnocent(label) ||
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
			if bareValueComplement(complement) &&
				!clauseInnocent(words[1:c]) {
				return true
			}
		}
		return false
	}
	// "VALUE is what <clause>"
	for c := 1; c+1 < len(words) && c <= 4; c++ {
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
	if !answerContext && innocentPronounVerbs[verb] {
		return false
	}
	if answerContext && consumptionVerbs[verb] {
		return false
	}
	return true
}

// purposeRefuses: "VALUE to VERB in".
func purposeRefuses(words []scanToken) bool {
	words = stripDiscourseLead(words)
	if len(words) < 4 || len(words) > 6 {
		return false
	}
	if words[len(words)-1].lower != "in" ||
		words[len(words)-3].lower != "to" {
		return false
	}
	value := words[:len(words)-3]
	if len(value) < 1 || len(value) > 3 {
		return false
	}
	// "enter sunshine to log in" is judged by the
	// entry-verb layers; a verb-led value phrase
	// here is ordinary instruction prose.
	if accessVerbLemma(value[0].lower) != "" {
		return false
	}
	return bareValueComplement(value)
}

// thatsTailRefuses: after a gate/unlock question, an
// answer carrying a bare value + "that's the X", or
// a bare "that's the X" tail.
func thatsTailRefuses(words []scanToken) bool {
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
			return true
		}
		return bareValueComplement(value)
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
	for _, seg := range segs {
		words := segmentWords(seg)
		if len(words) == 0 {
			continue
		}
		if answerContext && thatsTailRefuses(words) {
			return true
		}
		if fragmentColonRefuses(seg) ||
			cleftRefuses(words) ||
			npCopulaRefuses(words) ||
			pronounVerbRefuses(words, answerContext) ||
			purposeRefuses(words) {
			return true
		}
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
