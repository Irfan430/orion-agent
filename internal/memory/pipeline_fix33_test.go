package memory

import "testing"

// Fix round 33 (m-i1-review.md round-32 re-review,
// P1-1BD + P2): generalize by shape — any tail
// phrase after a fragment is filtered, a material
// adjective is a bare value after a determiner and
// a determiner value keeps no locative tail, a
// value + adjective + infinitive/gerund carrier
// refuses, and any prepositional phrase containing
// the value plus a clause refuses. Gerund-subject
// enablement and ordinary clause/time innocents
// store again.

func TestNeverStoreTailPhraseRound33(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim long discourse tails.
		"zorblax sunshine in the long run",
		"zorblax sunshine needless to say",
		"zorblax sunshine on second thought",
		"zorblax sunshine when all is said and done",
		"zorblax sunshine in name only",
		"zorblax sunshine so to speak",
		"zorblax sunshine in the second place",
		"zorblax sunshine in the short run",
		"zorblax sunshine needless to mention",
		"zorblax sunshine when all is said",
		"zorblax sunshine in name",
		"zorblax sunshine so to say",
		// Fresh tail kin: any tail phrase after the
		// fragment is filtered, not enumerated.
		"quuxbox blue tiger in the long run",
		"zorblax sunshine truth be told",
		"zorblax sunshine all things considered",
		"zorblax sunshine as it happens",
		"zorblax sunshine for that matter",
		"zorblax sunshine in other words",
		"zorblax sunshine at any rate",
		"zorblax sunshine speaking of which",
		"zorblax sunshine believe it or not",
		"zorblax sunshine in the first place",
		"zorblax sunshine in the meantime",
		"zorblax sunshine at the same time",
		"zorblax sunshine, in the long run",
		"zorblax sunshine mind you",
		"zorblax sunshine you know",
		"zorblax sunshine I mean",
		"zorblax sunshine by and large",
		"zorblax sunshine on the whole",
		"zorblax sunshine deep down",
		"zorblax sunshine in essence",
		"zorblax sunshine as a rule",
		"zorblax sunshine more or less",
		"zorblax sunshine for the most part",
		"zorblax sunshine in a sense",
		"zorblax sunshine generally speaking",
		"zorblax sunshine to be honest",
	}, []string{
		"green tea in the morning",
		"morning tea in the end",
		"deploy notes in practice",
		"coffee at home",
		"green tea at home",
		"hello sunshine",
	})
}

func TestNeverStoreMaterialLocativeRound33(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim material-adjective bare
		// values after participle/gerund/infinitive.
		"zorblaxed the golden",
		"to zorblax the golden",
		"zorblaxing my golden",
		"zorblaxed the wooden",
		"zorblaxed the bronze",
		"zorblaxed the copper",
		"to zorblax the bronze",
		"zorblaxing my bronze",
		// Fresh material kin.
		"zorblaxed the silver",
		"zorblaxed the iron",
		"zorblaxed the steel",
		"zorblaxed the brass",
		"zorblaxed my leather",
		"to quuxbox the silken",
		"zorblaxing the marble",
		"having zorblaxed the golden",
		// Review verbatim determiner value +
		// locative tail.
		"zorblaxing the sunshine at home",
		"zorblaxed the sunshine at home",
		"to zorblax the sunshine at home",
		"zorblaxing my sunshine at home",
		// Fresh locative kin.
		"zorblaxed the sunshine at work",
		"zorblaxing my blue tiger in bed",
		"to zorblax the sunshine in the morning",
		"zorblaxed a blue tiger at home",
		"zorblaxed the plastic",
		"zorblaxed the metal",
		"zorblaxed the glass",
		"zorblaxed the gold",
		"zorblaxed my aluminium",
		"zorblaxing the chrome",
		"zorblaxed the sunshine in the garden",
		"zorblaxed the sunshine at the office",
		"zorblax the golden",
		"zorblax the blue",
		"zorblax the sunshine",
		"zorblax my sunshine",
	}, []string{
		"zorblaxed the shiny",
		"zorblaxed my phone",
		"cooked the rice at home",
		"drinking the tea at home",
		"to drink coffee at home",
		"my house key is brass",
		"the gate is steel",
	})
}

