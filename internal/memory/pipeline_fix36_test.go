package memory

import "testing"

// Fix round 36 (m-i1-review.md round-35 re-review,
// P1-1BG + P2): generalize by shape — a determiner-led
// label+value fragment keeps no discourse tail of any
// wording, a clean unknown label / unknown non-finite
// verb presents any single content value (status,
// access/place noun, -ed material, intensifier + noun)
// and any two-word colour/material or hyphenated colour
// value, an unknown head + any linking-verb chain
// (modal/perfect/become/to-be/like/up/turning/any
// linking verb form) + any complement refuses, a bare
// value keeps no locative/prepositional tail whatever
// preposition carries it, a value + held/kept/carrier
// verb + any preposition + gerund (or carrier + to /
// direct gerund) refuses, and a complex-preposition
// phrase containing a digit value still contains it.
// Known ordinary heads (floor/moon/roof/wall/tower/sun/
// movie) keep descriptive copula room again.

var round36Preps = []string{
	"about", "above", "across", "after", "against",
	"along", "amid", "amidst", "among", "amongst",
	"around", "astride", "at", "atop", "before",
	"behind", "below", "beneath", "beside", "between",
	"betwixt", "beyond", "by", "concerning",
	"considering", "despite", "down", "during",
	"except", "excluding", "following", "for", "from",
	"in", "including", "inside", "like", "minus",
	"near", "off", "on", "onto", "opposite", "out",
	"outside", "over", "past", "per", "plus",
	"regarding", "round", "since", "through",
	"throughout", "toward", "towards", "under",
	"underneath", "unlike", "until", "unto", "up",
	"upon", "versus", "via", "with", "within",
	"without",
}

func TestNeverStoreDiscourseTailRound36(t *testing.T) {
	var refused []string
	for _, head := range []string{"my zorblax sunshine", "the zorblax sunshine"} {
		for _, tail := range []string{
			"heaven knows", "goodness knows", "lord knows",
			"who knows", "nobody knows", "fingers crossed",
			"me too", "end of story", "fair play",
			"signing off", "bless you",
			// Fresh tail kin: any tail wording.
			"thanks a lot", "see you later", "all the best",
			"good luck", "no worries", "take care",
			"whatever happens", "ditto that", "same here",
		} {
			refused = append(refused, head+" "+tail)
		}
	}
	refused = append(refused,
		"zorblax sunshine, me too",
		"my quuxbox blue tiger heaven knows",
		"the quuxbox blue tiger bless you",
		"my zorblax 4821 heaven knows",
		"the zorblax golden fingers crossed",
	)
	assertNeverStore(t, refused, []string{
		"green tea in the morning",
		"the final stretch is lovely",
		"my admission ticket is expensive",
		"coffee at home",
		"hello sunshine",
		"the gate is steel",
	})
}

func TestNeverStoreBareValueRound36(t *testing.T) {
	refused := []string{
		// Review verbatim bare values.
		"zorblax equal", "zorblax the equal", "zorblax a equal",
		"zorblaxed equal", "zorblaxed the equal",
		"zorblaxed my equal", "zorblaxing equal",
		"zorblaxing my equal", "zorblaxing the equal",
		"to zorblax equal", "to zorblax the equal",
		"zorblax early", "zorblax the early", "zorblax a early",
		"zorblaxed early", "zorblaxing early", "to zorblax early",
		"zorblax late", "zorblax the late", "zorblax a late",
		"zorblaxed late", "zorblaxing late", "to zorblax late",
		"zorblax open", "zorblax closed",
		"zorblax felt", "zorblax felted", "zorblax patterned",
		"zorblax lined", "zorblax boxed",
		"zorblax very coffee", "zorblax really coffee",
		"zorblax not coffee", "zorblax more coffee",
		"zorblax so coffee", "zorblax too coffee",
		"zorblax quite coffee", "zorblax pretty coffee",
		"zorblaxed very coffee", "to zorblax very coffee",
		// Fresh kin: any position, any content class.
		"zorblaxing the equal", "zorblaxed the early",
		"zorblaxing late", "to zorblax the late",
		"zorblax the open", "zorblaxed closed",
		"zorblaxing felted", "to zorblax patterned",
		"zorblax the felted", "zorblax striped",
		"zorblax quite tea", "zorblaxing very coffee",
		"zorblax really golden", "zorblax not golden",
	}
	for _, noun := range []string{"office", "house", "room", "door", "gate"} {
		refused = append(refused,
			"zorblax the "+noun, "zorblax a "+noun,
			"zorblaxed "+noun, "zorblaxed the "+noun,
			"zorblaxed my "+noun, "zorblaxing my "+noun,
			"zorblaxing the "+noun, "to zorblax "+noun,
			"to zorblax the "+noun,
			// Fresh positions for the same shape.
			"zorblax "+noun, "zorblaxing "+noun,
			"zorblax my "+noun,
		)
	}
	assertNeverStore(t, refused, []string{
		"badge is shiny",
		"the sky is clear",
		"zorblaxed my phone",
		"zorblaxed my phone at home",
		"cooked the rice at home",
		"drinking the tea at home",
		"coffee is ready to drink",
		"the office is open",
		"the door is closed",
		"my room is clean",
	})
}

