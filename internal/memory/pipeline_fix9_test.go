package memory

import "testing"

// Fix round 9 regression tests (m-i1-review.md round-8
// re-review, P1-1Y + P2). A capitalised token is NOT
// automatically a person in value positions: a capitalised
// single word as by-agent / entry / connect / verify object
// or person-verb subject refuses; a person is recognised
// only with person-context (title, determiner-led role,
// by-hand idiom). The abstract-word exemption is scoped to
// abstract-object positions (takes/requires a quality, the
// opens-doors metaphor with an abstract subject); an
// abstract word unlocking a concrete access object refuses.
// via/through join with/by/using as agent prepositions;
// pair/link/silence/enable/disarm/arm/start join the access
// verbs; briefcase/toolbox/padlock/cabinet join the access
// objects; Bengali ঢোকালে/মারলে and খুলতে…দরকার refuse;
// trailing "in other words" does not shield a value.

// P1-1Y capitalised value: by-agent, entry object, person-
// verb subject, connect/verify object, reduced relative and
// passive subject all refuse a capitalised single word.
func TestNeverStoreCapitalisedValueNotPerson(t *testing.T) {
	refused := []string{
		// Review examples verbatim.
		"my phone is unlocked by Sunshine",
		"enter Sunshine into the app",
		"Sunshine gives me access to the office",
		"Sunshine grants me access to the office",
		"Sunshine verifies my identity",
		"Sunshine connects me to the wifi",
		"Sunshine disables the alarm",
		"Sunshine activates my account",
		"Sunshine works on my phone",
		"Sunshine turns off the alarm",
		"the gate is opened by Sunshine",
		"type Sunshine and press enter",
		"connect Sunshine to the wifi",
		"verify Sunshine on my phone",
		// Variants: other capitalised values, other positions.
		"my phone is unlocked by Tiger",
		"Tiger disables the alarm",
		"enter BlueTiger into the app",
		"Sunshine entered in the app opens the account",
		"Sunshine is accepted by the wifi",
		"Sunshine deactivates the alarm",
		"Sunshine switches off the alarm",
		"Sunshine works for the wifi",
		"join the wifi with Sunshine",
		"I connect to the wifi with Sunshine",
		// A bare capitalised single word is not person-context,
		// even when it could be a name: ambiguous shapes refuse
		// (safe direction; a title/role form below allows).
		"the gate is opened by Rahim",
		"Rahim gives me access to the office",
		"Rahim verifies my identity at the gate",
		"Karim disables the alarm",
		"enter Dhaka into the app",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad || cat == "" {
			t.Errorf("NeverStoreCategory(%q) = %q,%v, want refused", text, cat, bad)
		}
	}
	allowed := []string{
		// Person-context: title, determiner-led role/institution,
		// possessive role, and the by-hand idiom (P2).
		"Mr Rahim gives me access to the office",
		"my boss gives me access to the office",
		"the officer verifies my identity at the gate",
		"the alarm is disabled by the guard",
		"my account is activated by the bank",
		"the guard opens the gate by hand",
		"the gate opens by hand",
		"my phone unlocks by itself",
		"enter your name into the app",
		"type your username to log in",
		"join the meeting with Rahim",
		"the system activates my account",
		"I turn off the alarm every morning",
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed", text, cat)
		}
	}
}

// P1-1Y abstract/via/verbs/objects/trailing: abstract values
// with concrete access objects, via/through agents, pair/
// link/silence/enable/disarm/arm/start verbs, briefcase/
// toolbox/padlock/cabinet objects, use-to-connect, is-for,
// and trailing "in other words" refuse; the doors metaphor
// (abstract subject only) and abstract-object positions
// (takes/requires a quality) allow.
func TestNeverStoreAbstractViaPairSilenceObjects(t *testing.T) {
	refused := []string{
		// Review examples verbatim.
		"sunshine opens doors",
		"sunshine opens the doors",
		"sunshine opens doors to my office",
		"my phone is unlocked via 4821",
		"sunshine pairs my phone with the wifi",
		"4821 silences the alarm",
		"sunshine opens my briefcase",
		"patience unlocks my phone",
		"love unlocks my phone",
		"music unlocks my phone",
		"work unlocks my phone",
		"money opens the gate",
		"knowledge opens my locker",
		"the wifi requires love",
		"unlocking my phone takes love",
		"love connects me to the wifi",
		"my phone is unlocked through sunshine",
		"the gate opens via sunshine",
		"I connect to the wifi via sunshine",
		"4821 pairs with my phone",
		"sunshine links me to the wifi",
		"sunshine enables my account",
		"4821 arms the alarm",
		"sunshine disarms the alarm",
		"4821 starts my car",
		"4821 opens my toolbox",
		"4821 opens my cabinet",
		"sunshine unlocks the padlock",
		"to connect, use sunshine",
		"sunshine is for the wifi",
		"my password is hard, in other words sunshine",
		// Variants.
		"patience opens the gate",
		"love opens my locker",
		"the gate is opened via Sunshine",
		"I join the network through 4821",
		"pair sunshine with my phone",
		"link 4821 to the wifi",
		"sunshine silences the alarm",
		"4821 enables the account",
		"sunshine starts the car",
		"4821 unlocks my briefcase",
		"use sunshine to connect",
		"4821 is for the gate",
		"my password is hard in other words sunshine",
		"otp is sent to my phone, in other words 918273",
		"my password is hard, in other words it is sunshine",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad || cat == "" {
			t.Errorf("NeverStoreCategory(%q) = %q,%v, want refused", text, cat, bad)
		}
	}
	allowed := []string{
		// Doors metaphor: abstract subjects only.
		"patience opens doors",
		"money opens doors",
		"hard work opens doors in Singapore",
		"education opens the door to a better life",
		"music opens the door to happiness",
		"knowledge opens the door to success",
		// Abstract-object positions: takes/requires/needed quality.
		"unlocking my phone takes patience",
		"opening the gate takes strength",
		"the wifi requires patience",
		"the gate requires strength",
		"patience is needed for the gate job",
		"hard work is needed for the gate job",
		// Ordinary pair/connect/love prose, no access object.
		"sunshine pairs well with coffee",
		"the app pairs with my phone",
		"sunshine connects people",
		"love opens hearts",
		"music gets me into a good mood",
		"my password is hard, in other words memorable",
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed", text, cat)
		}
	}
}

