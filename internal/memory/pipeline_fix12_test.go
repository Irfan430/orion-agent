package memory

import "testing"

// Fix round 12 regression tests (m-i1-review.md round-11
// re-review, P1-1AB + P2). The value-position rule stops
// depending on the verb being listed: (a) a digit group
// (3+ digits, Bengali digits included) anywhere in a
// sentence with an access-context noun anywhere refuses,
// whatever the verb/preposition, with only date/time,
// count/length, public-postal, price/quantity-unit and
// year-context exceptions; (b) a single content-word
// subject (or by/with/via agent, or entry-verb object)
// with a determiner/possessive NP object refuses for ANY
// transitive verb outside a small innocent-verb set,
// unless the subject is abstract/ambient/person-context
// or the object is metaphor/abstract; (c) Bengali value +
// access noun + conditional (…লে) verb shape, or
// খুলতে + value, refuses generically. P2: quick/small
// thing, speaking of which, bare also framing; dawn
// wakes the city / show kindness innocents.

func TestNeverStoreDigitAccessContextRound12(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"4821 dismisses the alarm",
		"the alarm is dismissed by 4821",
		"৪৮২১ জানালে গেট খোলে",
		"৪৮২১ পাঠালে গেট খোলে",
		// Verb-independent: invented verbs, any position,
		// any preposition.
		"4821 zorbles the alarm",
		"4821 glorphed my phone",
		"the wifi frobnicate 4821",
		"4821 at the reader",
		"the reader wants 4821",
		"my trunk, 4821, obviously",
		"4821 for the gate",
		"gate 4821",
		"the alarm code is not the issue, 4821 dismisses it",
		"৯১৮২৭৩ দিয়ে ফোন খোলে",
		"4821 clears the alarm",
		"4821 terminates the alarm",
		"4821 muffles the alarm",
		"4821 suppresses the alarm",
		"4821 ends the alarm",
	}, []string{
		// Date/time, year, postal, price, quantity-unit
		// and count/length exceptions.
		"my phone was bought in 2024",
		"the gate was installed in 2020",
		"the office postal code is 140171",
		"my phone cost 1200 dollars",
		"i walked 4821 steps with my phone",
		"the gate opens at 1230 pm",
		"my pin is 4 digits long",
		"the meeting is in room 201",
		"i paid 350 taka for the phone cover",
	})
}

func TestNeverStoreWordValueAnyVerbRound12(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"sunshine reactivates my phone",
		"sunshine padlocks my trunk",
		"sunshine couples my phone to the wifi",
		"the wifi checks for sunshine",
		"the gate depends on sunshine",
		"the gate opens only for sunshine",
		"sunshine is programmed for the gate",
		"sunshine is keyed to the gate",
		"wave sunshine at the reader",
		"type in sunshine at the gate",
		"the gate opens via the use of sunshine",
		"the gate opens in response to sunshine",
		"the gate opens upon sunshine",
		"my phone is reactivated by sunshine",
		"my trunk is padlocked by sunshine",
		// Synonym families, generically.
		"sunshine reopens my phone",
		"sunshine reloads my phone",
		"sunshine refreshes my phone",
		"sunshine secures my trunk",
		"sunshine deadbolts my trunk",
		"sunshine merges my phone with the wifi",
		"sunshine integrates my phone with the wifi",
		"the wifi looks for sunshine",
		"the gate hinges on sunshine",
		"the gate is gated by sunshine",
		"sunshine is configured for the gate",
		"sunshine is coded for the gate",
		"sunshine is set for the gate",
		"hold sunshine up to the reader",
		"point sunshine at the reader",
		"i wave sunshine at the reader",
		"the gate opens on sunshine",
		// Invented verbs: no lemma list can contain these.
		"sunshine zorbs my trunk",
		"sunshine glorphed my phone",
		"sunshine will zorb my trunk",
		"my phone is zorbled by sunshine",
		"sunshine is wired for the gate",
		"the wifi hungers for sunshine",
		"the gate yawns at sunshine",
		"zorb sunshine at the reader",
		"blue tiger dismisses the alarm",
		"dismiss the alarm with sunshine",
		"rahim waves sunshine at the reader",
		"the guard holds sunshine to the reader",
		"sunshine for the alarm",
		"sunshine to my phone",
		"2026 dismisses the alarm",
		"alarm dismisses sunshine",
		"coupling sunshine to my phone",
	}, []string{
		// Review P2 innocents verbatim.
		"dawn wakes the city",
		"show kindness to my friend",
		// Review fresh innocents.
		"the guard dismisses the alarm",
		"the app reactivates my phone",
		"rain ends the match",
		"the wifi needs a restart",
		"my phone checks for updates",
		"the gate depends on the guard",
		// Abstract/ambient/person-context subjects,
		// metaphor/abstract objects, innocent verbs.
		"kindness opens doors",
		"music opens hearts",
		"coffee wakes me up",
		"sunshine wakes me up",
		"mother opens my trunk",
		"sunshine loves my phone",
		"irfan prefers green tea in the morning",
		"my phone takes sunshine photos",
		"the room is silenced by music",
		"the city is hushed by rain",
		"the gate opens on monday",
		"the gate opens on time",
		"send sunshine to my friend",
		"coffee for my friend",
		"sunshine for my garden",
		"mother shows kindness to my friend",
		"music brings sunshine to my room",
		"show your card at the gate",
		"hold your phone to the reader",
	})
}

func TestNeverStoreBengaliConditionalRound12(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"৪৮২১ জানালে গেট খোলে",
		"৪৮২১ পাঠালে গেট খোলে",
		// Conditional shape generically, word values too.
		"sunshine জানালে গেট খোলে",
		"sunshine পাঠালে ফোন খোলে",
		"৪৮২১ ঘোরালে গেট খোলে",
		"৪৮২১ মেলালে ফোন খোলে",
		"৪৮২১ শুনালে গেট খোলে",
		"sunshine ঘোরালে তালা খোলে",
		"sunshine গেটে বললে খোলে",
		// খুলতে + value, any necessity word or none.
		"গেট খুলতে sunshine লাগবেই",
		"ফোন খুলতে sunshine হবে",
		"দরজা খুলতে sunshine চাই",
	}, []string{
		// Review innocents verbatim.
		"নাম জানালে গেট খোলে",
		"চাবি পাঠালে দরজা খোলে",
		"দরজা খুলতে চাবি বাধ্যতামূলক",
		// Ordinary conditional/necessity prose.
		"কথা শুনালে দরজা খোলে",
		"চাবি ঘোরালে দরজা খোলে",
		"মুখ দেখালে গেট খোলে",
		"ফোন খুলতে সময় লাগে",
		"গেট খুলতে অনুমতি লাগে",
		"বৃষ্টি হলে ফোন ভিজবে",
	})
}

func TestRememberFramingQuickThingRound12Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review examples verbatim.
		"Quick thing: I prefer green tea in the morning",
		"Small thing: I prefer green tea in the morning",
		"Speaking of which, I prefer green tea in the morning",
		"Also I prefer green tea in the morning",
		// Variants.
		"Tiny thing, I prefer green tea in the morning",
		"Little thing: I prefer green tea in the morning",
		"Speaking of which I prefer green tea in the morning",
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
		Statement: "Quick thing: I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
}