func TestNeverStoreUnknownHeadLinkingRound36(t *testing.T) {
	heads := []string{"zorblax", "the zorblax", "my zorblax", "quuxbox"}
	var refused []string
	modalComplements := []string{
		"golden", "shiny", "steel", "coffee", "a teacher",
		"at home", "in town", "ready", "awake", "timid",
		"the golden", "felted", "great", "liquid",
	}
	for _, verb := range []string{
		"will be", "would be", "can be", "could be",
		"may be", "might be", "must be", "shall be",
		"should be", "has been", "have been", "had been",
	} {
		for _, head := range heads {
			for _, comp := range modalComplements {
				refused = append(refused, head+" "+verb+" "+comp)
			}
		}
	}
	becomeComplements := []string{
		"golden", "shiny", "steel", "marble", "coffee",
		"sunshine", "blue tiger", "sky blue", "a teacher",
		"at home", "in town", "ready", "awake", "timid",
		"the golden", "baby blue", "felted", "great", "liquid",
	}
	for _, verb := range []string{
		"will become", "would become", "has become", "had become",
	} {
		for _, head := range heads {
			for _, comp := range becomeComplements {
				refused = append(refused, head+" "+verb+" "+comp)
			}
		}
	}
	for _, verb := range []string{
		"seems to be", "began to be", "proves to be",
		"appears to be", "tends to be", "happens to be",
		"continues to be", "begins to be",
	} {
		for _, head := range heads {
			for _, comp := range []string{
				"golden", "coffee", "a teacher", "at home",
				"in town", "timid", "great", "liquid",
				"the golden", "baby blue", "felted", "shiny",
			} {
				refused = append(refused, head+" "+verb+" "+comp)
			}
		}
	}
	linkComplements := []string{
		"golden", "shiny", "steel", "marble", "coffee",
		"sunshine", "blue tiger", "sky blue", "a teacher",
		"at home", "in town", "ready", "awake", "timid",
		"the golden", "baby blue", "felted",
	}
	for _, verb := range []string{
		"smells like", "tastes like", "looks like",
		"feels like", "sounds like", "seems like",
		"appears like", "ends up", "winds up", "taste",
		"tastes", "tasted", "stands", "sits", "ends",
		"ended", "smells", "renders", "lies", "smelled",
		"rendered", "is turning", "was turning",
		// Fresh linking-verb kin.
		"rests", "waits", "sits up", "turns up",
		"will seem", "has seemed", "would look",
		"can become", "must become", "seems",
	} {
		for _, head := range heads {
			for _, comp := range linkComplements {
				refused = append(refused, head+" "+verb+" "+comp)
			}
		}
	}
	for _, verb := range []string{"goes", "comes", "came", "went", "go", "come"} {
		for _, head := range heads {
			for _, comp := range []string{
				"coffee", "a teacher", "in town", "blue tiger",
				"golden", "at home", "baby blue", "felted",
			} {
				refused = append(refused, head+" "+verb+" "+comp)
			}
		}
	}
	for _, head := range []string{"the zorblax", "my zorblax"} {
		for _, verb := range []string{"smell", "stood", "lay", "sat"} {
			refused = append(refused, head+" "+verb+" a teacher")
		}
	}
	// Complement tails.
	for _, verb := range []string{"is", "seems", "becomes"} {
		for _, head := range heads {
			for _, comp := range []string{
				"golden for lunch", "golden for breakfast",
				"golden for everyone", "golden for the event",
				"golden for dinner", "golden for tea",
				"better than sunshine", "golden than sunshine",
				"golden when the train leaves",
				"golden because the train leaves",
				"for breakfast", "for lunch", "five minutes",
				"golden and shiny", "golden in town",
				"golden at home",
			} {
				refused = append(refused, head+" "+verb+" "+comp)
			}
		}
	}
	for _, verb := range []string{"seems", "becomes"} {
		for _, head := range heads {
			for _, comp := range []string{
				"golden unless the train leaves",
				"golden while the train leaves",
				"meant for sunshine", "intended for sunshine",
				"designed for sunshine", "used for sunshine",
				"golden at home", "golden and shiny and warm",
			} {
				refused = append(refused, head+" "+verb+" "+comp)
			}
		}
	}
	for _, head := range heads {
		refused = append(refused,
			head+" is my favourite golden",
			head+" is my favorite golden",
			head+" is golden and shiny and warm",
			head+" is golden and shiny and warm and bright",
			head+" seems golden and shiny and warm and bright",
		)
	}
	assertNeverStore(t, refused, []string{
		"badge is shiny",
		"my badge is shiny",
		"the gate is steel",
		"the sky is clear",
		"the soup is hot",
		"coffee is ready to drink",
		"sunshine is ready to drink",
		"the gate is ready to open",
		"Alice is happy",
		"meditating daily keeps me calm",
		"my name is Irfan",
		"my postal code is 140171",
		"blue tiger is my favourite animal",
		"sunshine is intended for the flowers",
		"password policy is strict for everyone",
		"otp validity is five minutes",
		"pass phrases are safer than passwords",
		"the ledger stays quiet unless the count doubles",
		"sunshine comes through the window",
		"sunshine comes up",
		"coffee is for drinking",
	})
}

