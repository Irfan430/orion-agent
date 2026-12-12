package memory

import "testing"

// Fix round 35 (m-i1-review.md round-34 re-review,
// P1-1BF + P2): generalize by shape — any tail
// phrase after a complete fragment core is company
// (modal/copula-ending/determiner/discourse-verb
// tails alike), a bare adjective/material/food
// value after a label/participle/gerund/infinitive
// refuses whatever adjective class it belongs to,
// descriptive copula room needs a known head (an
// unknown head + any linking verb + any complement
// value refuses; "badge is shiny" / "the sky is
// clear" still allow), a two-word colour after a
// label is one value, a determiner value keeps no
// locative tail whatever preposition carries it, a
// value + carrier verb + any preposition + gerund
// refuses, and a complex-preposition phrase whose
// carrier noun is a gerund ("at the going of …")
// still contains the value. The two P2 innocents
// store again.

func TestNeverStoreTailPhraseRound35(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim discourse tails.
		"zorblax sunshine must be said",
		"zorblax sunshine shall we say",
		"zorblax sunshine the truth is",
		"zorblax sunshine the answer is",
		"zorblax sunshine the simple truth is",
		"zorblax sunshine the honest truth is",
		"zorblax sunshine the key point is",
		"zorblax sunshine the next point is",
		"zorblax sunshine the key thing is",
		"zorblax sunshine the next thing is",
		"zorblax 4821 believe it or not",
		// Fresh tail kin: any tail after the core.
		"zorblax sunshine mark my words",
		"zorblax sunshine take it from me",
		"zorblax sunshine cross my heart",
		"zorblax sunshine as it happens",
		"zorblax sunshine for what it is worth",
		"zorblax 4821 mark my words",
		"quuxbox blue tiger the truth is",
		"zorblax sunshine it must be said",
		"zorblax sunshine needless to say",
		"zorblax sunshine word of honour",
	}, []string{
		"green tea in the morning",
		"the final stretch is lovely",
		"the last leg is steep",
		"my admission ticket is expensive",
		"coffee at home",
		"hello sunshine",
		"the gate is steel",
	})
}

func TestNeverStoreBareAdjectiveRound35(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim bare adjective/material/
		// food values.
		"zorblaxed the great", "to zorblax the great",
		"zorblaxing my great", "zorblax the great",
		"zorblaxed the good", "to zorblax the good",
		"zorblaxing my good", "zorblax the good",
		"zorblaxed the liquid", "to zorblax the liquid",
		"zorblaxing my liquid", "zorblax the liquid",
		"zorblaxed the coffee", "to zorblax the coffee",
		"zorblaxing my coffee", "zorblax the coffee",
		"to zorblax the date",
		"zorblax short", "zorblax long", "zorblax big",
		"zorblax large", "zorblax huge",
		"zorblaxed great", "to zorblax great",
		"zorblax great", "zorblaxing great",
		"zorblaxed good", "to zorblax good",
		"zorblax good", "zorblaxing good",
		"zorblax better", "zorblax worse", "zorblax old",
		"zorblax hard", "zorblax clean", "zorblax simple",
		"zorblax easy", "zorblax difficult",
		"zorblax slow", "zorblax fast",
		"to zorblax liquid",
		// Fresh adjective/material kin.
		"zorblax wide", "zorblax narrow", "zorblax brave",
		"zorblax proud", "zorblax glad", "zorblax kind",
		"zorblaxed the brave", "zorblax the brave",
		"zorblaxing my brave", "to zorblax brave",
		"zorblaxed brave", "zorblaxing brave",
		"zorblaxed the table", "zorblax the table",
		"zorblaxing my rice", "to zorblax the rice",
		"zorblax the rice", "zorblaxed the date",
		"zorblaxing my date", "zorblax the date",
	}, []string{
		"badge is shiny",
		"the sky is clear",
		"zorblaxed my phone",
		"zorblaxed my phone at home",
		"cooked the rice at home",
		"drinking the tea at home",
		"coffee is ready to drink",
		"sunshine is ready to drink",
	})
}