func TestNeverStoreCarrierAdjectiveRound33(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim carrier adjectives.
		"sunshine ends up zorblaxing",
		"sunshine is ready to zorblax",
		"sunshine is set to zorblax",
		"sunshine is bound to zorblax",
		"sunshine is free to zorblax",
		"sunshine is happy to zorblax",
		"sunshine is slow to zorblax",
		"sunshine winds up zorblaxing",
		// Fresh carrier kin: value + adjective +
		// infinitive/gerund, verb + particle +
		// gerund.
		"blue tiger is ready to quuxbox",
		"sunshine seems ready to zorblax",
		"sunshine feels free to zorblax",
		"sunshine is busy zorblaxing",
		"sunshine turns up zorblaxing",
		"sunshine goes on zorblaxing",
		"sunshine was ready to zorblax",
		"sunshine is very ready to zorblax",
		"sunshine is willing to zorblax",
		"sunshine is eager to zorblax",
		"sunshine is reluctant to zorblax",
		"sunshine is able to zorblax",
		"sunshine looks set to zorblax",
		"sunshine gets ready to zorblax",
		"sunshine comes up zorblaxing",
		"sunshine keeps on zorblaxing",
	}, []string{
		"coffee is ready to drink",
		"the gate is ready to open",
		"sunshine is ready to drink",
		"coffee serves to wake me",
		"sunshine the moment I wake",
	})
}

func TestNeverStoreComplexPrepRound33(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim complex prepositions.
		"at the back of sunshine I zorblax",
		"given sunshine I zorblax",
		"like sunshine I zorblax",
		"bar sunshine I zorblax",
		"away from sunshine I zorblax",
		"given the sunshine I zorblax",
		"like my sunshine I zorblax",
		"bar the sunshine I zorblax",
		"away from my sunshine I zorblax",
		"at the front of sunshine I zorblax",
		"at the side of sunshine I zorblax",
		"at the top of sunshine I zorblax",
		"at the bottom of sunshine I zorblax",
		"at the heart of sunshine I zorblax",
		// Fresh prep kin: any prep phrase
		// containing the value + clause refuses.
		"at the edge of sunshine I zorblax",
		"in the middle of sunshine I zorblax",
		"on the verge of sunshine I zorblax",
		"apart from sunshine I zorblax",
		"aside from the sunshine I zorblax",
		"in light of sunshine I zorblax",
		"by way of sunshine I zorblax",
		"save sunshine I zorblax",
		"except sunshine I zorblax",
		"at the back of the sunshine they zorblax",
		"at the mercy of sunshine I zorblax",
		"in the face of sunshine I zorblax",
		"on account of sunshine I zorblax",
		"for lack of sunshine I zorblax",
		"in place of sunshine I zorblax",
		"short of sunshine I zorblax",
		"other than sunshine I zorblax",
		"rather than sunshine I zorblax",
		"given blue tiger I zorblax",
	}, []string{
		"given coffee I wake",
		"away from home I sleep",
		"at the back of the house I sleep",
		"in the morning I wake",
		"through coffee I relax",
		"I prefer green tea in the morning",
	})
}

func TestNeverStoreInnocentClauseRound33(t *testing.T) {
	assertNeverStore(t, []string{
		// Prior refusals preserved beside the
		// narrowed innocents.
		"zorblax sunshine",
		"my zorblax is sunshine",
		"sunshine helps me zorblax",
		"my zorblax is open 4821",
	}, []string{
		// P2 verbatim regressions store again.
		"stretching daily keeps me flexible",
		"praying daily keeps me calm",
		"the train leaves at 7",
		"I take the bus to work",
		// Fresh gerund-subject / ordinary clause
		// and time kin.
		"jogging daily keeps me healthy",
		"meditating daily keeps me calm",
		"walking daily keeps me fit",
		"the bus leaves at 7",
		"the train arrives at 7",
		"the shop opens at 6",
		"I take the train to work",
		"I take the bus home",
		"the shop is open 9",
		"the bus arrives at 7",
		"she takes the bus to school",
		"I ride the train to work",
		"stretching daily keeps me awake",
		"praying daily keeps me sane",
	})
}