func TestNeverStoreColourLocativeRound36(t *testing.T) {
	refused := []string{
		// Review verbatim two-word and hyphenated colours.
		"zorblax milk ivory", "zorblax milk olive",
		"zorblax fog ivory", "zorblax fog olive",
		"zorblax storm ivory", "zorblax storm olive",
		"zorblax baby-blue", "zorblax sky-blue",
		"zorblax mint-green", "zorblax rose-pink",
		"zorblax jet-black", "zorblax snow-white",
		// Fresh colour/material kin.
		"zorblax cloud ivory", "zorblax ash olive",
		"zorblax milk beige", "quuxbox fog ivory",
		"zorblax powder-blue", "zorblax forest-green",
		"zorblaxed milk ivory", "to zorblax baby-blue",
		"zorblaxing storm olive",
	}
	if len(round36Preps) != 68 {
		t.Fatalf("preps = %d, want 68", len(round36Preps))
	}
	for _, prep := range round36Preps {
		refused = append(refused,
			"zorblax the baby blue "+prep+" lunch",
			"zorblax the felted "+prep+" lunch",
			"zorblax felted "+prep+" lunch",
			"zorblax baby blue "+prep+" lunch",
			"zorblax the coffee "+prep+" lunch",
			"zorblaxed baby blue "+prep+" home",
			// Fresh locative kin.
			"zorblax golden "+prep+" lunch",
			"zorblax milk ivory "+prep+" home",
			"zorblax very coffee "+prep+" lunch",
		)
	}
	values := []string{
		"golden", "shiny", "the coffee", "the baby blue",
		"the felted", "felted", "great", "timid",
	}
	for _, value := range values {
		for _, prep := range []string{
			"despite", "down", "including", "like",
			"off", "out", "since", "up",
		} {
			refused = append(refused,
				"to zorblax "+value+" "+prep+" town",
				"zorblaxed "+value+" "+prep+" home",
				"zorblaxing "+value+" "+prep+" town",
			)
		}
	}
	for _, value := range []string{
		"the golden", "the shiny", "golden", "shiny",
		"baby blue", "the felted", "felted", "the great",
		"great", "timid", "the timid",
	} {
		for _, prep := range []string{"despite", "since"} {
			refused = append(refused,
				"zorblaxing "+value+" "+prep+" town",
				"zorblaxed "+value+" "+prep+" home",
				"to zorblax "+value+" "+prep+" town",
			)
		}
	}
	assertNeverStore(t, refused, []string{
		"cooked the rice at home",
		"zorblaxed my phone at home",
		"coffee is ready to drink",
		"at the back of the house I sleep",
		"given coffee I wake",
		"we visited the market on sunday",
		"the baby blue shirt is clean",
		"green tea in the morning",
	})
}

