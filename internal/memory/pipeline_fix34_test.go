package memory

import "testing"

// Fix round 34 (m-i1-review.md round-33 re-review,
// P1-1BE): generalize by shape — any tail phrase
// after a complete fragment core is filtered, any
// determiner + adjective (or bare adjective, or
// two-word colour) is a bare value after a
// participle/gerund/infinitive/label, a determiner
// value keeps no locative/temporal tail, a value +
// adjective/particle carrier refuses whatever the
// adjective/particle, and any complex-preposition
// phrase containing the value plus a clause
// refuses. A pure descriptive complement after a
// copula with a known/descriptive head still
// allows ("badge is shiny").

func TestNeverStoreTailPhraseRound34(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim longer discourse tails.
		"zorblax sunshine when it comes down to it",
		"zorblax sunshine not to mention",
		"zorblax sunshine side by side",
		"zorblax sunshine back to back",
		"zorblax sunshine come rain or shine",
		"zorblax sunshine out of thin air",
		"zorblax sunshine to say nothing of it",
		"zorblax sunshine, to say nothing of it",
		"zorblax sunshine need I say more",
		"zorblax sunshine fact of the matter",
		"quuxbox blue tiger side by side",
		"quuxbox blue tiger back to back",
		"zorblax 4821 whatever it takes",
		"zorblax 4821 off the record",
		"zorblax 4821 long and short of it",
		// Fresh tail kin: any tail phrase after the
		// fragment core, no length cap.
		"zorblax sunshine hand in hand",
		"zorblax sunshine step by step",
		"zorblax sunshine year after year",
		"zorblax sunshine point blank",
		"zorblax sunshine without a doubt",
		"zorblax sunshine first things first",
		"zorblax sunshine at the end of the day",
		"zorblax 4821 sooner or later",
		"quuxbox blue tiger when it comes down to it",
		"zorblax sunshine in a nutshell",
		"zorblax sunshine day in day out",
		"zorblax sunshine for better or worse",
	}, []string{
		"green tea in the morning",
		"morning tea in the end",
		"coffee at home",
		"meditating daily keeps me calm",
		"the train arrives at 7",
		"I take the bus home",
		"hello sunshine",
	})
}

func TestNeverStoreBareAdjectiveRound34(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim bare adjective values
		// after participle/gerund/infinitive.
		"zorblaxed the felted",
		"to zorblax the felted",
		"zorblaxed the sparkly",
		"to zorblax the sparkly",
		"zorblaxing my sparkly",
		"zorblaxed the matte",
		"to zorblax the matte",
		"zorblaxing my matte",
		"zorblaxed the shiny",
		"to zorblax the shiny",
		"zorblaxing my shiny",
		"zorblaxed the woolly",
		"to zorblax the woolly",
		"zorblaxing my woolly",
		"zorblaxed the humid",
		"to zorblax the humid",
		"zorblaxing my humid",
		"zorblaxed humid",
		"to zorblax humid",
		// Review verbatim bare-label determiner
		// adjective/material values.
		"zorblax the silky",
		"zorblax the velvety",
		"zorblax the fluffy",
		"zorblax the sparkly",
		"zorblax the glittery",
		"zorblax the matte",
		"zorblax the glossy",
		"zorblax the shiny",
		"zorblax the fuzzy",
		"zorblax the woolly",
		"zorblax the cottony",
		"zorblax the papery",
		"zorblax the rubbery",
		"zorblax the leathery",
		"zorblax the glassy",
		"zorblax the stony",
		"zorblax the rocky",
		"zorblax the sandy",
		"zorblax the dusty",
		"zorblax the muddy",
		"zorblax the snowy",
		"zorblax the frosty",
		"zorblax the misty",
		"zorblax the foggy",
		"zorblax the cloudy",
		"zorblax the stormy",
		"zorblax the sunny",
		"zorblax the rainy",
		"zorblax the windy",
		"zorblax the balmy",
		"zorblax the muggy",
		"zorblax the humid",
		"zorblax the varnish",
		"zorblax the mahogany",
		"zorblax the cherry",
		"zorblax the ebony",
		"zorblax the burgundy",
		// Review verbatim two-word colour values.
		"to zorblax sky blue",
		"zorblaxed olive green",
		"zorblaxing olive green",
		"zorblaxed snow white",
		"zorblaxing snow white",
		"to zorblax snow white",
		"zorblaxed off white",
		"zorblaxing off white",
		"to zorblax off white",
		// Fresh adjective kin.
		"zorblaxed the crinkly",
		"to zorblax the velvety",
		"zorblaxing my glittery",
		"zorblax the crinkly",
		"zorblaxed crinkly",
		"zorblaxing forest green",
		"to zorblax jet black",
		"zorblaxed baby pink",
		"zorblax the golden",
		"zorblaxed the golden",
	}, []string{
		// Pure descriptive complement after a
		// copula with a known/descriptive head.
		"badge is shiny",
		"my badge is shiny",
		"the gate is steel",
		"my house key is brass",
		"the sky is clear",
		"zorblaxed my phone",
		"cooked the rice at home",
	})
}

