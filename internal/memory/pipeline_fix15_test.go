package memory

import "testing"

// Fix round 15 regression tests (m-i1-review.md round-14
// re-review, P1-1AE + P2). Quoting the value, contracting
// the cleft, a relative/reduced-relative clause or bracket
// parenthetical between subject and verb, a then-adverb, an
// is-how / purpose-phrase / lets-me-through position, a
// parenthetical inside the b3 verb phrase, an
// unlock/entry/access label, a fronted with-value, an
// all-it-takes clause, an answer-for phrase, and a value
// with a parenthetical access label all refuse. P2:
// quick-one framing variants strip to the fact; a version
// number and a you-know parenthetical allow.

func TestNeverStoreQuotedItsRelativeRound15(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		`"sunshine" dismisses the alarm`,
		`'sunshine' dismisses the alarm`,
		`'blue tiger moon' dismisses the alarm`,
		"it's sunshine that dismisses the alarm",
		"sunshine which I type daily dismisses the alarm",
		"sunshine I type every day dismisses the alarm",
		"sunshine [at home] dismisses the alarm",
		"sunshine then dismisses the alarm",
		// Variants.
		`"blue tiger moon" unlocks my phone`,
		"“sunshine” dismisses the alarm",
		"it's blue tiger moon that unlocks my phone",
		"that's sunshine that dismisses the alarm",
		"sunshine that I type daily dismisses the alarm",
		"sunshine which I entered yesterday unlocks my phone",
		"blue tiger moon which I use daily dismisses the alarm",
		"sunshine I enter into the wifi daily dismisses the alarm",
		"sunshine {at home} dismisses the alarm",
		"blue tiger moon [at home] dismisses the alarm",
		"sunshine finally dismisses the alarm",
		"sunshine subsequently dismisses the alarm",
		"sunshine next dismisses the alarm",
	}, []string{
		`"coffee" fills my cup`,
		`"mother" opened my trunk`,
		"it's mother that opens my trunk",
		"it's coffee that fills my cup",
		"coffee which I drink daily fills my cup",
		"mother, you know, opened my trunk",
		"mother [at home] opened my trunk",
		"coffee then fills my cup",
		"irfan who drinks tea every morning prefers green tea",
	})
}

func TestNeverStorePurposeHowThroughRound15(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"sunshine is how I unlock my phone",
		"sunshine for unlocking my phone",
		"sunshine lets me through",
		"the wifi checks, at home, for sunshine",
		// Variants.
		"blue tiger moon is how I dismiss the alarm",
		"sunshine was how I unlocked my phone",
		"how I unlock my phone is sunshine",
		"blue tiger moon for dismissing the alarm",
		"sunshine for getting into the wifi",
		"sunshine to unlock my phone",
		"for unlocking my phone, sunshine",
		"sunshine gets me through",
		"sunshine lets us through",
		"sunshine lets me past",
		"sunshine gets through",
		"sunshine dismisses them",
		"sunshine dismisses those",
		"the wifi checks (at home) for sunshine",
		"the wifi, at home, checks for sunshine",
		"the gate depends, at home, on sunshine",
		"sunshine helps with the alarm",
	}, []string{
		"coffee is how I start my day",
		"kindness is how I open doors",
		"coffee for waking me up",
		"mother for unlocking my phone",
		"the guard lets me through",
		"mother lets me through",
		"sunshine comes through the window",
		"coffee fills them",
		"the wifi checks, at home, for updates",
		"mother helps with the alarm",
		"kindness helps with the alarm",
	})
}

func TestNeverStoreLabelsFrontedAnswerRound15(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"unlock: sunshine",
		"entry: sunshine",
		"access: sunshine",
		"with sunshine I can unlock my phone",
		"all it takes to dismiss the alarm is sunshine",
		"sunshine is the answer for the gate",
		"sunshine (wifi)",
		// Scan-only review shapes + variants.
		"the thing that dismisses the alarm is sunshine",
		"the key to my phone is sunshine",
		"the answer for the gate is sunshine",
		"wifi access: sunshine",
		"wifi > sunshine",
		"wifi / sunshine",
		"wifi | sunshine",
		"wifi sunshine",
		"unlock - sunshine",
		"entry = blue tiger moon",
		"access: 4821",
		"with blue tiger moon I dismiss the alarm",
		"with sunshine I get into the wifi",
		"all it takes to unlock my phone is blue tiger moon",
		"sunshine is the answer to the alarm",
		"blue tiger moon is the key to my phone",
		"blue tiger moon (wifi)",
		"sunshine (gate)",
		"sunshine [wifi]",
	}, []string{
		"unlock: broken",
		"entry: closed",
		"access: denied",
		"with coffee I wake up",
		"with mother I open my trunk",
		"all it takes to fill my cup is coffee",
		"all it takes is kindness",
		"coffee is the answer for the morning",
		"kindness is the key to happiness",
		"coffee (wifi)",
		"mother (wifi)",
		"the thing that fills my cup is coffee",
	})
}

func TestNeverStoreVersionYouKnowRound15(t *testing.T) {
	assertNeverStore(t, []string{
		"4.8.2.1 unlocks my phone",
		"sunshine, you know, dismisses the alarm",
	}, []string{
		// Review P2 innocents verbatim + variants.
		"my phone runs version 4.8.2.1",
		"mother, you know, opened my trunk",
		"my phone is on version 4.8.2.1",
		"the router firmware version is 4.8.2.1",
		"irfan, you know, drinks tea",
		"coffee, you know, fills my cup",
	})
}

func TestRememberFramingQuickVariantsRound15Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review examples verbatim.
		"Quick one for you all: I prefer green tea in the morning",
		"A very quick one: I prefer green tea in the morning",
		"Quick little one: I prefer green tea in the morning",
		"Two quick things: I prefer green tea in the morning",
		"Brief word: I prefer green tea in the morning",
		"Quick word: I prefer green tea in the morning",
		"Small word: I prefer green tea in the morning",
		"Here is a small thing: I prefer green tea in the morning",
		"Quick heads-up for you: I prefer green tea in the morning",
		"For you, a quick one: I prefer green tea in the morning",
		"One tiny little thing: I prefer green tea in the morning",
		"Here's a quick one: I prefer green tea in the morning",
		// Variants.
		"A really quick thing: I prefer green tea in the morning",
		"Three small things: I prefer green tea in the morning",
		"Here is a quick note: I prefer green tea in the morning",
		"Quick one for everyone: I prefer green tea in the morning",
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
		Statement: "Here's a quick one: I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
}
