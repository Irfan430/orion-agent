package memory

import "testing"

// Fix round 31 (m-i1-review.md round-30 re-review,
// P1-1AZ + P2): generalize by shape — connective/
// adverb tail company never makes a clause, a
// participle fragment takes a determiner value, any
// value plus a subordinate/purpose/enablement clause
// with an unknown verb refuses whatever carrier
// introduces it, a bracketed copula tail in any
// subject form refuses, and a digit beside an
// unknown head is the value whatever status company
// it keeps. Gerund-subject enablement innocents
// store again.

func TestNeverStoreConnectiveTailParticipleRound31(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim connective tails (14) and
		// compounds (4).
		"zorblax sunshine instead",
		"zorblax sunshine otherwise",
		"zorblax sunshine meanwhile",
		"zorblax sunshine yet",
		"zorblax sunshine hence",
		"zorblax sunshine thus",
		"zorblax sunshine therefore",
		"zorblax sunshine nevertheless",
		"zorblax sunshine nonetheless",
		"zorblax sunshine moreover",
		"zorblax sunshine furthermore",
		"zorblax sunshine besides",
		"zorblax sunshine regardless",
		"zorblax sunshine whenever",
		"zorblax sunshine instead now",
		"zorblax sunshine yet still",
		"zorblax sunshine meanwhile now",
		"zorblax sunshine otherwise now",
		// Fresh connective kin: the company shape
		// decides, not the tail word.
		"quuxbox blue tiger consequently",
		"zorblax sunshine alternatively",
		"zorblax sunshine likewise",
		"zorblax sunshine anyhow",
		"zorblax sunshine, instead",
		"zorblax meanwhile sunshine",
		"zorblax sunshine in",
		// Review verbatim participle + determiner/
		// possessive value (11).
		"zorblaxed the sunshine",
		"zorblaxed my sunshine",
		"zorblaxed the blue tiger",
		"zorblaxed a sunshine",
		"zorblaxed this sunshine",
		"zorblaxed that sunshine",
		"zorblaxed our sunshine",
		"zorblaxed your sunshine",
		"zorblaxed his sunshine",
		"zorblaxed her sunshine",
		"zorblaxed their sunshine",
		// Fresh participle identities/tails.
		"quuxboxed my blue tiger",
		"zorblaxed the sunshine instead",
		"zorblaxed our blue tiger daily",
	}, []string{
		"green tea instead",
		"morning tea meanwhile",
		"deploy notes therefore",
		"cooked the rice",
		"updated the roadmap",
		"zorblaxed the shiny",
		"zorblaxed my phone",
		"drinking the tea",
		"hello sunshine",
	})
}

func TestNeverStorePurposeCarriersRound31(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim purpose/enablement/
		// temporal carriers (33).
		"sunshine in order for me to zorblax",
		"sunshine for me to zorblax",
		"sunshine for you to zorblax",
		"sunshine for us to zorblax",
		"sunshine to help me zorblax",
		"sunshine to help you zorblax",
		"sunshine to let me zorblax",
		"sunshine to enable me to zorblax",
		"sunshine with which to zorblax",
		"sunshine with which I zorblax",
		"sunshine by which I zorblax",
		"sunshine through which I zorblax",
		"sunshine after zorblaxing",
		"sunshine before zorblaxing",
		"sunshine during zorblaxing",
		"sunshine upon zorblaxing",
		"sunshine if zorblaxing",
		"sunshine unless zorblaxing",
		"sunshine until zorblaxing",
		"sunshine since zorblaxing",
		"sunshine as zorblaxing",
		"sunshine after I zorblax",
		"sunshine before I zorblax",
		"sunshine if I zorblax",
		"sunshine unless I zorblax",
		"sunshine until I zorblax",
		"sunshine since I zorblax",
		"sunshine as I zorblax",
		"sunshine once I zorblax",
		"with sunshine I zorblax",
		"with sunshine you zorblax",
		"with sunshine we zorblax",
		"using sunshine I zorblax",
		// Fresh carriers/clause shapes: any value +
		// subordinate clause with an unknown verb.
		"blue tiger for her to quuxbox",
		"sunshine so that I can zorblax",
		"sunshine whenever I zorblax",
		"sunshine while I zorblax",
		"sunshine because I zorblax",
		"sunshine although I zorblax",
		"sunshine to allow me to zorblax",
		"sunshine helps zorblax",
		"sunshine for me to zorblax it",
		"sunshine after I zorblax in the morning",
		"using blue tiger we quuxbox",
		"sunshine is meant for zorblaxing",
	}, []string{
		"coffee for me to drink",
		"coffee to help me wake",
		"sunshine for breakfast",
		"sunshine after sleeping",
		"sunshine before work",
		"sunshine once I wake",
		"with coffee I wake",
		"using coffee I relax",
		"sunshine helps me sleep",
		"tea after walking",
		"I prefer green tea in the morning",
		"the deploy finished before noon",
	})
}

func TestNeverStoreBracketTailStatusDigitRound31(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim bracketed copula tails.
		"sunshine (this one's my zorblax)",
		"sunshine (that one's my zorblax)",
		"sunshine (this one is my zorblax)",
		"sunshine (its my zorblax)",
		// Fresh subject forms.
		"blue tiger [that thing is my quuxbox]",
		"sunshine, this one was my zorblax",
		"sunshine (these are my zorblax)",
		// Review verbatim status+digit complements.
		"my zorblax is open 4821",
		"my zorblax is broken 4821",
		"my zorblax is written 4821",
		"my zorblax is closed 4821",
		"my zorblax is locked 4821",
		"my zorblax is hidden 4821",
		"my zorblax is forgotten 4821",
		"my zorblax is frozen 4821",
		// Fresh status/digit company beside an
		// unknown head.
		"my quuxbox is shiny 731",
		"my zorblax is closed 2026",
		"the zorblax was installed 12 12 2026",
	}, []string{
		"coffee (this one's my drink)",
		"sunshine (its shiny)",
		"the gate was installed 12 12 2026",
		"the date is written 2026",
		"my postal code is 140171",
		"my zorblax is shiny",
		"the sky is clear",
	})
}

func TestNeverStoreGerundEnablementRound31(t *testing.T) {
	assertNeverStore(t, []string{
		// Value-first enablement still refuses.
		"sunshine helps me zorblax",
		"sunshine keeps me zorblax",
		"blue tiger lets me quuxbox",
	}, []string{
		// Review verbatim P2 innocents.
		"sleeping early helps me wake",
		"walking daily keeps me fit",
		"sleeping early helps me wake up",
		// Fresh gerund-subject innocents.
		"drinking tea helps me relax",
		"cooking rice takes time",
		"eating breakfast gives me energy",
		"making tea is easy",
		"sleeping early helps me relax",
	})
}
