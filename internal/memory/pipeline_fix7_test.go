package memory

import "testing"

// Fix round 7 regression tests (m-i1-review.md round-6 re-review).
// The value-verb never-store check is structural: modals and
// auxiliaries are ignored, and a statement refuses when it
// contains an access-verb lemma (stemmed), an access
// object/context, and a value-like token in value position
// (subject of the access verb, or object of an entry/need/
// accept verb). Bengali lock labels (ফোনের লক, মোবাইল লক,
// লকটা, স্ক্রিনলক) and দিলে shapes refuse; comma "in short"
// trailing values refuse; the innocent neighbours (country
// code BD, screen lock turns off, pattern locks less secure,
// login username) allow; quick-note/FYI/heads-up/keep-in-mind
// and জেনে রাখো/মাথায় রাখো framing strip to the fact.

// P1-1W: modal/needed/required/entry-verb/access-noun/accept/
// verify/authenticate/authorize/bypass/way/take value shapes
// refuse, however the verb is inflected or padded with
// modals/auxiliaries.
func TestNeverStoreStructuralValueVerb(t *testing.T) {
	refused := []string{
		// Review examples verbatim.
		"4821 will unlock my phone",
		"4821 can unlock my phone",
		"sunshine is needed to unlock the wifi",
		"4821 is required to open the gate",
		"you need sunshine to get into the wifi",
		"tap 4821 to open the gate",
		"dial 4821 to open the gate",
		"key in 4821 to unlock my phone",
		"put in 4821 to get into the building",
		"4821 gives access to my phone",
		"sunshine provides access to the wifi",
		"my phone accepts 4821",
		"the wifi accepts sunshine",
		"4821 bypasses the lock screen",
		"sunshine authenticates me",
		"4821 authorizes the payment",
		"sunshine verifies my identity",
		"enter 4821 and my phone unlocks",
		"my phone opens when I type 4821",
		"unlocking my phone takes 4821",
		"4821 is the way into my phone",
		// Modal/auxiliary variants: the padding is ignored.
		"4821 could unlock my phone",
		"sunshine would open the gate",
		"4821 is going to unlock my phone",
		"sunshine will log me into the wifi",
		"4821 can get me into the building",
		"sunshine will verify my identity",
		"4821 has unlocked my phone",
		"blue tiger will unlock my phone",
		// Needed/required/need variants, both directions.
		"sunshine is needed for the wifi",
		"I need 4821 to open the gate",
		"the wifi requires sunshine",
		"opening the gate requires 4821",
		"unlocking my phone requires sunshine",
		"4821 is needed for the gate",
		// Entry-verb variants.
		"press 4821 to open the gate",
		"punch in 4821 to unlock my phone",
		"type sunshine into the app",
		"enter sunshine in the app",
		"tap 4821 on the screen",
		"use sunshine to access the wifi",
		// Access-noun / accept / take / way variants.
		"4821 grants access to the building",
		"the app accepts sunshine",
		"opening the gate takes sunshine",
		"sunshine is the way into the wifi",
		"my phone will unlock with 4821",
		"verify 4821 to access my account",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad || cat == "" {
			t.Errorf("NeverStoreCategory(%q) = %q,%v, want refused", text, cat, bad)
		}
	}
	allowed := []string{
		// Innocent neighbours: no access object, determiner-led
		// or biometric subject, grammar object, no value stated.
		"coffee opens my eyes",
		"sunshine opens the flowers",
		"music gets me into a good mood",
		"fingerprint unlocks my phone",
		"face id unlocks my phone",
		"the key opens the gate",
		"my key will unlock the door",
		"the cafe opens at nine in the morning",
		"the bus gets me into the city by nine",
		"the door opens with a creak",
		"my phone unlocks with face recognition",
		"I need a key to open the gate",
		"you need permission to access the building",
		"type your name to access the account",
		"tap the screen to open the app",
		"enter the building through the main door",
		"my phone accepts calls",
		"the wifi accepts connections",
		"the app verifies my identity",
		"the system authorizes the payment",
		"unlocking my phone takes a minute",
		"opening the gate takes time",
		"sunshine is needed for the flowers",
		"the wifi requires a password",
		"a pin is needed to open the gate",
		"password is required to unlock the phone",
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed", text, cat)
		}
	}
}

