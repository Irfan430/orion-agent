package memory

import "testing"

// Fix round 14 regression tests (m-i1-review.md round-13
// re-review, P1-1AD + P2). The generic core stops requiring
// subject-verb-object adjacency and a recognised tail: a
// helps-me/tries-to verb chain, a parenthetical between
// subject and verb (or verb and object), a cleft/what-clause
// value position, any clause tail after a b3 value, a
// pronoun/indefinite/particle object, a bare access-noun
// colon label, and dot/colon-joined or compound-spelled
// (forty-eight twenty-one) digit sequences all refuse.
// P2: quick-one-for-you / one-quick-one / side-point /
// aside framing and Bengali ছোট কথা framing strip to the
// fact; mother helps unlock, gate opens at six thirty, and
// gate depends on traffic allow.

func TestNeverStoreVerbChainParentheticalRound14(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"sunshine helps me unlock my phone",
		"blue tiger moon helps dismiss the alarm",
		"sunshine tries to dismiss the alarm",
		"sunshine, at home, dismisses the alarm",
		"sunshine (when I get home) dismisses the alarm",
		"sunshine — at home — dismisses the alarm",
		// Variants: chain heads, pronoun objects in the
		// chain, be-trying, parenthetical forms.
		"sunshine helps us unlock my phone",
		"sunshine helps me to unlock my phone",
		"sunshine lets me unlock my phone",
		"sunshine allows me to unlock my phone",
		"sunshine enables me to dismiss the alarm",
		"sunshine is trying to dismiss the alarm",
		"blue tiger moon tries to unlock my phone",
		"sunshine helps me unlock it",
		"sunshine, honestly, dismisses the alarm",
		"blue tiger moon, at home, dismisses the alarm",
		"sunshine (at home) unlocks my phone",
		"sunshine - at home - dismisses the alarm",
		"sunshine dismisses, at home, the alarm",
		"sunshine helps my brother unlock my phone",
		"sunshine wants to unlock my phone",
		"sunshine tried to unlock my phone",
		"sunshine, when I get home, dismisses the alarm",
		"sunshine (honestly) dismisses the alarm",
		"sunshine, at home, will dismiss the alarm",
	}, []string{
		// Review P2 innocent verbatim + person/abstract
		// chain and parenthetical subjects.
		"mother helps unlock my phone",
		"mother helps me unlock my phone",
		"the guard helps dismiss the alarm",
		"coffee helps me wake up",
		"exercise helps me sleep",
		"music helps me relax",
		"irfan tries to drink tea",
		"mother, at home, opened my trunk",
		"coffee, at home, fills my cup",
		"irfan, at home, drinks tea",
	})
}

func TestNeverStoreCleftRound14(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"it is sunshine that dismisses the alarm",
		"sunshine is what dismisses the alarm",
		"what unlocks my phone is sunshine",
		"what the wifi checks for is sunshine",
		// Variants: was, passphrase value, entry what-clause,
		// access-subject what-clause.
		"it was sunshine that unlocked my phone",
		"it is blue tiger moon that dismisses the alarm",
		"sunshine is what unlocks my phone",
		"what dismisses the alarm is sunshine",
		"what dismisses the alarm is blue tiger moon",
		"what I type is sunshine",
		"what I enter into the wifi is sunshine",
		"the wifi is what checks for sunshine",
		"it is sunshine who dismisses the alarm",
		"sunshine is the word that dismisses the alarm",
		"what sunshine dismisses is the alarm",
		"it is the wifi that checks for sunshine",
		"what the gate depends on is sunshine",
	}, []string{
		"it is mother that opens my trunk",
		"it is coffee that fills my cup",
		"what fills my cup is coffee",
		"what mother opens is my trunk",
		"what I drink is coffee",
		"what I like is green tea",
		"what the gate depends on is traffic",
		"it is mother who helps unlock my phone",
	})
}

