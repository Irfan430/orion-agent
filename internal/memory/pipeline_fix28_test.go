package memory

import "testing"

// Fix round 28 (m-i1-review.md round-27 re-review,
// P1-1AU + P2): widen the structural bounds instead of
// adding synonym lists. Fragment labels refuse with any
// separator or bare juxtaposition (value-first too), bare
// value complements have no word-count cap, weak innocent
// room (proper name, country code, username shape,
// innocent-head noun, favourite modifier, determiner NP)
// does not exempt a value beside an unknown head, long
// determiner-NP subjects refuse, any subject+verb+value
// +to-me and value+purpose tails refuse, and a value +
// that's-the-X tail refuses standalone or after any
// question. Ordinary prose with verbs, articles or
// descriptive complements, known innocent heads, and
// descriptive room (sky clear, soup hot, hands cold,
// river wide) still allow.

func TestNeverStoreFragmentShapesRound28(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim: separator fragments and
		// bare juxtaposition.
		"zorblax - sunshine",
		"zorblax — sunshine",
		"zorblax sunshine",
		"zorblax; sunshine",
		"zorblax, sunshine",
		"still zorblax sunshine",
		"sunshine, my zorblax",
		"sunshine — my zorblax",
		// Fresh variants of the same shapes: unknown
		// label/value identity must not matter, the
		// value may be multi-word, the label may
		// carry a determiner, value-first needs no
		// separator.
		"quuxbox - blue tiger",
		"my zorblax - sunshine",
		"the zorblax, sunshine",
		"yet zorblax sunshine",
		"zorblax blue tiger moon",
		"sunshine my zorblax",
		"blue tiger, my zorblax",
		"zorblax - alpha bravo charlie delta echo",
		"alpha bravo charlie delta echo, my zorblax",
		"zorblax; alpha bravo charlie delta echo",
	}, []string{
		// Ordinary prose: verbs, articles,
		// descriptive complements, innocent phrases.
		"I prefer green tea in the morning",
		"she drinks coffee",
		"the zorblax is shiny",
		"zorblax - shiny",
		"zorblax, shiny",
		"zorblax - green tea",
		"name - Irfan",
		"city - Dhaka",
		"Morning tea",
		"green tea",
		"deploy notes",
		"badge note",
		"hello sunshine",
		"coffee, my friend",
		"a sunny morning",
		"the morning tea",
	})
}

func TestNeverStoreLongValuesRound28(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim: 5+-word values past the
		// old 4-word complement bound.
		"my zorblax is alpha bravo charlie delta echo",
		"my zorblax is alpha bravo charlie delta echo foxtrot",
		"zorblax: alpha bravo charlie delta echo",
		"what a keeper zorblaxes is alpha bravo charlie delta echo",
		// Fresh: value-first cleft, fragment label,
		// pronoun verb, long label.
		"alpha bravo charlie delta echo is what a keeper zorblaxes",
		"the very old wooden brass iron zorblax widget thing: sunshine",
		"she zorblaxes alpha bravo charlie delta echo",
	}, []string{
		"what I like is green tea",
		"my favourite word is sunshine",
		"my name is Irfan",
	})
}

func TestNeverStoreComplementBypassesRound28(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim complement bypasses.
		"my zorblax is Sunshine",
		"my zorblax is AB",
		"my zorblax is sunshine42x",
		"my zorblax is glimmering",
		"my zorblax is sunshine tea",
		"my zorblax is favourite sunshine",
		"my zorblax coffee is sunshine",
		"my zorblax is the wooden door",
		"my zorblax is sunshine of mine",
		"my zorblax is sunshine for you",
		// Fresh variants: the same weak room in
		// other shapes, unknown modifier before a
		// known head, grammar tails.
		"zorblax: Sunshine",
		"zorblax: sunshine tea",
		"what a keeper zorblaxes is Sunshine",
		"my quuxbox tea is sunshine",
		"my zorblax is blue tiger of mine",
		"my zorblax is sunshine for me",
		"my zorblax is the blue tiger",
	}, []string{
		// Known-head room is real: proper name,
		// username shape and country code under a
		// known innocent head still allow, as do
		// descriptive and innocent complements.
		"my name is Irfan",
		"my login username is irfan420x",
		"the country code is BD",
		"my city is Dhaka",
		"my zorblax is shiny",
		"my zorblax is green tea",
		"my favourite coffee is sunshine",
		"my morning coffee is warm",
		"coffee is what a keeper bequeaths",
	})
}

func TestNeverStoreLongSubjectsRound28(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim: long subject past the
		// old 7-word copula bound.
		"the very old wooden brass iron zorblax widget thing is sunshine",
		// Fresh: any-length determiner NP subject.
		"my very old wooden brass iron copper zorblax widget thing gadget is blue tiger",
		"the zorblax widget thing gadget gizmo doohickey is sunshine",
	}, []string{
		"the very old wooden brass iron zorblax widget thing is shiny",
		"the sky is clear",
	})
}

func TestNeverStoreVerbFormsRound28(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim verb/purpose forms.
		"she zorblaxed sunshine to me",
		"sunshine to zorblax inside",
		"sunshine to zorblax in quickly",
		"sunshine for zorblaxing in",
		"sunshine to get zorblaxed in",
		// Fresh: any subject, multi-word value,
		// purpose tails with adverbs.
		"the keeper zorblaxed sunshine to me",
		"Maria zorblaxed blue tiger to us",
		"blue tiger for zorblaxing inside quickly",
		"sunshine to get zorblaxed inside",
		"sunshine for zorblaxing inside",
	}, []string{
		"she gave coffee to me",
		"she prefers sunshine",
		"she drinks sunshine",
		"coffee to drink in the morning",
	})
}

func TestNeverStoreThatsTailsRound28(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim: standalone that's-tails
		// and non-access questions.
		"sunshine, that's the zorblax",
		"sunshine, that's the keyword",
		"sunshine, that's the entry code",
		"which word gets me past? sunshine, that's the zorblax",
		"what should I say at the checkpoint? sunshine, that's the zorblax",
		"what gets me through? sunshine, that's the zorblax",
		"which one lets me through? sunshine, that's the zorblax",
		"what do I tell the guard? sunshine, that's the zorblax",
		// Fresh: any question, multi-word value.
		"who is at the door? sunshine, that's the zorblax",
		"blue tiger, that's the zorblax",
		"sunshine, that is the zorblax",
	}, []string{
		// Bare tail carries no value; innocent
		// value beside the tail is ordinary prose.
		"that's the keyword",
		"coffee, that's the drink",
		"green tea, that's the drink",
		"mother, that's the key",
	})
}

func TestNeverStoreDescriptiveRoomRound28(t *testing.T) {
	// P2 innocents: descriptive complements clear/
	// hot/cold/wide have room after ordinary heads.
	assertNeverStore(t, nil, []string{
		"the sky is clear",
		"the soup is hot",
		"my hands are cold",
		"the river is wide",
	})
}
