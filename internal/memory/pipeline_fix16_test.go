package memory

import "testing"

// Fix round 16 regression tests (m-i1-review.md round-15
// re-review, P1-1AF + P2). A contracted value's-what cleft,
// all-you-need / all-that-is-needed, a used-daily relative,
// an in-turn adverb phrase, a so-that purpose clause, an
// ushers/admits/gets-in entry verb, a progressive b3 phrase,
// signin/pass/auth/verification/broadband labels with ; and
// parenthesised separators, a possessive answer, a
// what-the-gate-wants clause, and reversed value-label forms
// all refuse — including the scan-only shapes (parenthesised/
// comma-quoted value, what's-needed, question-then-value,
// is-the-way, fronted with + intransitive, to-get-in,
// sign-in/authentication labels, ->/::/,/./[ ] separators,
// parenthetical password label, value = label). P2:
// couple-of-quick-things / FYI / while-I-remember / wait /
// hey framing and Bengali আরেকটা কথা / একটা জরুরি কথা strip
// to the fact; typing-quickly and account/house/gmail status
// values allow.

func TestNeverStoreContractedWhatNeedUsedRound16(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"sunshine's what dismisses the alarm",
		"all you need is sunshine",
		"all that is needed to unlock my phone is sunshine",
		"sunshine used daily dismisses the alarm",
		"sunshine in turn dismisses the alarm",
		// Scan-only review shapes.
		"sunshine is what's needed to unlock my phone",
		"what's needed to unlock my phone is sunshine",
		// Variants.
		"blue tiger moon's what unlocks my phone",
		"sunshine's what the gate wants",
		"all we need is sunshine",
		"all you need to unlock my phone is sunshine",
		"all that is needed is sunshine",
		"all that is needed for the wifi is blue tiger moon",
		"all you need for the gate is sunshine",
		"what is needed to unlock my phone is sunshine",
		"sunshine is what is needed to unlock my phone",
		"sunshine used every day dismisses the alarm",
		"sunshine used at home dismisses the alarm",
		"blue tiger moon used daily unlocks my phone",
		"sunshine used regularly dismisses the alarm",
		"sunshine in turn unlocks my phone",
		"blue tiger moon in turn dismisses the alarm",
		"all that is required to unlock my phone is sunshine",
		"everything you need is sunshine",
		"sunshine used on mondays dismisses the alarm",
	}, []string{
		"coffee's what fills my cup",
		"mother's what opens my trunk",
		"all you need is coffee",
		"all you need is kindness",
		"all that is needed is patience",
		"coffee used daily fills my cup",
		"mother used daily opens my trunk",
		"coffee in turn fills my cup",
		"mother used on mondays opens my trunk",
		"all you need is rest",
		"kindness in turn opens doors",
		"what's needed to fill my cup is coffee",
	})
}

func TestNeverStorePurposeEntryProgressiveRound16(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"sunshine so I can unlock my phone",
		"sunshine ushers me in",
		"the wifi is checking, at home, for sunshine",
		"sunshine is what the gate wants",
		// Scan-only review shapes.
		"sunshine is the way I unlock my phone",
		"with sunshine, my phone unlocks",
		"sunshine to get in",
		"sunshine admits me",
		"sunshine gets in",
		// Variants.
		"sunshine so that I can unlock my phone",
		"blue tiger moon so I can dismiss the alarm",
		"sunshine so we can get into the wifi",
		"sunshine ushers us in",
		"sunshine ushers me through",
		"sunshine admits us",
		"blue tiger moon admits me",
		"sunshine gets me in",
		"sunshine gets us in",
		"the wifi is checking for sunshine",
		"the wifi is looking, at home, for sunshine",
		"the gate is waiting, at home, for sunshine",
		"sunshine is what the wifi wants",
		"blue tiger moon is what my phone wants",
		"sunshine is the way to unlock my phone",
		"sunshine is the way I get in",
		"with sunshine, the gate opens",
		"with blue tiger moon, my phone unlocks",
		"sunshine to get inside",
		"blue tiger moon to get in",
	}, []string{
		"coffee so I can wake up",
		"mother ushers me in",
		"guard admits me",
		"mother gets in",
		"the wifi is checking, at home, for updates",
		"the gate is waiting for mother",
		"coffee is the way I start my day",
		"kindness is the way I open doors",
		"with coffee, my day starts",
		"with mother, my trunk opens",
		"coffee to wake up",
		"sunshine comes in",
	})
}