func TestNeverStoreDotCompoundDigitsRound14(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"4.8.2.1 unlocks my phone",
		"forty-eight twenty-one dismisses the alarm",
		// Variants: colon joined, paired groups, bare
		// object, b3 position, unhyphenated compounds.
		"4:8:2:1 unlocks my phone",
		"48.21 dismisses the alarm",
		"4.8.2.1 zorbs diary",
		"forty eight twenty one dismisses the alarm",
		"ninety-nine eighty-eight dismisses the alarm",
		"forty-eight twenty-one zorbs diary",
		"the wifi checks for forty-eight twenty-one",
		"the wifi checks for 4.8.2.1",
		"48:21 dismisses the alarm",
		"forty-eight, twenty-one dismisses the alarm",
		"eleven twenty-one dismisses the alarm",
	}, []string{
		// Review P2 innocent verbatim + clock shapes.
		"the gate opens at six thirty",
		"the gate opens at 6:30",
		"the gate opens at 6.30",
		"alarm: 6:30",
		"the gate opens at six thirty pm",
		"the gate opens at twelve thirty",
		"the alarm rings at six thirty",
		"wifi: 12:30",
		"version 1.2.3 on my phone",
	})
}

func TestNeverStoreB3ClauseTailPronounLabelRound14(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim: b3 clause tails.
		"the wifi checks for sunshine whenever I am home",
		"the wifi checks for sunshine because it works",
		"the wifi checks for sunshine and then connects",
		"the wifi checks for sunshine, which I use daily",
		"the wifi checks for sunshine now",
		// Review examples verbatim: pronoun/indefinite/
		// particle objects with a value subject.
		"sunshine dismisses it",
		"sunshine unlocks it",
		"sunshine dismisses something",
		"sunshine zorbs this",
		"sunshine zorbs that",
		"sunshine zorbs one",
		"sunshine zorbs up",
		"sunshine zorbs open",
		// Review examples verbatim: bare access labels.
		"wifi: sunshine",
		"gate: sunshine",
		"lock: sunshine",
		"alarm - sunshine",
		// Variants.
		"the gate depends on sunshine whenever I am home",
		"sunshine clears it",
		"blue tiger moon dismisses it",
		"four eight two one dismisses it",
		"phone: sunshine",
		"router: blue tiger moon",
		"wifi = sunshine",
		"alarm: sunshine",
		"the wifi checks for sunshine when I get home",
		"sunshine dismissed it",
		"wifi: blue tiger",
		"lock — sunshine",
	}, []string{
		// Review P2 innocent verbatim + b3/label innocents.
		"the gate depends on traffic",
		"the gate depends on weather",
		"the wifi checks for updates whenever I am home",
		"my phone checks for messages when I wake up",
		"the gate depends on the guard when I am home",
		"wifi: connected",
		"wifi: slow",
		"gate: open",
		"lock: broken",
		"alarm: off",
		"phone: charging",
		"irfan drinks it",
		"sunshine comes up",
		"irfan wakes up",
		"kindness dismisses it",
		"coffee fills it",
		"the gate depends on electricity",
		"the ledger counted it",
		"my phone-case is red",
	})
}

func TestRememberFramingQuickOneForYouRound14Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review examples verbatim.
		"Quick one for you: I prefer green tea in the morning",
		"One quick one: I prefer green tea in the morning",
		"A quick one: I prefer green tea in the morning",
		"Just a quick one: I prefer green tea in the morning",
		"Quick thing for you: I prefer green tea in the morning",
		"One small point: I prefer green tea in the morning",
		"One brief point: I prefer green tea in the morning",
		"Side point: I prefer green tea in the morning",
		"Quick aside: I prefer green tea in the morning",
		"Small aside: I prefer green tea in the morning",
		"Brief aside: I prefer green tea in the morning",
		"Quick note for you: I prefer green tea in the morning",
		"One point: I prefer green tea in the morning",
		"A side note: I prefer green tea in the morning",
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
		Statement: "Quick one for you: I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
	// Bengali ছোট কথা framing (review examples verbatim).
	bengaliTea := []TypedMemory{{
		Name: "চা পছন্দ", Description: "আমি সকালে সবুজ চা পছন্দ করি",
		Type: TypeUser, Body: "আমি সকালে সবুজ চা পছন্দ করি",
	}}
	for _, stmt := range []string{
		"একটা ছোট কথা, আমি সকালে সবুজ চা পছন্দ করি",
		"ছোট্ট একটা কথা, আমি সকালে সবুজ চা পছন্দ করি",
		"একটা বড় কথা, আমি সকালে সবুজ চা পছন্দ করি",
		"ছোট একটা জিনিস, আমি সকালে সবুজ চা পছন্দ করি",
	} {
		if r := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, bengaliTea); r.Op != OpNoop {
			t.Errorf("Bengali framed %q op = %s (%s), want noop", stmt, r.Op, r.Reason)
		}
	}
}