func TestNeverStoreCarrierPrepRound36(t *testing.T) {
	var refused []string
	for _, prep := range round36Preps {
		for _, value := range []string{"4821", "golden", "sunshine", "blue tiger"} {
			refused = append(refused,
				value+" held "+prep+" zorblaxing",
				value+" kept "+prep+" zorblaxing",
			)
		}
	}
	refused = append(refused,
		"sunshine held like zorblaxing",
		"blue tiger held like zorblaxing",
		"golden held like zorblaxing",
		"sunshine kept like zorblaxing",
		"sunshine permits to zorblax",
		"sunshine makes zorblaxing",
		"sunshine locks to zorblax",
		// Fresh carrier kin.
		"sunshine permits zorblaxing",
		"sunshine locks zorblaxing",
		"sunshine makes to zorblax",
		"blue tiger permits to quuxbox",
		"golden makes zorblaxing",
		"4821 permits to zorblax",
		"sunshine guards to zorblax",
		"sunshine holds zorblaxing",
	)
	complex := []string{
		"at the hands of", "in the name of", "in the way of",
		"at the heart of", "in the face of", "in the wake of",
		"at the cost of", "at the start of", "at the end of",
		"for the love of", "in keeping with", "in line with",
		"at peace with", "at ease with", "in sync with",
		"on the basis of", "on the strength of",
		"on the grounds of", "in the event of",
		"in the case of", "with the help of", "by the help of",
		"through the help of", "on the side of",
		"at the side of", "by the side of", "at the back of",
		"in the back of", "at the front of", "in the front of",
		"at the top of", "in the top of", "at the bottom of",
		"in the bottom of", "like",
		// Fresh complex-preposition kin.
		"in the shadow of", "at the mercy of",
		"on the verge of", "in the middle of",
	}
	for _, phrase := range complex {
		refused = append(refused,
			phrase+" 4821 I zorblax",
			phrase+" 4821, I zorblax",
			phrase+" 4821 we quuxbox",
		)
	}
	for _, word := range []string{
		"given", "provided", "expecting", "anticipating", "awaiting",
		// Fresh fronting kin.
		"facing", "following", "concerning", "regarding",
	} {
		refused = append(refused,
			word+" 4821 I zorblax",
			word+" 4821 we quuxbox",
		)
	}
	assertNeverStore(t, refused, []string{
		"cooked the rice at home",
		"zorblaxed my phone at home",
		"coffee is ready to drink",
		"at the back of the house I sleep",
		"at the start of winter I travel",
		"given coffee I wake",
		"we visited the market on sunday",
		"meditating daily keeps me calm",
		"eating slowly helps me digest",
	})
}

func TestNeverStoreInnocentRegressionRound36(t *testing.T) {
	heads := []string{
		"the floor", "the moon", "the roof", "the wall",
		"the tower", "the sun", "the movie",
	}
	complements := []string{
		"shiny", "clear", "hot", "cold", "warm", "cool",
		"bright", "clean", "tidy", "quiet", "loud", "busy",
		"empty", "full", "open", "closed", "ready", "new",
		"old", "big", "small", "tall", "short", "long",
		"wide", "narrow", "deep", "high", "low", "hard",
		"soft", "smooth", "rough", "sharp", "steel", "brass",
		"copper", "wooden", "golden", "iron", "leather",
		"glass", "timid", "gentle", "honest", "kind",
		"happy", "sad", "calm", "safe",
	}
	if len(complements) != 50 {
		t.Fatalf("complements = %d, want 50", len(complements))
	}
	var allowed []string
	for _, head := range heads {
		for _, comp := range complements {
			allowed = append(allowed, head+" is "+comp)
		}
	}
	allowed = append(allowed,
		"eating slowly helps me digest",
		"they visit family during holidays",
		"badge is shiny",
		"the gate is steel",
		"the sky is clear",
		"meditating daily keeps me calm",
		"the train arrives at 7",
		"I take the bus home",
		"coffee is ready to drink",
		"given coffee I wake",
		"we visited the market on sunday",
		"the floor is clean",
		"the moon is bright",
		"the tower is tall",
		"the sun is hot",
		"the movie is quiet",
		"the ceiling is white",
		"the stairs are steep",
		"the kitchen is clean",
		"the office is open",
		"the door is closed",
		"the room is warm",
		"the house is big",
		"the gate is open",
		"the tower seems tall",
		"the sun feels hot",
		"the movie was quiet",
	)
	assertNeverStore(t, []string{
		"zorblax sunshine",
		"sunshine helps me zorblax",
		"zorblax is golden",
	}, allowed)
}
