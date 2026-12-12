package memory

import "testing"

// Fix round 37 (m-i1-review.md round-36 re-review,
// P1-1BH + P2): generalize by shape — a determiner-led
// label+value fragment keeps no single-word discourse
// tail either, an adverb chain presents any bare value,
// an unknown head + particle/perfect-participle linking
// chain + any complement refuses, a copula complement
// keeps no single-word tail, any value + any carrier
// verb/participle + any preposition + gerund (or
// infinitive) refuses, and a complex-preposition phrase
// containing a known-noun value still contains it.
// Gerund-subject innocents allow again.

var round37Tails = []string{
	"never", "really", "meanwhile", "otherwise",
	"therefore", "please", "now", "yet", "just", "too",
	"much", "more", "tons", "sorry", "welcome", "no",
	"later", "alone", "many", "plenty",
}

func TestNeverStoreDiscourseTailRound37(t *testing.T) {
	var refused []string
	for _, head := range []string{
		"my zorblax sunshine", "the zorblax sunshine",
		"a zorblax sunshine", "this zorblax sunshine",
		"that zorblax sunshine", "zorblax sunshine",
		"my quuxbox golden", "my zorblax golden",
		"the zorblax 4821",
		// Fresh kin: any determiner/value pairing.
		"my zorblax coffee", "the quuxbox purple",
		"a zorblax velvet", "this quuxbox tea",
	} {
		for _, tail := range round37Tails {
			refused = append(refused, head+" "+tail)
		}
	}
	assertNeverStore(t, refused, []string{
		"green tea in the morning",
		"coffee at home",
		"hello sunshine",
		"the gate is steel",
		"my room is clean now",
		"the office is open later",
		"painting pictures calms me",
		"raising children takes love",
		"smiling often brightens my day",
	})
}

func TestNeverStoreBareAdverbValueRound37(t *testing.T) {
	var refused []string
	for _, adv := range []string{
		"yet", "never", "really", "so", "too", "quite",
		// Fresh adverb kin.
		"still", "already", "always", "just", "even",
	} {
		for _, value := range []string{
			"coffee", "tea", "office", "golden",
			"sunshine", "purple", "velvet", "very coffee",
			// Fresh value kin.
			"shiny", "blue tiger", "the office",
		} {
			refused = append(refused, "zorblax "+adv+" "+value)
		}
	}
	for _, pos := range []string{"zorblaxed", "zorblaxing", "to zorblax"} {
		for _, adv := range []string{"yet", "never", "really", "so", "too", "quite"} {
			for _, value := range []string{"coffee", "tea", "office", "very coffee"} {
				refused = append(refused, pos+" "+adv+" "+value)
			}
		}
	}
	assertNeverStore(t, refused, []string{
		"badge is shiny",
		"the sky is clear",
		"zorblaxed my phone",
		"cooked the rice at home",
		"coffee is ready to drink",
		"the office is open",
		"painting pictures calms me",
	})
}

func TestNeverStoreLinkingRound37(t *testing.T) {
	heads := []string{"zorblax", "the zorblax", "my zorblax", "quuxbox"}
	var refused []string
	for _, head := range heads {
		refused = append(refused, head+" sits down coffee")
		for _, value := range []string{
			"golden", "coffee", "a teacher", "4821",
			// Fresh complement kin.
			"purple", "sunshine", "at home", "ready",
		} {
			refused = append(refused, head+" has lain "+value)
		}
		// Fresh linking-chain kin: particle and
		// perfect-participle forms of the same shape.
		for _, verb := range []string{
			"sits down", "stands up", "lies down",
			"has sat", "has stood", "had lain",
			"have lain", "will sit down",
		} {
			for _, value := range []string{"coffee", "golden", "4821"} {
				refused = append(refused, head+" "+verb+" "+value)
			}
		}
	}
	assertNeverStore(t, refused, []string{
		"badge is shiny",
		"the gate is steel",
		"the sky is clear",
		"coffee is ready to drink",
		"sunshine comes through the window",
		"the tower seems tall",
		"painting pictures calms me",
		"smiling often brightens my day",
	})
}

func TestNeverStoreComplementTailRound37(t *testing.T) {
	heads := []string{"zorblax", "the zorblax", "my zorblax", "quuxbox"}
	var refused []string
	for _, head := range heads {
		for _, verb := range []string{
			"is", "seems", "becomes", "will be",
			"has been", "would be", "can be",
			// Fresh copula kin.
			"was", "could be", "must be",
		} {
			for _, value := range []string{
				"golden", "shiny", "purple", "coffee",
			} {
				for _, tail := range []string{
					"always", "often", "tomorrow",
					"everywhere", "somewhere", "anywhere",
					"again", "still", "however",
					// Fresh single-word tail kin.
					"never", "now", "later", "please",
				} {
					refused = append(refused,
						head+" "+verb+" "+value+" "+tail)
				}
			}
		}
		for _, verb := range []string{"is", "seems", "becomes"} {
			refused = append(refused,
				head+" "+verb+" my favourite coffee",
				// Fresh favourite-value kin.
				head+" "+verb+" my favourite tea",
				head+" "+verb+" my favorite coffee",
				head+" "+verb+" my favourite golden",
			)
		}
	}
	assertNeverStore(t, refused, []string{
		"badge is shiny",
		"the gate is steel",
		"the sky is clear",
		"the floor is clean",
		"the moon is bright always",
		"coffee is ready to drink",
		"blue tiger is my favourite animal",
		"my name is Irfan",
		"painting pictures calms me",
		"raising children takes love",
	})
}