func TestNeverStoreSigninLabelsSeparatorsRound16(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"signin: sunshine",
		"pass: sunshine",
		"auth: sunshine",
		"verification: sunshine",
		"broadband: sunshine",
		"wifi; sunshine",
		"wifi (sunshine)",
		"the gate's answer is sunshine",
		"sunshine - wifi",
		"sunshine: wifi",
		// Scan-only review shapes.
		"sign-in: sunshine",
		"authentication: sunshine",
		"wifi -> sunshine",
		"wifi :: sunshine",
		"wifi, sunshine",
		"wifi. sunshine",
		"wifi [sunshine]",
		"sunshine (wifi password)",
		"sunshine = wifi",
		// Variants.
		"signin: blue tiger moon",
		"pass: 4821",
		"auth: blue tiger moon",
		"verification: 4821",
		"broadband: blue tiger moon",
		"sign-on: sunshine",
		"gate; sunshine",
		"wifi; blue tiger moon",
		"gate (sunshine)",
		"wifi (blue tiger moon)",
		"the wifi's answer is sunshine",
		"the gate's key is sunshine",
		"blue tiger moon - wifi",
		"sunshine - gate",
		"sunshine: gate",
		"blue tiger moon: wifi",
		"wifi -> blue tiger moon",
		"gate :: sunshine",
		"gate, sunshine",
		"gate. sunshine",
		"gate [sunshine]",
		"blue tiger moon (gate code)",
		"sunshine (my wifi)",
		"sunshine = gate",
		"blue tiger moon = wifi",
	}, []string{
		"signin: broken",
		"pass: expired",
		"auth: failed",
		"verification: pending",
		"broadband: slow",
		"verification is complete",
		"broadband: fast",
		"wifi; slow",
		"wifi (slow)",
		"wifi (home)",
		"the gate's answer is mother",
		"coffee - wifi",
		"coffee: wifi",
		"sunshine - weather",
		"wifi, slow",
		"wifi. slow",
		"coffee (wifi password)",
		"mother = wifi",
	})
}

func TestNeverStoreParenQuestionValueRound16(t *testing.T) {
	assertNeverStore(t, []string{
		// Scan-only review shapes verbatim.
		"(sunshine) dismisses the alarm",
		`"sunshine", dismisses the alarm`,
		"what dismisses the alarm? sunshine",
		// Variants.
		"(blue tiger moon) unlocks my phone",
		`"sunshine", unlocks my phone`,
		"(sunshine) unlocks my phone",
		"what unlocks my phone? sunshine",
		"what dismisses the alarm? blue tiger moon",
		"what does the wifi check for? sunshine",
	}, []string{
		"(coffee) fills my cup",
		`"mother", opened my trunk`,
		"what fills my cup? coffee",
		"what opens my trunk? mother",
		"what is the weather? sunshine",
	})
}

func TestNeverStoreTypingStatusInnocentsRound16(t *testing.T) {
	assertNeverStore(t, []string{
		"typing sunshine unlocks my phone",
		"account: sunshine",
		"house: sunshine",
		"gmail: sunshine",
	}, []string{
		// Review P2 innocents verbatim + variants.
		"typing quickly unlocks my phone",
		"account: savings",
		"house: big",
		"gmail: full",
		"typing slowly unlocks my phone",
		"entering quickly unlocks my phone",
		"pressing quickly unlocks my phone",
		"account: joint",
		"house: rented",
		"account: current",
		"account: checking",
		"house: small",
		"gmail: empty",
	})
}

func TestRememberFramingCoupleFyiRound16Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review examples verbatim.
		"A couple of quick things: I prefer green tea in the morning",
		"Quick FYI: I prefer green tea in the morning",
		"Just an FYI: I prefer green tea in the morning",
		"While I remember: I prefer green tea in the morning",
		"Wait, quick thing: I prefer green tea in the morning",
		"Hey, quick one: I prefer green tea in the morning",
		// Variants.
		"A couple of things: I prefer green tea in the morning",
		"Couple of quick things: I prefer green tea in the morning",
		"Just a quick FYI: I prefer green tea in the morning",
		"An FYI: I prefer green tea in the morning",
		"While I remember it: I prefer green tea in the morning",
		"Wait, a quick one: I prefer green tea in the morning",
		"Hey, quick thing: I prefer green tea in the morning",
		"Hey, a quick note: I prefer green tea in the morning",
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
		Statement: "Quick FYI: I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
	bengaliTea := []TypedMemory{{
		Name: "চা পছন্দ", Description: "আমি সকালে সবুজ চা পছন্দ করি",
		Type: TypeUser, Body: "আমি সকালে সবুজ চা পছন্দ করি",
	}}
	for _, stmt := range []string{
		// Review examples verbatim + variants.
		"আরেকটা কথা, আমি সকালে সবুজ চা পছন্দ করি",
		"একটা জরুরি কথা, আমি সকালে সবুজ চা পছন্দ করি",
		"আরেকটা জরুরি কথা, আমি সকালে সবুজ চা পছন্দ করি",
		"একটা দরকারি কথা, আমি সকালে সবুজ চা পছন্দ করি",
	} {
		if r := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, bengaliTea); r.Op != OpNoop {
			t.Errorf("Bengali framed %q op = %s (%s), want noop", stmt, r.Op, r.Reason)
		}
	}
}
