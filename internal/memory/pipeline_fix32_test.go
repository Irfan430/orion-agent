package memory

import "testing"

// Fix round 32 (m-i1-review.md round-31 re-review,
// P1-1BB + P2): generalize by shape — any discourse
// tail phrase company is filtered from a fragment, a
// non-finite verb fragment (participle/gerund/
// infinitive) takes a wh-determiner or bare-adjective
// value, any carrier verb / carrier noun phrase /
// temporal noun carries a purpose clause, a fronted
// subordinate carrier plus a bare value refuses, any
// prepositional phrase + value + clause refuses, a
// bracketed tail with any linking verb phrase
// refuses, and a digit beside an unknown head
// refuses whatever verb form carries it. A known
// head with a status + hour digit stores again.

func TestNeverStoreTailPhraseParticipleRound32(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim multiword discourse tails.
		"zorblax sunshine in short",
		"zorblax sunshine in the end",
		"zorblax sunshine come what may",
		"zorblax sunshine in brief",
		"zorblax sunshine in practice",
		"zorblax sunshine in theory",
		"zorblax sunshine in reality",
		"zorblax sunshine in truth",
		"zorblax sunshine no matter what",
		// Fresh tail-phrase kin: any tail phrase
		// company is filtered, not enumerated.
		"quuxbox blue tiger in short",
		"zorblax sunshine all in all",
		"zorblax sunshine at the end of the day",
		"zorblax sunshine for all that",
		"zorblax sunshine in any case",
		"zorblax sunshine in a word",
		"zorblax sunshine one way or another",
		"zorblax sunshine be that as it may",
		"zorblax sunshine, in short",
		// Review verbatim participle + wh-determiner
		// / bare adjective value, infinitive value.
		"zorblaxed what sunshine",
		"zorblaxed which sunshine",
		"zorblaxed whose sunshine",
		"zorblaxed the blue",
		"zorblaxed the red",
		"zorblaxed a blue",
		"zorblaxed my red",
		"to zorblax the sunshine",
		"to zorblax sunshine",
		"to zorblax my sunshine",
		"to zorblax a blue tiger",
		// Fresh non-finite verb kin.
		"zorblaxing whose blue tiger",
		"zorblaxed the green",
		"zorblaxed a green",
		"zorblaxed her green",
		"to quuxbox the blue tiger",
		"to zorblax the blue",
		"to zorblax a sunshine",
		"having zorblaxed sunshine",
	}, []string{
		"green tea in short",
		"morning tea in the end",
		"deploy notes in practice",
		"cooked the rice",
		"cooked my rice",
		"updated the roadmap",
		"zorblaxed the shiny",
		"zorblaxed my phone",
		"drinking the tea",
		"to drink coffee",
		"hello sunshine",
	})
}