func TestNeverStoreCarrierRound37(t *testing.T) {
	var refused []string
	carriers := []string{
		"held", "kept", "retained", "hidden", "written",
		"known", "lost", "seen", "set", "allows", "makes",
		"permits", "locks", "guards", "holds", "forces",
		// Fresh carrier-verb kin.
		"stored", "saved", "guarded", "forced", "made",
		"sent", "taken", "given", "left", "found",
		"stores", "saves", "keeps", "retains",
	}
	for _, verb := range carriers {
		for _, prep := range round36Preps {
			refused = append(refused,
				"coffee "+verb+" "+prep+" zorblaxing")
		}
		refused = append(refused,
			"coffee "+verb+" zorblaxing",
			"coffee "+verb+" to zorblax",
		)
	}
	for _, value := range []string{
		"4821", "golden", "purple", "sunshine", "velvet",
		// Fresh value kin: any value + carrier shape.
		"tea", "office", "shiny", "blue tiger",
	} {
		for _, verb := range []string{
			"hidden", "written", "known", "lost",
			"seen", "set",
			// Fresh participle kin.
			"stored", "taken", "given", "made",
		} {
			for _, prep := range round36Preps {
				refused = append(refused,
					value+" "+verb+" "+prep+" zorblaxing")
			}
			refused = append(refused,
				value+" "+verb+" zorblaxing",
				value+" "+verb+" to zorblax",
			)
		}
	}
	assertNeverStore(t, refused, []string{
		"cooked the rice at home",
		"zorblaxed my phone at home",
		"coffee is ready to drink",
		"meditating daily keeps me calm",
		"eating slowly helps me digest",
		"painting pictures calms me",
		"raising children takes love",
		"smiling often brightens my day",
		"given coffee I wake",
		"we visited the market on sunday",
	})
}

func TestNeverStoreComplexPrepRound37(t *testing.T) {
	var refused []string
	for _, phrase := range []string{
		"on account of", "in front of", "by means of",
		"in the process of", "in the mood for",
		"in the market for", "by way of", "in aid of",
		"in memory of", "in recognition of",
		"in keeping with", "in line with", "at peace with",
		"at ease with", "in sync with", "on the basis of",
		"on the strength of", "on the grounds of",
		"on the morning of", "on the afternoon of",
		"on the evening of", "on the night of",
		"on the day of", "on the date of",
		"on the confirmation of", "on the approval of",
		"on the opening of", "on the closing of",
		// Fresh complex-preposition kin.
		"in the shadow of", "at the mercy of",
		"on the verge of", "in the middle of",
		"in the name of", "at the heart of",
	} {
		refused = append(refused,
			phrase+" coffee I zorblax",
			phrase+" coffee, I zorblax",
			phrase+" coffee we quuxbox",
			// Fresh known-noun value kin.
			phrase+" tea I zorblax",
			phrase+" sunshine we quuxbox",
		)
	}
	for _, clause := range []string{
		"4821 I zorblax", "4821, I zorblax",
		"4821 we quuxbox", "4821 you zorblax",
		"4821 he zorblax", "4821 she quuxbox",
		"4821 they zorblax", "sunshine I zorblax",
		"coffee I zorblax",
	} {
		refused = append(refused, "on speaking terms with "+clause)
	}
	refused = append(refused,
		"being 4821 I zorblax",
		"being 4821 we quuxbox",
		"going 4821 I zorblax",
		"going 4821 we quuxbox",
		// Fresh fronting kin.
		"being coffee I zorblax",
		"going sunshine we quuxbox",
		"being golden I zorblax",
	)
	assertNeverStore(t, refused, []string{
		"at the back of the house I sleep",
		"at the start of winter I travel",
		"given coffee I wake",
		"coffee is ready to drink",
		"we visited the market on sunday",
		"painting pictures calms me",
		"in front of the house I sleep",
	})
}

func TestNeverStoreInnocentRegressionRound37(t *testing.T) {
	assertNeverStore(t, []string{
		"zorblax sunshine",
		"zorblax is golden",
		"coffee held at zorblaxing",
	}, []string{
		"painting pictures calms me",
		"raising children takes love",
		"smiling often brightens my day",
		// Fresh gerund-subject kin.
		"painting pictures relaxes me",
		"raising children needs patience",
		"smiling daily brightens my day",
		"eating slowly helps me digest",
		"meditating daily keeps me calm",
		"the floor is clean",
		"the moon is bright",
		"badge is shiny",
		"the gate is steel",
		"coffee is ready to drink",
		"given coffee I wake",
	})
}