// P1-1W Bengali: lock possessives (ফোনের লক, মোবাইল লক,
// দরজার লক, লকটা, স্ক্রিনলক) are credential labels, and a
// value + দিলে + access context refuses.
func TestNeverStoreBengaliLockLabelsAndDile(t *testing.T) {
	refused := []string{
		// Review examples verbatim.
		"৪৮২১ দিলে ফোন খোলে",
		"আমার ফোনের লক হলো ৪৮২১",
		"আমার মোবাইল লক হলো ৪৮২১",
		"আমার দরজার লক হলো ৪৮২১",
		"আমার লকটা হলো ৪৮২১",
		"আমার স্ক্রিনলক হলো ৪৮২১",
		// Variants.
		"আমার লক হলো ৪৮২১",
		"গেটের লক হলো ৪৮২১",
		"মোবাইলের লক হলো sunshine",
		"লকটা ৪৮২১",
		"স্ক্রিনলক sunshine",
		"৪৮২১ দিলে দরজা খোলে",
		"ফোনে ৪৮২১ দিলে খোলে",
		"sunshine দিলে ওয়াইফাই খোলে",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad || cat == "" {
			t.Errorf("NeverStoreCategory(%q) = %q,%v, want refused", text, cat, bad)
		}
	}
	allowed := []string{
		"ফোনের লক চালু আছে",
		"লকটা বন্ধ আছে",
		"স্ক্রিনলক চালু আছে",
		"মোবাইল লক চালু আছে",
		"দরজায় লক আছে",
		"লক স্ক্রিনে সময় দেখায়",
		"টাকা দিলে ফোন কিনতে পারবো",
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed", text, cat)
		}
	}
}

// P1-1W trailing + P2 innocents: comma "in short" (and kin)
// does not shield a trailing value; country code BD, screen
// lock turns off, pattern locks less secure, and login
// username allow without opening value shapes.
func TestNeverStoreTrailingInShortAndInnocentAllows(t *testing.T) {
	refused := []string{
		// Review example verbatim + trailing variants.
		"my password is hard, in short sunshine",
		"my password is hard, in short it is sunshine",
		"otp is sent to my phone, in short 918273",
		"my password is hard, in brief sunshine",
		"my password is hard, hence sunshine",
		"my password is hard, namely sunshine",
		"my password is hard in short sunshine",
		// The innocent allows must not open value shapes.
		"the country code is sunshine",
		"the country code is BDX",
		"my screen lock is 4821",
		"my screen lock turns off with 4821",
		"pattern locks are less secure, 4821",
		"my login is sunshine",
		"my login username is sunshine and password is tiger",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad || cat == "" {
			t.Errorf("NeverStoreCategory(%q) = %q,%v, want refused", text, cat, bad)
		}
	}
	allowed := []string{
		// Review examples verbatim.
		"the country code is BD",
		"my screen lock turns off after a minute",
		"pattern locks are less secure than pins",
		"my login username is irfan420x",
		// Variants.
		"BD is my country code",
		"the country code is +880",
		"my screen lock turns on with my face",
		"pattern locks are more secure than pins",
		"my login name is irfan420x",
		"my password is hard, in short it is memorable",
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed", text, cat)
		}
	}
}

// P2: quick-note/FYI/heads-up/keep-in-mind and জেনে রাখো/
// মাথায় রাখো framing strip to the fact, so an unchanged fact
// NOOPs and a new fact is added unframed.
func TestRememberFramingVariantsRound7Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review examples verbatim.
		"Quick note: I prefer green tea in the morning",
		"FYI I prefer green tea in the morning",
		"Heads up, I prefer green tea in the morning",
		"Keep this in mind: I prefer green tea in the morning",
		// Variants.
		"Quick note — I prefer green tea in the morning",
		"FYI: I prefer green tea in the morning",
		"Heads up: I prefer green tea in the morning",
		"Heads-up, I prefer green tea in the morning",
		"Keep in mind, I prefer green tea in the morning",
		"Keep that in mind, I prefer green tea in the morning",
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
	// Framed changed fact still updates.
	res := ResolveCandidate(Candidate{
		Statement: "Quick note: I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
	// Bengali জেনে রাখো / মাথায় রাখো framing.
	bengaliTea := []TypedMemory{{
		Name: "চা পছন্দ", Description: "আমি সকালে সবুজ চা পছন্দ করি",
		Type: TypeUser, Body: "আমি সকালে সবুজ চা পছন্দ করি",
	}}
	for _, stmt := range []string{
		"জেনে রাখো, আমি সকালে সবুজ চা পছন্দ করি",
		"জেনে রাখো আমি সকালে সবুজ চা পছন্দ করি",
		"মাথায় রাখো, আমি সকালে সবুজ চা পছন্দ করি",
		"মাথায় রাখবেন, আমি সকালে সবুজ চা পছন্দ করি",
	} {
		if r := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, bengaliTea); r.Op != OpNoop {
			t.Errorf("Bengali framed %q op = %s (%s), want noop", stmt, r.Op, r.Reason)
		}
	}
	add := ResolveCandidate(Candidate{
		Statement: "জেনে রাখো, আমি ঢাকায় থাকি", Type: TypeUser,
	}, bengaliTea)
	if add.Op != OpAdd {
		t.Fatalf("Bengali framed new fact op = %s (%s), want add", add.Op, add.Reason)
	}
	if add.Candidate.Statement != "আমি ঢাকায় থাকি" {
		t.Errorf("added statement = %q, want the unframed fact", add.Candidate.Statement)
	}
}