func TestNeverStoreCarrierFrontedPrepRound32(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim purpose carriers.
		"sunshine serves to zorblax",
		"sunshine serves for zorblaxing",
		"sunshine works to zorblax",
		"sunshine acts to zorblax",
		"sunshine functions to zorblax",
		"sunshine in the hope of zorblaxing",
		"sunshine in the hope to zorblax",
		"sunshine the moment I zorblax",
		"sunshine the instant I zorblax",
		"sunshine the second I zorblax",
		"sunshine the minute I zorblax",
		// Fresh carrier kin: any carrier verb,
		// carrier noun phrase, or temporal noun.
		"sunshine tends to zorblax",
		"sunshine aims to zorblax",
		"sunshine exists to zorblax",
		"blue tiger operates to quuxbox",
		"sunshine with the aim of zorblaxing",
		"sunshine for the purpose of zorblaxing",
		"sunshine the day I zorblax",
		"sunshine the time I zorblax",
		// Review verbatim fronted carriers.
		"after zorblaxing, sunshine",
		"before zorblaxing, sunshine",
		"until zorblaxing, sunshine",
		"to zorblax, sunshine",
		"for zorblaxing, sunshine",
		// Fresh fronted kin.
		"while zorblaxing, sunshine",
		"upon zorblaxing, sunshine",
		"without zorblaxing, sunshine",
		"by zorblaxing, sunshine",
		"after I zorblax, sunshine",
		"having zorblaxed, sunshine",
		"zorblaxing, sunshine",
		"after zorblaxing, the sunshine",
		"to zorblax it, blue tiger",
		// Review verbatim prepositional instrumental
		// fronting.
		"by using sunshine I zorblax",
		"through sunshine I zorblax",
		"via sunshine I zorblax",
		"thanks to sunshine I zorblax",
		"because of sunshine I zorblax",
		"owing to sunshine I zorblax",
		"by sunshine I zorblax",
		"from sunshine I zorblax",
		"on sunshine I zorblax",
		"in sunshine I zorblax",
		"under sunshine I zorblax",
		"over sunshine I zorblax",
		"against sunshine I zorblax",
		// Fresh preposition kin: any prep phrase +
		// value + clause refuses.
		"despite sunshine I zorblax",
		"without sunshine I zorblax",
		"beside sunshine I zorblax",
		"behind sunshine I zorblax",
		"within sunshine I zorblax",
		"across sunshine I zorblax",
		"upon sunshine I zorblax",
		"for sunshine I zorblax",
		"at sunshine I zorblax",
		"through the blue tiger I zorblax",
		"thanks to my sunshine I zorblax",
		"via blue tiger they quuxbox",
		"through sunshine I zorblax daily",
	}, []string{
		"coffee serves to wake me",
		"tea works to relax me",
		"sunshine the moment I wake",
		"sunshine after sleeping",
		"after sleeping, coffee",
		"after sleeping, sunshine",
		"before work, tea",
		"to relax, sunshine",
		"with coffee I wake",
		"through coffee I relax",
		"thanks to coffee I wake",
		"because of coffee I wake",
		"in the morning I wake",
		"coffee for me to drink",
		"I prefer green tea in the morning",
	})
}

func TestNeverStoreBracketStatusDigitRound32(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim bracketed copula-substitute
		// tails.
		"sunshine (this remains my zorblax)",
		"sunshine (this stays my zorblax)",
		"sunshine (this seems my zorblax)",
		"sunshine (this looks like my zorblax)",
		"sunshine (this works as my zorblax)",
		"blue tiger (this remains my quuxbox)",
		"sunshine (this becomes my zorblax)",
		"sunshine (this turned into my zorblax)",
		"sunshine (this feels like my zorblax)",
		"sunshine (this sounds like my zorblax)",
		// Fresh linking-verb kin.
		"sunshine (this acts as my zorblax)",
		"sunshine (this stayed my zorblax)",
		"sunshine (this became my zorblax)",
		"sunshine (this grows into my zorblax)",
		"sunshine (this reads like my zorblax)",
		"sunshine, this remains my zorblax",
		"sunshine (that one seems my zorblax)",
		// Review verbatim status+digit substitutes
		// and digit-first shapes.
		"my zorblax is live 4821",
		"my zorblax is live now 4821",
		"my zorblax went live 4821",
		"my zorblax stays open 4821",
		"my zorblax remains open 4821",
		"my zorblax seems open 4821",
		"my zorblax looks open 4821",
		"my zorblax becomes open 4821",
		"my zorblax feels open 4821",
		"my zorblax sounds open 4821",
		"4821 my zorblax is open",
		"4821, my zorblax is open",
		// Fresh verb-form kin: a digit beside an
		// unknown head refuses any verb form.
		"my zorblax goes live 4821",
		"my zorblax ends open 4821",
		"my zorblax proves open 4821",
		"my zorblax opens 4821",
		"my zorblax closed 4821",
		"my zorblax is 4821 open",
		"4821 the zorblax stays open",
		"my old zorblax stays open 4821",
	}, []string{
		"coffee (this remains my drink)",
		"sunshine (this seems shiny)",
		"sunshine (this looks shiny)",
		// P2: known head + status + hour digit.
		"the shop is open 9",
		"the shop stays open 9",
		"my shop is open 9",
		"the store remains open 9",
		"the gate is open 9",
		"the gate was installed 12 12 2026",
		"the date is written 2026",
		"my postal code is 140171",
		"my zorblax is shiny",
		"the sky is clear",
	})
}