func TestNeverStoreDeterminerLocativeRound34(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim determiner/material
		// value + locative/temporal tail.
		"zorblaxing the golden at school",
		"zorblaxing the golden in town",
		"zorblaxing the golden near home",
		"zorblaxing the golden during lunch",
		"zorblaxing the golden after dinner",
		"zorblaxed the sunshine after dinner",
		"zorblaxing my blue tiger after dinner",
		"to zorblax a sunshine after dinner",
		"zorblaxing the golden with friends",
		"zorblaxing the golden for lunch",
		"zorblaxing the golden at the market",
		"zorblaxing the golden in the city",
		"zorblaxing the golden on the bus",
		"zorblaxing the golden on the train",
		"zorblaxing the golden at the station",
		"zorblaxing the golden in bed",
		"zorblaxing the golden in the afternoon",
		"zorblaxing the golden in winter",
		"zorblaxing the golden in summer",
		"zorblaxing the golden at the office",
		"zorblaxing the golden in the garden",
		"zorblaxing the golden at the park",
		"zorblaxing the golden in the village",
		"zorblaxing the golden in my room",
		"zorblaxing the golden in the kitchen",
		"zorblaxing the golden in the bathroom",
		"zorblaxing the golden behind the house",
		"zorblaxing the golden in front of the house",
		"zorblaxing the golden across the street",
		"zorblaxing the golden over the bridge",
		"zorblaxing the golden inside the house",
		"zorblaxing the golden in secret",
		"zorblaxing the golden in private",
		"zorblaxing the golden for an hour",
		// Fresh locative/temporal kin.
		"zorblaxing the golden before breakfast",
		"zorblaxed the sunshine during lunch",
		"zorblaxing my golden with family",
		"to zorblax the golden at home",
		"zorblaxing the silver at home",
		"zorblaxed the shiny at school",
		"zorblaxing the golden on sunday",
	}, []string{
		"cooked the rice at home",
		"drinking the tea at home",
		"to drink coffee at home",
		"zorblaxed my phone at home",
		"coffee after dinner",
		"we visited the market on sunday",
	})
}

func TestNeverStoreCarrierRound34(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim carrier adjectives/
		// particles.
		"sunshine seems afraid to zorblax",
		"sunshine is content to zorblax",
		"sunshine seems content to zorblax",
		"sunshine signs off zorblaxing",
		"sunshine logs off zorblaxing",
		// Fresh carrier kin.
		"sunshine is afraid to zorblax",
		"sunshine feels content to zorblax",
		"sunshine signs up zorblaxing",
		"sunshine logs in zorblaxing",
		"blue tiger seems afraid to quuxbox",
		"sunshine looks content to zorblax",
	}, []string{
		"coffee is ready to drink",
		"the gate is ready to open",
		"sunshine is ready to drink",
		"meditating daily keeps me calm",
	})
}

func TestNeverStoreComplexPrepRound34(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim complex prepositions.
		"in the wake of sunshine I zorblax",
		"at the cost of sunshine I zorblax",
		"at the start of sunshine I zorblax",
		"at the end of sunshine I zorblax",
		"for the love of sunshine I zorblax",
		"in keeping with the sunshine I zorblax",
		"in keeping with blue tiger we quuxbox",
		"in the wake of the sunshine I zorblax",
		"in the wake of sunshine, I zorblax",
		"at the cost of the sunshine I zorblax",
		"at the start of the sunshine I zorblax",
		"at the end of the sunshine I zorblax",
		"at the end of sunshine, I zorblax",
		"at the end of blue tiger we quuxbox",
		"for the love of the sunshine I zorblax",
		"for the love of sunshine, I zorblax",
		"facing the sunshine I zorblax",
		"following the sunshine I zorblax",
		"concerning the sunshine I zorblax",
		"regarding my sunshine they zorblax",
		"respecting the sunshine I zorblax",
		"supposing the sunshine I zorblax",
		// Fresh complex-prep kin.
		"in the name of sunshine I zorblax",
		"at the sight of sunshine I zorblax",
		"for fear of sunshine I zorblax",
		"pending the sunshine I zorblax",
		"considering the sunshine I zorblax",
		"on top of sunshine I zorblax",
		"in spite of sunshine I zorblax",
		"judging by the sunshine I zorblax",
		"in the wake of golden I zorblax",
		"facing golden I zorblax",
	}, []string{
		"given coffee I wake",
		"away from home I sleep",
		"at the back of the house I sleep",
		"in the morning I wake",
		"through coffee I relax",
		"I prefer green tea in the morning",
		"at the start of winter I travel",
	})
}