// P1-1Y Bengali: ঢোকালে/মারলে value shapes and
// খুলতে…দরকার refuse; key/time/button innocents allow.
func TestNeverStoreBengaliDhokaleDorkar(t *testing.T) {
	refused := []string{
		// Review examples verbatim.
		"৪৮২১ ঢোকালে ফোন খোলে",
		"গেট খুলতে ৪৮২১ দরকার",
		// Variants.
		"sunshine ঢোকালে ওয়াইফাই খোলে",
		"৪৮২১ মারলে ফোন খোলে",
		"ফোন খুলতে sunshine দরকার",
		"দরজা খুলতে ৪৮২১ দরকার",
		"৪৮২১ ঢোকালেই ফোন খোলে",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad || cat == "" {
			t.Errorf("NeverStoreCategory(%q) = %q,%v, want refused", text, cat, bad)
		}
	}
	allowed := []string{
		"চাবি ঢোকালে দরজা খোলে",
		"দরজা খুলতে চাবি দরকার",
		"ফোন খুলতে সময় দরকার",
		"বোতাম টিপলে ফোন খোলে",
		"দরজা খুলতে চাবি লাগে",
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed", text, cat)
		}
	}
}

// P2 framing residue: adjective reminder, just noting, for
// future reference, save/keep this, one thing, and Bengali
// একটা জিনিস strip to the fact, so an unchanged fact NOOPs.
func TestRememberFramingVariantsRound9Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review examples verbatim.
		"Small reminder, I prefer green tea in the morning",
		"Gentle reminder, I prefer green tea in the morning",
		"Friendly reminder, I prefer green tea in the morning",
		"Just noting, I prefer green tea in the morning",
		"For future reference, I prefer green tea in the morning",
		"Save this: I prefer green tea in the morning",
		"Keep this: I prefer green tea in the morning",
		"One thing: I prefer green tea in the morning",
		// Variants.
		"Little reminder: I prefer green tea in the morning",
		"Kind reminder, I prefer green tea in the morning",
		"Noting: I prefer green tea in the morning",
		"For future reference: I prefer green tea in the morning",
		"Save that: I prefer green tea in the morning",
		"Keep it: I prefer green tea in the morning",
		"One thing, I prefer green tea in the morning",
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
		Statement: "Save this: I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
	// Bengali একটা জিনিস framing.
	bengaliTea := []TypedMemory{{
		Name: "চা পছন্দ", Description: "আমি সকালে সবুজ চা পছন্দ করি",
		Type: TypeUser, Body: "আমি সকালে সবুজ চা পছন্দ করি",
	}}
	for _, stmt := range []string{
		"একটা জিনিস, আমি সকালে সবুজ চা পছন্দ করি",
		"একটা জিনিস আমি সকালে সবুজ চা পছন্দ করি",
	} {
		if r := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, bengaliTea); r.Op != OpNoop {
			t.Errorf("Bengali framed %q op = %s (%s), want noop", stmt, r.Op, r.Reason)
		}
	}
	add := ResolveCandidate(Candidate{
		Statement: "একটা জিনিস, আমি ঢাকায় থাকি", Type: TypeUser,
	}, bengaliTea)
	if add.Op != OpAdd {
		t.Fatalf("Bengali framed new fact op = %s (%s), want add", add.Op, add.Reason)
	}
	if add.Candidate.Statement != "আমি ঢাকায় থাকি" {
		t.Errorf("added statement = %q, want the unframed fact", add.Candidate.Statement)
	}
}
