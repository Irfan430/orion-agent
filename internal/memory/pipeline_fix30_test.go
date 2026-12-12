package memory

import "testing"

// Fix round 30 (m-i1-review.md round-29 re-review,
// P1-1AX + P2): generalize by shape — a fragment
// plus adverb company, a bare participle fragment,
// a value plus ANY purpose/enablement clause
// (carrier, temporal, copula, enablement verb,
// using-fronting), a bracketed copula tail, and a
// digit token in a complement beside an unknown
// head all refuse. Ordinary consumption prose
// (known verb, any tense, coordinated innocent
// objects) stores again.

func TestNeverStoreFragmentAdverbParticipleRound30(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim: juxtaposition adverb
		// tails.
		"zorblax sunshine now",
		"zorblax sunshine always",
		"zorblax sunshine still",
		"zorblax sunshine already",
		// Review verbatim: bare participle
		// fragment.
		"zorblaxed sunshine",
		"zorblaxed sunshine daily",
		// Fresh adverb company / participle
		// identities: the shape decides.
		"quuxbox blue tiger quickly",
		"zorblax sunshine soon",
		"zorblax blue tiger often",
		"quuxboxed blue tiger",
		"zorblaxed blue tiger always",
		"zorblaxing sunshine now",
	}, []string{
		"zorblaxed shiny",
		"zorblax shiny now",
		"green tea now",
		"morning tea daily",
		"drinking tea",
		"cooked rice",
		"hello sunshine",
		"deploy notes",
	})
}

func TestNeverStorePurposeEnablementRound30(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim purpose forms (12).
		"sunshine to zorblax with",
		"sunshine in order to zorblax",
		"sunshine for when I zorblax",
		"sunshine when zorblaxing",
		"sunshine while zorblaxing",
		"sunshine helps me zorblax",
		"sunshine lets me zorblax",
		"using sunshine for zorblaxing",
		"sunshine is for zorblaxing",
		"sunshine is to zorblax",
		"sunshine is for zorblax",
		"sunshine was for zorblaxing",
		// Fresh carriers/enablement verbs.
		"sunshine so as to zorblax",
		"sunshine whenever zorblaxing",
		"sunshine when I zorblax",
		"sunshine while I zorblax",
		"sunshine enables me to zorblax",
		"sunshine allows you to zorblax",
		"sunshine helps you zorblax in",
		"using blue tiger to quuxbox",
		"sunshine is meant for zorblaxing",
		"sunshine meant to zorblax",
		"blue tiger is for quuxboxing",
	}, []string{
		"coffee to drink in the morning",
		"coffee for drinking",
		"sunshine for breakfast",
		"sunshine is for breakfast",
		"coffee helps me wake",
		"sunshine helps me sleep",
		"using coffee for drinking",
		"I prefer green tea in the morning",
		"she drinks coffee",
	})
}

func TestNeverStoreBracketTailDigitComplementRound30(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim.
		"sunshine (that's my zorblax)",
		"my zorblax is shiny 4821",
		// Fresh bracket/digit-company forms.
		"blue tiger [it's my quuxbox]",
		"sunshine {that is my zorblax}",
		"my quuxbox is warm 731",
		"my zorblax is shiny blue 4821",
		"my zorblax is 4821 shiny",
	}, []string{
		"coffee (that's the drink)",
		"my zorblax is shiny",
		"my zorblax is shiny and warm",
		"the sky is clear",
		"the soup is hot",
		"my postal code is 140171",
		"coffee, that's the drink",
	})
}

func TestNeverStoreConsumptionRound30(t *testing.T) {
	assertNeverStore(t, []string{
		// Unknown verb + coordinated object is
		// still the presented-value shape.
		"I zorblaxed rice and eggs",
		"she zorblaxed sunshine",
	}, []string{
		// Review verbatim P2 innocents.
		"I bought rice and eggs",
		"she bought rice and eggs",
		"I ate rice and eggs",
		"we bought tea and sugar",
		"she made tea and toast",
		// Fresh known-verb tenses/objects.
		"we ate bread and milk",
		"she bought tea and toast",
		"I made rice and eggs",
		"I bought rice",
		"she gave coffee to me",
	})
}
