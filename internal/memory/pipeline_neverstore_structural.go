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

// hasInternalCapital reports whether a token carries
// a lowercase-to-uppercase boundary: manufactured
// field-splice residue ("repliesReply"), not an
// authored word.
func hasInternalCapital(t scanToken) bool {
	for i := 1; i < len(t.text); i++ {
		if t.text[i] >= 'A' && t.text[i] <= 'Z' {
			return true
		}
	}
	return false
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
			// A determiner + concrete ordinary noun
			// is an ordinary object NP ("the bus",
			// "the train", "the shop"), not a bare
			// value (fix round 33, P2).
			return isAccessObjectWord(head) ||
				isAccessContextWord(head) ||
				concreteNounWord(head)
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
		descriptiveIdAdjectives[w] ||
		basicAdjectiveWord(w) {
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
	if len(w) > 3 && (w[len(w)-2:] == "ly" ||
		w[len(w)-4:] == "wise") {
		return true // adverb morphology
	}
	if len(w) > 5 && w[len(w)-5:] == "forth" {
		return true // henceforth shape
	}
	switch w {
	case "please", "ok", "okay", "thanks", "thank",
		"indeed", "not", "never", "no", "yes",
		"and", "or", "but", "favourite", "favorite":
		return true
	}
	return false
}

// trueModalWord reports whether w is a true modal/
// auxiliary: clause grammar, not company.
func trueModalWord(w string) bool {
	switch w {
	case "will", "can", "could", "would", "shall",
		"should", "must", "may", "might", "has",
		"have", "had", "do", "does", "did", "going",
		"gonna", "to", "be", "been", "being", "set":
		return true
	}
	return false
}

// connectiveCompanyWord reports whether w is
// connective/adverb company: it joins or tails a
// fragment without making it a clause, wherever it
// sits ("zorblax sunshine instead/meanwhile/yet",
// "zorblax meanwhile sunshine" — fix round 31,
// P1-1AZ). The class is grammatical — adverbs,
// introducers, adverb morphology and clause
// connectives — never a list of tail words.
// Prepositions are not connective company inside a
// fragment (they introduce a phrase); as a tail
// with no object they are grammarTailWord company.
func connectiveCompanyWord(w string) bool {
	if determiners[w] || pronouns[w] || copulaWords[w] ||
		trueModalWord(w) {
		return false
	}
	if adverbWords[w] {
		return true
	}
	switch w {
	case "now", "currently", "presently", "very",
		"really", "quite", "so", "too", "just",
		"please", "much", "far", "less", "more":
		return true // adverbial introducers; negation
		// (not/never/no) is instruction grammar
	}
	if len(w) > 3 && (w[len(w)-2:] == "ly" ||
		w[len(w)-4:] == "wise") {
		return true
	}
	if len(w) > 5 && w[len(w)-5:] == "forth" {
		return true
	}
	switch w {
	case "and", "or", "but", "yet", "then",
		"therefore", "thus", "hence", "meanwhile",
		"otherwise", "instead", "besides", "moreover",
		"furthermore", "nevertheless", "nonetheless",
		"regardless", "whenever", "wherever", "whereas",
		"because", "although", "while", "if", "unless",
		"despite", "as", "since", "anyhow", "albeit",
		"notwithstanding":
		return true
	}
	return false
}

// grammarTailWord reports whether w is adverb/
// discourse company that can tail a fragment
// without making it a clause ("zorblax sunshine
// now/always/still/already/instead/in" — fix
// rounds 30-31, P1-1AX/P1-1AZ): connective company
// or a preposition with no object after it. True
// modals/auxiliaries are clause grammar, not
// company.
func grammarTailWord(w string) bool {
	if determiners[w] || pronouns[w] || copulaWords[w] ||
		trueModalWord(w) {
		return false
	}
	return connectiveCompanyWord(w) || functionWords[w]
}

// colourWord reports whether w is a colour adjective:
// nominalised after a determiner ("the blue", "my
// red") it is a bare adjective value, not descriptive
// company (fix round 32, P1-1BB).
func colourWord(w string) bool {
	switch w {
	case "blue", "red", "green", "black", "white",
		"yellow", "orange", "purple", "pink", "brown",
		"grey", "gray", "olive", "beige", "turquoise",
		"magenta", "cyan", "maroon", "teal", "lavender":
		return true
	}
	return false
}

// materialAdjectiveWord reports whether w is a
// material adjective/noun: nominalised after a
// determiner ("the golden/wooden/bronze/copper",
// "my golden/bronze") it is a bare adjective value
// like a nominalised colour, not descriptive
// company (fix round 33, P1-1BD). The class is the
// material vocabulary already judged descriptive
// in complement position (keyMaterials and the
// material complements), not a list of attacks.
func materialAdjectiveWord(w string) bool {
	if keyMaterials[w] {
		return true
	}
	switch w {
	case "leather", "glass", "marble", "granite",
		"tin", "clay", "paper", "cardboard",
		"rubber", "silk", "wool", "cotton", "linen",
		"velvet", "satin", "denim", "canvas",
		"porcelain", "ceramic", "stone", "brick",
		"concrete", "ivory", "jade", "pearl",
		"crystal", "diamond", "ruby", "emerald",
		"sapphire", "amber", "coral", "bamboo",
		"cork", "felt", "fur", "bone", "horn":
		return true
	}
	return false
}

// nominalisedColourMaterialWord reports whether w
// is a colour/material adjective that nominalises
// after a determiner ("the blue", "the golden").
func nominalisedColourMaterialWord(w string) bool {
	return colourWord(w) || materialAdjectiveWord(w)
}

// basicAdjectiveWord reports whether w is a basic
// adjective of size/quality/state with no adjective
// morphology to key on ("great/good/big/short/
// hard/clean/simple/easy/difficult/slow/fast" —
// fix round 35, P1-1BF). The class is the basic
// adjective lexicon, like descriptiveComplementWords;
// the POSITION (after a label, determiner,
// participle, gerund or infinitive, or as a split
// value) is what makes it a bare value, and after a
// copula with a known head it still describes
// ("the sky is clear", "badge is shiny").
// Comparatives/superlatives of a basic/descriptive
// stem are the same class ("taller", "biggest").
func basicAdjectiveWord(w string) bool {
	switch w {
	case "great", "good", "bad", "big", "large",
		"huge", "small", "tiny", "tall", "short",
		"long", "wide", "narrow", "thick", "thin",
		"deep", "shallow", "high", "low", "hard",
		"soft", "easy", "difficult", "simple",
		"complex", "fast", "slow", "quick", "rapid",
		"steady", "stable", "loose", "tight",
		"rough", "smooth", "sharp", "blunt",
		"bright", "dark", "heavy", "light", "clean",
		"dirty", "dry", "wet", "hot", "cold", "warm",
		"cool", "fresh", "stale", "new", "old",
		"young", "ancient", "modern", "pretty",
		"ugly", "handsome", "fancy", "plain",
		"brave", "proud", "glad", "kind", "happy",
		"sad", "sweet", "sour", "bitter", "strong",
		"weak", "rich", "poor", "full", "empty",
		"safe", "dangerous", "true", "false",
		"right", "wrong", "same", "different",
		"better", "worse", "best", "worst",
		"liquid", "solid", "pure", "raw", "ripe",
		"vast", "grand", "neat", "tidy", "damp", "extreme",
		"first", "last", "final", "next", "previous",
		"moist", "firm", "dim", "swift", "calm",
		"equal", "early", "late", "open", "closed",
		"ready", "awake", "asleep", "alive", "alone":
		return true
	}
	for _, suf := range []string{"est", "er"} {
		if !hasSuffix(w, suf) || len(w) <= len(suf)+2 {
			continue
		}
		stem := w[:len(w)-len(suf)]
		cands := []string{stem, stem + "e"}
		if len(stem) > 2 &&
			stem[len(stem)-1] == stem[len(stem)-2] {
			cands = append(cands, stem[:len(stem)-1])
		}
		for _, cand := range cands {
			if basicAdjectiveWord(cand) ||
				descriptiveComplementWords[cand] {
				return true
			}
		}
	}
	return false
}

// statusBasicAdjectiveWord reports whether w is a
// status/time basic adjective that stands as a bare
// value whatever noun/adverb class it also belongs
// to ("equal/early/late/open/closed/ready/awake").
func statusBasicAdjectiveWord(w string) bool {
	switch w {
	case "equal", "early", "late", "open", "closed",
		"ready", "awake", "asleep", "alive", "alone":
		return true
	}
	return false
}

// bareAdjectiveValueWord reports whether w is any
// adjective that stands as a bare value after a
// determiner, a participle/gerund/infinitive, or a
// label ("the silky/velvety/fluffy/matte/shiny/
// humid/varnish/mahogany/cherry", "the great/good",
// "zorblax short/big/hard" — fix rounds 34-35,
// P1-1BE/P1-1BF). The class is descriptive-adjective
// vocabulary and morphology (isDescriptiveComplement
// -y/-ed/-ish/-ous/-ful/-less/-ive/-able/-ible
// shapes plus the descriptive lists), basic
// adjectives, colour and material words — never an
// enumerated attack list. In pure descriptive
// complement position after a copula with a known
// head it still describes ("badge is shiny"); that
// room is judged by the copula rules, not here.
func bareAdjectiveValueWord(w string) bool {
	return nominalisedColourMaterialWord(w) ||
		isDescriptiveComplement(w) ||
		descriptiveIdAdjectives[w] ||
		basicAdjectiveWord(w)
}

// metaContentWord reports whether w is pipeline
// template/meta vocabulary, not unknown content.
func metaContentWord(w string) bool {
	switch w {
	case "fact", "facts", "note", "notes", "memory",
		"preference", "preferences", "style", "details",
		"detail", "title", "description", "status",
		"type", "preview", "content", "rule", "finding",
		"choice", "replacement", "name", "value", "info",
		"user", "project", "reference", "feedback",
		"skill", "update", "updated", "review",
		"reviewed", "deploy", "deployment", "build",
		"commit", "session", "source", "kind", "order",
		"repeated":
		return true
	}
	return false
}

// knownContentWord reports whether w is known
// vocabulary by class — grammar, descriptive/status
// (exact lists, never participle morphology: an
// unknown -ed form is unknown content), innocent/
// abstract/ambient/kin/entry nouns, known ordinary
// nouns, access vocabulary, meta vocabulary, number
// words, quantifiers, or a known ordinary/discourse/
// consumption/access verb in any inflected form.
// Anything else value-like is an unknown content
// token: the label or value head whatever shape
// carries it (fix round 32, P1-1BB/P1-1BC).
func knownContentWord(w string) bool {
	if functionWords[w] || introducerWords[w] ||
		determiners[w] || pronouns[w] ||
		modalAuxWords[w] || copulaWords[w] ||
		connectorWords[w] || adverbWords[w] ||
		predicateWords[w] ||
		descriptiveComplementWords[w] ||
		descriptiveIdAdjectives[w] ||
		basicAdjectiveWord(w) ||
		isInnocentValueWord(w) || abstractWords[w] ||
		ambientSubjectWords[w] || kinSubjectWords[w] ||
		entryInnocentWords[w] || roleWords[w] ||
		innocentFactHeads[w] || publicDigitHeads[w] ||
		genericLabelHeads[w] || numberWords[w] ||
		lengthUnits[w] || quantityUnits[w] ||
		labelExtensions[w] || titleWords[w] ||
		agentIdiomWords[w] || displayWords[w] ||
		metaContentWord(w) || colourWord(w) ||
		knownNounWord(w) ||
		isAccessObjectWord(w) || isAccessContextWord(w) ||
		consumptionVerbs[w] || innocentPronounVerbs[w] ||
		innocentTransitiveVerbs[w] ||
		discourseVerbWord(w) ||
		purposeVerbKnownOrdinary(w) ||
		knownClauseVerbWord(w) ||
		accessVerbLemma(w) != "" ||
		isLabelNounWord(w) {
		return true
	}
	switch w {
	case "sweet", "blind", "happy", "good", "great",
		"fine", "ok", "okay", "given", "written",
		"taken", "shown", "known", "seen", "made",
		"held", "kept", "sent", "brought", "found",
		"dropped", "redacted", "withheld", "applying",
		"told", "sold", "paid", "said", "read",
		"wrote", "spoke", "drank", "ate", "saw",
		"came", "went", "became", "forgot", "began",
		"gave", "took", "left", "got", "live",
		"all", "any", "some", "each", "every", "both",
		"neither", "either", "none", "another",
		"other", "others", "whatever", "whichever",
		"whoever", "whomever", "having", "being", "multi",
		"like", "up", "down", "out", "off", "away",
		"back", "favourite", "favorite", "own",
		"same", "thing", "things", "way", "case",
		"word", "words", "end", "brief", "matter",
		"moment", "instant", "second", "minute",
		"hope", "aim", "purpose", "thanks", "using",
		"meant", "designed", "intended",
		"thirty", "forty", "fifty", "sixty", "seventy",
		"eighty", "ninety", "hundred", "thousand",
		"pm", "am", "send", "wait", "waiting",
		"plan", "plans", "list", "routine", "hour",
		"hours", "train", "flight", "deadline",
		"use", "used", "one", "ones", "s", "t", "re",
		"ve", "ll", "d", "m":
		return true
	}
	return false
}

// unknownContentToken reports whether t is an unknown
// content token: value-like, not known vocabulary,
// not a digit group (judged by the digit shapes).
func unknownContentToken(t scanToken) bool {
	return isValueLike(t) && !hasDigit(t.text) &&
		!knownContentWord(t.lower)
}

// tailCompanyWord reports whether w can sit inside a
// discourse tail phrase: known vocabulary or
// descriptive/abstract morphology ("in theory/
// reality", "in practice/truth" — fix round 32,
// P1-1BB). An unknown content noun ("sunshine",
// "tiger") is never tail company.
func tailCompanyWord(w string) bool {
	// A concrete kin/access/entry/place noun is an
	// ordinary phrase argument ("to my friend",
	// "for mother", "for breakfast", "in the
	// garden"), not discourse company; abstract/
	// descriptive/grammar/time company is.
	if kinSubjectWords[w] || roleWords[w] ||
		entryInnocentWords[w] ||
		isAccessObjectWord(w) || isAccessContextWord(w) {
		return false
	}
	if knownNounWord(w) && !adverbWords[w] &&
		!abstractWords[w] {
		switch w {
		case "day", "week", "month", "year", "time",
			"morning", "evening", "night", "end",
			"way", "case", "word", "words", "moment",
			"instant", "second", "minute":
		default:
			return false
		}
	}
	if knownContentWord(w) || connectiveCompanyWord(w) ||
		grammarCompanyWord(w) {
		return true
	}
	if isDescriptiveComplement(w) {
		return true
	}
	return hasSuffix(w, "ity") || hasSuffix(w, "ness") ||
		hasSuffix(w, "ism") || hasSuffix(w, "ship")
}

// stripTailPhrase drops a trailing discourse tail
// phrase of any wording (fix round 32, P1-1BB): a
// multiword suffix introduced by grammar/company
// ("in short", "in the end", "come what may", "no
// matter what", "be that as it may") whose every
// token is tail company. The core before it is
// judged as the fragment/complement it is; a tail
// carrying an unknown content token is not company
// and is kept.
// temporalCompanyWord reports whether w is calendar/
// frequency company ("sunday", "daily"), not a bare
// adjective value standing alone.
func temporalCompanyWord(w string) bool {
	switch w {
	case "monday", "tuesday", "wednesday", "thursday",
		"friday", "saturday", "sunday", "daily",
		"weekly", "monthly", "yearly", "hourly":
		return true
	}
	return false
}

// fragmentCoreShape counts unknown value tokens and
// bare-adjective value tokens in a fragment core and
// reports whether it carries no clause grammar of
// its own. A gerund activity subject + adverb
// ("meditating daily") and a temporal head
// ("sunday") are ordinary company, not an adjective
// value core.
func fragmentCoreShape(core []scanToken) (unknowns, adjValues int, ok bool) {
	ok = true
	for ci, t := range core {
		w := t.lower
		if pronouns[w] || functionWords[w] ||
			copulaWords[w] || modalAuxWords[w] ||
			connectorWords[w] ||
			knownClauseVerbWord(w) ||
			consumptionVerbs[w] ||
			innocentPronounVerbs[w] ||
			discourseVerbWord(w) {
			return 0, 0, false
		}
		if unknownContentToken(t) || hasDigit(t.text) {
			unknowns++
		}
		if ci > 0 && determiners[core[ci-1].lower] &&
			bareAdjectiveValueWord(w) {
			adjValues++
		}
		// An unknown finite verb form inside the
		// core is a clause subject+verb
		// ("applying acts on this memory …"), not
		// a label+value fragment. A participle
		// after having/being or a determiner is
		// the fragment verb/value.
		if ci > 0 && unknownContentToken(t) &&
			(hasSuffix(w, "s") || hasSuffix(w, "ed")) &&
			!descriptiveCompanyWord(w) {
			prev := core[ci-1].lower
			if prev != "having" && prev != "being" &&
				!determiners[prev] {
				ok = false
			}
		}
	}
	if !ok {
		return unknowns, adjValues, false
	}
	// A bare adjective/colour phrase core ("golden
	// …", "sky blue …", "zorblax shiny …") is a
	// value core even with no unknown token. The
	// head must be known descriptive vocabulary,
	// not an unknown participle ("zorblaxed …")
	// or temporal company ("daily …").
	head := core[len(core)-1]
	if adjValues == 0 && bareAdjectiveValueWord(head.lower) &&
		!unknownContentToken(head) &&
		!temporalCompanyWord(head.lower) {
		adjCore := true
		for _, t := range core[:len(core)-1] {
			if determiners[t.lower] ||
				descriptiveCompanyWord(t.lower) ||
				(unknowns > 0 &&
					!hasSuffix(t.lower, "ing") &&
					!isCapitalised(t.text) &&
					!discourseVerbWord(t.lower) &&
					!knownClauseVerbWord(t.lower) &&
					(knownContentWord(t.lower) ||
						unknownContentToken(t))) {
				continue
			}
			switch t.lower {
			case "off", "sky", "olive", "snow",
				"jet", "baby", "forest", "navy",
				"royal", "pale", "dark", "light":
				continue
			}
			adjCore = false
		}
		if adjCore {
			adjValues = 1
		}
	}
	return unknowns, adjValues, true
}

// strongFragmentCore reports whether core is a
// complete label+value / digit-value / adjective-
// value fragment: any tail phrase after it is
// company (fix round 34, P1-1BE).
func strongFragmentCore(core []scanToken) bool {
	if len(core) == 0 || len(core) > 4 {
		return false
	}
	unknowns, adjValues, ok := fragmentCoreShape(core)
	if !ok {
		return false
	}
	last := core[len(core)-1]
	if !unknownContentToken(last) && !hasDigit(last.text) &&
		!bareAdjectiveValueWord(last.lower) {
		return false
	}
	// A digit sequence alone, or a meta/identifier
	// compound with a digit ("git commit abc1234",
	// "4 8 2 1 steps"), is an identifier NP, not a
	// label+value fragment.
	digit := false
	nonDigitUnknown := false
	meta := false
	for _, t := range core {
		if hasDigit(t.text) {
			digit = true
		} else if unknownContentToken(t) {
			nonDigitUnknown = true
		}
		if metaContentWord(t.lower) {
			meta = true
		}
	}
	if digit && meta {
		return false
	}
	if digit && !nonDigitUnknown {
		return false
	}
	return unknowns >= 2 ||
		(unknowns >= 1 && adjValues >= 1) ||
		(len(core) == 2 && adjValues >= 1)
}

// bareAdjectivePhraseValue reports whether words are
// a bare adjective/colour value phrase with no
// determiner requirement ("golden", "shiny",
// "silky", "sky blue", "the golden"), as opposed
// to a status predicate ("bluetooth connected",
// "tunnel up", "clearance granted") or a known
// noun head ("the city", "energy", "today").
func bareAdjectivePhraseValue(words []scanToken) bool {
	if len(words) == 0 || len(words) > 3 {
		return false
	}
	head := words[len(words)-1].lower
	// A pronoun/determiner/function head is grammar,
	// not an adjective value, whatever -y morphology
	// it carries ("they" — fix round 35, P2).
	if pronouns[head] || determiners[head] ||
		functionWords[head] ||
		(copulaWords[head] && !basicAdjectiveWord(head)) ||
		modalAuxWords[head] || connectorWords[head] {
		return false
	}
	// An adverb derived from a basic adjective
	// ("slowly/quickly/softly") is company, not an
	// adjective value ("sparkly/woolly" are).
	if hasSuffix(head, "ly") && len(head) > 4 {
		stem := head[:len(head)-2]
		if basicAdjectiveWord(stem) ||
			descriptiveComplementWords[stem] {
			return false
		}
	}
	// A colour/material/basic adjective head is a
	// bare value whatever noun class it also belongs
	// to ("milk ivory", "fog olive", "early", "open"
	// — fix round 36, P1-1BG); a known noun head
	// that is none of those ("the shiny badge") is
	// an ordinary NP.
	if !bareAdjectiveValueWord(head) ||
		temporalCompanyWord(head) ||
		metaContentWord(head) ||
		(!nominalisedColourMaterialWord(head) &&
			!statusBasicAdjectiveWord(head) &&
			(knownNounWord(head) ||
				isInnocentValueWord(head) ||
				isAccessObjectWord(head) ||
				isAccessContextWord(head) ||
				kinSubjectWords[head] ||
				entryInnocentWords[head])) {
		return false
	}
	// A status participle predicate ("connected",
	// "granted") is not a value; a basic adjective
	// that is also a predicate word ("short/huge/
	// hard/old") is a bare value after a label or
	// beside an unknown label (fix round 35,
	// P1-1BF).
	if predicateWords[head] &&
		!descriptiveComplementWords[head] &&
		!materialAdjectiveWord(head) && !colourWord(head) &&
		!basicAdjectiveWord(head) {
		return false // status predicate, not a value
	}
	for _, t := range words[:len(words)-1] {
		// A pronoun/function modifier is clause
		// grammar ("me calm"), not adjective
		// company (fix round 35, P2).
		if pronouns[t.lower] || functionWords[t.lower] ||
			copulaWords[t.lower] || modalAuxWords[t.lower] {
			return false
		}
		if determiners[t.lower] ||
			descriptiveCompanyWord(t.lower) ||
			adverbWords[t.lower] ||
			grammarCompanyWord(t.lower) {
			continue
		}
		// A two-word colour takes any single
		// modifier company ("baby/kelly/milk/
		// sparkly/woolly/snow/powder blue" — fix
		// round 35, P1-1BF): the colour head is
		// the value, the modifier identity does
		// not matter.
		if nominalisedColourMaterialWord(head) &&
			len(words) <= 3 &&
			!pronouns[t.lower] && !functionWords[t.lower] &&
			!copulaWords[t.lower] && !modalAuxWords[t.lower] &&
			!knownClauseVerbWord(t.lower) &&
			!discourseVerbWord(t.lower) &&
			!consumptionVerbs[t.lower] &&
			!innocentPronounVerbs[t.lower] {
			continue
		}
		switch t.lower {
		case "off", "sky", "olive", "snow", "jet",
			"baby", "forest", "navy", "royal", "pale",
			"dark", "light":
			continue
		}
		return false
	}
	return true
}

// filterConnectiveCompany drops connective/adverb
// company tokens, except a determiner + adjective
// value token ("zorblax the sparkly/woolly" — the
// -ly adjective after a determiner is the value,
// not connective company; fix round 34, P1-1BE).
func filterConnectiveCompany(words []scanToken) []scanToken {
	filtered := words[:0:0]
	for i, t := range words {
		if connectiveCompanyWord(t.lower) &&
			!hasInternalCapital(t) &&
			!(i > 0 && bareAdjectiveValueWord(t.lower) &&
				(determiners[words[i-1].lower] ||
					unknownContentToken(words[i-1]))) {
			continue
		}
		filtered = append(filtered, t)
	}
	return filtered
}

// discourseTailShape reports whether a tail phrase
// is discourse company by shape, whatever its
// wording (fix round 35, P1-1BF): it ends in a
// copula with no complement ("the truth/answer/key
// point is"), is a modal clause with no value
// complement ("must be said", "shall we say"), a
// verb + pronoun + coordinator + negation ("believe
// it or not"), a noun + copula + participle
// ("truth be told"), or known-vocabulary company
// carrying a copula/modal/discourse verb and no
// descriptive complement head. A copula +
// descriptive complement ("is lovely") is a
// predicate, not discourse company.
func discourseTailShape(tail []scanToken) bool {
	if len(tail) < 2 {
		return false
	}
	last := tail[len(tail)-1].lower
	if copulaWords[last] {
		return true // copula-ending, no complement
	}
	// Verb + pronoun + or + not ("believe it or
	// not"): the head verb identity does not matter.
	if len(tail) == 4 && pronouns[tail[1].lower] &&
		tail[2].lower == "or" && tail[3].lower == "not" {
		return true
	}
	// Modal clause with no descriptive complement
	// ("must be said", "shall we say").
	if trueModalWord(tail[0].lower) &&
		!copulaWords[tail[0].lower] &&
		!descriptiveCompanyWord(last) &&
		!bareAdjectiveValueWord(last) {
		return true
	}
	// Noun + copula + participle ("truth be told").
	for i := 1; i+1 < len(tail); i++ {
		if copulaWords[tail[i].lower] &&
			(hasSuffix(last, "ed") ||
				hasSuffix(last, "en") ||
				descriptiveCompanyWord(last)) {
			return true
		}
	}
	// Known-vocabulary company with clause grammar
	// and no descriptive head ("as it happens",
	// "for what it is worth" — worth is the only
	// unknown-shaped token and it heads no value).
	unknown := 0
	grammar := false
	company := false
	for _, t := range tail {
		if unknownContentToken(t) || hasDigit(t.text) {
			unknown++
		}
		if (trueModalWord(t.lower) &&
			!copulaWords[t.lower]) ||
			discourseVerbWord(t.lower) {
			grammar = true
		}
		if functionWords[t.lower] ||
			connectiveCompanyWord(t.lower) ||
			pronouns[t.lower] || determiners[t.lower] {
			company = true
		}
	}
	// A discourse-verb head with an unknown
	// modifier and no grammar company is an
	// ordinary NP ("Bengali replies"), not a
	// discourse tail ("mark my words").
	return grammar && company && unknown <= 1 &&
		!descriptiveCompanyWord(last)
}

// predicateTailShape reports whether a tail is a
// copula/linking predicate of a subject NP ("is
// lovely", "seems steep", "stretch is lovely"),
// not discourse company after a fragment core.
func predicateTailShape(tail []scanToken) bool {
	for i, t := range tail {
		if !copulaWords[t.lower] &&
			!linkingVerbWord(t.lower) {
			continue
		}
		rest := tail[i+1:]
		if len(rest) == 0 {
			return false // copula-ending discourse
		}
		// Noun + copula + participle ("truth be
		// told") is discourse, not a predicate;
		// copula + participle ("is written") is a
		// status predicate.
		if i > 0 && hasSuffix(rest[0].lower, "ed") {
			return false
		}
		for _, u := range rest {
			if descriptiveCompanyWord(u.lower) ||
				bareAdjectiveValueWord(u.lower) ||
				adverbWords[u.lower] ||
				grammarTailWord(u.lower) ||
				u.lower == "and" || u.lower == "but" {
				continue
			}
			return false
		}
		return true
	}
	return false
}

func stripTailPhrase(words []scanToken) []scanToken {
	for i := 1; i+1 < len(words); i++ {
		tail := words[i:]
		// A bare adjective/colour value tail
		// ("zorblax kelly/sparkly/woolly blue") is
		// the value, not discourse company, whatever
		// -ly morphology its modifier carries (fix
		// round 35, P1-1BF).
		if bareAdjectivePhraseValue(tail) {
			continue
		}
		// A core carrying a known finite verb is a
		// clause subject+verb ("sunshine opens in
		// the morning"), and a participle + determiner
		// NP tail is a clause remainder ("git commit
		// abc1234 fixed the deploy"), not discourse
		// company after a fragment.
		clauseCore := false
		for _, t := range words[:i] {
			if knownClauseVerbWord(t.lower) ||
				accessVerbLemma(t.lower) != "" {
				clauseCore = true
			}
		}
		if clauseCore {
			continue
		}
		if hasSuffix(tail[0].lower, "ed") &&
			len(tail) >= 3 && determiners[tail[1].lower] {
			continue
		}
		// A copula + determiner NP tail is a
		// predicate ("sunshine is my favourite
		// word"), not discourse company.
		if copulaWords[tail[0].lower] {
			predicate := false
			for _, t := range tail[1:] {
				if determiners[t.lower] ||
					t.lower == "favourite" ||
					t.lower == "favorite" {
					predicate = true
				}
			}
			if predicate &&
				!copulaWords[tail[len(tail)-1].lower] {
				continue
			}
		}
		intro := tail[0].lower
		// Introducer shape: grammar/quantifier
		// company ("in short", "no matter what",
		// "one way or another", "all in all"), or a
		// discourse verb phrase of pure grammar
		// ("come what may", "be that as it may"). A
		// copula + descriptive complement ("is
		// steep"), a noun phrase ("the door code"
		// tail) or an innocent noun phrase is not a
		// discourse tail.
		quantifier := false
		switch intro {
		case "all", "any", "some", "each", "every",
			"both", "neither", "either", "none",
			"one", "another", "other":
			quantifier = true
		}
		verbIntro := copulaWords[intro] ||
			purposeVerbKnownOrdinary(intro) ||
			discourseVerbWord(intro)
		if verbIntro && !functionWords[intro] &&
			!connectiveCompanyWord(intro) {
			grammarOnly := true
			for i, t := range tail {
				if i == 0 {
					continue // the discourse verb itself
				}
				w := t.lower
				if functionWords[w] || determiners[w] ||
					pronouns[w] || modalAuxWords[w] ||
					copulaWords[w] ||
					introducerWords[w] {
					continue
				}
				grammarOnly = false
			}
			if !grammarOnly {
				continue
			}
		} else if !functionWords[intro] &&
			!connectiveCompanyWord(intro) &&
			!introducerWords[intro] && !quantifier {
			continue
		}
		if determiners[intro] || pronouns[intro] {
			continue // an NP/clause tail, not discourse
		}
		company := true
		for _, t := range tail {
			if !tailCompanyWord(t.lower) {
				company = false
				break
			}
		}
		// Tail head class: abstract/descriptive/
		// grammar/time/meta, not a concrete or
		// access-verb noun object ("for a restart",
		// "in the garden" are ordinary phrases).
		head := tail[len(tail)-1].lower
		headOK := functionWords[head] ||
			determiners[head] || pronouns[head] ||
			modalAuxWords[head] || copulaWords[head] ||
			introducerWords[head] || adverbWords[head] ||
			descriptiveComplementWords[head] ||
			predicateWords[head] || abstractWords[head] ||
			ambientSubjectWords[head] ||
			metaContentWord(head) ||
			isDescriptiveComplement(head)
		switch head {
		case "all", "any", "some", "each", "every",
			"both", "neither", "either", "none",
			"one", "another", "other", "end", "way",
			"case", "word", "words", "matter", "brief",
			"moment", "instant", "second", "minute",
			"day", "week", "month", "year", "time",
			"morning", "evening", "night":
			headOK = true
		}
		// The core left behind must end in content,
		// not grammar residue ("zorblax sunshine
		// when all is said and done" must not strip
		// to "zorblax sunshine when" — fix round
		// 33, P1-1BD).
		lastCore := words[i-1].lower
		corePronoun := false
		for _, t := range words[:i] {
			if pronouns[t.lower] {
				corePronoun = true
			}
		}
		// A partial discourse strip must not leave
		// residue after a strong fragment core
		// ("zorblax sunshine fact of the matter"
		// must not strip to "zorblax sunshine
		// fact"; the strong-core pass below filters
		// the whole tail — fix round 34, P1-1BE).
		strongPrefix := false
		for k := 1; k < i; k++ {
			if strongFragmentCore(words[:k]) {
				strongPrefix = true
			}
		}
		if company && headOK && !corePronoun &&
			!strongPrefix &&
			!pronouns[lastCore] &&
			!functionWords[lastCore] &&
			!copulaWords[lastCore] &&
			!modalAuxWords[lastCore] &&
			!determiners[lastCore] &&
			!connectiveCompanyWord(lastCore) {
			return words[:i]
		}
	}
	// Any tail phrase after a fragment core is
	// filtered, whatever its wording (fix round 33,
	// P1-1BD): "zorblax sunshine in the long run /
	// needless to say / on second thought / when
	// all is said and done / in name only / so to
	// speak / in the second place / truth be told"
	// is the bare fragment with discourse company,
	// and a determiner value with a locative tail
	// ("zorblaxing the sunshine at home") is the
	// same value. The core is a complete fragment:
	// a label+value phrase (two unknown content
	// tokens), a single bare value, or a determiner
	// value, with no clause grammar (pronoun,
	// preposition, copula, modal, known verb) of
	// its own — an ordinary clause/NP core ("I take
	// the bus …", "the gate opens …", "my passport
	// photo in the drawer") keeps its tail. After a
	// strong fragment core (label+value, digit
	// value, unknown verb + determiner adjective
	// value, or a determiner adjective value alone)
	// ANY tail phrase is filtered whatever its
	// wording or length ("when it comes down to
	// it", "not to mention", "side by side", "come
	// rain or shine", "out of thin air", "fact of
	// the matter", "whatever it takes", "off the
	// record", "long and short of it", a locative/
	// temporal phrase — fix round 34, P1-1BE); the
	// tail-intro shape below only guards a weak
	// single-value core, where a copula predicate
	// ("the input text is long"), a subordinate
	// clause carrier ("sunshine once I wake"), a
	// determiner label phrase ("sunshine my
	// zorblax") or a bare noun continuation
	// ("zorblax blue tiger moon") is not company.
	// Shortest strong fragment core first: a tail
	// intro that is itself descriptive/predicate
	// company ("off the record", "long and short
	// of it") must not be swallowed into the core.
	// A copula predicate tail ("the final stretch
	// is lovely"), a pronoun clause tail
	// ("sunshine once I wake"), an unknown value
	// continuation ("my old zorblax sunshine") or
	// a known-noun continuation ("the last leg is
	// steep", "4 8 2 1 steps") is not discourse
	// company; a repeated discourse pattern ("side
	// by side", "back to back", "hand in hand",
	// "year after year") is.
	for i := 1; i+1 < len(words); i++ {
		if hasDigit(words[i].text) {
			continue
		}
		if !strongFragmentCore(words[:i]) {
			continue
		}
		core, tail := words[:i], words[i:]
		// A single-token tail is a value head
		// completing the core ("zorblax baby
		// blue"), not a tail phrase; grammar
		// single tails are stripped elsewhere.
		if len(tail) < 2 {
			continue
		}
		unknowns, adjValues, _ := fragmentCoreShape(core)
		discourse := discourseTailShape(tail)
		// An adjective-only core ("the mercy of
		// sunshine") is a carrier phrase containing
		// the unknown value in its tail, not a
		// value with discourse company.
		if unknowns == 0 {
			tailUnknown := false
			for _, t := range tail {
				if unknownContentToken(t) || hasDigit(t.text) {
					tailUnknown = true
				}
			}
			if tailUnknown && !discourse {
				continue
			}
		}
		// A determiner-led unknown NP core ("its
		// references flag …", "my admission ticket
		// is expensive") is a subject phrase, not
		// a label+value fragment — unless the tail
		// is discourse company, which no subject
		// NP takes ("my zorblax sunshine must be
		// said" — fix round 35, P1-1BF).
		determinerCore := determiners[core[0].lower] &&
			unknowns >= 2 && adjValues == 0
		if determinerCore && !discourse {
			continue
		}
		// A copula/linking predicate tail of a
		// determiner-led or adjective-only subject
		// core ("the final stretch is lovely",
		// "the last leg is steep") is ordinary
		// prose. After a label+value fragment core
		// ("zorblax sunshine is lovely / must be
		// said / the truth is / believe it or
		// not / mark my words") ANY tail phrase is
		// company, whatever intro class carries it
		// — modal, copula, determiner, pronoun,
		// known noun or unknown discourse verb
		// (fix round 35, P1-1BF).
		if predicateTailShape(tail) &&
			(determinerCore || unknowns == 0 ||
				determiners[core[0].lower]) {
			continue
		}
		// A capitalised proper-name core keeps an
		// ordinary clause tail ("Kaki Bukit is in
		// Singapore"); discourse company after it
		// is still company.
		capitalisedCore := false
		for _, t := range core {
			if isCapitalised(t.text) &&
				!determiners[t.lower] {
				capitalisedCore = true
			}
		}
		if capitalisedCore && !discourse {
			// Repeated discourse pattern ("side by
			// side") after a capitalised core is
			// company by its repeated shape.
			repeated := false
			for _, t := range tail[1:] {
				if t.lower == tail[0].lower {
					repeated = true
				}
			}
			if !repeated {
				continue
			}
		}
		// A known-noun continuation with clause
		// grammar after an adjective-only core
		// ("steps with my phone") is prose; after
		// a label+value core it is company.
		if unknowns == 0 && !discourse {
			intro := tail[0].lower
			if knownNounWord(intro) ||
				metaContentWord(intro) ||
				isInnocentValueWord(intro) ||
				isAccessObjectWord(intro) ||
				isAccessContextWord(intro) {
				clauseTail := false
				for _, t := range tail[1:] {
					if copulaWords[t.lower] ||
						(modalAuxWords[t.lower] &&
							t.lower != "to") ||
						pronouns[t.lower] {
						clauseTail = true
					}
				}
				if clauseTail {
					continue
				}
			}
		}
		return core
	}
	// Longest fragment core first, so the value
	// itself is never stripped as tail company
	// ("zorblax sunshine …" keeps both tokens).
	for i := len(words) - 2; i >= 1; i-- {
		core, tail := words[:i], words[i:]
		if len(core) > 4 || hasDigit(tail[0].text) {
			continue
		}
		unknowns, adjValues, coreOK := fragmentCoreShape(core)
		if !coreOK || (unknowns == 0 && adjValues == 0) {
			continue
		}
		lastCore := core[len(core)-1]
		completeCore := unknowns >= 2 ||
			adjValues >= 1 ||
			len(core) == 1 ||
			(len(core) == 2 &&
				determiners[core[0].lower])
		if !completeCore ||
			(!unknownContentToken(lastCore) &&
				!hasDigit(lastCore.text) &&
				!bareAdjectiveValueWord(lastCore.lower)) {
			continue
		}
		// Strong fragment cores are handled by the
		// guarded strong pass above; this loop only
		// filters discourse tails after a weak core.
		// A tail that is itself a bare adjective/
		// colour value ("zorblax snow blue") is the
		// value continuation, never discourse
		// company; a discourse-shaped tail after a
		// weak value core ("golden truth be told",
		// "shiny the truth is") is company whatever
		// intro carries it (fix round 35, P1-1BF).
		if len(tail) < 2 || bareAdjectivePhraseValue(tail) {
			continue
		}
		// Participle + determiner NP tail is a clause
		// remainder ("… fixed the deploy").
		if hasSuffix(tail[0].lower, "ed") &&
			len(tail) >= 3 && determiners[tail[1].lower] {
			continue
		}
		if discourseTailShape(tail) &&
			!predicateTailShape(tail) {
			return core
		}
		intro := tail[0].lower
		// A single adjective core + known-noun
		// continuation is an NP ("old note body"),
		// not a value with discourse company.
		if len(core) == 1 &&
			bareAdjectiveValueWord(core[0].lower) &&
			(knownNounWord(intro) ||
				metaContentWord(intro)) {
			continue
		}
		whenDiscourse := false
		if copulaWords[intro] || modalAuxWords[intro] ||
			determiners[intro] {
			continue // predicate / label phrase tail
		}
		switch intro {
		case "once", "after", "before", "until",
			"since", "while", "if", "unless",
			"whenever", "wherever":
			continue // subordinate clause carrier
		case "when":
			// "when all is said …" is discourse;
			// "when I wake" is a temporal clause.
			switch tail[1].lower {
			case "all", "any", "every", "each":
				whenDiscourse = true
			default:
				continue
			}
		}
		// Descriptive-adjective intro ("needless to
		// say"), never a colour/material
		// value modifier ("blue tiger …") or a verb
		// form ("zorblaxed …", "fixed the deploy").
		descriptiveIntro := !nominalisedColourMaterialWord(intro) &&
			(hasSuffix(intro, "less") ||
				hasSuffix(intro, "ful") ||
				hasSuffix(intro, "ous") ||
				hasSuffix(intro, "ish") ||
				hasSuffix(intro, "ive") ||
				hasSuffix(intro, "ible") ||
				hasSuffix(intro, "able"))
		discourseIntro := whenDiscourse ||
			functionWords[intro] ||
			connectiveCompanyWord(intro) ||
			abstractWords[intro] ||
			discourseVerbWord(intro) ||
			descriptiveIntro
		switch intro {
		case "all", "any", "some", "each", "every",
			"both", "neither", "either", "none",
			"one", "another", "other", "mind",
			"believe", "speaking", "frankly":
			discourseIntro = true
		}
		if pronouns[intro] && intro != "when" {
			// "you know / I mean" discourse, not a
			// subject clause ("sunshine I wake").
			switch tail[1].lower {
			case "know", "mean", "guess", "suppose",
				"see":
				discourseIntro = true
			default:
				discourseIntro = false
			}
		}
		// A tail carrying unknown content is not
		// discourse company ("mercy of sunshine"
		// is a carrier phrase containing the
		// value, not "mercy" with a tail).
		tailUnknown := false
		for _, t := range tail {
			if unknownContentToken(t) || hasDigit(t.text) {
				tailUnknown = true
			}
		}
		if discourseIntro && !tailUnknown {
			return core
		}
	}
	return words
}

// clauseStructureWord reports whether w gives a
// phrase ordinary clause structure: a preposition/
// subordinator or a known preference/consumption
// verb. Such a phrase is prose, not a bare value.
func clauseStructureWord(w string) bool {
	if connectiveCompanyWord(w) {
		return false // company, not clause structure
	}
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

// adjectiveValueTail reports whether the last token
// is an adjective/colour value head with modifier
// company before it ("the sparkly", "zorblax
// sparkly", "baby/snow blue", "golden shiny"): it
// is the value itself, never grammar tail company,
// whatever -y/-ly morphology it carries (fix rounds
// 34-35, P1-1BE/P1-1BF).
func adjectiveValueTail(words []scanToken) bool {
	if len(words) < 2 {
		return false
	}
	last := words[len(words)-1].lower
	if !bareAdjectiveValueWord(last) ||
		pronouns[last] || determiners[last] {
		return false
	}
	prev := words[len(words)-2]
	return determiners[prev.lower] ||
		unknownContentToken(prev) ||
		descriptiveCompanyWord(prev.lower) ||
		isInnocentValueWord(prev.lower) ||
		knownNounWord(prev.lower) ||
		bareAdjectiveValueWord(prev.lower)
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
		// A determiner/label + adjective tail is
		// the bare adjective value itself ("the
		// sparkly", "zorblax sparkly"), not grammar
		// company (fix round 34, P1-1BE).
		if grammarTailWord(last) && !adjectiveValueTail(words) {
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
	// A discourse tail phrase after the value is
	// company, whatever its wording ("sunshine in
	// short / come what may" — fix round 32,
	// P1-1BB).
	words = stripValueTail(stripTailPhrase(stripValueTail(words)))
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
	// A digit token in a complement beside an
	// unknown head is the value, whatever status/
	// descriptive company it keeps ("is shiny/
	// open/closed/written 4821" refuse — fix rounds
	// 30-31, P1-1AX/P1-1AZ). Date/status room is
	// judged with the subject head
	// (statusDigitRoom), not here.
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
		basicAdjectiveWord(w) ||
		isInnocentValueWord(w) ||
		w == "favourite" || w == "favorite" {
		return true
	}
	switch w {
	case "admission", "boarding", "entry",
		"hardware", "jade", "ledger", "spare",
		"passport", "dress", "access",
		"farewell", "swan", "password",
		"otp", "backup", "intercom", "exit", "tail", "end",
		"notification", "input", "very",
		"login", "username", "account", "wifi",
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
	// A bare single innocent noun complement is a
	// value ("zorblax is coffee"), not a known
	// label; the label form carries a determiner/
	// possessive ("is my name/postal code" — fix
	// round 35, P1-1BF).
	if len(words) == 1 {
		return false
	}
	// The label form carries a determiner/
	// possessive ("is my name/postal code"); a bare
	// tail ending in an innocent head ("golden for
	// tea") is a value tail, not a known label
	// (fix round 36, P1-1BG).
	if len(words) <= 1 || !determiners[words[0].lower] {
		return false
	}
	words = words[1:]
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

// statusDigitRoom reports whether a status/
// descriptive + digit complement is a date/status
// statement under a known head ("the gate was
// installed 12 12 2026", "the date is written
// 2026") rather than a digit value beside an
// unknown head ("my zorblax is closed 4821/2026"
// refuses — fix round 31, P1-1AZ). A pronoun/
// demonstrative subject with a date-shaped digit
// sequence ("it was installed 2026") is the same
// status statement; an unknown modifier before a
// known head ("my zorblax gate is open 4821") is
// an unknown compound label and keeps no room.
func statusDigitRoom(subject, complement []scanToken) bool {
	digits := 0
	status := false
	year := false
	for _, t := range complement {
		if hasDigit(t.text) {
			digits++
			if len(t.text) == 4 &&
				digitsOnly(t.text) == t.text &&
				t.text >= "1900" && t.text <= "2099" {
				year = true
			}
			continue
		}
		if descriptiveCompanyWord(t.lower) ||
			predicateWords[t.lower] ||
			grammarTailWord(t.lower) {
			status = true
			continue
		}
		return false
	}
	if digits == 0 || !status || len(subject) == 0 {
		return false
	}
	if len(subject) == 1 &&
		(pronouns[subject[0].lower] ||
			determiners[subject[0].lower]) {
		return digits >= 2 || year
	}
	return knownHeadSubject(subject)
}

// knownHeadSubject reports whether an NP subject
// has a known innocent/access/public head with only
// known modifiers ("my postal code", "the sky",
// "the gate"); an unknown modifier before a known
// head is an unknown compound label.
func knownHeadSubject(subject []scanToken) bool {
	if len(subject) == 0 {
		return false
	}
	head := subject[len(subject)-1].lower
	knownHead := innocentFactHeads[head] ||
		ambientSubjectWords[head] || kinSubjectWords[head] ||
		entryInnocentWords[head] ||
		isAccessObjectWord(head) ||
		isAccessContextWord(head) ||
		// A known ordinary noun head with only known
		// modifiers is a known head ("the shop is
		// open 9"); a generic label head ("my thing
		// is open 4821") is not.
		(knownNounWord(head) && !genericLabelHeads[head])
	for _, t := range subject {
		if publicDigitHeads[t.lower] {
			knownHead = true
		}
	}
	if !knownHead {
		return false
	}
	// A public-digit head compound ("the router
	// firmware version", "my postal code") keeps its
	// room whatever compound modifiers precede it,
	// as in publicDigitComplement.
	if publicDigitHeads[head] || head == "code" {
		for _, t := range subject {
			if publicDigitHeads[t.lower] {
				return true
			}
		}
	}
	for _, t := range subject[:len(subject)-1] {
		if (knownModifierWord(t.lower) ||
			descriptiveCompanyWord(t.lower)) &&
			!unknownParticipleWord(t.lower) {
			continue
		}
		return false
	}
	return true
}

// unknownParticipleWord reports whether w is an
// unknown -ed/-ing verb form: descriptive
// morphology alone does not make it descriptive
// company ("zorblaxed" is a label verb, "updated/
// written" are known status words — fix round 31,
// P1-1BA).
func unknownParticipleWord(w string) bool {
	if !hasSuffix(w, "ed") && !hasSuffix(w, "ing") {
		return false
	}
	return !descriptiveComplementWords[w] &&
		!predicateWords[w] && !innocentPronounVerbs[w] &&
		!consumptionVerbs[w] && !discourseVerbWord(w) &&
		accessVerbLemma(w) == ""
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
		// A conditional/subordinate clause subject
		// ("if the underlying cause is fixed, reject
		// …") is prose, not an NP label.
		switch subject[0].lower {
		case "if", "when", "while", "unless",
			"because", "although", "whenever":
			continue
		}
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
			statusDigitRoom(subject, complement) ||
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

// linkingVerbWord reports whether w is a linking
// verb carrying a complement value: copula or
// seem/look/feel/stay/remain/become/turn/get/sound/
// appear/grow/prove/go/come in any inflected form.
// The class is grammatical; the complement identity
// does not matter (fix round 35, P1-1BF).
func linkingVerbWord(w string) bool {
	if copulaWords[w] {
		return true
	}
	switch w {
	case "seem", "seems", "seemed", "look", "looks",
		"looked", "feel", "feels", "felt", "stay",
		"stays", "stayed", "remain", "remains",
		"remained", "become", "becomes", "became",
		"turn", "turns", "turned", "turning", "get",
		"gets", "got", "sound", "sounds", "sounded",
		"appear", "appears", "appeared", "grow",
		"grows", "grew", "prove", "proves", "proved",
		"go", "goes", "went", "come", "comes", "came",
		// Any linking verb form carries the same
		// complement (fix round 36, P1-1BG):
		// taste/smell/stand/sit/end/wind/render/
		// lie/begin/tend/happen/continue/rest/wait.
		"taste", "tastes", "tasted", "tasting",
		"smell", "smells", "smelled", "smelling",
		"stand", "stands", "stood", "standing",
		"sit", "sits", "sat", "sitting",
		"end", "ends", "ended", "ending",
		"wind", "winds", "wound", "winding",
		"render", "renders", "rendered", "rendering",
		"lie", "lies", "lay", "lying",
		"begin", "begins", "began", "beginning",
		"tend", "tends", "tended",
		"happen", "happens", "happened",
		"continue", "continues", "continued",
		"rest", "rests", "rested",
		"wait", "waits", "waited",
		"becoming", "seeming", "looking", "feeling",
		"staying", "remaining", "getting", "sounding",
		"appearing", "growing", "proving", "going",
		"coming", "tending", "happening",
		"continuing", "resting", "waiting":
		return true
	}
	return false
}

// linkingChainLength returns the length of a linking
// verb chain at the start of words (fix round 36,
// P1-1BG): modal/perfect copula ("will be", "has
// been"), modal/perfect become ("will/has become"),
// linking verb + to be ("seems/began/proves to be"),
// linking verb + like/up ("smells like", "ends up"),
// is/was turning, or any single linking verb form.
// The chain identity does not matter; an unknown
// head + chain + any complement refuses, and a chain
// + bare value is a carried value beside a label.
func linkingChainLength(words []scanToken) int {
	n := 0
	sawVerb := false
	for n < len(words) {
		w := words[n].lower
		switch w {
		case "will", "would", "can", "could", "may",
			"might", "must", "shall", "should",
			"has", "have", "had":
			n++
			continue
		case "to":
			if n+1 < len(words) &&
				(words[n+1].lower == "be" ||
					words[n+1].lower == "become") {
				n += 2
				sawVerb = true
				continue
			}
			return 0
		case "like", "up":
			if sawVerb {
				n++
				continue
			}
			return 0
		}
		if copulaWords[w] || linkingVerbWord(w) {
			n++
			sawVerb = true
			continue
		}
		if (adverbWords[w] || intensifierWord(w)) &&
			n+1 < len(words) &&
			(copulaWords[words[n+1].lower] ||
				linkingVerbWord(words[n+1].lower)) {
			n++
			continue
		}
		break
	}
	if !sawVerb {
		return 0
	}
	return n
}

// predicateSlotWord reports whether w is a predicate
// adjective slot that takes an infinitive known-verb
// clause ("ready/happy/afraid/content to drink/help")
// rather than a bare material/colour value head
// ("golden/shiny to drink" refuses).
func predicateSlotWord(w string) bool {
	switch w {
	case "ready", "happy", "glad", "proud", "brave",
		"kind", "calm", "safe", "afraid", "content",
		"willing", "able", "free", "bound", "set",
		"slow", "quick", "eager", "keen", "sorry",
		"sure", "certain", "likely", "unlikely":
		return true
	}
	return false
}

// linkingComplementRoom reports whether a complement
// after an unknown head + linking chain keeps
// ordinary room: known-label complement, favourite
// + known noun ("my favourite animal", not "my
// favourite golden"), predicate slot + infinitive
// known verb ("ready to drink"), intended/meant +
// prep + determiner known object ("intended for the
// flowers", not "meant for sunshine"), an
// interrogative clause, or a determiner known-noun
// NP with a clause tail ("the reason I wake").
func linkingComplementRoom(complement []scanToken) bool {
	if len(complement) == 0 {
		return true
	}
	if knownLabelComplementRoom(complement) {
		return true
	}
	head := complement[len(complement)-1].lower
	for i, t := range complement {
		if (t.lower == "favourite" ||
			t.lower == "favorite") &&
			i+1 < len(complement) {
			favHead := complement[i+1].lower
			if (knownNounWord(favHead) ||
				isInnocentValueWord(favHead) ||
				isAccessObjectWord(favHead) ||
				placeValueWord(favHead)) &&
				!bareAdjectiveValueWord(favHead) {
				return true
			}
			// Splice residue on a known favourite
			// head ("my favourite wordsunshine" from
			// a field join) keeps the room; a bare
			// unknown favourite value ("my favourite
			// sunshine/golden") does not.
			for i := 4; i < len(favHead)-2; i++ {
				if knownNounWord(favHead[:i]) &&
					(!knownContentWord(favHead[i:]) && !descriptiveCompanyWord(favHead[i:])) {
					return true
				}
			}
		}
	}
	if len(complement) >= 3 &&
		predicateSlotWord(complement[0].lower) &&
		complement[1].lower == "to" &&
		(purposeVerbKnownOrdinary(complement[2].lower) ||
			consumptionVerbs[complement[2].lower] ||
			innocentPronounVerbs[complement[2].lower]) {
		return true
	}
	switch complement[0].lower {
	case "intended", "designed", "meant", "used":
		if len(complement) >= 4 &&
			functionWords[complement[1].lower] &&
			determiners[complement[2].lower] &&
			(knownNounWord(head) ||
				isAccessObjectWord(head) ||
				isAccessContextWord(head) ||
				placeValueWord(head)) {
			return true
		}
	}
	switch complement[0].lower {
	case "what", "which", "who", "whom", "whose",
		"where", "when", "why", "how":
		return true // cleft/interrogative, judged there
	}
	// Innocent two-word phrase complement ("green
	// tea", "morning coffee") is a preference fact,
	// unlike a single known noun ("is coffee") or a
	// colour/material value ("is baby blue/golden
	// for tea").
	if len(complement) == 2 &&
		!numberWords[complement[0].lower] &&
		!hasDigit(complement[0].text) &&
		!functionWords[complement[0].lower] &&
		!determiners[complement[0].lower] &&
		(descriptiveCompanyWord(complement[0].lower) ||
			colourWord(complement[0].lower) ||
			knownNounWord(complement[0].lower) ||
			temporalCompanyWord(complement[0].lower)) &&
		(isInnocentValueWord(head) ||
			knownNounWord(head)) &&
		!bareAdjectiveValueWord(head) &&
		!unknownContentToken(complement[0]) &&
		!unknownContentToken(complement[1]) {
		return true
	}
	// Complement NP with its own copula clause is a
	// subject continuation, not a complement value
	// ("the tail end piece is beautiful": chain
	// verb "end" is the subject noun there).
	for i := 1; i < len(complement); i++ {
		if copulaWords[complement[i].lower] &&
			(knownNounWord(complement[0].lower) ||
				genericLabelHeads[complement[0].lower] ||
				placeValueWord(complement[0].lower)) {
			return true
		}
	}
	if len(complement) >= 4 &&
		determiners[complement[0].lower] &&
		(knownNounWord(complement[1].lower) ||
			isAccessObjectWord(complement[1].lower) ||
			placeValueWord(complement[1].lower)) &&
		!bareAdjectiveValueWord(complement[1].lower) {
		for _, t := range complement[2:] {
			if pronouns[t.lower] ||
				knownClauseVerbWord(t.lower) ||
				consumptionVerbs[t.lower] {
				return true
			}
		}
	}
	return false
}

// unknownHeadChainRefuses: unknown head (or unknown
// modifier before a known head) + any linking verb
// chain + any complement refuses (fix round 36,
// P1-1BG). Known heads, proper names and the narrow
// complement room above keep their innocents.
func unknownHeadChainRefuses(words []scanToken) bool {
	words = stripDiscourseLead(words)
	for s := 1; s <= 3 && s+1 < len(words); s++ {
		subject := words[:s]
		n := linkingChainLength(words[s:])
		if n == 0 || s+n >= len(words) {
			continue
		}
		subjectOK := true
		for i, t := range subject {
			w := t.lower
			if i == 0 && determiners[w] {
				continue
			}
			if pronouns[w] || functionWords[w] ||
				copulaWords[w] || modalAuxWords[w] ||
				connectorWords[w] || determiners[w] ||
				hasDigit(t.text) {
				subjectOK = false
			}
		}
		if !subjectOK {
			continue
		}
		if len(subject) == 1 &&
			(pronouns[subject[0].lower] ||
				determiners[subject[0].lower]) {
			continue
		}
		if subjectInnocent(subject) ||
			knownHeadSubject(subject) {
			continue
		}
		head := subject[len(subject)-1]
		if isCapitalised(head.text) &&
			!unknownParticipleWord(head.lower) {
			continue
		}
		unknownHead := unknownContentToken(head)
		unknownModifier := false
		for _, t := range subject[:len(subject)-1] {
			if unknownContentToken(t) &&
				!determiners[t.lower] {
				unknownModifier = true
			}
		}
		if !unknownHead && !unknownModifier {
			continue
		}
		// Known credential-label subject with known
		// modifiers keeps descriptive room ("my
		// password hint will be shiny").
		labelSubject := false
		for _, t := range subject {
			if isLabelNounWord(t.lower) {
				labelSubject = true
			}
		}
		if labelSubject && knownContentWord(head.lower) {
			labelRoom := true
			for _, t := range subject[:len(subject)-1] {
				if determiners[t.lower] ||
					knownModifierWord(t.lower) ||
					descriptiveCompanyWord(t.lower) ||
					isLabelNounWord(t.lower) {
					continue
				}
				labelRoom = false
			}
			if labelRoom {
				continue
			}
		}
		// Participle/superlative modifier before a
		// known head is an ordinary NP; an unknown
		// head itself keeps no room.
		if !unknownHead && unknownModifier {
			modifierShape := true
			for _, t := range subject[:len(subject)-1] {
				if determiners[t.lower] ||
					knownModifierWord(t.lower) ||
					descriptiveCompanyWord(t.lower) ||
					hasSuffix(t.lower, "ing") ||
					hasSuffix(t.lower, "ed") ||
					hasSuffix(t.lower, "most") ||
					hasSuffix(t.lower, "est") {
					continue
				}
				modifierShape = false
			}
			if modifierShape {
				continue
			}
		}
		complement := words[s+n:]
		if linkingComplementRoom(complement) {
			continue
		}
		// Go/come ambient particle/prep clause
		// ("sunshine comes up / through the
		// window") is prose; a bare value / bare
		// place complement ("comes in town / at
		// home / coffee / a teacher") refuses.
		chain := words[s : s+n]
		if len(chain) == 1 {
			switch chain[0].lower {
			case "go", "goes", "went", "come",
				"comes", "came":
				switch complement[0].lower {
				case "up", "down", "out", "off",
					"away", "back", "inside",
					"through", "over", "under":
					if len(complement) == 1 ||
						(len(complement) >= 3 &&
							determiners[complement[1].lower]) {
						continue
					}
				case "in":
					if len(complement) == 1 {
						continue
					}
				}
			}
		}
		return true
	}
	return false
}

// unknownHeadLinkingRefuses: descriptive copula
// room needs a known head (fix round 35, P1-1BF).
// An NP subject with an unknown head (or an unknown
// modifier before a known head) + any linking verb
// + any complement value refuses — descriptive/
// material/colour/basic adjective, known or unknown
// noun, determiner NP, digit, status participle or
// short prep phrase ("zorblax is/was/seems/looks/
// feels/stays/remains/becomes/turns/gets golden/
// steel/coffee", "the/my zorblax is shiny", "zorblax
// is a teacher/at home"). A known head keeps its
// descriptive room ("badge is shiny", "the gate is
// steel", "the sky is clear", "the soup is hot"),
// as do pronoun/demonstrative subjects, proper-name
// subjects ("Alice is happy"), abstract/innocent
// heads ("hope is strong", "coffee is hot"),
// favourite/innocent fact heads, known gerund
// activity subjects, a known-label complement
// ("zorblax is my name"), and an adjective +
// infinitive known-verb clause ("sunshine/coffee
// is ready to drink", "she is happy to help").
func unknownHeadLinkingRefuses(words []scanToken) bool {
	words = stripDiscourseLead(words)
	if len(words) < 3 {
		return false
	}
verbLoop:
	for c := 1; c+1 < len(words); c++ {
		if !linkingVerbWord(words[c].lower) {
			continue
		}
		subject := words[:c]
		complement := words[c+1:]
		// Subject must be an NP: optional
		// determiner, then content tokens, no
		// clause grammar of its own.
		subjectOK := true
		for i, t := range subject {
			w := t.lower
			if i == 0 && determiners[w] {
				continue
			}
			if pronouns[w] || functionWords[w] ||
				copulaWords[w] || modalAuxWords[w] ||
				connectorWords[w] || determiners[w] ||
				hasDigit(t.text) {
				subjectOK = false
			}
		}
		if !subjectOK || len(subject) == 0 {
			continue
		}
		if len(subject) == 1 &&
			(pronouns[subject[0].lower] ||
				determiners[subject[0].lower]) {
			continue
		}
		// Known-head / innocent room.
		if subjectInnocent(subject) ||
			knownHeadSubject(subject) ||
			knownLabelComplementRoom(complement) {
			continue
		}
		head := subject[len(subject)-1]
		// A known credential-label head with known
		// modifiers keeps descriptive room ("my
		// password hint is shiny"); an unknown
		// modifier before it is an unknown compound.
		labelSubject := isLabelNounWord(head.lower)
		for _, t := range subject {
			if isLabelNounWord(t.lower) {
				labelSubject = true
			}
		}
		if labelSubject && knownContentWord(head.lower) {
			labelRoom := true
			for _, t := range subject[:len(subject)-1] {
				if determiners[t.lower] ||
					knownModifierWord(t.lower) ||
					descriptiveCompanyWord(t.lower) ||
					isLabelNounWord(t.lower) {
					continue
				}
				labelRoom = false
			}
			if labelRoom {
				continue
			}
		}
		// Proper-name subject describes freely.
		if isCapitalised(head.text) &&
			!unknownParticipleWord(head.lower) {
			// A capitalised unknown modifier before
			// a lowercase unknown head is still an
			// unknown compound; a capitalised head
			// itself is a name.
			continue
		}
		unknownHead := unknownContentToken(head)
		unknownModifier := false
		for _, t := range subject[:len(subject)-1] {
			if unknownContentToken(t) &&
				!determiners[t.lower] {
				unknownModifier = true
			}
		}
		if !unknownHead && !unknownModifier {
			continue // known/abstract/descriptive head
		}
		// A participle/superlative modifier before a
		// known head is an ordinary NP ("departing
		// words are warm", "the concluding piece is
		// coffee", "the backmost bit is beautiful");
		// an unknown head itself keeps no room.
		if !unknownHead && unknownModifier {
			modifierShape := true
			for _, t := range subject[:len(subject)-1] {
				if determiners[t.lower] ||
					knownModifierWord(t.lower) ||
					descriptiveCompanyWord(t.lower) ||
					hasSuffix(t.lower, "ing") ||
					hasSuffix(t.lower, "ed") ||
					hasSuffix(t.lower, "most") ||
					hasSuffix(t.lower, "est") {
					continue
				}
				modifierShape = false
			}
			if modifierShape {
				continue
			}
		}
		// Known gerund activity subject ("reading
		// is fun") is ordinary prose; an unknown
		// gerund head is a label verb.
		if hasSuffix(head.lower, "ing") &&
			!unknownHead {
			continue
		}
		// Skip complement adverbs ("is now shiny").
		for len(complement) > 1 &&
			(adverbWords[complement[0].lower] ||
				complement[0].lower == "now" ||
				complement[0].lower == "currently" ||
				complement[0].lower == "still" ||
				complement[0].lower == "very" ||
				complement[0].lower == "really") {
			complement = complement[1:]
		}
		if len(complement) == 0 {
			continue
		}
		// Ordinary complement room is narrow (fix
		// round 36, P1-1BG): favourite + known noun,
		// predicate slot + infinitive known verb, and
		// intended + prep + determiner known object
		// keep theirs (linkingComplementRoom); a
		// comparative/subordinate tail keeps its room
		// only under a known subject head ("pass
		// phrases are safer than passwords", "the
		// ledger stays quiet unless …"). Duration,
		// benefactive for, adjective + prep/and tails
		// and meant-for-unknown-object complements
		// under an unknown head refuse ("five
		// minutes", "for lunch", "golden for lunch /
		// in town / and shiny / when the train
		// leaves", "meant for sunshine").
		if linkingComplementRoom(complement) {
			continue verbLoop
		}
		if !unknownHead {
			for _, t := range complement {
				switch t.lower {
				case "than", "unless", "when",
					"while", "because":
					continue verbLoop
				}
			}
		}
		// Go/come carry a descriptive complement
		// only ("zorblax goes golden"); a particle/
		// prep clause is ambient prose ("sunshine
		// comes up/in/through the window").
		switch words[c].lower {
		case "go", "goes", "went", "come", "comes",
			"came":
			// Ambient particle/prep clause allows;
			// bare value, determiner NP and bare
			// place complements refuse ("comes
			// coffee / a teacher / in town / blue
			// tiger" — fix round 36).
			ambient := false
			switch complement[0].lower {
			case "up", "down", "out", "off", "away",
				"back", "inside", "through", "over",
				"under":
				ambient = len(complement) == 1 ||
					(len(complement) >= 3 &&
						determiners[complement[1].lower])
			case "in":
				ambient = len(complement) == 1
			}
			if ambient {
				continue verbLoop
			}
		}
		// Adjective + infinitive known-verb clause
		// is ordinary prose ("ready to drink",
		// "happy to help"); an unknown infinitive
		// verb is the carrier shape, judged there
		// and refused here as a complement value.
		for i, t := range complement {
			if t.lower == "to" && i+1 < len(complement) {
				if i == 1 &&
					predicateSlotWord(complement[0].lower) &&
					(purposeVerbKnownOrdinary(
						complement[i+1].lower) ||
						consumptionVerbs[complement[i+1].lower] ||
						innocentPronounVerbs[complement[i+1].lower]) {
					continue verbLoop
				}
				return true
			}
		}
		// Complement clause starting with its own
		// subject pronoun / interrogative is prose
		// or a cleft, judged by those layers; a
		// pronoun inside a value tail ("golden when
		// I wake") does not exempt the value.
		switch complement[0].lower {
		case "i", "you", "he", "she", "we", "they",
			"what", "which", "who", "how", "where",
			"when", "why":
			continue verbLoop
		}
		// Any complement value refuses: descriptive/
		// material/colour/basic adjective phrase,
		// bare known/unknown noun phrase, determiner
		// NP, digit, status participle, or short
		// prep phrase. A long complement with clause
		// grammar of its own is prose.
		if len(complement) <= 4 {
			return true
		}
		// A long complement headed by a bare value
		// refuses whatever clause tail follows
		// ("golden when/unless/while the train
		// leaves", "golden and shiny and warm and
		// bright" — fix round 36).
		if valuePrefixShape(complement[:1]) ||
			(len(complement) >= 2 &&
				valuePrefixShape(complement[:2])) ||
			(len(complement) >= 3 &&
				valuePrefixShape(complement[:3])) {
			return true
		}
		// Longer complement: refuse only when every
		// token is descriptive/grammar/known company
		// around a value head, with no known clause
		// verb.
		clause := false
		for _, t := range complement {
			if knownClauseVerbWord(t.lower) &&
				!linkingVerbWord(t.lower) {
				clause = true
			}
		}
		if !clause {
			return true
		}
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
		publicDigitComplement(label, value) ||
		statusDigitRoom(label, value) {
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
	// Ordinary clause: a known verb with a
	// determiner + concrete-noun object and only
	// known destination/locative company after it
	// ("I take the bus to work/home", "I take the
	// train to work" — fix round 33, P2) is prose,
	// not a pronoun presenting a bare value. An
	// unknown object head ("I take the sunshine
	// home") keeps the refusal.
	if (knownClauseVerbWord(verb) ||
		purposeVerbKnownOrdinary(verb) ||
		accessVerbLemma(verb) != "") &&
		len(rest) >= 2 && determiners[rest[0].lower] &&
		concreteNounWord(rest[1].lower) {
		tailOK := true
		for _, t := range rest[2:] {
			if unknownContentToken(t) || hasDigit(t.text) {
				tailOK = false
			}
		}
		if tailOK {
			return false
		}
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
// I can sleep", "sunshine once I wake"), not a
// presented value. An unknown verb head is the
// credential-use shape. Inflected forms judge by
// their stem ("sleeping/walking/helps/keeps").
func purposeVerbKnownOrdinary(w string) bool {
	known := func(x string) bool {
		if consumptionVerbs[x] || innocentPronounVerbs[x] ||
			innocentTransitiveVerbs[x] ||
			discourseVerbWord(x) || abstractWords[x] ||
			entryInnocentWords[x] ||
			ambientSubjectWords[x] || kinSubjectWords[x] ||
			roleWords[x] || concreteNounWord(x) {
			return true
		}
		switch x {
		case "visit", "travel", "return", "meet",
			"call", "talk", "listen", "clean", "wash",
			"sell", "pay", "send", "receive", "finish",
			"open", "close", "move", "change", "try",
			"wake", "walk", "relax", "fit", "run",
			"sit", "stand", "come", "go", "stay",
			"keep", "feel", "look", "seem", "help",
			"let", "enable", "allow", "give", "take",
			"get", "bring", "hold", "leave", "start",
			"end", "fall", "rise", "grow", "show",
			"turn", "fill", "lack", "arrive", "renew",
			"expire":
			return true
		}
		return false
	}
	if known(w) {
		return true
	}
	for _, suf := range []string{"ing", "ed", "es", "s"} {
		if !hasSuffix(w, suf) || len(w) <= len(suf)+2 {
			continue
		}
		stem := w[:len(w)-len(suf)]
		cands := []string{stem, stem + "e"}
		if len(stem) > 2 &&
			stem[len(stem)-1] == stem[len(stem)-2] {
			cands = append(cands, stem[:len(stem)-1])
		}
		for _, cand := range cands {
			if known(cand) {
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
// "I bought a ticket to Dhaka" allows). A gerund
// activity subject ("sleeping early", "walking
// daily", "drinking tea") is a clause subject, not
// a bare value (fix round 31, P2); a gerund with an
// unknown object ("zorblaxing sunshine") still
// presents its value.
func purposeValuePhrase(words []scanToken) bool {
	for len(words) > 1 &&
		grammarTailWord(words[len(words)-1].lower) &&
		!adjectiveValueTail(words) {
		words = words[:len(words)-1]
	}
	if len(words) == 0 {
		return false
	}
	// A bare adjective/colour value heading a
	// carrier shape ("in the wake of golden I
	// zorblax", "golden is ready to zorblax"); a
	// lone participle ("Proposed by …") is a
	// passive clause subject, not a value.
	if bareAdjectivePhraseValue(words) &&
		!(len(words) == 1 &&
			(hasSuffix(words[0].lower, "ed") ||
				hasSuffix(words[0].lower, "ing")) &&
			!descriptiveComplementWords[words[0].lower] &&
			!materialAdjectiveWord(words[0].lower) &&
			!colourWord(words[0].lower)) {
		return true
	}
	if accessVerbLemma(words[0].lower) != "" ||
		discourseVerbWord(words[0].lower) {
		return false // entry/discourse instruction prose
	}
	if subjectInnocent(words) || knownHeadSubject(words) {
		return false // known-head fact subject
	}
	// A quantifier/grammar-only side is a clause
	// subject, not a value ("all it takes …",
	// "all I lack …").
	quantifierOnly := true
	for _, t := range words {
		switch t.lower {
		case "all", "any", "some", "each", "every",
			"both", "neither", "either", "none",
			"one", "thing", "way":
			continue
		}
		if determiners[t.lower] || pronouns[t.lower] {
			continue
		}
		quantifierOnly = false
	}
	if quantifierOnly {
		return false
	}
	if hasSuffix(words[0].lower, "ing") {
		activity := true
		for _, t := range words[1:] {
			if isInnocentValueWord(t.lower) ||
				descriptiveCompanyWord(t.lower) ||
				adverbWords[t.lower] ||
				connectiveCompanyWord(t.lower) ||
				determiners[t.lower] {
				continue
			}
			activity = false
		}
		if activity {
			return false
		}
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
		// A known clause verb counts even when it
		// is also status/predicate company ("the
		// train arrives at 7" — fix round 33, P2).
		if i > 0 && knownClauseVerbWord(w) {
			return false
		}
		if (hasSuffix(w, "s") || hasSuffix(w, "ed")) &&
			!descriptiveCompanyWord(w) &&
			!isInnocentValueWord(w) && i > 0 {
			return false
		}
	}
	return fragmentBareValue(words)
}

// knownNounWord reports whether w is known ordinary
// noun vocabulary: a prep/determiner phrase headed
// by it is a location/benefactive NP ("in room
// 201", "for the flowers", "through the side
// door"), not a label verb clause. An unknown noun
// in that position ("for the zorblax") is the
// label.
func knownNounWord(w string) bool {
	if isInnocentValueWord(w) || ambientSubjectWords[w] ||
		isAccessObjectWord(w) || isAccessContextWord(w) ||
		genericLabelHeads[w] || ambientObjectVI[w] ||
		abstractObjectVI[w] || numberWords[w] ||
		adverbWords[w] {
		return true
	}
	return concreteNounWord(w)
}

// concreteNounWord reports whether w is a concrete
// ordinary noun (place/object/time), not an abstract
// or label noun ("version/password/code" are not
// verbs in purpose position; "shopping" stems to a
// concrete noun).
func concreteNounWord(w string) bool {
	switch w {
	case "flower", "flowers", "garden", "window",
		"cup", "table", "chair", "children", "kids",
		"home", "house", "kitchen", "bedroom",
		"bathroom", "office", "school", "meeting",
		"entrance", "drawer", "back", "front",
		"side", "top", "bottom", "left", "right",
		"day", "week", "month", "year", "time",
		"morning", "evening", "night", "room",
		"door", "gate", "card", "phone", "book",
		"bag", "box",
		// Ordinary place/business nouns are known
		// heads ("the shop/store/market is open 9"
		// — fix round 32, P2).
		"soup", "stretch", "leg", "ticket", "meal",
		"fibre", "fiber", "application", "carrier",
		"cession", "clearance", "entry", "giveaway",
		"handover", "hybrid", "pyramid", "sacrifice",
		"orchid", "river", "ledger", "bequest",
		"consignment", "delivery", "disbursement",
		"endpoint", "exit", "form", "ingredient",
		"bill", "bit", "text", "presentation",
		"proposal", "relinquishment", "tribute",
		"valediction", "tip", "beep", "buzz",
		"output", "message", "signal", "tone",
		"panel", "page", "validity", "policy",
		"phrases", "passphrases", "backup", "photo",
		"dress", "notification", "speech", "song",
		"wallet", "device", "adieu", "swan", "line",
		"cause", "count", "pattern", "source",
		"provenance", "occurrence", "refs", "hint",
		"keystone", "coldcard", "tangem", "yubico",
		"ngrave", "seedsigner", "animal", "city",
		"neighbour", "neighbor", "event",
		"university", "clerk", "breakfast",
		"shop", "store", "market", "restaurant",
		"cafe", "bank", "hospital", "station",
		"airport", "hotel", "library", "park",
		"bakery", "pharmacy", "checklist", "journal",
		// Ordinary transport nouns are known heads
		// ("the train leaves at 7", "I take the bus
		// to work" — fix round 33, P2).
		"floor", "ceiling", "roof", "wall", "tower",
		"moon", "sun", "star", "movie", "film", "sky",
		"stairs", "bridge", "building", "street", "road",
		"sea", "ocean", "mountain", "town", "village",
		"forest", "field", "island", "beach", "desert",
		"valley", "cliff", "cave", "lake", "pond",
		"stream", "hallway", "balcony", "terrace",
		"porch", "attic", "basement", "garage", "shed",
		"barn", "castle", "temple", "church", "mosque",
		"palace", "cottage", "cabin", "apartment",
		"flat", "studio", "theatre", "theater", "cinema",
		"museum", "gallery", "stadium", "gym", "pool",
		"playground", "classroom", "laboratory",
		"factory", "warehouse", "harbour", "harbor",
		"port", "shirt", "clothes", "clothing", "hat",
		"coat", "jacket", "trousers", "pants", "skirt",
		"shoes", "shoe", "socks", "gloves", "scarf",
		"tie", "suit", "uniform", "bed", "sofa",
		"couch", "lamp", "mirror", "clock", "watch",
		"train", "bus", "tram", "ferry", "car",
		"bike", "bicycle", "boat", "ship", "plane",
		"flight", "taxi", "van", "truck",
		"moment", "instant",
		"second", "minute", "end", "way", "case",
		"word", "words":
		return true
	}
	return false
}

// knownNounPhrase reports whether a final phrase is
// an ordinary NP/clause remainder: a known noun
// head with only known/descriptive/grammar company
// ("room 201", "knight drinks", "gate is mother",
// "back of the card"), or a determiner NP with a
// known head ("the flowers", "my garden", "the
// side door").
func knownNounPhrase(phrase []scanToken) bool {
	if len(phrase) == 0 {
		return false
	}
	knownCompany := func(w string) bool {
		switch w {
		case "fact", "facts", "note", "notes",
			"memory", "preference", "preferences",
			"style", "details", "detail", "title",
			"description", "status", "type",
			"preview", "content", "rule", "finding":
			return true
		}
		return determiners[w] || functionWords[w] ||
			copulaWords[w] || pronouns[w] ||
			connectiveCompanyWord(w) ||
			descriptiveCompanyWord(w) ||
			isInnocentValueWord(w) ||
			knownNounWord(w) ||
			purposeVerbKnownOrdinary(w) ||
			hasDigit(w)
	}
	// Clause remainder: subject NP (at most one
	// unknown content token, meta/descriptive
	// company aside) + copula/known verb + known
	// remainder ("deploy-notes was recorded …",
	// "deploy-notes comes up", "preview … content
	// is in the memory file", "knight drinks"). A
	// label+value subject ("zorblax sunshine
	// comes") has two unknown tokens and keeps no
	// room; a bare unknown complement after the
	// copula ("zorblax is sunshine") is the value.
	for v := 1; v < len(phrase) && v <= 5; v++ {
		w := phrase[v].lower
		isCopula := copulaWords[w]
		if !isCopula && !purposeVerbKnownOrdinary(w) {
			continue
		}
		unknownSubject := 0
		subjectOK := true
		for _, t := range phrase[:v] {
			if knownCompany(t.lower) ||
				descriptiveCompanyWord(t.lower) {
				continue
			}
			if hasDigit(t.text) ||
				functionWords[t.lower] {
				subjectOK = false
				break
			}
			unknownSubject++
		}
		if !subjectOK || unknownSubject > 1 {
			continue
		}
		rest := phrase[v+1:]
		if isCopula && len(rest) > 0 {
			head := rest[0].lower
			if !descriptiveCompanyWord(head) &&
				!descriptiveComplementWords[head] &&
				!predicateWords[head] &&
				!functionWords[head] &&
				!determiners[head] &&
				!knownNounWord(head) &&
				!adverbWords[head] {
				continue // bare value complement
			}
		}
		unknownRest := 0
		restOK := true
		proseTail := false
		for _, t := range rest {
			if functionWords[t.lower] ||
				pronouns[t.lower] ||
				copulaWords[t.lower] ||
				connectiveCompanyWord(t.lower) {
				proseTail = true
			}
			if knownCompany(t.lower) ||
				descriptiveCompanyWord(t.lower) ||
				t.lower == "up" || t.lower == "down" ||
				t.lower == "out" || t.lower == "off" {
				continue
			}
			if hasDigit(t.text) {
				continue
			}
			unknownRest++
		}
		// A long prose tail after a copula/
		// participle head ("was recorded … in at
		// least 2 distinct sessions, so it is a
		// repeated pattern") is ordinary prose,
		// however many unknown nouns it carries;
		// a short unknown remainder is judged by
		// count.
		if unknownRest > 2 && !proseTail {
			restOK = false
		}
		if restOK {
			return true
		}
	}
	if determiners[phrase[0].lower] {
		if !knownNounWord(phrase[len(phrase)-1].lower) {
			return false
		}
		for _, t := range phrase {
			if !knownCompany(t.lower) {
				return false
			}
		}
		return true
	}
	if len(phrase) >= 2 &&
		purposeVerbKnownOrdinary(phrase[1].lower) &&
		!hasDigit(phrase[0].text) {
		// Subject noun + known verb is a relative
		// clause remainder ("what a knight
		// drinks", "what a baker eats"), whatever
		// the subject noun.
		for _, t := range phrase[2:] {
			if !knownCompany(t.lower) {
				return false
			}
		}
		return true
	}
	if !knownNounWord(phrase[0].lower) {
		return false
	}
	for _, t := range phrase[1:] {
		if !knownCompany(t.lower) {
			return false
		}
	}
	return true
}

// purposeVerbPhraseRefuses judges the final phrase
// of a purpose/subordinate clause. In verb position
// (after a pronoun subject, infinitive to, or an
// enablement verb) an unknown verb head refuses
// whatever object follows ("after I zorblax it").
// After for, a bare unknown noun/gerund is the
// label ("for zorblax/zorblaxing/blue tiger") but a
// determiner NP with a known head is benefactive
// prose ("for the flowers/my garden"). A prep NP
// with a known head is location prose ("in room
// 201"); an unknown head there is the label ("in
// zorblax"). A known ordinary verb, descriptive
// head, or capitalised destination allows.
func purposeVerbPhraseRefuses(verbPhrase []scanToken,
	verbPosition, forCarrier bool) bool {
	for len(verbPhrase) > 1 {
		last := verbPhrase[len(verbPhrase)-1].lower
		if functionWords[last] || grammarTailWord(last) {
			verbPhrase = verbPhrase[:len(verbPhrase)-1]
			continue
		}
		switch last {
		case "up", "down", "out", "off", "away", "back":
			verbPhrase = verbPhrase[:len(verbPhrase)-1]
			continue
		}
		break
	}
	if len(verbPhrase) < 1 {
		return false
	}
	head := verbPhrase[0]
	// get/be + participle: judge the participle.
	if (head.lower == "get" || head.lower == "be" ||
		head.lower == "getting" || head.lower == "being") &&
		len(verbPhrase) > 1 {
		head = verbPhrase[1]
		verbPhrase = verbPhrase[1:]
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
	if !verbPosition && knownNounPhrase(verbPhrase) {
		return false
	}
	// Descriptive head with only company after it
	// states no use ("for shiny/steel"); a
	// descriptive modifier before an unknown noun
	// is a value phrase ("for blue tiger").
	if (descriptiveCompanyWord(head.lower) ||
		descriptiveComplementWords[head.lower]) &&
		!(verbPosition && unknownParticipleWord(head.lower)) {
		for _, t := range verbPhrase[1:] {
			if descriptiveCompanyWord(t.lower) ||
				grammarTailWord(t.lower) ||
				knownNounWord(t.lower) {
				continue
			}
			return true
		}
		return false
	}
	if !isValueLike(head) && !hasDigit(head.text) {
		return false
	}
	if hasDigit(head.text) && !verbPosition &&
		!forCarrier {
		// Date-shaped digit after a prep is a
		// time statement ("in 2028"); a bare
		// digit value after for/to refuses.
		if len(head.text) == 4 &&
			digitsOnly(head.text) == head.text &&
			head.text >= "1900" && head.text <= "2099" {
			return false
		}
	}
	return true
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
	// Any prepositional phrase containing the value
	// is carrier company (fix rounds 33-34, P1-1BD/
	// P1-1BE): "at the back/front/side/top/bottom/
	// heart/wake/cost/start/end of sunshine", "for
	// the love of sunshine", "in keeping with the
	// sunshine", "facing/following/concerning/
	// regarding/respecting/supposing/pending the
	// sunshine", "given/like/bar sunshine", "away
	// from (the/my) sunshine" — a prep-carrier
	// prefix (grammar/known company, with a carrier
	// noun allowed before its preposition whatever
	// verb class it also belongs to: "wake/cost/
	// start/end/love/keeping of/with", or a gerund
	// carrier head) before a determiner value
	// phrase at the end. A known innocent object
	// ("given coffee", "at the back of the house",
	// "away from home") is no value suffix and
	// keeps its room.
	for k := 1; k < len(words); k++ {
		suffix := words[k:]
		if len(suffix) > 4 {
			continue
		}
		value := suffix
		if determiners[value[0].lower] {
			value = value[1:]
		}
		if len(value) == 0 || len(value) > 3 ||
			isCapitalised(value[len(value)-1].text) {
			continue
		}
		// Value suffix: an unknown-head phrase, or a
		// bare adjective/colour value ("in the wake
		// of golden / the golden / sky blue"), not
		// an ordinary determiner NP ("the
		// deterministic mistake", "the same
		// finding").
		valueOK := bareAdjectivePhraseValue(suffix)
		// A digit value inside a complex-preposition
		// phrase is still the value ("in the wake
		// of / at the hands of / in keeping with /
		// like / given 4821 I zorblax" — fix round
		// 36, P1-1BG); a known-verb clause after it
		// ("at the start of 2026 I travel") allows
		// through the final-phrase judgement.
		if len(value) == 1 && hasDigit(value[0].text) {
			valueOK = true
		}
		// An adverb suffix is activity company, not
		// a value ("eating slowly …" — fix round
		// 35, P2).
		if len(value) == 1 &&
			(adverbWords[value[0].lower] ||
				hasSuffix(value[0].lower, "ly")) &&
			!bareAdjectivePhraseValue(suffix) {
			valueOK = false
		}
		if len(words[:k]) == 1 && len(value) == 1 &&
			hasSuffix(words[0].lower, "ing") &&
			purposeVerbKnownOrdinary(words[0].lower) &&
			hasSuffix(value[0].lower, "ly") {
			valueOK = false // "eating slowly …"
		} else if !valueOK &&
			unknownContentToken(value[len(value)-1]) {
			valueOK = true
			for _, t := range value {
				if unknownContentToken(t) ||
					descriptiveCompanyWord(t.lower) ||
					colourWord(t.lower) {
					continue
				}
				valueOK = false
			}
		}
		if !valueOK {
			continue
		}
		prefix := words[:k]
		if len(prefix) > 5 {
			continue // a prep phrase, not long prose
		}
		// A discourse verb prefix is an imperative
		// instruction ("Summarise tool results in a
		// few Bengali lines"), not a preposition.
		// A gerund carrier head ("facing the
		// sunshine") is prep company, but a gerund
		// subject + finite verb ("Applying deletes
		// it …") is a main clause, not a carrier
		// phrase containing a value.
		gerundCarrier := len(prefix) == 1 &&
			(hasSuffix(prefix[0].lower, "ing") ||
				hasSuffix(prefix[0].lower, "ed")) &&
			!(len(value) == 1 &&
				(hasSuffix(value[0].lower, "s") ||
					hasSuffix(value[0].lower, "ed")))
		// A known activity gerund subject ("eating
		// slowly helps …") is a clause subject, not
		// a prepositional carrier containing a value
		// (fix round 35, P2); a gerund carrier head
		// ("facing/following/concerning …") is prep
		// company.
		prepCarrier := accessVerbLemma(prefix[0].lower) != "" ||
			connectiveCompanyWord(prefix[0].lower) ||
			prefix[0].lower == "like" ||
			prefix[0].lower == "unlike" ||
			gerundCarrier
		prefixOK := true
		for i, t := range prefix {
			w := t.lower
			// A carrier noun before its preposition
			// ("wake/cost/start/end/love of",
			// "keeping with", "the going/coming/
			// passing/rising of sunshine" — fix
			// round 35, P1-1BF) is prep company
			// whatever verb/modal class it belongs
			// to ("going" is modal company elsewhere).
			carrierNoun := i+1 < len(prefix) &&
				functionWords[prefix[i+1].lower]
			if ((copulaWords[w] || modalAuxWords[w]) &&
				!carrierNoun) ||
				pronouns[w] ||
				(i > 0 && knownClauseVerbWord(w) &&
					!carrierNoun) {
				prefixOK = false
			}
			if functionWords[w] {
				prepCarrier = true
			}
			if knownContentWord(w) || determiners[w] ||
				pronouns[w] || connectiveCompanyWord(w) ||
				descriptiveCompanyWord(w) ||
				grammarCompanyWord(w) {
				continue
			}
			// Carrier noun before its preposition
			// ("the heart/verge/edge of sunshine"),
			// or a gerund/participle carrier head
			// ("facing/following/concerning the
			// sunshine").
			if (i+1 < len(prefix) &&
				functionWords[prefix[i+1].lower]) ||
				(i == 0 && (hasSuffix(w, "ing") ||
					hasSuffix(w, "ed"))) {
				continue
			}
			prefixOK = false
		}
		if prefixOK && prepCarrier {
			return suffix
		}
	}
	// Any prepositional phrase fronting the value is
	// carrier company (fix round 32, P1-1BB):
	// "through/via/by/from/on/in/under/over/against/
	// despite/without/beside sunshine I zorblax",
	// "thanks to / because of / owing to sunshine I
	// zorblax" — strip leading carrier grammar and
	// a carrier-content + preposition pair ("owing
	// to", "due to", "according to") alike; what
	// remains must be the bare value phrase itself.
	for len(words) > 1 {
		w := words[0].lower
		if functionWords[w] || connectiveCompanyWord(w) ||
			w == "using" || w == "use" ||
			w == "thanks" || w == "because" {
			words = words[1:]
			continue
		}
		if len(words) > 2 &&
			(words[1].lower == "to" ||
				words[1].lower == "of") &&
			!determiners[w] && !pronouns[w] {
			words = words[2:]
			continue
		}
		break
	}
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

// carrierGrammarWord reports whether w is grammar
// that can carry a subordinate/purpose clause:
// function word, pronoun, determiner, modal,
// copula, or connective company. The carrier class
// is grammatical, so any carrier wording ("for me
// to", "in order for me to", "with which I",
// "after/before/if/unless/until/since/as/once I")
// is the same shape (fix round 31, P1-1AZ).
func carrierGrammarWord(w string) bool {
	return functionWords[w] || pronouns[w] ||
		determiners[w] || modalAuxWords[w] ||
		copulaWords[w] || connectiveCompanyWord(w)
}

// purposeCarrierVerb reports whether w is a verb
// that carries a purpose/enablement clause rather
// than heading a main clause ("helps/lets/enables
// me …", "meant/designed/intended/used for …").
// An ordinary main verb ("starts at nine", "loves
// my phone", "expires in 2028") is prose.
func purposeCarrierVerb(w string) bool {
	switch w {
	case "help", "helps", "helped", "let", "lets",
		"enable", "enables", "enabled", "allow",
		"allows", "allowed", "meant", "designed",
		"intended", "used", "order":
		return true
	}
	return false
}

// adjectiveCarrierClauseRefuses judges a carrier
// clause headed by a linking/carrier verb plus an
// adjective complement or a particle, carrying an
// infinitive or gerund label verb (fix rounds
// 33-35, P1-1BD/P1-1BE/P1-1BF): "sunshine is ready/
// set/bound/free/happy/slow/afraid/content to
// zorblax", "sunshine seems ready/afraid/content to
// zorblax", "sunshine ends/winds up zorblaxing",
// "sunshine signs/logs off zorblaxing", "sunshine
// locks/permits under/across/behind/near zorblaxing"
// — any finite carrier verb (whatever noun class it
// also belongs to: "locks/permits/guards/holds")
// plus any preposition/particle plus a gerund. The
// adjective/particle identity does not matter — any
// content slot between the carrier verb and the
// infinitive/gerund is the same shape, whatever
// noun/adjective class the slot word also belongs
// to ("afraid", "content"); a known ordinary final
// verb ("coffee is ready to drink", "sunshine is
// ready to drink") allows through the final-phrase
// judgement, and the caller requires a bare value
// subject before the clause.
func adjectiveCarrierClauseRefuses(clause []scanToken) bool {
	if len(clause) < 2 {
		return false
	}
	head := clause[0].lower
	// A finite verb-form head (-s/-ed/-ing) in
	// clause position is a carrier verb whatever
	// noun/adjective class it also belongs to
	// ("locks/permits" are access nouns and finite
	// verbs alike); a descriptive head with no verb
	// form is not.
	verbHead := copulaWords[head] ||
		linkingVerbWord(head) ||
		// Irregular past carrier verbs ("held/kept
		// <any prep> zorblaxing" — fix round 36).
		head == "held" || head == "kept" ||
		head == "made" || head == "sent" ||
		head == "brought" || head == "found" ||
		head == "told" || head == "sold" ||
		head == "paid" || head == "said" ||
		head == "took" || head == "gave" ||
		head == "left" || head == "got" ||
		knownClauseVerbWord(head) ||
		purposeVerbKnownOrdinary(head) ||
		accessVerbLemma(head) != "" ||
		((hasSuffix(head, "s") || hasSuffix(head, "ed") ||
			hasSuffix(head, "ing")) &&
			!temporalCompanyWord(head))
	if !verbHead {
		return false
	}
	// Verb + any preposition/particle + gerund
	// ("ends/winds/turns up zorblaxing", "goes/
	// keeps on zorblaxing", "locks under/across/
	// along/around/behind/beside/between/beyond/
	// below/above/beneath/underneath/inside/
	// within/without/against/toward/towards/near
	// zorblaxing", "permits in/over zorblaxing"):
	// the preposition identity does not matter, and
	// a preposition-shaped token before the gerund
	// ("past/round zorblaxing") is the same shape.
	// Direct gerund or infinitive after a carrier
	// verb ("makes zorblaxing", "permits/locks to
	// zorblax" — fix round 36, P1-1BG); a known
	// ordinary gerund/base verb allows through the
	// final-phrase judgement.
	if hasSuffix(clause[1].lower, "ing") &&
		unknownContentToken(clause[1]) {
		return purposeVerbPhraseRefuses(clause[1:],
			true, false)
	}
	if clause[1].lower == "to" && len(clause) >= 3 {
		return purposeVerbPhraseRefuses(clause[2:],
			true, false)
	}
	// Any preposition-shaped token before the gerund
	// is the particle, whatever preposition carries
	// it ("held/kept <any prep> zorblaxing", "held
	// like zorblaxing"): not a determiner/pronoun/
	// copula/modal, known noun/meta/access head, or
	// adjective value slot (judged below).
	particle := functionWords[clause[1].lower] ||
		connectiveCompanyWord(clause[1].lower)
	switch clause[1].lower {
	case "up", "down", "out", "off", "away", "back",
		"on", "in", "over", "through", "past",
		"round", "opposite", "near", "like":
		particle = true
	}
	if !particle {
		w := clause[1].lower
		particle = !determiners[w] && !pronouns[w] &&
			!copulaWords[w] && !modalAuxWords[w] &&
			!knownNounWord(w) && !metaContentWord(w) &&
			!isAccessObjectWord(w) &&
			!isAccessContextWord(w) &&
			!bareAdjectiveValueWord(w) &&
			!knownClauseVerbWord(w) &&
			!discourseVerbWord(w)
	}
	if particle && len(clause) >= 3 &&
		hasSuffix(clause[2].lower, "ing") {
		return purposeVerbPhraseRefuses(clause[2:],
			true, false)
	}
	// Adjective slot + infinitive/gerund: any
	// content slot (no determiner/pronoun/function
	// grammar of its own) between the carrier verb
	// and the infinitive/gerund.
	slotOK := func(t scanToken) bool {
		w := t.lower
		if determiners[w] || pronouns[w] ||
			functionWords[w] || copulaWords[w] ||
			(modalAuxWords[w] && w != "set") {
			return false
		}
		return true
	}
	for j := 1; j < len(clause) && j <= 5; j++ {
		// Slot is clause[1:j]; clause[j] introduces
		// the infinitive or is the gerund itself.
		if j == 1 {
			continue // empty slot: plain carrier clause
		}
		slot := true
		for _, t := range clause[1:j] {
			if !slotOK(t) {
				slot = false
				break
			}
		}
		if !slot {
			continue
		}
		if clause[j].lower == "to" && j+1 < len(clause) {
			return purposeVerbPhraseRefuses(clause[j+1:],
				true, false)
		}
		if hasSuffix(clause[j].lower, "ing") &&
			unknownContentToken(clause[j]) {
			return purposeVerbPhraseRefuses(clause[j:],
				true, false)
		}
	}
	return false
}

// purposeClauseRefuses judges the clause after a
// value phrase: carrier grammar (with enablement/
// carrier content between grammar tokens — "helps
// me", "to help me", "in order for", "is meant
// for") followed by a final phrase in verb or NP
// position. The clause must carry grammar of its
// own; a plain subject-verb-object sentence
// ("alice hired bob", "the meeting starts at
// nine") is prose, judged by the other layers.
func purposeClauseRefuses(clause []scanToken) bool {
	if adjectiveCarrierClauseRefuses(clause) {
		return true
	}
	if len(clause) > 0 && copulaWords[clause[0].lower] {
		// Copula complement is judged by the
		// NP-copula rule with its subject relief
		// ("my postal code is 140171", "the sky is
		// clear" allow; "my zorblax is sunshine"
		// refuses there). A copula purpose carrier
		// ("sunshine is for zorblaxing") is caught
		// at the split after the copula.
		return false
	}
	// Determiner subject NP with a known head + an
	// unknown verb is the clause after a value
	// ("through sunshine the gate zorblaxes" — fix
	// round 32, P1-1BB); a known verb there is
	// ordinary prose ("sunshine the meeting starts").
	if len(clause) >= 3 && determiners[clause[0].lower] {
		for v := 2; v < len(clause); v++ {
			subjectOK := true
			for _, t := range clause[1:v] {
				if !knownContentWord(t.lower) ||
					unknownContentToken(t) {
					subjectOK = false
				}
			}
			if !subjectOK {
				continue
			}
			// Subject head must be a known noun
			// head, and the verb a verb form: a
			// determiner NP complement ("my
			// favourite animal") is not a clause.
			head := clause[v-1].lower
			if !knownNounWord(head) &&
				!isAccessObjectWord(head) &&
				!isAccessContextWord(head) &&
				!isInnocentValueWord(head) &&
				!ambientSubjectWords[head] &&
				!kinSubjectWords[head] {
				continue
			}
			verb := clause[v].lower
			if !unknownContentToken(clause[v]) ||
				(!hasSuffix(verb, "s") &&
					!hasSuffix(verb, "ed") &&
					!hasSuffix(verb, "ing")) {
				continue
			}
			restOK := true
			for _, t := range clause[v+1:] {
				if knownContentWord(t.lower) ||
					determiners[t.lower] ||
					pronouns[t.lower] ||
					connectiveCompanyWord(t.lower) {
					continue
				}
				restOK = false
			}
			if restOK {
				return true
			}
		}
	}
	j := 0
	carrier := false
	verbPosition := false
	forCarrier := false
	for j < len(clause) {
		w := clause[j].lower
		if carrierGrammarWord(w) &&
			!hasInternalCapital(clause[j]) {
			// A determiner alone introduces an
			// object NP, not a clause ("Forget
			// this memory" is an instruction, not
			// a value plus subordinate clause), and
			// negation/adverb company alone ("never
			// raw tool dumps" spliced after a title)
			// is not a subordinate carrier either:
			// the carrier is function/pronoun/true-
			// modal grammar.
			if functionWords[w] || pronouns[w] {
				carrier = true
			}
			switch w {
			case "will", "can", "could", "would",
				"shall", "should", "must", "may",
				"might":
				carrier = true
			}
			switch w {
			case "i", "you", "he", "she", "we",
				"they", "it", "me", "us", "him",
				"her", "them", "to":
				verbPosition = true
			case "for":
				forCarrier = true
			}
			j++
			continue
		}
		// Carrier content: an enablement verb
		// before an object pronoun ("helps me",
		// "zorbs me zorblax"), a purpose carrier
		// verb before grammar or a verb phrase
		// ("meant for", "lets zorblax"), or
		// content between function words ("in
		// order for", "is designed for") —
		// provided a final phrase still follows,
		// so the label verb itself ("for zorblax
		// in") is never consumed as carrier. An
		// ordinary main verb or known noun here
		// heads prose, not a carrier.
		if j+1 >= len(clause) {
			break
		}
		next := clause[j+1].lower
		objectPronoun := next == "me" || next == "you" ||
			next == "us" || next == "him" ||
			next == "her" || next == "them"
		// Carrier content between carrier grammar
		// tokens ("in the hope of/to …", "with the
		// aim of …", "for the purpose of …" — fix
		// round 32, P1-1BB): the carrier noun phrase
		// is company whatever noun carries it.
		betweenGrammar := j > 0 &&
			(functionWords[clause[j-1].lower] ||
				copulaWords[clause[j-1].lower] ||
				(determiners[clause[j-1].lower] &&
					j >= 2 &&
					functionWords[clause[j-2].lower])) &&
			functionWords[next]
		// Temporal-noun carrier before a subject
		// pronoun ("the moment/instant/second/
		// minute/day/time I zorblax"): any noun in
		// that slot carries the clause.
		temporalCarrier := j > 0 &&
			carrierGrammarWord(clause[j-1].lower) &&
			(next == "i" || next == "you" ||
				next == "he" || next == "she" ||
				next == "we" || next == "they" ||
				next == "it")
		// Any verb before carrier grammar carries
		// the purpose clause ("serves/works/acts/
		// functions/tends/aims/exists to/for/as …"):
		// the carrier verb identity does not matter,
		// the final phrase is judged. A known noun
		// object after it keeps its room there
		// ("loves my phone", "starts at nine").
		trueModalNext := false
		switch next {
		case "will", "can", "could", "would", "shall",
			"should", "must", "may", "might":
			trueModalNext = true
		}
		carrierVerb := carrierGrammarWord(next) &&
			!copulaWords[next] && !trueModalNext &&
			!knownNounWord(w) &&
			(purposeCarrierVerb(w) ||
				knownClauseVerbWord(w) ||
				purposeVerbKnownOrdinary(w) ||
				(unknownContentToken(clause[j]) &&
					!isCapitalised(clause[j].text)) ||
				hasSuffix(w, "s") || hasSuffix(w, "ed") ||
				hasSuffix(w, "ing"))
		consume := objectPronoun || betweenGrammar ||
			temporalCarrier || carrierVerb ||
			(purposeCarrierVerb(w) &&
				(carrierGrammarWord(next) ||
					!knownNounWord(next)))
		if !consume {
			break
		}
		// A final phrase must remain after the
		// carrier sequence.
		k := j + 1
		for k < len(clause) &&
			carrierGrammarWord(clause[k].lower) {
			k++
		}
		if k >= len(clause) {
			break
		}
		carrier = true
		if purposeCarrierVerb(w) && !objectPronoun &&
			!carrierGrammarWord(next) {
			verbPosition = true // "lets zorblax"
		}
		j++
	}
	if !carrier || j >= len(clause) {
		return false
	}
	return purposeVerbPhraseRefuses(clause[j:],
		verbPosition, forCarrier)
}

// purposeRefuses: any bare value + subordinate/
// purpose/enablement clause with an unknown verb
// refuses (fix rounds 29-31, P1-1AW/P1-1AX/
// P1-1AZ), whatever carrier introduces the label
// verb — "VALUE to/for VERB", multiword carriers,
// copula purpose, temporal/conditional clauses
// with a gerund or pronoun subject, enablement
// ("helps/lets/enables PRONOUN VERB"), fronted
// "with/using VALUE PRONOUN VERB", and "VALUE so
// that PRONOUN VERB". Ordinary preference/
// consumption prose and gerund-subject enablement
// allow through the known-verb, innocent-value and
// activity-subject room.
func purposeRefuses(words []scanToken) bool {
	words = stripDiscourseLead(words)
	if len(words) < 3 {
		return false
	}
	for i := 1; i < len(words); i++ {
		if purposeValuePhrase(purposeValueSide(words[:i])) {
			// Occupation/role predicate under a
			// proper or known subject ("Irfan
			// works as a surveyor", "the gate
			// works as a barrier") is ordinary
			// prose, not a purpose carrier; a
			// value subject ("sunshine works as
			// a zorblax") keeps refusing.
			clause := words[i:]
			if len(clause) == 4 &&
				(clause[0].lower == "works" ||
					clause[0].lower == "acts" ||
					clause[0].lower == "serves" ||
					clause[0].lower == "functions") &&
				clause[1].lower == "as" &&
				(clause[2].lower == "a" ||
					clause[2].lower == "an") &&
				(isCapitalised(words[i-1].text) ||
					knownHeadSubject(words[:i])) {
				continue
			}
			if purposeClauseRefuses(words[i:]) {
				return true
			}
		}
	}
	return false
}

// bareValueSide reports whether words are a bare
// value side of a fragment shape: a bare value
// phrase (unknown head, digit, or nominalised
// colour) with no clause grammar of its own.
func bareValueSide(words []scanToken) bool {
	return bareValueSideMode(words, false)
}

// valuePrefixShape reports whether words are a bare
// value prefix: single/determiner content value,
// intensifier + content value, or a bare adjective/
// colour/material phrase ("coffee", "the coffee",
// "very coffee", "baby blue", "milk ivory", "felted"
// — fix round 36, P1-1BG).
func valuePrefixShape(words []scanToken) bool {
	if len(words) == 1 && singleContentValueWord(words[0]) {
		return true
	}
	if determinerSingleValue(words) ||
		bareAdjectivePhraseValue(words) {
		return true
	}
	if len(words) == 2 && intensifierWord(words[0].lower) &&
		singleContentValueWord(words[1]) {
		return true
	}
	return false
}

func bareValueSideMode(words []scanToken, clauseTail bool) bool {
	if len(words) == 1 && companyOnlyWord(words[0].lower) &&
		!bareAdjectivePhraseValue(words) {
		return false
	}
	// Intensifier + content value ("very coffee")
	// and a linking-chain value ("will be golden",
	// "has been shiny", "seems to be golden") are
	// bare values beside an unknown label (fix
	// round 36, P1-1BG).
	if valuePrefixShape(words) {
		return true
	}
	// Duration value ("five seconds", "ten minutes")
	// and a bare value + single-word tail ("golden
	// tomorrow", "coffee never", "baby blue always")
	// beside an unknown label (fix round 37, P1-1BH).
	if len(words) == 2 &&
		(numberWords[words[0].lower] || hasDigit(words[0].text)) {
		switch words[1].lower {
		case "second", "seconds", "minute", "minutes",
			"hour", "hours", "day", "days", "week",
			"weeks", "month", "months", "year", "years":
			return true
		}
	}
	if len(words) >= 2 && len(words) <= 3 &&
		singleTailWord(words[len(words)-1].lower) &&
		valuePrefixShape(words[:len(words)-1]) {
		return true
	}
	if n := linkingChainLength(words); n > 0 &&
		n < len(words) && valuePrefixShape(words[n:]) {
		return true
	}
	// A known ordinary verb + innocent/known object
	// clause tail is prose, not a bare value side
	// ("visit family during holidays" — fix round
	// 36, P2).
	if clauseTail && len(words) >= 2 &&
		(purposeVerbKnownOrdinary(words[0].lower) ||
			innocentTransitiveVerbs[words[0].lower] ||
			knownClauseVerbWord(words[0].lower)) &&
		(isInnocentValueWord(words[1].lower) ||
			knownNounWord(words[1].lower) ||
			kinSubjectWords[words[1].lower]) {
		return false
	}
	// Bare adjective value + any tail phrase
	// ("golden side by side / when it comes down
	// to it / at school") beside a label is the
	// same value with company; an adjective +
	// known noun head ("old note body", "shiny
	// badge at home") is an ordinary NP.
	repeatTail := false
	if len(words) >= 3 {
		for _, t := range words[2:] {
			if t.lower == words[1].lower {
				repeatTail = true
			}
		}
	}
	if len(words) >= 3 && len(words) <= 9 &&
		bareAdjectiveValueWord(words[0].lower) &&
		bareAdjectivePhraseValue(words[:1]) &&
		!temporalCompanyWord(words[0].lower) {
		tail := words[1:]
		// A status participle + adverb is a
		// predicate ("Seen repeatedly"), not a
		// bare adjective value with company.
		if len(tail) == 1 &&
			(adverbWords[tail[0].lower] ||
				hasSuffix(tail[0].lower, "ly")) &&
			(descriptiveComplementWords[words[0].lower] ||
				knownContentWord(words[0].lower)) &&
			(hasSuffix(words[0].lower, "en") ||
				hasSuffix(words[0].lower, "ed")) &&
			!basicAdjectiveWord(words[0].lower) {
			return false
		}
		// Any tail phrase after an adjective value
		// is company (fix round 35, P1-1BF):
		// discourse-shaped ("truth be told", "must
		// be said", "the truth is", "mark my
		// words"), function/connective-led, or a
		// repeated pattern. An adjective + known
		// noun head ("shiny badge at home") is an
		// ordinary NP, not a value with company.
		if discourseTailShape(tail) {
			return true
		}
		// Any tail phrase after an adjective value
		// is company ("great/shiny bless you",
		// "silky who knows", "golden heaven knows /
		// take care", "shiny ditto that" — fix
		// round 36, P1-1BG), unless the tail is a
		// known-noun NP ("shiny badge at home",
		// "green tea in the morning") or a
		// capitalised title phrase ("Short Bengali
		// replies").
		if len(tail) >= 2 {
			head := tail[len(tail)-1].lower
			knownNP := knownNounWord(head) ||
				metaContentWord(head) ||
				isAccessObjectWord(head) ||
				isAccessContextWord(head) ||
				placeValueWord(head)
			if knownNP {
				for _, t := range tail {
					if determiners[t.lower] ||
						functionWords[t.lower] ||
						descriptiveCompanyWord(t.lower) ||
						adverbWords[t.lower] ||
						knownNounWord(t.lower) ||
						isInnocentValueWord(t.lower) ||
						metaContentWord(t.lower) ||
						placeValueWord(t.lower) {
						continue
					}
					knownNP = false
				}
			}
			if !knownNP &&
				!(isCapitalised(words[0].text) &&
					(knownNounWord(head) ||
						metaContentWord(head) ||
						discourseVerbWord(head) ||
						roleWords[head])) {
				return true
			}
		}
		if functionWords[tail[0].lower] ||
			connectiveCompanyWord(tail[0].lower) ||
			repeatTail ||
			(!knownNounWord(tail[0].lower) &&
				!metaContentWord(tail[0].lower) &&
				!isInnocentValueWord(tail[0].lower) &&
				!isAccessObjectWord(tail[0].lower) &&
				!isAccessContextWord(tail[0].lower)) {
			unknownTail := 0
			tailPhrase := false
			for _, t := range tail {
				if unknownContentToken(t) || hasDigit(t.text) {
					unknownTail++
				}
				if functionWords[t.lower] ||
					connectiveCompanyWord(t.lower) ||
					copulaWords[t.lower] ||
					modalAuxWords[t.lower] {
					tailPhrase = true
				}
			}
			// A discourse-verb head with known
			// company ("mark my words", "cross my
			// heart") is a tail phrase whatever
			// verb carries it.
			// A discourse-verb tail carries
			// grammar company ("mark my words");
			// an adjective + unknown noun phrase
			// is an ordinary title/NP ("Short
			// Bengali replies").
			if unknownTail == 1 &&
				unknownContentToken(tail[0]) &&
				len(tail) >= 3 {
				tailPhrase = true
			}
			if unknownTail <= 1 && tailPhrase {
				return true
			}
		}
	}
	// Determiner/adjective value + locative tail
	// whatever preposition carries it ("the shiny
	// past/round/opposite the shop" — fix round 35,
	// P1-1BF): a bare value prefix, then any
	// preposition-shaped token + determiner NP with
	// a known/access head. An adjective + known
	// noun NP ("the shiny badge at home") has no
	// bare value prefix before its locative tail.
	// A bare value + any preposition + known-noun
	// object ("baby blue / felted / the coffee
	// <any prep> lunch", "golden despite/since
	// town" — fix round 36, P1-1BG): the
	// preposition identity does not matter, and the
	// object needs no determiner ("at lunch/home").
	for i := 1; i+1 < len(words) && i <= 3; i++ {
		tail := words[i:]
		if len(tail) < 2 || len(tail) > 4 {
			continue
		}
		head := tail[len(tail)-1].lower
		if !knownNounWord(head) &&
			!isInnocentValueWord(head) &&
			!isAccessObjectWord(head) &&
			!isAccessContextWord(head) &&
			!concreteNounWord(head) &&
			!placeValueWord(head) {
			continue
		}
		prep := tail[0].lower
		if knownNounWord(prep) ||
			metaContentWord(prep) ||
			isAccessObjectWord(prep) ||
			determiners[prep] || pronouns[prep] ||
			copulaWords[prep] || modalAuxWords[prep] ||
			knownClauseVerbWord(prep) ||
			discourseVerbWord(prep) ||
			consumptionVerbs[prep] ||
			innocentPronounVerbs[prep] ||
			bareAdjectiveValueWord(prep) {
			continue // NP continuation, not a prep
		}
		objectOK := true
		for _, t := range tail[1 : len(tail)-1] {
			if determiners[t.lower] ||
				descriptiveCompanyWord(t.lower) ||
				knownNounWord(t.lower) ||
				isInnocentValueWord(t.lower) {
				continue
			}
			objectOK = false
		}
		// The prefix must be a bare value phrase,
		// not an unknown verb + innocent object
		// clause ("visit family during holidays"
		// is prose, "baby blue at lunch" is a
		// value with a locative tail).
		prefix := words[:i]
		prefixOK := valuePrefixShape(prefix)
		if !prefixOK && len(prefix) >= 2 &&
			len(prefix) <= 3 &&
			unknownContentToken(prefix[len(prefix)-1]) {
			prefixOK = true
			for _, t := range prefix[:len(prefix)-1] {
				if determiners[t.lower] ||
					descriptiveCompanyWord(t.lower) ||
					colourWord(t.lower) ||
					unknownContentToken(t) {
					continue
				}
				prefixOK = false
			}
		}
		if objectOK && prefixOK {
			return true
		}
	}
	words = stripValueTail(stripTailPhrase(words))
	if len(words) == 0 || len(words) > 4 {
		return false
	}
	// A bare adjective/colour phrase is a value
	// side whatever verb-form morphology its head
	// carries ("felted", "short", "huge", "great",
	// "baby blue" — fix round 35, P1-1BF).
	if bareAdjectivePhraseValue(words) {
		return true
	}
	for i, t := range words {
		w := t.lower
		if i > 0 && determiners[w] {
			return false
		}
		if functionWords[w] || copulaWords[w] ||
			modalAuxWords[w] || pronouns[w] ||
			knownClauseVerbWord(w) ||
			discourseVerbWord(w) ||
			consumptionVerbs[w] ||
			innocentPronounVerbs[w] {
			return false
		}
	}
	// A determinerless verb-form head is a clause
	// verb, not a bare value ("…unless the count
	// doubles", "coffee is what a keeper bequeaths"
	// allow).
	headTok := words[len(words)-1]
	if clauseTail && unknownContentToken(headTok) &&
		!determiners[words[0].lower] &&
		(hasSuffix(headTok.lower, "s") ||
			hasSuffix(headTok.lower, "ed") ||
			hasSuffix(headTok.lower, "ing")) {
		return false
	}
	// A known innocent/access head with no unknown
	// token is an ordinary object, not a bare value
	// ("zorblaxed my phone" allows).
	unknown := false
	for _, t := range words {
		if unknownContentToken(t) || hasDigit(t.text) {
			unknown = true
		}
	}
	if unknown && fragmentBareValueMode(words, true) {
		return true
	}
	// Bare adjective value ("the blue", "my red",
	// "the golden", "the silky", a lone "golden",
	// two-word colour "sky blue / olive green /
	// snow white / off white") is descriptive by
	// morphology but a bare value after a label or
	// determiner, and beside an unknown label in
	// another field (fix rounds 33-34, P1-1BD/
	// P1-1BE). Modifiers are descriptive/known
	// company only; a known noun head ("the shiny
	// badge", "green tea") is an ordinary NP.
	head := words[len(words)-1].lower
	if bareAdjectiveValueWord(head) &&
		!metaContentWord(head) &&
		(nominalisedColourMaterialWord(head) ||
			statusBasicAdjectiveWord(head) ||
			(!knownNounWord(head) &&
				!isInnocentValueWord(head) &&
				!isAccessObjectWord(head) &&
				!isAccessContextWord(head))) &&
		!(len(words) == 1 && temporalCompanyWord(head)) {
		for _, t := range words[:len(words)-1] {
			if determiners[t.lower] ||
				descriptiveCompanyWord(t.lower) ||
				adverbWords[t.lower] ||
				grammarCompanyWord(t.lower) {
				continue
			}
			// Two-word colour: any modifier
			// company before a colour head.
			if nominalisedColourMaterialWord(head) &&
				len(words) <= 3 &&
				!pronouns[t.lower] &&
				!functionWords[t.lower] {
				continue
			}
			switch t.lower {
			case "off", "sky", "olive", "snow", "jet",
				"baby", "forest", "navy", "royal",
				"hot", "pale", "deep", "bright",
				"dark", "light":
				continue // colour modifier company
			}
			return false
		}
		return true
	}
	return false
}

// companyOnlyWord reports whether w is adverb/
// connective/temporal company alone, never a bare
// value ("once", "always", "daily", "now").
func companyOnlyWord(w string) bool {
	if connectiveCompanyWord(w) || grammarTailWord(w) ||
		temporalCompanyWord(w) || adverbWords[w] {
		return true
	}
	switch w {
	case "once", "twice", "always", "often",
		"sometimes", "never", "already", "still",
		"yet", "just", "only", "even", "also",
		"again", "now", "then", "here", "there",
		"today", "tomorrow", "yesterday":
		return true
	}
	return false
}

// singleContentValueWord reports whether a lone
// content word in value position (after a label, a
// determiner after a label, an unknown participle/
// gerund/infinitive, or as a split field beside an
// unknown label) is a bare value whatever noun/
// adjective class it belongs to ("the coffee/date/
// liquid/table", "zorblax coffee" — fix round 35,
// P1-1BF). Grammar, temporal company, meta/title
// heads, access objects, kin/role persons and known
// clause/discourse verbs are not bare values; a
// known verb presenting the same object ("cooked
// the rice", "drinking coffee") allows through the
// caller requiring an unknown label/verb.
// placeValueWord reports whether w is an access/
// place noun that stands as a bare value after an
// unknown label/verb or beside an unknown label
// ("zorblax the office/house/room/door/gate", split
// value "room"/"the office" — fix round 36,
// P1-1BG), unlike a personal object ("zorblaxed my
// phone" allows).
func placeValueWord(w string) bool {
	switch w {
	case "office", "house", "room", "door", "gate",
		"home", "building", "flat", "apartment",
		"garage", "entrance", "kitchen", "bedroom",
		"bathroom", "hallway", "balcony", "terrace",
		"porch", "attic", "basement", "shed", "barn",
		"castle", "temple", "church", "mosque",
		"palace", "cottage", "cabin", "studio",
		"theatre", "theater", "cinema", "museum",
		"gallery", "stadium", "classroom", "factory",
		"warehouse", "harbour", "harbor", "port",
		"village", "town", "city", "street", "road",
		"bridge", "tower", "floor", "roof", "wall",
		"ceiling", "stairs", "garden", "park", "market",
		"shop", "store", "restaurant", "cafe", "bank",
		"hospital", "station", "airport", "hotel",
		"library", "school", "university", "bakery",
		"pharmacy":
		return true
	}
	return false
}

// intensifierWord reports whether w is intensifier/
// negation company before a bare value ("very/really/
// not/more/so/too/quite/pretty coffee" — fix round
// 36, P1-1BG): company never exempts the value.
func intensifierWord(w string) bool {
	switch w {
	case "very", "really", "not", "more", "so", "too",
		"quite", "pretty", "just", "rather", "fairly",
		"extremely", "truly", "indeed", "less", "most",
		"much", "far", "even", "still", "already":
		return true
	}
	return adverbWords[w]
}

func singleContentValueWord(t scanToken) bool {
	w := t.lower
	// Status/time adjectives and place nouns are
	// bare values in value position whatever grammar
	// class they also belong to ("equal/early/late/
	// open/closed", "office/room" — fix round 36).
	if placeValueWord(w) {
		return true
	}
	switch w {
	case "equal", "early", "late", "open", "closed":
		return true
	}
	if pronouns[w] || determiners[w] || functionWords[w] ||
		copulaWords[w] || modalAuxWords[w] ||
		connectorWords[w] || temporalCompanyWord(w) ||
		(metaContentWord(w) && !basicAdjectiveWord(w) &&
			!descriptiveComplementWords[w]) ||
		isAccessObjectWord(w) ||
		(kinSubjectWords[w] && !basicAdjectiveWord(w)) ||
		roleWords[w] || discourseVerbWord(w) ||
		consumptionVerbs[w] || innocentPronounVerbs[w] ||
		genericLabelHeads[w] {
		return false
	}
	switch w {
	case "up", "down", "out", "off", "away", "back",
		"in", "on", "over", "through", "past":
		return false // particle company
	case "list", "plan", "routine", "check", "ideas",
		"tips", "guide", "choice", "replacement",
		"connected", "granted":
		return false // title/status head
	}
	if knownClauseVerbWord(w) &&
		!bareAdjectiveValueWord(w) {
		return false
	}
	// Connective/temporal company ("once", "moment",
	// "daily") is not a bare value; an adjective
	// value with -y morphology ("shiny") still is.
	if companyOnlyWord(w) &&
		!bareAdjectivePhraseValue([]scanToken{t}) {
		return false
	}
	switch w {
	case "moment", "instant", "second", "minute",
		"hour", "day", "week", "month", "year",
		"time", "morning", "evening", "night",
		"afternoon", "today", "tomorrow", "yesterday":
		return false
	}
	return isValueLike(t) || bareAdjectiveValueWord(w) ||
		knownNounWord(w) || isInnocentValueWord(w) ||
		hasDigit(t.text)
}

// determinerSingleValue reports whether words are a
// determiner + single content value ("the coffee",
// "my date", "the great").
func determinerSingleValue(words []scanToken) bool {
	return len(words) == 2 && determiners[words[0].lower] &&
		singleContentValueWord(words[1])
}

// frontedCarrierRefuses: a fronted subordinate
// carrier clause carrying an unknown content token,
// followed by a bare value, refuses whatever carrier
// introduces it (fix round 32, P1-1BB): "after/
// before/until/while/upon/without/by zorblaxing,
// sunshine", "to zorblax (it), sunshine/blue tiger",
// "for zorblaxing, sunshine", "having zorblaxed,
// sunshine", "after I zorblax, sunshine". A carrier
// clause with only known vocabulary ("after
// sleeping, sunshine", "to relax, sunshine") is
// ordinary prose.
func frontedCarrierRefuses(words []scanToken) bool {
	words = stripDiscourseLead(words)
	if len(words) < 3 {
		return false
	}
	// Capitalised imperative discourse clause
	// ("Reply short, never raw tool dumps") is
	// instruction prose, not a fronted carrier.
	if isCapitalised(words[0].text) &&
		discourseVerbWord(words[0].lower) {
		for _, t := range words[1:] {
			if t.lower == "never" || t.lower == "not" ||
				t.lower == "no" {
				return false
			}
		}
	}
	for i := 1; i < len(words); i++ {
		left, right := words[:i], words[i:]
		// A fronted carrier clause is a short
		// subordinate phrase, not a long main-clause
		// sentence ending in an ordinary noun (the
		// mistake-ledger rule prose).
		if len(left) > 8 || len(right) > 8 {
			// The fronted value is a short bare
			// phrase, not a long main clause
			// ("…the ledger stays quiet unless
			// the finding's … count doubles
			// again").
			continue
		}
		// Metadata compound tail ("… sess-1") is
		// provenance, not a fronted value.
		if len(right) == 1 && hasDigit(right[0].text) {
			switch left[len(left)-1].lower {
			case "sess", "session", "chat", "rev":
				continue
			}
		}
		// Gerund-subject main clause, not a fronted
		// carrier (fix round 33, P2): an activity
		// gerund subject with a known finite verb
		// and an object pronoun, ending in an
		// adjective complement ("stretching daily
		// keeps me flexible", "praying daily keeps
		// me calm") is ordinary prose. A noun value
		// in the complement slot ("zorblaxing daily
		// keeps me sunshine") is not descriptive
		// company and keeps the refusal.
		if len(left) >= 3 && len(right) <= 2 &&
			hasSuffix(left[0].lower, "ing") {
			mainClause := false
			for v := 1; v+1 < len(left); v++ {
				if knownClauseVerbWord(left[v].lower) &&
					pronouns[left[v+1].lower] {
					mainClause = true
				}
			}
			adjective := true
			for _, t := range right {
				if descriptiveCompanyWord(t.lower) ||
					isDescriptiveComplement(t.lower) ||
					adverbWords[t.lower] {
					continue
				}
				adjective = false
			}
			if mainClause && adjective {
				continue
			}
		}
		if !bareValueSideMode(right, true) {
			continue
		}
		// A right side with no unknown/digit token
		// must be a bare adjective/colour value
		// ("after zorblaxing, golden/shiny/sky
		// blue"), not a known noun or status
		// predicate ("coffee to gain energy",
		// "what I still owe is money"); a copula
		// left side is a descriptive main clause
		// ("my departing words are warm", "the
		// handing-in is late"), not a fronted
		// carrier.
		rightUnknown := false
		for _, t := range right {
			if unknownContentToken(t) || hasDigit(t.text) {
				rightUnknown = true
			}
		}
		if !rightUnknown &&
			!bareAdjectivePhraseValue(right) {
			continue
		}
		if !rightUnknown {
			copulaLeft := false
			for _, t := range left {
				if copulaWords[t.lower] {
					copulaLeft = true
				}
			}
			if copulaLeft {
				continue
			}
		}
		// Passive agent phrase ("Proposed by the
		// deterministic mistake ledger …") is a
		// main clause, not a fronted carrier
		// presenting the agent NP as a value.
		if len(left) >= 2 && left[1].lower == "by" &&
			(hasSuffix(left[0].lower, "ed") ||
				hasSuffix(left[0].lower, "ing")) &&
			len(right) > 1 {
			continue
		}
		unknown := false
		unknownCount := 0
		unknownVerb := false
		carrier := false
		leftOK := true
		for k, t := range left {
			w := t.lower
			// An internal-capital token is a
			// join-splice manufacture
			// ("styleReply"), not unknown
			// carrier content.
			if unknownContentToken(t) &&
				!hasInternalCapital(t) {
				unknown = true
				unknownCount++
				// Unknown verb position: verb-form
				// suffix, base after a carrier/
				// pronoun, or clause head before a
				// carrier ("zorblax before work").
				if hasSuffix(w, "ing") ||
					hasSuffix(w, "ed") {
					unknownVerb = true
					carrier = true
				}
				if k > 0 {
					prev := left[k-1].lower
					// Base verb position after a
					// purpose/subordinate carrier or
					// pronoun subject, not a locative
					// prep object ("in Kaki Bukit").
					switch prev {
					case "to", "for", "when", "if",
						"unless", "while", "after",
						"before", "until", "since",
						"as", "once", "because",
						"although":
						unknownVerb = true
					default:
						if pronouns[prev] ||
							modalAuxWords[prev] {
							unknownVerb = true
						}
					}
				}
				if k == 0 && len(left) > 1 &&
					(functionWords[left[1].lower] ||
						connectiveCompanyWord(left[1].lower)) {
					unknownVerb = true
				}
				continue
			}
			if carrierGrammarWord(w) || pronouns[w] ||
				determiners[w] ||
				connectiveCompanyWord(w) ||
				knownContentWord(w) ||
				hasDigit(t.text) {
				if functionWords[w] ||
					connectiveCompanyWord(w) ||
					pronouns[w] {
					carrier = true
				}
				continue
			}
			leftOK = false
		}
		// A long main clause with known verbs and
		// unknown place/object nouns is ordinary
		// prose ("I live in Kaki Bukit and work as a
		// surveyor in Singapore"), not a fronted
		// carrier: the unknown token must be the
		// carrier verb, or the carrier phrase short
		// and carrier-led ("after buying zorblax,
		// sunshine").
		shortCarrierLed := len(left) <= 5 &&
			(functionWords[left[0].lower] ||
				connectiveCompanyWord(left[0].lower) ||
				left[0].lower == "having" ||
				left[0].lower == "being")
		if leftOK && unknown && unknownCount == 1 &&
			carrier && (unknownVerb || shortCarrierLed) {
			return true
		}
	}
	return false
}

// nonFiniteVerbValueRefuses: a non-finite verb
// fragment — participle, gerund, having/being +
// participle, or infinitive — with an unknown verb
// presenting a value phrase refuses whatever
// determiner the value keeps (fix round 32,
// P1-1BB): "zorblaxed what/which/whose sunshine",
// "zorblaxed the blue / a blue / my red", "to
// zorblax (the/my) sunshine / a blue tiger / the
// blue". Any determiner + adjective, a bare
// adjective, or a two-word colour is the same bare
// value ("zorblaxed the felted/sparkly/matte/
// shiny/woolly/humid", "zorblaxed humid", "to
// zorblax sky blue / snow white / off white" —
// fix round 34, P1-1BE; the round-33 descriptive
// carve-out for "zorblaxed the shiny" is removed),
// and a determiner/material value keeps no
// locative/temporal tail ("zorblaxing the golden
// at school / in town / during lunch / after
// dinner / with friends / for an hour"). A known
// verb ("cooked the rice", "drinking the tea",
// "to drink coffee") or a known innocent/access
// object ("zorblaxed my phone at home") allows.
func nonFiniteVerbValueRefuses(words []scanToken) bool {
	words = stripDiscourseLead(words)
	// Connective company anywhere is filtered, as in
	// the juxtaposition fragment.
	filtered := filterConnectiveCompany(words)
	words = stripTailPhrase(filtered)
	if len(words) < 2 {
		return false
	}
	j := 0
	if words[0].lower == "having" ||
		words[0].lower == "being" {
		j = 1
		if len(words) < 3 {
			return false
		}
	}
	verb := words[j]
	rest := words[j+1:]
	if verb.lower == "to" {
		if len(rest) < 2 {
			return false
		}
		verb = rest[0]
		rest = rest[1:]
	} else if !hasSuffix(verb.lower, "ed") &&
		!hasSuffix(verb.lower, "ing") {
		return false
	}
	if !unknownContentToken(verb) {
		return false // known ordinary verb fragment
	}
	if len(rest) == 0 {
		return false
	}
	// A long rest carrying clause grammar is an
	// ordinary clause, not a bare value phrase
	// ("Applying deletes it permanently; the
	// current content is shown in the preview…").
	if len(rest) > 6 {
		for _, t := range rest {
			if copulaWords[t.lower] ||
				modalAuxWords[t.lower] {
				return false
			}
		}
	}
	// Value phrase: optional determiner/wh-determiner,
	// then content with no clause grammar. A known
	// innocent/access head with only known company
	// is an ordinary object; an unknown head, an
	// unknown modifier before a known head, or a
	// nominalised colour head is the value.
	head := rest[len(rest)-1]
	if metaContentWord(head.lower) {
		return false // title/meta object, not a value
	}
	if bareAdjectiveValueWord(head.lower) && len(rest) >= 2 &&
		(determiners[rest[0].lower] ||
			pronouns[rest[0].lower]) {
		return true
	}
	// Bare adjective / two-word colour / determiner
	// value phrase with no determiner of its own
	// ("zorblaxed humid", "to zorblax sky blue"),
	// a single content value whatever class
	// ("to zorblax liquid/coffee", "zorblaxed
	// great/brave"), or determiner + single content
	// value ("zorblaxed the coffee/date/great",
	// "zorblaxing my rice" — fix round 35,
	// P1-1BF). An access/meta/kin object ("zorblaxed
	// my phone") allows.
	if bareValueSide(rest) ||
		(len(rest) == 1 && singleContentValueWord(rest[0])) ||
		determinerSingleValue(rest) {
		return true
	}
	// Determiner/material value + any locative/
	// temporal prepositional tail: judge the value
	// phrase before the preposition ("to zorblax a
	// sunshine after dinner", "zorblaxing the
	// golden in front of the house", "zorblaxing
	// the shiny past the shop" — any preposition,
	// listed or not). A known object before the
	// tail ("my phone at home") is no bare value
	// and allows.
	for i := 1; i < len(rest); i++ {
		if functionWords[rest[i].lower] &&
			(bareValueSide(rest[:i]) ||
				determinerSingleValue(rest[:i]) ||
				(i == 1 && singleContentValueWord(rest[0]))) {
			return true
		}
		// Preposition-shaped tail: any token +
		// determiner NP with a known/access head
		// after a bare value prefix.
		tail := rest[i:]
		if len(tail) >= 3 && determiners[tail[1].lower] &&
			!knownNounWord(tail[0].lower) &&
			!metaContentWord(tail[0].lower) &&
			!determiners[tail[0].lower] &&
			(bareValueSide(rest[:i]) ||
				determinerSingleValue(rest[:i])) {
			head := tail[len(tail)-1].lower
			if knownNounWord(head) ||
				isAccessObjectWord(head) ||
				isAccessContextWord(head) ||
				concreteNounWord(head) {
				return true
			}
		}
	}
	unknown := false
	for i, t := range rest {
		w := t.lower
		if i == 0 && (determiners[w] || pronouns[w]) {
			continue // article / wh-determiner
		}
		if functionWords[w] || copulaWords[w] ||
			modalAuxWords[w] || pronouns[w] ||
			determiners[w] ||
			knownClauseVerbWord(w) ||
			consumptionVerbs[w] ||
			innocentPronounVerbs[w] {
			return false
		}
		if unknownContentToken(t) || hasDigit(t.text) {
			unknown = true
			continue
		}
		if knownContentWord(w) ||
			descriptiveCompanyWord(w) {
			continue
		}
		return false
	}
	if !unknown {
		return false
	}
	if knownContentWord(head.lower) &&
		!unknownContentToken(head) {
		// Unknown modifier before a known head is a
		// value phrase ("the sunshine tea" shape);
		// known company before it is an object.
		for _, t := range rest[:len(rest)-1] {
			if unknownContentToken(t) {
				return true
			}
		}
		return false
	}
	return true
}

// digitUnknownHeadRefuses: a digit beside an unknown
// head refuses whatever verb form carries it (fix
// round 32, P1-1BB): copula/linking/unknown verb +
// status company + digit in any order — "my zorblax
// is live (now) 4821", "my zorblax went/goes live
// 4821", "my zorblax stays/remains/seems/looks/
// becomes/feels/sounds/ends/proves open 4821", "my
// zorblax opens/closed 4821", digit-first "4821 (,)
// my zorblax is open". A known head with only known
// modifiers keeps its status/date/hour room ("the
// shop is/stays open 9", "the gate was installed
// 12 12 2026", "my postal code is 140171" — the
// last judged by the NP-copula rule).
func digitUnknownHeadRefuses(words []scanToken) bool {
	words = stripDiscourseLead(words)
	// A trailing metadata compound ("… sess-1") is
	// provenance, not a digit value beside a head.
	for len(words) >= 2 && hasDigit(words[len(words)-1].text) {
		switch words[len(words)-2].lower {
		case "sess", "session", "chat", "rev":
			words = words[:len(words)-2]
		default:
			goto metadataDone
		}
	}
metadataDone:
	if len(words) < 3 {
		return false
	}
	digit := false
	for _, t := range words {
		if hasDigit(t.text) {
			digit = true
		}
	}
	if !digit {
		return false
	}
	// Optional leading digit group ("4821, my zorblax
	// is open").
	leadingDigit := false
	for len(words) > 2 && hasDigit(words[0].text) {
		leadingDigit = true
		words = words[1:]
	}
	if len(words) < 2 {
		return false
	}
	// Subject NP: optional determiner, modifiers, head
	// — the head is the last subject token before the
	// verb phrase. Try every verb position: subject
	// before it, verb/status/digit company after it.
	for v := 1; v < len(words); v++ {
		subject := words[:v]
		rest := words[v:]
		// Subject must be an NP: optional determiner
		// then content tokens, no clause grammar.
		subjectOK := true
		for i, t := range subject {
			w := t.lower
			if i == 0 && determiners[w] {
				continue
			}
			if functionWords[w] || copulaWords[w] ||
				modalAuxWords[w] || pronouns[w] ||
				determiners[w] || hasDigit(t.text) {
				subjectOK = false
			}
		}
		if !subjectOK {
			continue
		}
		head := subject[len(subject)-1]
		// Verb phrase + status/digit company: every
		// remaining token is a verb form, status/
		// descriptive company, adverb/grammar
		// company, or a digit; at least one verb
		// form and (a digit here or a leading digit).
		verbForm := false
		restDigit := leadingDigit
		restOK := true
		for _, t := range rest {
			w := t.lower
			if hasDigit(t.text) {
				restDigit = true
				continue
			}
			if copulaWords[w] || modalAuxWords[w] ||
				knownClauseVerbWord(w) ||
				purposeVerbKnownOrdinary(w) ||
				discourseVerbWord(w) ||
				consumptionVerbs[w] ||
				innocentPronounVerbs[w] ||
				accessVerbLemma(w) != "" ||
				purposeCarrierVerb(w) ||
				hasSuffix(w, "s") ||
				hasSuffix(w, "ed") ||
				hasSuffix(w, "ing") {
				verbForm = true
				continue
			}
			if descriptiveCompanyWord(w) ||
				descriptiveComplementWords[w] ||
				predicateWords[w] ||
				grammarTailWord(w) ||
				connectiveCompanyWord(w) ||
				adverbWords[w] || colourWord(w) ||
				w == "live" || w == "open" {
				continue
			}
			restOK = false
			break
		}
		if !restOK || !verbForm || !restDigit {
			continue
		}
		// Known-head room: known head, only known
		// modifiers.
		if knownHeadSubject(subject) ||
			subjectInnocent(subject) {
			return false
		}
		// Unknown head, or an unknown modifier before
		// a known head (unknown compound label).
		if unknownContentToken(head) {
			return true
		}
		for _, t := range subject {
			if unknownContentToken(t) {
				return true
			}
		}
		// Known vocabulary throughout with no known-
		// head room judged above is ordinary prose.
		return false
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
	if len(words) < 2 {
		return false
	}
	// Subject shape (fix round 31, P1-1AZ): a
	// demonstrative/pronoun subject, with an
	// optional generic head and a copula/
	// contraction ("that's", "this one's", "that
	// one is", "these are"), or the possessive
	// form standing for it ("its my zorblax").
	j := 0
	if words[0].lower == "its" {
		j = 1
	} else {
		switch words[0].lower {
		case "that", "this", "it", "these", "those":
		default:
			return false
		}
		j = 1
		if j < len(words) {
			switch words[j].lower {
			case "one", "ones", "thing", "things",
				"stuff":
				j++
			}
		}
		// Any linking verb phrase carries the tail
		// (fix round 32, P1-1BB): copula/contraction
		// ("that's", "this one is") or any verb form
		// with optional particle/preposition company
		// ("this remains/stays/seems/becomes my
		// zorblax", "this looks/feels/sounds/reads
		// like my zorblax", "this works/acts as my
		// zorblax", "this turned/grows into my
		// zorblax", "this ends up my zorblax"). The
		// verb identity does not matter; a content
		// tail must remain after it.
		if j >= len(words) {
			return false
		}
		verbLike := func(t scanToken) bool {
			w := t.lower
			return w == "s" || copulaWords[w] ||
				modalAuxWords[w] ||
				knownClauseVerbWord(w) ||
				purposeVerbKnownOrdinary(w) ||
				discourseVerbWord(w) ||
				consumptionVerbs[w] ||
				innocentPronounVerbs[w] ||
				accessVerbLemma(w) != "" ||
				purposeCarrierVerb(w) ||
				hasSuffix(w, "s") ||
				hasSuffix(w, "ed") ||
				hasSuffix(w, "ing") ||
				unknownContentToken(t)
		}
		if determiners[words[j].lower] ||
			pronouns[words[j].lower] ||
			!verbLike(words[j]) {
			return false
		}
		j++
		for j+1 < len(words) {
			w := words[j].lower
			if determiners[w] || pronouns[w] {
				break
			}
			if functionWords[w] || copulaWords[w] ||
				modalAuxWords[w] ||
				connectiveCompanyWord(w) ||
				adverbWords[w] || w == "like" ||
				w == "up" || w == "down" ||
				w == "out" || w == "off" ||
				verbLike(words[j]) &&
					!unknownContentToken(words[j]) {
				j++
				continue
			}
			break
		}
	}
	tail := stripTailPhrase(words[j:])
	if len(tail) == 0 {
		return false
	}
	// Pronoun tail alone, with optional company.
	rest := stripValueTail(tail)
	if len(rest) == 1 {
		switch rest[0].lower {
		case "it", "that", "this", "mine", "yours",
			"his", "hers", "ours", "theirs", "one",
			"ones":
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
		if bareAdjectiveValueWord(w) && len(tail) >= 2 &&
			determiners[tail[0].lower] {
			content = true // nominalised colour/material tail
			continue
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
// thatsValueSide reports whether a bare value side
// before a that's-tail carries an unknown/digit/
// adjective/intensifier/linking/locative value, not
// an innocent known noun alone ("coffee, that's
// it/the one" allows; "sunshine/golden/very coffee,
// that's the zorblax" refuses).
func thatsValueSide(words []scanToken) bool {
	for _, t := range words {
		if unknownContentToken(t) || hasDigit(t.text) {
			return true
		}
	}
	if bareAdjectivePhraseValue(words) ||
		(len(words) >= 1 &&
			bareAdjectivePhraseValue(words[:1])) {
		return true
	}
	if len(words) >= 2 && intensifierWord(words[0].lower) {
		return true
	}
	if linkingChainLength(words) > 0 {
		return true
	}
	// Locative value phrase ("the coffee at lunch,
	// that's the zorblax").
	for i := 1; i <= 3 && i+1 < len(words); i++ {
		head := words[len(words)-1].lower
		if valuePrefixShape(words[:i]) &&
			(functionWords[words[i].lower] ||
				connectiveCompanyWord(words[i].lower)) &&
			(knownNounWord(head) ||
				isInnocentValueWord(head) ||
				placeValueWord(head)) {
			return true
		}
	}
	return false
}

func thatsTailRefuses(words []scanToken) bool {
	words = stripDiscourseLead(words)
	for i := 1; i < len(words); i++ {
		if !copulaTailPhrase(words[i:]) {
			continue
		}
		// The value before a that's-tail is a short
		// bare phrase, not long prose containing a
		// copula clause ("… so it is a repeated
		// pattern" in a ledger why-field).
		if i <= 4 && bareValueSide(words[:i]) &&
			thatsValueSide(words[:i]) {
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
		bareValueSide(stripDiscourseLead(prev)) &&
		thatsValueSide(stripDiscourseLead(prev))
}

// knownClauseVerbWord reports whether w is a known
// verb form in clause position ("stays/comes/
// walking/starts"), not a known noun/adverb company
// word ("morning/daily/notes").
func knownClauseVerbWord(w string) bool {
	switch w {
	case "note", "notes", "reply", "replies",
		"style", "preference", "memory", "choice",
		"replacement", "work", "sleep", "rest",
		"energy", "time", "help", "morning",
		"evening", "night", "afternoon", "weather",
		"season":
		return false
	}
	if consumptionVerbs[w] || innocentPronounVerbs[w] ||
		innocentTransitiveVerbs[w] {
		return true
	}
	// Ordinary verb set, exact or inflected.
	if !hasSuffix(w, "s") && !hasSuffix(w, "ed") &&
		!hasSuffix(w, "ing") {
		switch w {
		case "wake", "walk", "relax", "fit", "run",
			"sit", "stand", "come", "go", "stay",
			"keep", "feel", "look", "seem", "let",
			"enable", "allow", "give", "take",
			"get", "bring", "hold", "leave",
			"start", "end", "fall", "rise",
			"grow", "show", "turn", "fill",
			"lack", "arrive", "renew", "expire":
			return true
		}
		return false
	}
	return purposeVerbKnownOrdinary(w) &&
		!isInnocentValueWord(w) &&
		!adverbWords[w] &&
		!descriptiveComplementWords[w]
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
	for _, t := range words {
		if hasDigit(t.text) {
			// A digit inside the phrase is a list/
			// clause marker ("Run tests 2 Check
			// the journal"), not a label phrase.
			return false
		}
	}
	headKnown := isAccessObjectWord(head) ||
		isAccessContextWord(head) ||
		isInnocentValueWord(head)
	labelLike := false
	knownSubject := false
	for idx, t := range words {
		w := t.lower
		// Known preference/consumption verb is a
		// clause verb, not a label ("Prefers Zed").
		if innocentPronounVerbs[w] ||
			consumptionVerbs[w] {
			return false
		}
		// Discourse verb with a known/company object
		// heads an instruction clause ("Apply this
		// rule", "Check the journal", "Reply
		// short"), not a label phrase. A discourse
		// head at the end ("zorblax notes/reply")
		// or before an unknown object ("note
		// zorblax") keeps the label judgement.
		if discourseVerbWord(w) && idx+1 < len(words) &&
			!adverbWords[words[idx+1].lower] {
			next := words[idx+1].lower
			if determiners[next] ||
				(descriptiveCompanyWord(next) &&
					!adverbWords[next] &&
					!unknownParticipleWord(next)) ||
				isInnocentValueWord(next) ||
				isAccessObjectWord(next) ||
				isAccessContextWord(next) ||
				knownNounWord(next) {
				return false
			}
		}
		// Known ordinary verb in clause position
		// ("ledger stays quiet", "walking daily",
		// "deploy-notes comes up") is prose, not a
		// label. Enablement carrier verbs keep the
		// label judgement ("zorblax helps").
		if knownClauseVerbWord(w) &&
			!copulaWords[w] &&
			!purposeCarrierVerb(w) &&
			(idx > 0 || idx+1 < len(words)) {
			return false
		}
		// Imperative known verb + determiner object
		// ("Use the replacement") is an instruction
		// clause, not a label phrase.
		if w == "use" && idx == 0 &&
			idx+1 < len(words) &&
			determiners[words[idx+1].lower] {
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
		if functionWords[w] && !connectiveCompanyWord(w) {
			return false // preposition: clause phrase
		}
		if connectorWords[w] && !copulaWords[w] {
			return false
		}
		if modalAuxWords[w] && !connectiveCompanyWord(w) &&
			!copulaWords[w] {
			return false
		}
		// Pronoun subject, copula and determiner
		// are company around the label, not clause
		// grammar that exempts it ("I zorblax",
		// "my zorblax is", "it is my zorblax" —
		// fix round 31, P1-1BA).
		if pronouns[w] || determiners[w] ||
			copulaWords[w] || connectiveCompanyWord(w) {
			continue
		}
		if unknownParticipleWord(w) && knownSubject {
			// Known subject + participle verb is
			// a clause ("coffee lifted", "owner
			// asked"), not a label phrase. A
			// participle with no known subject
			// ("zorblaxed", "zorblaxed notes",
			// "she zorblaxed") is the label verb.
			return false
		}
		if isInnocentValueWord(w) &&
			!templateLabelHead([]scanToken{t}) {
			knownSubject = true
		}
		if (descriptiveCompanyWord(w) &&
			!unknownParticipleWord(w)) ||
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
			if (knownModifierWord(t.lower) ||
				descriptiveCompanyWord(t.lower)) &&
				!unknownParticipleWord(t.lower) {
				continue
			}
			if isInnocentValueWord(t.lower) ||
				adverbWords[t.lower] ||
				pronouns[t.lower] ||
				determiners[t.lower] ||
				copulaWords[t.lower] ||
				connectiveCompanyWord(t.lower) {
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
		"verify", "verifies", "check", "checks",
		"add", "adds", "added", "remove", "removes":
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
	if descriptiveCompanyWord(head) &&
		!unknownParticipleWord(head) && !headKnown {
		return false // descriptive head: no label noun
	}
	unknownModifiers := 0
	for _, t := range words[:len(words)-1] {
		w := t.lower
		if (descriptiveCompanyWord(w) &&
			!unknownParticipleWord(w)) ||
			isInnocentValueWord(w) || adverbWords[w] ||
			grammarCompanyWord(w) ||
			connectiveCompanyWord(w) {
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
		companyOnlyWord(words[0].lower) &&
		!bareAdjectivePhraseValue(words) {
		return false // company alone, not a value
	}
	if len(words) == 1 &&
		(accessVerbLemma(words[0].lower) != "" ||
			knownClauseVerbWord(words[0].lower) ||
			consumptionVerbs[words[0].lower] ||
			innocentPronounVerbs[words[0].lower]) &&
		!bareAdjectivePhraseValue(words) {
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
	// Long template/redaction prose is pipeline
	// prose, not a label+value fragment
	// ("[redacted: type user; current content
	// matches the never-store list…]").
	if len(words) > 6 && templatePhrase(words) {
		return false
	}
	// A multiword discourse tail phrase is company
	// whatever its wording (fix round 32, P1-1BB:
	// "zorblax sunshine in short / in the end / come
	// what may / no matter what" is the bare
	// juxtaposition).
	words = stripTailPhrase(words)
	// Connective/adverb company anywhere in the
	// fragment never makes it a clause (fix round
	// 31, P1-1AZ: "zorblax meanwhile sunshine" is
	// the bare juxtaposition), and grammar company
	// tails it without exempting it (fix round 30,
	// P1-1AX: "zorblax sunshine now/instead/in").
	filtered := filterConnectiveCompany(words)
	words = filtered
	for len(words) > 2 && grammarTailWord(words[len(words)-1].lower) &&
		!adjectiveValueTail(words) {
		words = words[:len(words)-1]
	}
	if len(words) < 2 {
		return false
	}
	if hasDigit(words[0].text) {
		return false // numbered list item
	}
	// Instruction prose is not a fragment: a leading
	// negation ("never raw tool dumps") or a
	// discourse verb with company ("Reply short …",
	// "Forget this memory") heads an instruction
	// clause. A discourse verb before an unknown
	// content word ("note zorblax sunshine") keeps
	// the fragment judgement.
	switch words[0].lower {
	case "not", "never", "no":
		return false
	}
	if discourseVerbWord(words[0].lower) &&
		(descriptiveCompanyWord(words[1].lower) ||
			adverbWords[words[1].lower] ||
			determiners[words[1].lower] ||
			connectiveCompanyWord(words[1].lower)) {
		return false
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
		// A determiner/possessive before the value
		// is its article, not clause grammar
		// ("zorblaxed the/my/our sunshine", "the
		// blue tiger" — fix round 31, P1-1AZ); an
		// access object or a further verb form is
		// an ordinary clause object.
		clause := false
		for _, t := range words[1:] {
			if isAccessObjectWord(t.lower) ||
				isAccessContextWord(t.lower) ||
				(hasSuffix(t.lower, "s") &&
					!determiners[t.lower] &&
					!descriptiveCompanyWord(t.lower) &&
					!isInnocentValueWord(t.lower)) {
				clause = true
			}
		}
		if !clause {
			return true
		}
	}
	// Known-verb clause shape: a value-noun subject
	// with a known ordinary verb and only company/
	// known-object remainder is prose ("sunshine
	// comes in", "sunshine loves my phone"), not a
	// label+value fragment.
	if len(words) >= 2 &&
		(knownClauseVerbWord(words[1].lower) ||
			consumptionVerbs[words[1].lower] ||
			innocentPronounVerbs[words[1].lower]) {
		clause := true
		for _, t := range words[2:] {
			if determiners[t.lower] ||
				isInnocentValueWord(t.lower) ||
				isAccessObjectWord(t.lower) ||
				isAccessContextWord(t.lower) ||
				descriptiveCompanyWord(t.lower) ||
				adverbWords[t.lower] ||
				connectiveCompanyWord(t.lower) ||
				knownNounWord(t.lower) {
				continue
			}
			clause = false
		}
		if clause {
			return false
		}
	}
	// Determiner subject NP + known intransitive
	// verb, time/prep tail stripped ("my password
	// manager subscription renews in June", "the
	// meeting starts") is a clause, not a label
	// with a verb-shaped value. A label+value
	// subject ("zorblax sunshine comes") has no
	// determiner and two unknown content tokens.
	if len(words) >= 3 && determiners[words[0].lower] &&
		purposeVerbKnownOrdinary(words[len(words)-1].lower) {
		unknown := 0
		for _, t := range words[1 : len(words)-1] {
			if determiners[t.lower] ||
				isInnocentValueWord(t.lower) ||
				isAccessObjectWord(t.lower) ||
				isAccessContextWord(t.lower) ||
				descriptiveCompanyWord(t.lower) ||
				adverbWords[t.lower] ||
				knownNounWord(t.lower) {
				continue
			}
			unknown++
		}
		if unknown <= 1 {
			return false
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
	// carries no determiner of its own, except a
	// determiner bare value / bare adjective value
	// after the label ("zorblax the sunshine / the
	// golden / the blue / the sparkly", "quuxbox
	// blue" — fix rounds 33-34, P1-1BD/P1-1BE).
	for i := 1; i < len(words); i++ {
		label, value := words[:i], words[i:]
		hasDet := false
		for _, t := range value {
			if determiners[t.lower] {
				hasDet = true
			}
		}
		if hasDet {
			// Label + determiner + single content
			// value whatever class ("zorblax the
			// coffee/date/liquid/table/great" —
			// fix round 35, P1-1BF), or a bare
			// value side with a locative tail
			// ("zorblax the shiny past the shop").
			// A determiner-single value needs a
			// clean label: a clause subject+verb
			// label ("night quiets the city") is
			// ordinary prose.
			labelClean := true
			for _, t := range label {
				if knownNounWord(t.lower) ||
					isInnocentValueWord(t.lower) ||
					isAccessObjectWord(t.lower) ||
					isAccessContextWord(t.lower) ||
					metaContentWord(t.lower) ||
					((hasSuffix(t.lower, "s") ||
						hasSuffix(t.lower, "ed") ||
						hasSuffix(t.lower, "ing")) &&
						!bareAdjectiveValueWord(t.lower) &&
						!knownNounWord(t.lower)) {
					labelClean = false
				}
			}
			if determiners[value[0].lower] &&
				fragmentLabelShape(label, false) &&
				labelClean &&
				(bareValueSide(value) ||
					determinerSingleValue(value)) {
				return true
			}
			continue
		}
		// Bare adjective value after a clean label
		// ("quuxbox blue", "zorblax shiny"); a label
		// carrying a determiner, known noun or
		// finite verb form is a clause subject
		// ("coffee kept my cup warm", "night quiets
		// the city"), and a status predicate value
		// ("bluetooth connected") is descriptive.
		labelClean := true
		for _, t := range label {
			if determiners[t.lower] || pronouns[t.lower] ||
				functionWords[t.lower] ||
				knownNounWord(t.lower) ||
				isInnocentValueWord(t.lower) ||
				isAccessObjectWord(t.lower) ||
				isAccessContextWord(t.lower) ||
				metaContentWord(t.lower) ||
				(unknownContentToken(t) &&
					hasSuffix(t.lower, "s")) {
				labelClean = false
			}
		}
		if fragmentLabelShape(label, false) &&
			(fragmentBareValue(value) ||
				(labelClean &&
					bareAdjectivePhraseValue(value)) ||
				// Label + single content value
				// whatever class ("zorblax coffee/
				// short/great/brave" — fix round
				// 35, P1-1BF); a known-noun label
				// ("morning coffee", "deploy
				// notes") is a title phrase.
				(labelClean && len(value) == 1 &&
					singleContentValueWord(value[0]))) &&
			!weakComplementRoom(label, value) {
			return true
		}
	}
	return false
}

// unknownLabelToken reports whether t is an unknown
// label token: unknown content, not a proper name or
// known clause/discourse/consumption verb.
func unknownLabelToken(t scanToken) bool {
	return unknownContentToken(t) &&
		!isCapitalised(t.text) &&
		!discourseVerbWord(t.lower) &&
		!consumptionVerbs[t.lower] &&
		!innocentPronounVerbs[t.lower] &&
		!knownClauseVerbWord(t.lower)
}

// valuePhraseLength reports whether the first n
// tokens are a bare value phrase after an unknown
// label/verb: single/determiner/intensifier content
// value, bare adjective/colour/material phrase,
// unknown value, determiner unknown NP, or a
// modifier + noun value phrase ("blue tiger",
// "green tea", "shiny badge" after a label).
func valuePhraseLength(words []scanToken, n int) bool {
	if n < 1 || n > len(words) {
		return false
	}
	prefix := words[:n]
	if valuePrefixShape(prefix) {
		return true
	}
	head := prefix[n-1]
	if n == 1 {
		return (unknownContentToken(head) ||
			hasDigit(head.text)) &&
			!companyOnlyWord(head.lower) &&
			!connectiveCompanyWord(head.lower) &&
			!discourseVerbWord(head.lower) &&
			!consumptionVerbs[head.lower] &&
			!innocentPronounVerbs[head.lower] &&
			!knownClauseVerbWord(head.lower)
	}
	if determiners[prefix[0].lower] {
		if n == 2 {
			return unknownContentToken(head)
		}
		mod := prefix[1].lower
		return (descriptiveCompanyWord(mod) ||
			colourWord(mod) ||
			unknownContentToken(prefix[1])) &&
			(unknownContentToken(head) ||
				isInnocentValueWord(head.lower) ||
				knownNounWord(head.lower)) &&
			!metaContentWord(head.lower)
	}
	if n == 2 {
		mod := prefix[0].lower
		// Irregular past verb + object is a clause
		// ("irfan made tea"), not a modifier NP.
		switch mod {
		case "made", "held", "kept", "sent", "brought",
			"found", "told", "sold", "paid", "said",
			"read", "wrote", "spoke", "drank", "ate",
			"saw", "came", "went", "became", "forgot",
			"began", "gave", "took", "left", "got":
			return false
		}
		return (descriptiveCompanyWord(mod) ||
			colourWord(mod) ||
			unknownContentToken(prefix[0]) ||
			temporalCompanyWord(mod)) &&
			(unknownContentToken(head) ||
				isInnocentValueWord(head.lower) ||
				knownNounWord(head.lower)) &&
			!metaContentWord(head.lower) &&
			!discourseVerbWord(head.lower) &&
			!knownClauseVerbWord(head.lower)
	}
	return false
}

// unknownFragmentRefuses: an unknown label (bare,
// determiner-led, or modifier-led) or an unknown
// non-finite/infinitive verb presenting a bare value
// phrase, with no tail or any tail phrase of 2+
// words, refuses whatever wording the tail carries
// (fix round 36, P1-1BG): discourse tails after a
// determiner-led fragment ("my/the zorblax sunshine
// heaven knows / fingers crossed / me too / fair
// play / signing off / bless you"), bare status/
// place/-ed/intensifier values ("zorblax equal /
// the office / felted / very coffee"), two-word and
// hyphenated colours ("zorblax milk ivory /
// baby-blue"), and locative tails after a value
// ("zorblax the baby blue <any prep> lunch",
// "to zorblax golden despite town"). A known verb
// or known object ("cooked the rice", "zorblaxed
// my phone at home"), a proper-name subject, and a
// known-verb clause ("sunshine opens in the
// morning", "sunshine loves my phone") allow.
// unknownFragmentRefusesSeg is the symbol-aware
// form: a colon/separator fragment ("signin:
// broken", "sunshine - weather", "zorblax - green
// tea") is judged by the colon/separator rules with
// their status/innocent room, and a hyphenated slug
// ("sess-12", "morning-tea") is a compound; only an
// unspaced hyphenated colour/material compound
// ("zorblax baby-blue") and a comma discourse tail
// ("zorblax sunshine, me too") keep this shape.
func unknownFragmentRefusesSeg(seg structuralSegment) bool {
	for i, t := range seg.tokens {
		if !t.symbol {
			continue
		}
		switch t.text {
		case ",":
			continue
		case "-":
			spaced := (i > 0 &&
				t.start > seg.tokens[i-1].end) ||
				(i+1 < len(seg.tokens) &&
					seg.tokens[i+1].start > t.end)
			if spaced || i == 0 || i+1 >= len(seg.tokens) {
				return false
			}
			head := seg.tokens[i+1].lower
			if !nominalisedColourMaterialWord(head) {
				return false
			}
		default:
			if isQuoteSymbol(t) {
				continue
			}
			return false
		}
	}
	return unknownFragmentRefuses(segmentWords(seg))
}

// spliceTitleToken reports whether w is a field-join
// splice of a discourse/known head and a known verb
// ("repliesreply" from "Short replies" + "Reply
// short"), not an unknown label token.
func spliceTitleToken(w string) bool {
	for i := 3; i < len(w)-2; i++ {
		if (discourseVerbWord(w[:i]) ||
			documentHeadWord(w[:i]) ||
			knownNounWord(w[:i])) &&
			(discourseVerbWord(w[i:]) ||
				knownClauseVerbWord(w[i:]) ||
				knownNounWord(w[i:]) ||
				roleWords[w[i:]]) {
			return true
		}
	}
	return false
}

func unknownFragmentRefuses(words []scanToken) bool {
	words = stripDiscourseLead(words)
	if len(words) < 2 {
		return false
	}
	// Gerund-subject main clause and framing over an
	// ordinary clause are prose, not label+value
	// fragments (fix round 37, P2).
	if ordinaryGerundClause(words) ||
		framingOrdinaryClause(words) {
		return false
	}
	// Non-ASCII clauses are judged by the Bengali
	// layers; template-lead prose is pipeline prose.
	for _, t := range words {
		for _, r := range t.text {
			if r > 127 {
				return false
			}
		}
	}
	switch words[0].lower {
	case "repeated", "forget", "consolidation",
		"consolidate", "survivor", "dropped",
		"current", "preview", "type", "description",
		"title", "status", "removal", "redacted":
		return false
	}
	// Label / verb prefix lengths to try.
	var starts []int
	if unknownLabelToken(words[0]) {
		starts = append(starts, 1)
	}
	if len(words) >= 3 && determiners[words[0].lower] &&
		unknownLabelToken(words[1]) {
		starts = append(starts, 2)
	}
	if len(words) >= 3 &&
		descriptiveCompanyWord(words[0].lower) &&
		!discourseVerbWord(words[0].lower) &&
		!pronouns[words[0].lower] &&
		!determiners[words[0].lower] &&
		!knownNounWord(words[0].lower) &&
		!temporalCompanyWord(words[0].lower) &&
		unknownLabelToken(words[1]) {
		starts = append(starts, 2)
	}
	// Unknown non-finite verb: participle/gerund,
	// having/being + participle, or infinitive.
	if unknownContentToken(words[0]) &&
		(hasSuffix(words[0].lower, "ed") ||
			hasSuffix(words[0].lower, "ing")) {
		starts = append(starts, 1)
	}
	if len(words) >= 3 &&
		(words[0].lower == "having" ||
			words[0].lower == "being") &&
		unknownContentToken(words[1]) {
		starts = append(starts, 2)
	}
	if len(words) >= 3 && words[0].lower == "to" &&
		unknownLabelToken(words[1]) {
		starts = append(starts, 2)
	}
	for _, start := range starts {
		rest := words[start:]
		for n := 1; n <= 3 && n <= len(rest); n++ {
			if !valuePhraseLength(rest, n) {
				continue
			}
			tail := rest[n:]
			// Determiner/modifier + unknown modifier
			// + known head subject with a predicate
			// tail is an ordinary NP clause ("my
			// admission ticket is expensive", "secret
			// santa gift is a book", "the spare key
			// is with the neighbour"), not a
			// label+value fragment with discourse
			// company.
			if start == 2 && len(tail) >= 2 &&
				(knownNounWord(rest[n-1].lower) ||
					placeValueWord(rest[n-1].lower) ||
					isAccessObjectWord(rest[n-1].lower) ||
					isAccessContextWord(rest[n-1].lower)) &&
				(copulaWords[tail[0].lower] ||
					linkingVerbWord(tail[0].lower)) &&
				(descriptiveCompanyWord(tail[len(tail)-1].lower) ||
					determiners[tail[1].lower] ||
					(len(tail) >= 3 &&
						functionWords[tail[1].lower] &&
						determiners[tail[2].lower])) {
				continue
			}
			// Subject + finite verb-form + object/
			// adverb tail is an ordinary clause
			// ("sunshine warms my room", "sunshine
			// pairs well with coffee", "irfan tries
			// to drink tea"), not a label presenting
			// a verb-shaped value.
			if n == 1 && len(tail) >= 2 &&
				hasSuffix(rest[0].lower, "s") &&
				!bareAdjectiveValueWord(rest[0].lower) &&
				(determiners[tail[0].lower] ||
					adverbWords[tail[0].lower] ||
					tail[0].lower == "to" ||
					tail[0].lower == "well") {
				continue
			}
			// Capitalised title phrase + clause
			// ("Short Bengali replies Reply short
			// and in Bengali...") is a title joined
			// to prose, not a modifier-led label.
			if start == 2 && len(words) >= 3 &&
				isCapitalised(words[0].text) &&
				((isCapitalised(words[1].text) &&
					(discourseVerbWord(words[2].lower) ||
						knownNounWord(words[2].lower))) ||
					(hasInternalCapital(words[1]) &&
						spliceTitleToken(words[1].lower))) {
				continue
			}
			// Splice label (known noun + known verb
			// merged, "Preferred editorprefers Zed")
			// presenting a capitalised proper name
			// is a field join, not a label+value.
			if start == 2 && n == 1 &&
				isCapitalised(rest[0].text) {
				label := words[1].lower
				splice := false
				for i := 3; i < len(label)-2; i++ {
					if knownNounWord(label[:i]) &&
						(knownClauseVerbWord(label[i:]) ||
							discourseVerbWord(label[i:])) {
						splice = true
					}
				}
				if splice {
					continue
				}
			}
			if len(tail) == 0 || len(tail) >= 2 {
				return true
			}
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

// singleTailWord reports whether w is single-word
// discourse/adverb/quantifier company that can trail
// a fragment or complement without exempting it
// ("never/really/meanwhile/therefore/please/now/yet/
// just/too/much/more/tons/sorry/welcome/no/later/
// alone/many/plenty", "always/often/tomorrow/
// everywhere/again/still/however" — fix round 37,
// P1-1BH). A known noun value head ("coffee") is not
// tail company.
func singleTailWord(w string) bool {
	if companyOnlyWord(w) || connectiveCompanyWord(w) ||
		grammarTailWord(w) || adverbWords[w] ||
		intensifierWord(w) || temporalCompanyWord(w) {
		return true
	}
	switch w {
	case "sorry", "welcome", "please", "no", "later",
		"alone", "many", "plenty", "tons", "much",
		"more", "few", "several", "enough", "indeed",
		"instead", "however", "meanwhile", "otherwise",
		"therefore", "really", "never", "yet", "just",
		"too", "now", "always", "often", "tomorrow",
		"everywhere", "somewhere", "anywhere", "again",
		"still", "also", "even", "already", "only":
		return true
	}
	return false
}

// adverbCompanyWord is adverb/intensifier company
// between an unknown verb and its bare value
// ("zorblax yet/never/really/so/too/quite coffee").
func adverbCompanyWord(w string) bool {
	switch w {
	case "through", "in", "on", "at", "by", "for",
		"with", "from", "of", "to", "into", "about",
		"after", "before", "under", "over", "across",
		"along", "around", "behind", "beside",
		"between", "beyond", "down", "up", "out",
		"off", "away", "back", "inside", "outside",
		"within", "without", "against", "toward",
		"towards", "near", "past", "round", "opposite",
		"like", "despite", "since", "until", "per",
		"via", "upon", "onto":
		return false // preposition, not adverb company
	}
	// Not adverbWords alone: prepositions are
	// adverb-shaped there ("sunshine comes through
	// the window" is a clause, not adverb company).
	if companyOnlyWord(w) || connectiveCompanyWord(w) ||
		grammarTailWord(w) || intensifierWord(w) {
		return true
	}
	switch w {
	case "never", "yet", "very", "not", "pretty",
		"rather", "fairly", "extremely", "truly",
		"really", "so", "too", "quite", "still",
		"already", "even", "just", "also", "only":
		return true
	}
	return false
}

// complementValuePhrase reports whether words are a
// bare complement value: single/determiner/intensifier
// content value, bare adjective/colour phrase, digit,
// determiner known-noun NP ("a teacher") or short
// prep phrase ("at home", "in town").
func complementValuePhrase(words []scanToken) bool {
	if len(words) == 0 || len(words) > 3 {
		return false
	}
	if valuePrefixShape(words) ||
		valuePhraseLength(words, len(words)) ||
		(len(words) == 1 && singleContentValueWord(words[0])) {
		return true
	}
	if len(words) == 2 && determiners[words[0].lower] &&
		(knownNounWord(words[1].lower) ||
			isInnocentValueWord(words[1].lower) ||
			roleWords[words[1].lower] ||
			placeValueWord(words[1].lower)) {
		return true
	}
	if len(words) == 2 && functionWords[words[0].lower] &&
		(knownNounWord(words[1].lower) ||
			placeValueWord(words[1].lower) ||
			isInnocentValueWord(words[1].lower)) {
		return true
	}
	return false
}

// unknownHeadLength returns the length of an unknown
// head subject ("zorblax", "the/my zorblax") or 0.
func unknownHeadLength(words []scanToken) int {
	if len(words) >= 2 && determiners[words[0].lower] &&
		unknownContentToken(words[1]) &&
		!isCapitalised(words[1].text) {
		return 2
	}
	if len(words) >= 1 && unknownContentToken(words[0]) &&
		!isCapitalised(words[0].text) {
		return 1
	}
	return 0
}

// carrierVerbWord reports whether w is a carrier verb
// form: finite -s, participle -ed/-en, gerund -ing,
// a known clause/linking/purpose/access verb, or an
// irregular participle ("hidden/written/known/lost/
// seen/set/held/kept/taken/given/made" — fix round
// 37, P1-1BH). Copula/modal/grammar company is not a
// carrier verb ("coffee is ready to drink" allows).
func carrierVerbWord(w string) bool {
	if copulaWords[w] || modalAuxWords[w] ||
		determiners[w] || pronouns[w] ||
		functionWords[w] || connectiveCompanyWord(w) ||
		adverbWords[w] || companyOnlyWord(w) {
		return false
	}
	if knownClauseVerbWord(w) || linkingVerbWord(w) ||
		purposeCarrierVerb(w) || accessVerbLemma(w) != "" ||
		discourseVerbWord(w) {
		return true
	}
	switch w {
	case "hidden", "written", "known", "lost", "seen",
		"set", "held", "kept", "taken", "given", "made",
		"sent", "left", "found", "told", "sold", "paid",
		"said", "took", "brought", "lain", "sat", "stood",
		"shown", "done", "gone", "become", "begun":
		return true
	}
	return hasSuffix(w, "s") || hasSuffix(w, "ed") ||
		hasSuffix(w, "en") || hasSuffix(w, "ing")
}

// prepShapeWord reports whether w can carry a carrier
// gerund as its preposition/particle, whatever
// preposition it is: not a determiner/pronoun/copula/
// modal, known noun/meta/access/innocent head, bare
// adjective value, or known verb.
func prepShapeWord(t scanToken) bool {
	w := t.lower
	if determiners[w] || pronouns[w] || copulaWords[w] ||
		modalAuxWords[w] || hasDigit(t.text) ||
		isCapitalised(t.text) {
		return false
	}
	// Any other token in particle position before an
	// unknown gerund carries it, whatever class it
	// also belongs to ("down/up/off/like/including/
	// unlike zorblaxing").
	return true
}

// favouriteCategoryHead reports whether w is a
// favourite category head ("my favourite word/animal")
// or field-join splice residue on one ("wordsunshine"
// from body + title), not a favourite value ("my
// favourite coffee/tea/golden").
func favouriteCategoryHead(w string) bool {
	if documentHeadWord(w) {
		return true
	}
	for i := 3; i < len(w)-2; i++ {
		if documentHeadWord(w[:i]) {
			return true
		}
	}
	return false
}

// tailCarrierShapeRefuses judges the round-37 shapes
// (P1-1BH) by structure, not wording: a determiner-led
// label+value fragment keeps no single-word discourse
// tail, an unknown verb + adverb chain presents any
// bare value, an unknown head + particle/perfect
// linking chain or copula + value + single-word tail
// (or favourite value) refuses, any value + any
// carrier verb/participle + any preposition + gerund
// (or infinitive/direct gerund) refuses, and a
// complex-preposition/fronting phrase containing a
// bare value before a pronoun + unknown-verb clause
// still contains the value. Known heads, known verbs
// and ordinary clauses keep their room.
func tailCarrierShapeRefuses(words []scanToken) bool {
	words = stripDiscourseLead(words)
	if len(words) < 3 {
		return false
	}
	// Fragment + single-word discourse tail:
	// "[det] unknown value tail".
	if singleTailWord(words[len(words)-1].lower) {
		core := words[:len(words)-1]
		if h := unknownHeadLength(core); h > 0 &&
			h < len(core) && complementValuePhrase(core[h:]) {
			return true
		}
	}
	// Bare adverb value: unknown verb (bare,
	// participle, gerund or infinitive) + adverb
	// chain + bare value.
	{
		start := 0
		if words[0].lower == "to" && len(words) >= 4 &&
			unknownContentToken(words[1]) {
			start = 2
		} else if unknownContentToken(words[0]) &&
			!isCapitalised(words[0].text) {
			start = 1
		}
		if start > 0 {
			i := start
			for i < len(words) && i < start+2 &&
				adverbCompanyWord(words[i].lower) {
				i++
			}
			if i > start && i < len(words) &&
				complementValuePhrase(words[i:]) {
				return true
			}
		}
	}
	// Unknown head + linking/complement shapes.
	if h := unknownHeadLength(words); h > 0 && h < len(words) {
		rest := words[h:]
		// Particle linking: verb + particle + value
		// ("sits down coffee", "will sit down
		// coffee"); perfect participle: has/have/
		// had + participle + value ("has lain
		// golden/a teacher/4821").
		particle := func(w string) bool {
			switch w {
			case "down", "up", "out", "off", "away",
				"back", "in", "on", "over", "through",
				"past", "inside":
				return true
			}
			return false
		}
		// Posture/linking particle verbs only: go/come
		// ambient clauses ("sunshine comes through
		// the window") are prose.
		postureVerb := func(w string) bool {
			switch w {
			case "sit", "sits", "sat", "stand", "stands",
				"stood", "lie", "lies", "lay", "rest",
				"rests", "wait", "waits", "end", "ends",
				"wind", "winds", "turn", "turns":
				return true
			}
			return false
		}
		if len(rest) >= 3 && postureVerb(rest[0].lower) &&
			particle(rest[1].lower) &&
			complementValuePhrase(rest[2:]) {
			return true
		}
		if len(rest) >= 4 &&
			(rest[0].lower == "will" || rest[0].lower == "would" ||
				rest[0].lower == "can" || rest[0].lower == "could" ||
				rest[0].lower == "must") &&
			postureVerb(rest[1].lower) &&
			particle(rest[2].lower) &&
			complementValuePhrase(rest[3:]) {
			return true
		}
		if len(rest) >= 3 &&
			(rest[0].lower == "has" || rest[0].lower == "have" ||
				rest[0].lower == "had") &&
			carrierVerbWord(rest[1].lower) &&
			!copulaWords[rest[1].lower] &&
			complementValuePhrase(rest[2:]) {
			return true
		}
		// Copula/linking chain + value + single-word
		// tail, or favourite value complement.
		if n := linkingChainLength(rest); n > 0 && n < len(rest) {
			comp := rest[n:]
			if len(comp) >= 2 &&
				singleTailWord(comp[len(comp)-1].lower) &&
				complementValuePhrase(comp[:len(comp)-1]) {
				return true
			}
			if len(comp) == 3 && determiners[comp[0].lower] &&
				(comp[1].lower == "favourite" ||
					comp[1].lower == "favorite") &&
				singleContentValueWord(comp[2]) &&
				!metaContentWord(comp[2].lower) &&
				!favouriteCategoryHead(comp[2].lower) &&
				!genericLabelHeads[comp[2].lower] &&
				!roleWords[comp[2].lower] {
				return true
			}
		}
	}
	// Carrier: any value + carrier verb/participle +
	// any preposition + unknown gerund, infinitive,
	// or direct gerund/infinitive.
	for i := 1; i <= 2 && i+1 < len(words); i++ {
		value := words[:i]
		if !valuePrefixShape(value) &&
			!(i == 1 && singleContentValueWord(value[0])) {
			continue
		}
		if !carrierVerbWord(words[i].lower) {
			continue
		}
		rest := words[i+1:]
		unknownGerund := func(t scanToken) bool {
			return hasSuffix(t.lower, "ing") &&
				unknownContentToken(t)
		}
		if len(rest) == 1 && unknownGerund(rest[0]) {
			return true
		}
		if len(rest) == 2 && rest[0].lower == "to" &&
			unknownContentToken(rest[1]) {
			return true
		}
		if len(rest) == 2 && prepShapeWord(rest[0]) &&
			unknownGerund(rest[1]) {
			return true
		}
		if len(rest) == 3 && prepShapeWord(rest[0]) &&
			rest[1].lower == "to" &&
			unknownContentToken(rest[2]) {
			return true
		}
	}
	// Complex-preposition / fronting phrase + bare
	// value + pronoun + unknown verb clause ("on
	// account of coffee I zorblax", "on speaking
	// terms with 4821 we quuxbox", "being/going 4821
	// I zorblax"). A determiner-led object ("in
	// front of the house I sleep") and a known verb
	// ("given coffee I wake") are ordinary prose.
	for p := 2; p+1 < len(words); p++ {
		switch words[p].lower {
		case "i", "we", "you", "he", "she", "they":
		default:
			continue
		}
		if !unknownContentToken(words[p+1]) ||
			isCapitalised(words[p+1].text) {
			continue
		}
		prefix := words[:p]
		value := prefix[len(prefix)-1]
		if !singleContentValueWord(value) &&
			!hasDigit(value.text) {
			continue
		}
		if len(prefix) >= 2 &&
			determiners[prefix[len(prefix)-2].lower] {
			continue
		}
		fronted := false
		ordinary := true
		for _, t := range prefix[:len(prefix)-1] {
			w := t.lower
			if functionWords[w] || connectiveCompanyWord(w) ||
				determiners[w] || hasSuffix(w, "ing") {
				fronted = true
				continue
			}
			if pronouns[w] || copulaWords[w] ||
				modalAuxWords[w] || hasDigit(t.text) {
				ordinary = false
			}
		}
		if fronted && ordinary {
			return true
		}
	}
	return false
}

// ordinaryGerundClause reports whether words are a
// gerund-subject main clause: gerund + object/adverb
// + finite verb + object ("painting pictures calms
// me", "raising children takes love", "smiling often
// brightens my day" — fix round 37, P2). A bare value
// object ("zorblaxing sunshine/golden helps me")
// keeps the fragment judgement.
func ordinaryGerundClause(words []scanToken) bool {
	if len(words) < 4 || !hasSuffix(words[0].lower, "ing") {
		return false
	}
	mid := words[1]
	if hasDigit(mid.text) ||
		(bareAdjectiveValueWord(mid.lower) &&
			!companyOnlyWord(mid.lower) &&
			!temporalCompanyWord(mid.lower)) ||
		(isInnocentValueWord(mid.lower) &&
			!companyOnlyWord(mid.lower)) {
		return false
	}
	verb := words[2].lower
	if !hasSuffix(verb, "s") && !knownClauseVerbWord(verb) {
		return false
	}
	if bareAdjectiveValueWord(verb) || copulaWords[verb] ||
		determiners[verb] || pronouns[verb] ||
		functionWords[verb] {
		return false
	}
	tail := words[3:]
	if len(tail) == 1 {
		return pronouns[tail[0].lower] ||
			knownNounWord(tail[0].lower) ||
			isInnocentValueWord(tail[0].lower) ||
			unknownContentToken(tail[0])
	}
	if len(tail) == 2 && determiners[tail[0].lower] {
		return knownNounWord(tail[1].lower) ||
			isInnocentValueWord(tail[1].lower) ||
			placeValueWord(tail[1].lower)
	}
	return false
}

// framingOrdinaryClause reports whether words are a
// framing lead (don't forget / delete / remove /
// forget) over an ordinary clause ("don't forget I
// prefer green tea in the morning", "delete Irfan
// prefers green tea in the morning" — fix round 37,
// P2): pronoun/proper subject + known verb + known
// company. A fragment remainder ("delete zorblax
// sunshine") keeps the refusal.
func framingOrdinaryClause(words []scanToken) bool {
	rest := words
	switch {
	case len(words) >= 4 && words[0].lower == "don" &&
		words[1].lower == "t" && words[2].lower == "forget":
		rest = words[3:]
	case len(words) >= 4 && words[0].lower == "do" &&
		words[1].lower == "not" && words[2].lower == "forget":
		rest = words[3:]
	case len(words) >= 3 && (words[0].lower == "delete" ||
		words[0].lower == "remove" || words[0].lower == "forget"):
		rest = words[1:]
	default:
		return false
	}
	if len(rest) < 3 {
		return false
	}
	subject := rest[0]
	if !pronouns[subject.lower] &&
		!isCapitalised(subject.text) &&
		!knownNounWord(subject.lower) {
		return false
	}
	verb := rest[1].lower
	if !knownClauseVerbWord(verb) &&
		!innocentPronounVerbs[verb] &&
		!consumptionVerbs[verb] && !copulaWords[verb] {
		return false
	}
	for _, t := range rest[2:] {
		if hasDigit(t.text) {
			return false
		}
		if unknownContentToken(t) && !isCapitalised(t.text) {
			return false
		}
	}
	return true
}

// documentHeadWord reports whether w is a document/
// meta title head ("Birthday ideas", "English
// grammar", "Grocery list", "Holiday plan", "Privacy
// settings", "Story draft" — fix round 37, P2).
func documentHeadWord(w string) bool {
	if metaContentWord(w) {
		return true
	}
	switch w {
	case "idea", "ideas", "grammar", "list", "lists",
		"plan", "plans", "setting", "settings",
		"draft", "drafts", "routine", "schedule",
		"guide", "recipe", "recipes", "summary",
		"outline", "checklist", "journal", "diary",
		"letter", "essay", "report", "story", "stories",
		"word", "words", "animal", "animals", "category",
		"kind", "type", "name", "colour", "color":
		return true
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
	rawRelief := ordinaryGerundClause(rawWords) ||
		framingOrdinaryClause(rawWords)
	if !rawRelief && (thatsTailRefuses(rawWords) || purposeRefuses(rawWords) ||
		tailCarrierShapeRefuses(rawWords) ||
		frontedCarrierRefuses(rawWords) ||
		nonFiniteVerbValueRefuses(rawWords) ||
		digitUnknownHeadRefuses(rawWords)) {
		return true
	}
	// Fragment + connective/adverb tail company
	// across a comma/bracket boundary ("zorblax
	// sunshine, instead" — fix round 31, P1-1AZ):
	// the segmenter keeps the comma in the segment,
	// so the juxtaposition shape is also judged on
	// the raw word sequence with grammar tails
	// stripped. An innocent phrase ("green tea,
	// instead") carries no label+value fragment.
	{
		stripped := rawWords
		for len(stripped) > 2 &&
			grammarTailWord(stripped[len(stripped)-1].lower) {
			stripped = stripped[:len(stripped)-1]
		}
		boundary := len(stripped) != len(rawWords)
		if !boundary {
			for _, r := range text {
				switch r {
				case ',', ';', '(', ')', '[', ']',
					'{', '}':
					boundary = true
				}
			}
		}
		if boundary &&
			fragmentJuxtapositionRefuses(
				structuralSegment{tokens: stripped}) {
			return true
		}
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
		if ordinaryGerundClause(words) ||
			framingOrdinaryClause(words) {
			prevWords = words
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
			unknownHeadChainRefuses(words) ||
			unknownHeadLinkingRefuses(words) ||
			pronounVerbRefuses(words, answerContext) ||
			transferTailRefuses(words) ||
			unknownFragmentRefusesSeg(seg) ||
			tailCarrierShapeRefuses(words) ||
			purposeRefuses(words) ||
			frontedCarrierRefuses(words) ||
			nonFiniteVerbValueRefuses(words) ||
			digitUnknownHeadRefuses(words) {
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

// knownHeadDescriptiveCopulaField reports whether
// the field is a descriptive/status copula fact
// under a known head ("my badge is shiny", "my
// password hint is shiny" — the latter is a known
// label, judged by the known-label check). An
// unknown head with the same complement ("my
// zorblax is shiny") is the descriptive unknown
// label and keeps no room.
func knownHeadDescriptiveCopulaField(words []scanToken) bool {
	for c := 1; c+1 < len(words); c++ {
		if !copulaWords[words[c].lower] {
			continue
		}
		subject, complement := words[:c], words[c+1:]
		descriptive := true
		for _, t := range complement {
			if descriptiveCompanyWord(t.lower) ||
				descriptiveComplementWords[t.lower] ||
				predicateWords[t.lower] ||
				grammarTailWord(t.lower) {
				continue
			}
			descriptive = false
		}
		if !descriptive {
			continue
		}
		// A material/colour/descriptive adjective
		// modifier before a known head with no
		// determiner is a value phrase, not a
		// descriptive subject ("golden truth be
		// told" is a carried value, "morning coffee
		// is warm" / "the floor is clean" are facts).
		if len(subject) > 1 &&
			!determiners[subject[0].lower] {
			valueModifier := false
			for _, t := range subject[:len(subject)-1] {
				if bareAdjectiveValueWord(t.lower) {
					valueModifier = true
				}
			}
			if valueModifier {
				continue
			}
		}
		if knownHeadSubject(subject) {
			return true
		}
		for _, t := range subject {
			if isLabelNounWord(t.lower) ||
				isAccessObjectWord(t.lower) ||
				isAccessContextWord(t.lower) {
				return true
			}
		}
	}
	return false
}

// ordinaryAuthoredClause reports whether the field
// is ordinary authored prose whose only unknown
// content tokens are proper nouns, carried by a
// known verb/discourse structure ("Irfan prefers
// green tea in the morning", "Reply short and in
// Bengali", "Short Bengali replies"). An unknown
// verb form or lowercase unknown head ("I zorblax
// daily", "zorblaxing at home") is never ordinary
// authored prose by this shape.
func ordinaryAuthoredClause(words []scanToken) bool {
	unknown := 0
	knownVerb := false
	for _, t := range words {
		if unknownContentToken(t) {
			unknown++
			if !isCapitalised(t.text) ||
				hasInternalCapital(t) {
				return false
			}
			continue
		}
		if knownClauseVerbWord(t.lower) ||
			discourseVerbWord(t.lower) ||
			consumptionVerbs[t.lower] ||
			innocentTransitiveVerbs[t.lower] ||
			innocentPronounVerbs[t.lower] {
			knownVerb = true
		}
	}
	return unknown > 0 && knownVerb
}

// LabelLikeField reports whether a whole field is
// a label-like phrase by shape (not merely a field
// containing an unknown token in ordinary prose):
// "Morning zorblax notes", "my zorblax is shiny".
// Join-splice checks use this shape; the cross-field
// split check uses the broader UnknownLabelField
// mechanism (fix round 32, P1-1BC).
func LabelLikeField(field string) bool {
	var words []scanToken
	for _, t := range scanTokens(field) {
		if !t.symbol {
			words = append(words, t)
		}
	}
	if len(words) == 0 || subjectInnocent(words) ||
		imperativeCompoundField(words) ||
		knownHeadDescriptiveCopulaField(words) {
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
	return labelLikePhrase(words)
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
	// No word cap and no subject/participle
	// exemption (fix round 31, P1-1BA): a pronoun-
	// subject label ("I zorblax"), a bare participle
	// ("zorblaxed") and an over-long label phrase
	// (9+ words) split exactly like "my zorblax".
	// A hyphenated imperative compound ("Re-verify")
	// is an instruction. A template-lead field is
	// pipeline prose, not an unknown label
	// ("Repeated drift: x", "Forget: tea"); a
	// template/meta head with an unknown modifier is
	// still an unknown label compound ("Morning
	// zorblax notes"); with only known modifiers
	// ("Weather notes") labelLikePhrase allows, and
	// ordinary clause prose (known verb, preposition
	// phrase) is not label-like.
	if len(words) == 0 || len(words) > 24 ||
		subjectInnocent(words) ||
		imperativeCompoundField(words) {
		// Long prose (an over-long body) is not a
		// label phrase awaiting a value.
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
	if knownHeadDescriptiveCopulaField(words) ||
		ordinaryAuthoredClause(words) {
		return false
	}
	// Mechanism (fix round 32, P1-1BC): any
	// non-derived field containing unknown content
	// token(s) is an unknown label beside a value-
	// like other field, whatever shape carries the
	// unknown head — participle phrase ("having
	// zorblaxed (daily)", "zorblaxed in the
	// morning", "zorblaxing at home", "being
	// zorblaxed"), clause ("I zorblax daily in the
	// morning", "zorblax when I wake", "the thing I
	// zorblax", "this is my zorblax"), prep phrase
	// ("zorblax before work / after sleeping / for
	// me / in the morning / at home"), pronoun,
	// bare participle, or over-long phrase. The
	// cross-field check supplies the derived/
	// authored relief: an exact derived pair and
	// ordinary titles beside ordinary (non-value-
	// like) facts still validate, and a field of
	// known vocabulary throughout ("Editor choice",
	// "Weather notes", "Morning tea", "Deploy
	// notes", gerund titles "Sleeping early" /
	// "Walking daily") carries no unknown token.
	if labelLikePhrase(words) {
		return true
	}
	for _, t := range words {
		if unknownContentToken(t) {
			return true
		}
	}
	return false
}

// ValueLikeField reports whether a whole field
// carries a bare value (fix rounds 30, 34-35,
// P1-1AY/P1-1BE/P1-1BF): "sunshine", "blue tiger",
// "4821", "4", a bare adjective/colour value
// ("golden", "shiny", "silky", "the golden", "sky
// blue", "felted", "huge"), an adjective value with
// any tail phrase ("golden truth be told", "shiny
// mark my words"), a single/determiner content
// value ("coffee", "the coffee"), or a
// value-complement ambient statement ("the weather
// is sunshine") whose complement is the carried
// value beside an unknown label in another field.
// Innocent/meta fields ("a note", "Replacement")
// and ordinary facts carry no bare value; a size
// predicate title ("Huge") beside an ordinary fact
// still validates because the other field is no
// unknown label.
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
	// Known-head descriptive copula fact ("the floor
	// is clean", "badge is shiny") carries no bare
	// value beside a label (fix round 36, P2).
	if knownHeadDescriptiveCopulaField(words) {
		return false
	}
	// Single/determiner content value beside an
	// unknown label ("coffee", "the coffee",
	// "felted", "huge").
	if (len(words) == 1 && singleContentValueWord(words[0])) ||
		determinerSingleValue(words) {
		return true
	}
	// A capitalised title NP with a known noun
	// head ("Short Bengali replies") and a status
	// participle + adverb predicate ("Seen
	// repeatedly") are ordinary fields, not carried
	// values beside an unknown label.
	if len(words) >= 2 && isCapitalised(words[0].text) &&
		(knownNounWord(words[len(words)-1].lower) ||
			metaContentWord(words[len(words)-1].lower)) &&
		!discourseTailShape(words[1:]) {
		return false
	}
	if len(words) == 2 &&
		(adverbWords[words[1].lower] ||
			hasSuffix(words[1].lower, "ly")) &&
		(descriptiveComplementWords[words[0].lower] ||
			knownContentWord(words[0].lower)) &&
		(hasSuffix(words[0].lower, "en") ||
			hasSuffix(words[0].lower, "ed")) &&
		!basicAdjectiveWord(words[0].lower) &&
		// A bare adjective value + tail ("golden
		// tomorrow/always") is a carried value, not
		// a status participle predicate ("Seen
		// repeatedly" — fix round 37, P1-1BH).
		!bareAdjectiveValueWord(words[0].lower) {
		return false
	}
	// A bare value phrase is short; long prose with
	// unknown words (a preview, an over-long body)
	// is not a carried value, and a discourse-verb
	// head ("Re-verify") is an instruction. The
	// value side shape covers determiner/possessive
	// values, nominalised colours and tail company
	// ("the sunshine", "my sunshine", "the blue
	// tiger", "sunshine daily/now", "shiny
	// sunshine" — fix round 32, P1-1BC).
	if len(words) <= 8 &&
		!discourseVerbWord(words[0].lower) &&
		!imperativeCompoundField(words) &&
		bareValueSide(words) {
		// The bare-value side shape itself is the
		// carried value: unknown/digit phrase, bare
		// adjective/colour phrase, adjective + tail
		// ("golden truth be told", "great bless
		// you"), intensifier + content ("very
		// coffee"), linking-chain value ("will be
		// golden"), two-word colour/material
		// ("milk ivory") or value + locative tail
		// ("baby blue at lunch") — fix round 36,
		// P1-1BG. Status participle predicates and
		// capitalised title NPs are guarded above.
		return true
	}
	// Known subject + verb + bare value complement:
	// the complement is the carried value beside an
	// unknown label in another field ("weather is
	// sunshine", "the sky is sunshine", "it is
	// sunshine", "today is sunshine", "weather
	// stays sunshine"). A subject carrying an
	// unknown token, a descriptive/innocent
	// complement ("the sky is clear", "I prefer
	// green tea"), or ordinary clause prose ("Model
	// said so", "sunshine drinks") carries no bare
	// value here.
	for c := 1; c+1 < len(words); c++ {
		// A carried-value complement is a short
		// phrase after a short known subject, not
		// long ordinary prose containing a verb
		// ("Do not rely on memory … against the
		// current tree").
		if c > 4 || len(words)-c-1 > 6 {
			continue
		}
		verb := words[c].lower
		if !copulaWords[verb] &&
			!knownClauseVerbWord(verb) &&
			!purposeVerbKnownOrdinary(verb) {
			continue
		}
		subject := words[:c]
		subjectKnown := true
		for _, t := range subject {
			if unknownContentToken(t) || hasDigit(t.text) {
				subjectKnown = false
			}
		}
		if !subjectKnown {
			continue
		}
		if bareValueComplement(words[c+1:]) {
			return true
		}
	}
	return false
}
