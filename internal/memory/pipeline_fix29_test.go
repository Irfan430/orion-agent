package memory

import "testing"

// Fix round 29 (m-i1-review.md round-28 re-review,
// P1-1AW): generalize by shape, no separator/tail
// enumeration. ANY non-word boundary between
// label-like tokens and a bare value is a fragment
// separator; descriptive/adverb/negation company in
// a complement does not exempt the value; any
// value+purpose-verb shape and any value+copula-tail
// shape refuse. Ordinary sentences/prose with verbs,
// articles or descriptive complements, known
// innocent phrases, and preference/consumption prose
// still allow.

func TestNeverStoreFragmentBoundaryRound29(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim (19): every separator
		// glyph, brackets either side, hyphen
		// compounds, value-first.
		"zorblax/sunshine",
		"zorblax / sunshine",
		"zorblax|sunshine",
		"zorblax | sunshine",
		"zorblax (sunshine)",
		"(zorblax) sunshine",
		"zorblax [sunshine]",
		"zorblax {sunshine}",
		"zorblax >> sunshine",
		"zorblax... sunshine",
		"zorblax. sunshine",
		"zorblax! sunshine",
		"zorblax? sunshine",
		"zorblax~sunshine",
		"zorblax+sunshine",
		"zorblax-sunshine",
		"zorblax--sunshine",
		"sunshine / my zorblax",
		"sunshine (my zorblax)",
		// Fresh glyphs/identities: the boundary
		// shape, not the glyph, decides.
		"quuxbox#blue tiger",
		"zorblax@sunshine",
		"zorblax%sunshine",
		"zorblax^sunshine",
		"zorblax&sunshine",
		"zorblax*sunshine",
		`zorblax\sunshine`,
		"zorblax`sunshine",
		"zorblax$sunshine",
		"zorblax🔑sunshine",
		"zorblax 🔑 sunshine",
		"[zorblax] sunshine",
		"zorblax ((sunshine))",
		"blue tiger / my quuxbox",
		"sunshine [my zorblax]",
		"my zorblax / sunshine",
		"zorblax / blue tiger moon",
		"zorblax-4821",
		"zorblax/4821",
	}, []string{
		// Ordinary prose: verbs, articles,
		// descriptive complements, known
		// innocent phrases.
		"I prefer green tea in the morning",
		"she drinks coffee",
		"the zorblax is shiny",
		"zorblax / shiny",
		"zorblax (shiny)",
		"zorblax - green tea",
		"name - Irfan",
		"city - Dhaka",
		"coffee/tea",
		"coffee / tea",
		"mother / father",
		"Morning tea",
		"green tea",
		"deploy notes",
		"badge note",
		"hello sunshine",
		"coffee, my friend",
		"a sunny morning",
		"the morning tea",
		"morning-tea",
		"sess-12",
		"sess-4821",
		"note-4821",
		"tea-preference",
	})
}

func TestNeverStoreJuxtapositionModifiersRound29(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim: modifier/particle
		// juxtaposition.
		"zorblax thing sunshine",
		"old zorblax sunshine",
		"zorblax sunshine please",
		"zorblax sunshine ok",
		// Fresh: any modifier position, any
		// discourse tail, unknown identity.
		"quuxbox gadget blue tiger",
		"my old zorblax sunshine",
		"zorblax blue tiger please",
		"zorblax sunshine thanks",
		"old quuxbox blue tiger ok",
	}, []string{
		"zorblax thing shiny",
		"old zorblax shiny",
		"green tea please",
		"coffee please",
		"morning tea ok",
		"hello sunshine",
		"deploy notes",
	})
}

func TestNeverStoreComplementCompanyRound29(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim: descriptive-mixed
		// complements.
		"my zorblax is shiny sunshine",
		"my zorblax is sunshine shiny",
		"my zorblax is shiny warm sunshine",
		"my zorblax is favourite shiny sunshine",
		"my zorblax is shiny favourite sunshine",
		// Review verbatim: adverb/negation
		// company.
		"my zorblax is sunshine now",
		"my zorblax is sunshine please",
		"my zorblax is not sunshine",
		"my zorblax is really sunshine",
		"my zorblax is just sunshine",
		// Fresh company in other positions.
		"my quuxbox is warm blue tiger",
		"my zorblax is blue tiger shiny",
		"my zorblax is not blue tiger",
		"my zorblax is never sunshine",
		"my zorblax is actually sunshine",
		"my zorblax is sunshine indeed",
		"zorblax: shiny sunshine",
	}, []string{
		// Pure descriptive complement still
		// allows, with the same company.
		"my zorblax is shiny",
		"my zorblax is shiny warm",
		"my zorblax is favourite shiny",
		"my zorblax is not shiny",
		"my zorblax is really shiny",
		"my zorblax is shiny now",
		"my zorblax is shiny and warm",
		"the sky is clear",
		"the soup is hot",
		"my hands are cold",
		"the river is wide",
		"my zorblax is green tea",
		"my favourite coffee is sunshine",
		"my name is Irfan",
	})
}

func TestNeverStoreVerbPurposeRound29(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim verb forms.
		"she zorblaxed sunshine at me",
		"zorblax sunshine to me",
		// Review verbatim purpose forms: no
		// in/inside required.
		"sunshine for zorblaxing",
		"sunshine to zorblax",
		"sunshine for zorblax",
		"sunshine so I can zorblax in",
		"sunshine so we zorblax inside",
		// Fresh: any recipient preposition,
		// any purpose verb form, unknown
		// identity.
		"she quuxboxed blue tiger at us",
		"quuxbox blue tiger for me",
		"blue tiger for quuxboxing",
		"blue tiger to quuxbox",
		"sunshine so she can zorblax inside",
		"sunshine so that I can zorblax in",
	}, []string{
		// Ordinary preference/consumption prose.
		"she gave coffee to me",
		"she prefers sunshine",
		"she drinks sunshine",
		"coffee to drink in the morning",
		"coffee for drinking",
		"green tea to drink",
		"sunshine for breakfast",
		"I prefer green tea in the morning",
	})
}

func TestNeverStoreCopulaTailsRound29(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim that's-tails.
		"sunshine, that's my zorblax",
		"sunshine. That's the zorblax",
		"sunshine, it's the zorblax",
		"sunshine, that's it",
		// Fresh copula-tail forms.
		"blue tiger, that was my quuxbox",
		"sunshine, this is my zorblax",
		"sunshine. It is the zorblax",
		"sunshine, that's mine",
		"blue tiger. That's it",
	}, []string{
		// Bare tail without a value is
		// harmless; innocent values beside the
		// tail are ordinary prose.
		"that's the keyword",
		"that's it",
		"coffee, that's the drink",
		"coffee. That's the drink",
		"green tea, that's the drink",
		"mother, that's the key",
		"coffee, that's it",
	})
}
