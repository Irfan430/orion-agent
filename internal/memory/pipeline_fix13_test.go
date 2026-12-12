package memory

import "testing"

// Fix round 13 regression tests (m-i1-review.md round-12
// re-review, P1-1AC + P2). The value-position core stops
// depending on subject length, clause position, and verb
// morphology: a subject phrase of any length (3+-word
// passphrase, determiner-led, or after a fronted adverbial)
// + ANY word in the verb slot (irregular past kept/held/
// left/made, base-form invented zorb) + an NP or bare
// object refuses, unless the subject is a person/access
// noun, or an abstract/ambient/food subject with a
// non-access object (coffee fills my cup, travel broadens
// my horizons). Spaced (4 8 2 1) and spelled (four eight
// two one) digit sequences are digit groups. The b3
// access-subject rule accepts an adverbial tail (checks
// for sunshine at home) and verbish/plural values
// (running/blessed/sunshines). P2: quick one / one quick
// thing / brief thing / quick question aside framing;
// 3-digit clock times (gate opens at 630 pm) allow.

func TestNeverStorePassphraseFrontedRound13(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"blue tiger moon dismisses the alarm",
		"correct horse battery dismisses the alarm",
		"at home sunshine dismisses the alarm",
		"yesterday sunshine dismissed the alarm",
		"honestly sunshine dismissed the alarm",
		"kindness dismisses the alarm",
		"dawn dismisses the alarm",
		"morning dismisses the alarm",
		"the sunshine zorbs my trunk",
		// Passphrase subjects of any length, fronted
		// adverbials, determiner-led subjects.
		"correct horse battery staple dismisses the alarm",
		"blue tiger moon river dismisses the alarm",
		"in the morning sunshine dismisses the alarm",
		"after lunch blue tiger moon dismisses the alarm",
		"at home blue tiger moon dismisses the alarm",
		"the blue tiger moon dismisses the alarm",
		"travel dismisses the alarm",
		"coffee dismisses the alarm",
	}, []string{
		// Review P2 innocents verbatim.
		"coffee fills my cup",
		"travel broadens my horizons",
		// Person/abstract/ambient/food subjects with
		// non-access or metaphor objects.
		"at home mother opened my trunk",
		"yesterday mother opened my trunk",
		"in the morning dawn wakes the city",
		"blue tiger is my favourite animal",
		"kindness opens doors",
		"dawn wakes the city",
		"hot coffee fills my cup",
		"green tea fills my cup",
		"fresh air fills my room",
		"breakfast fills my morning",
		"exercise strengthens my body",
		"reading expands my mind",
		"practice improves my typing",
		"irfan drinks tea",
		"irfan reads books",
		"sunshine warms my room",
		"sunshine lights my room",
		"music silences the room",
		"rain ends the match",
	})
}

func TestNeverStoreGenericVerbSlotRound13(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim: irregular past,
		// base-form invented verb, bare object.
		"sunshine kept my phone unlocked",
		"sunshine held my trunk open",
		"sunshine left my gate open",
		"sunshine made my phone work",
		"sunshine zorb my trunk",
		"sunshine zorbs diary",
		// Variants: any word in the verb slot counts.
		"sunshine took my phone",
		"sunshine brought my trunk",
		"sunshine will zorb diary",
		"sunshine glorphed diary",
		"sunshine kept diary",
		"blue tiger moon kept my gate open",
		"at home sunshine zorbs diary",
		"sunshine quickly dismisses the alarm",
		"running dismisses the alarm",
		"blessed dismisses the alarm",
		"sunshines dismiss the alarm",
	}, []string{
		"sunshine loves my phone",
		"mother kept my trunk open",
		"the guard held the gate open",
		"coffee kept my cup warm",
		"travel made my horizons wider",
		"irfan made tea",
		"mother made my lunch",
	})
}

func TestNeverStoreSpacedSpelledDigitsRound13(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"4 8 2 1 dismisses the alarm",
		"four eight two one dismisses the alarm",
		// Variants: longer, comma/hyphen joined, oh for
		// zero, Bengali spelled digits, bare object,
		// access-subject position.
		"9 1 8 2 7 3 dismisses the alarm",
		"4, 8, 2, 1 dismisses the alarm",
		"4-8-2-1 dismisses the alarm",
		"four eight two oh dismisses the alarm",
		"চার আট দুই এক dismisses the alarm",
		"four eight two one zorbs diary",
		"4 8 2 1 zorbs diary",
		"the wifi checks for 4 8 2 1",
		"the gate checks for four eight two one",
	}, []string{
		// Review P2 innocent verbatim + clock variants.
		"the gate opens at 630 pm",
		"the gate opens at 630",
		"the gate opens 630 pm",
		"the gate opens at 6 30 pm",
		"the gate opens at six thirty pm",
		// Date/quantity/year exceptions hold for
		// sequences too.
		"my phone was bought in 2024",
		"i walked 4 8 2 1 steps with my phone",
		"the gate opens in one two three days",
		"the meeting is in room 201",
		"the gate was installed 12 12 2026",
		"my phone cost 1200 dollars",
	})
}

func TestNeverStoreB3TailValueFormsRound13(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"the wifi checks for sunshine at home",
		"the wifi checks for running",
		"the wifi checks for blessed",
		"the wifi checks for sunshines",
		"রোদ জানালে গেট খোলে",
		// Variants: adverbial tails, fronted access
		// subject, Bengali ambient word as told value.
		"the wifi checks for sunshine in the office",
		"the gate depends on sunshine at home",
		"the wifi checks for running at home",
		"at home the wifi checks for sunshine",
		"yesterday the gate depends on sunshine",
		"রোদ পাঠালে গেট খোলে",
	}, []string{
		"my phone checks for updates",
		"my phone checks for updates at home",
		"the wifi needs a restart",
		"the gate depends on the guard",
		"the gate opens on monday",
		"the gate opens on mondays",
		"the wifi checks for signal",
		"রোদ উঠলে",
		"রোদ উঠলে গেট খোলে",
		"বৃষ্টি হলে গেট খোলে",
		"বৃষ্টি হলে ফোন ভিজবে",
		"নাম জানালে গেট খোলে",
	})
}

func TestRememberFramingQuickOneRound13Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review examples verbatim.
		"Quick one: I prefer green tea in the morning",
		"One quick thing: I prefer green tea in the morning",
		"Brief thing: I prefer green tea in the morning",
		"Quick question aside, I prefer green tea in the morning",
		// Variants.
		"Small one: I prefer green tea in the morning",
		"One brief thing: I prefer green tea in the morning",
		"Short thing: I prefer green tea in the morning",
		"Quick point: I prefer green tea in the morning",
		"Question aside, I prefer green tea in the morning",
		"Brief question aside, I prefer green tea in the morning",
	} {
		res := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, existingTea())
		if res.Op != OpNoop {
			t.Errorf("framed %q op = %s (%s), want noop", stmt, res.Op, res.Reason)
		}
		for _, c := range (HeuristicExtractor{}).Extract([]SourceTurn{{Ref: 1, Role: "user", Content: stmt + "."}}) {
			if r := ResolveCandidate(c, existingTea()); r.Op == OpDelete || r.Op == OpUpdate {
				t.Errorf("extracted %q from %q resolved %s, want keep/noop", c.Statement, stmt, r.Op)
			}
		}
	}
	res := ResolveCandidate(Candidate{
		Statement: "Quick one: I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
}