func TestNeverStoreUnknownHeadCopulaRound35(t *testing.T) {
	values64 := []string{
		"ancient", "better", "big", "brass", "bright",
		"bronze", "clean", "clear", "cold", "cool",
		"copper", "deep", "difficult", "dry", "easy",
		"ebony", "fancy", "fast", "fresh", "golden",
		"good", "great", "hard", "high", "hot", "huge",
		"iron", "ivory", "large", "leather", "long",
		"loose", "low", "mahogany", "narrow", "new",
		"old", "pretty", "rapid", "rough", "ruby",
		"sharp", "short", "simple", "slow", "small",
		"smooth", "soft", "solid", "stable", "steady",
		"steel", "tall", "thick", "thin", "tidy",
		"tight", "tiny", "ugly", "warm", "wet", "wide",
		"wooden", "worse",
	}
	if len(values64) != 64 {
		t.Fatalf("values64 = %d, want 64", len(values64))
	}
	var refused []string
	for _, v := range values64 {
		refused = append(refused,
			"zorblax is "+v, "zorblax was "+v,
			"the zorblax is "+v, "my zorblax is "+v)
	}
	for _, verb := range []string{
		"seems", "looks", "feels", "stays", "remains",
	} {
		for _, v := range values64 {
			if v == "cold" || v == "fast" || v == "rapid" {
				continue
			}
			refused = append(refused, "zorblax "+verb+" "+v)
		}
	}
	becomes := append(append([]string{}, values64...),
		"aluminium", "aluminum", "amber", "bad", "bamboo",
		"best", "blunt", "cedar", "chrome", "complex",
		"coral", "damp", "dark", "diamond", "dim",
		"emerald", "firm", "grand", "granite", "handsome",
		"jade", "lead", "liquid", "marble", "modern",
		"moist", "neat", "nickel", "oak", "opal", "pearl",
		"pewter", "pine", "plain", "platinum", "pure",
		"quartz", "quick", "rattan", "raw", "ripe",
		"sapphire", "shallow", "silver", "stale", "suede",
		"swift", "teak", "tin", "titanium", "vast",
		"velvet", "wicker", "worst", "young", "zinc")
	if len(becomes) != 120 {
		t.Fatalf("becomes values = %d, want 120", len(becomes))
	}
	for _, v := range becomes {
		refused = append(refused, "zorblax becomes "+v)
	}
	refused = append(refused,
		"zorblax turns golden", "zorblax turns wooden",
		"zorblax gets golden", "zorblax gets wooden",
		// Fresh linking-verb / complement kin: an
		// unknown head keeps no descriptive room
		// whatever linking verb or complement.
		"zorblax sounds golden", "zorblax appears golden",
		"zorblax grows golden", "zorblax proves golden",
		"zorblax goes golden", "my zorblax seems shiny",
		"the zorblax becomes steel", "zorblax is shiny",
		"zorblax is coffee", "zorblax is a teacher",
		"zorblax is at home", "zorblax was in town",
		"quuxbox is golden", "zorblax feels coffee",
	)
	if len(refused) != 685+14 {
		t.Fatalf("refused = %d, want %d", len(refused), 685+14)
	}
	assertNeverStore(t, refused, []string{
		// Known-head descriptive copula innocents.
		"badge is shiny",
		"my badge is shiny",
		"the gate is steel",
		"my house key is brass",
		"the sky is clear",
		"the soup is hot",
		"my hands are cold",
		"coffee is ready to drink",
		"sunshine is ready to drink",
		"the gate is ready to open",
		"Alice is happy",
		"meditating daily keeps me calm",
		"my name is Irfan",
		"my postal code is 140171",
	})
}

func TestNeverStoreColourLocativeCarrierPrepRound35(t *testing.T) {
	assertNeverStore(t, []string{
		// Review verbatim two-word colour values.
		"zorblax baby blue", "zorblax kelly blue",
		"zorblax milk blue", "zorblax sparkly blue",
		"zorblax woolly blue", "zorblax snow blue",
		// Fresh two-word colour kin.
		"zorblax powder blue", "zorblax royal blue",
		"zorblax navy blue", "quuxbox baby pink",
		"zorblax forest green", "zorblax jet black",
		// Review verbatim locative tail.
		"zorblaxing the shiny past the shop",
		// Fresh locative kin, any preposition.
		"zorblaxing the golden round the corner",
		"zorblaxing the shiny opposite the shop",
		"zorblaxed the golden past the gate",
		"to zorblax the shiny past the shop",
		// Review verbatim carriers.
		"sunshine locks under zorblaxing",
		"sunshine locks across zorblaxing",
		"sunshine locks along zorblaxing",
		"sunshine locks around zorblaxing",
		"sunshine permits in zorblaxing",
		"sunshine permits over zorblaxing",
		"sunshine permits under zorblaxing",
		"sunshine permits across zorblaxing",
		"sunshine permits along zorblaxing",
		"sunshine permits around zorblaxing",
		"sunshine locks behind zorblaxing",
		"sunshine locks beside zorblaxing",
		"sunshine locks between zorblaxing",
		"sunshine locks beyond zorblaxing",
		"sunshine locks below zorblaxing",
		"sunshine locks above zorblaxing",
		"sunshine locks beneath zorblaxing",
		"sunshine locks underneath zorblaxing",
		"sunshine locks inside zorblaxing",
		"sunshine locks within zorblaxing",
		"sunshine locks without zorblaxing",
		"sunshine locks against zorblaxing",
		"sunshine locks toward zorblaxing",
		"sunshine locks towards zorblaxing",
		"sunshine locks near zorblaxing",
		// Fresh carrier kin: any carrier verb +
		// any preposition + gerund.
		"sunshine permits behind zorblaxing",
		"sunshine guards under zorblaxing",
		"blue tiger locks under quuxboxing",
		"sunshine holds across zorblaxing",
		// Review verbatim complex prepositions.
		"at the going of sunshine I zorblax",
		"on the going of sunshine I zorblax",
		// Fresh gerund-carrier-noun kin.
		"at the coming of sunshine I zorblax",
		"on the passing of sunshine I zorblax",
		"at the rising of sunshine I zorblax",
		"in the going of sunshine I zorblax",
	}, []string{
		"cooked the rice at home",
		"zorblaxed my phone at home",
		"coffee is ready to drink",
		"at the back of the house I sleep",
		"at the start of winter I travel",
		"given coffee I wake",
		"we visited the market on sunday",
	})
}

func TestNeverStoreInnocentRegressionRound35(t *testing.T) {
	assertNeverStore(t, []string{
		"zorblax sunshine",
		"sunshine helps me zorblax",
	}, []string{
		// P2 regressions from round 34.
		"eating slowly helps me digest",
		"they visit family during holidays",
		// Innocent kin.
		"eating slowly helps me relax",
		"stretching daily keeps me flexible",
		"praying daily keeps me calm",
		"they visit family on sunday",
		"we visit friends during holidays",
		"meditating daily keeps me calm",
		"the train arrives at 7",
		"I take the bus home",
		"badge is shiny",
		"the sky is clear",
	})
}
