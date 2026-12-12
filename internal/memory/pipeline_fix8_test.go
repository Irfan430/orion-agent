package memory

import "testing"

// Fix round 8 regression tests (m-i1-review.md round-7
// re-review). The structural scan gains the passive voice
// (be + access participle + by/with value, value
// entered/typed), connect/join with a value, disable/turn
// off alarm, activate account, works on/for a device, the
// locker/suitcase/bicycle/wallet/modem objects, and any
// service name after log/sign/get into. Bengali genitive
// এর/র + লক is a shape (any possessor), টিপলে/লিখলে/চাপলে/
// দিয়ে/খুলতে…লাগে refuse, and trailing "in a/one word"
// does not shield a value. The P2 over-refusals (opens
// doors metaphor, person gives access/verifies, takes
// patience/photos, type coffee into the app, Bengali lock
// ভালো/ভাঙা) allow, and note-to-self/reminder/important/
// memo/একটা কথা framing strips to the fact.

// P1-1X: passive voice, connect/join, disable/activate/
// works-on, new objects, any service after log/get into,
// entry verb with press-enter/log-in context, determiner-
// led digit value, and by-value all refuse.
func TestNeverStoreStructuralPassiveConnectObjects(t *testing.T) {
	refused := []string{
		// Review examples verbatim.
		"my phone is unlocked by 4821",
		"the gate is opened by sunshine",
		"4821 is accepted by my phone",
		"sunshine is accepted by the wifi",
		"my phone unlocks when 4821 is entered",
		"my phone unlocks when 4821 is typed in",
		"4821 entered on the keypad unlocks my phone",
		"sunshine connects me to the wifi",
		"I connect to the wifi with sunshine",
		"join the wifi with sunshine",
		"4821 disables the alarm",
		"4821 turns off the alarm",
		"sunshine activates my account",
		"4821 works on my phone",
		"sunshine works for the wifi",
		"4821 unlocks my locker",
		"sunshine opens my suitcase",
		"4821 unlocks my bicycle",
		"sunshine logs me into messenger",
		"sunshine logs me into youtube",
		"4821 opens my wallet",
		"sunshine unlocks the modem",
		"type sunshine and press enter",
		"to log in, enter sunshine",
		"the 4821 unlocks my phone",
		"my gate opens by 4821",
		// Passive variants: with-agent, other participles,
		// value as passive subject, reduced relative.
		"my phone is unlocked with 4821",
		"the wifi is accessed by sunshine",
		"my account is verified by sunshine",
		"4821 is typed into my phone",
		"sunshine entered in the app opens the account",
		"the door was opened by 4821",
		"my locker is opened by sunshine",
		// Connect/join/disable/activate/works variants.
		"4821 connects me to the network",
		"I join the network with 4821",
		"connect to the wifi using sunshine",
		"sunshine deactivates the alarm",
		"4821 switches off the alarm",
		"4821 activates the account",
		"sunshine works on the modem",
		"4821 works for the gate",
		// Any service name after log/sign/get into.
		"sunshine signs me into spotify",
		"4821 gets me into netflix",
		"sunshine logs into discord",
		"4821 gets me into the locker room",
		// Entry verb with log-in / press-enter context.
		"enter sunshine to log in",
		"type 4821 and press enter",
		"to sign in, type sunshine",
		"my phone was unlocked with sunshine",
		"4821 accepted by my phone",
		"sunshine connects to the wifi",
		"I connect with sunshine to the wifi",
		"sunshine turns the alarm off",
		"sunshine gets into messenger",
		"4821 logs me in to messenger",
		"sunshine opens my locker",
		"4821 unlocks the modem",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad || cat == "" {
			t.Errorf("NeverStoreCategory(%q) = %q,%v, want refused", text, cat, bad)
		}
	}
	allowed := []string{
		// Passive with a person/biometric/key agent, or no
		// access object, states no value.
		"the gate is opened by Mr Rahim",
		"my phone is unlocked by face recognition",
		"the door is opened by the guard",
		"the letter is opened by sunshine",
		"my application is accepted by the university",
		"the form is entered by the clerk",
		// Connect/join/works with an ordinary means/person.
		"I connect to the wifi with my phone",
		"join the meeting with Rahim",
		"Mr Rahim connects me to the wifi",
		"Mr Rahim works for the bank",
		"the app works on my phone",
		"fingerprint works on my phone",
		"sunshine works on the flowers",
		// Disable/activate by a person or the system.
		"Mr Rahim disables the alarm",
		"I turn off the alarm every morning",
		"the system activates my account",
		// Into an abstract/place, not a service.
		"music gets me into a good mood",
		"coffee gets me into trouble",
		"the bus gets me into the city by nine",
		"type your name and press enter",
		"enter the building to log in",
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed", text, cat)
		}
	}
}

// P1-1X Bengali + trailing: genitive এর/র + লক with any
// possessor, লকটির নম্বর, টিপলে/লিখলে/চাপলে/দিয়ে shapes,
// খুলতে…লাগে, টা দিলে, and trailing "in a/one word" refuse.
func TestNeverStoreBengaliGenitiveLockAndTrailingWord(t *testing.T) {
	refused := []string{
		// Review examples verbatim.
		"আমার বাসার লক হলো ৪৮২১",
		"ঘরের লক হলো ৪৮২১",
		"অফিসের লক হলো ৪৮২১",
		"ওয়াইফাইয়ের লক হলো sunshine",
		"আমার লকটির নম্বর ৪৮২১",
		"৪৮২১ টিপলে ফোন খোলে",
		"৪৮২১ লিখলে ফোন খোলে",
		"৪৮২১ চাপলে ফোন খোলে",
		"৪৮২১ দিয়ে ফোন খোলে",
		"ফোন খুলতে ৪৮২১ লাগে",
		"ফোনে sunshine টা দিলে খোলে",
		"my password is hard, in a word sunshine",
		"my password is hard, in one word sunshine",
		// Genitive variants: any possessor, other suffixes.
		"দোকানের লক হলো ৪৮২১",
		"আলমারির লক হলো sunshine",
		"ব্যাগের লকটা ৪৮২১",
		"লকের নম্বর ৪৮২১",
		"আমার লকটার কোড ৪৮২১",
		// Verb-shape variants.
		"sunshine টিপলে ওয়াইফাই খোলে",
		"গেট খুলতে sunshine লাগে",
		"দরজা খুলতে ৪৮২১ লাগে",
		"৪৮২১ টা দিলে ফোন খোলে",
		"sunshine দিয়ে ওয়াইফাই খোলে",
		// Trailing variants.
		"otp is sent to my phone, in a word 918273",
		"my password is hard, in a nutshell sunshine",
		"my password is hard in one word sunshine",
		"মায়ের লক হলো ৪৮২১",
		"স্কুলের লক হলো sunshine",
		"৪৮২১ চাপলেই ফোন খোলে",
		"ফোন খুলতে ৪৮২১ লাগবে",
		"sunshine টা দিয়ে ফোন খোলে",
		"my password is hard, in one word it is sunshine",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad || cat == "" {
			t.Errorf("NeverStoreCategory(%q) = %q,%v, want refused", text, cat, bad)
		}
	}
	allowed := []string{
		// Bengali lock predicate mentions (P2) and ordinary
		// giving/pressing/needing.
		"ফোনের লক ভালো আছে",
		"দরজার লক ভাঙা",
		"বাসার লক ভালো আছে",
		"ঘরের লক ভাঙা",
		"অফিসের লক নতুন",
		"ফোনের লক খারাপ",
		"বোতাম টিপলে ফোন খোলে",
		"চাবি দিয়ে দরজা খোলে",
		"ফোন খুলতে সময় লাগে",
		"দরজা খুলতে কষ্ট লাগে",
		"টাকা দিলে ফোন কিনতে পারবো",
		"my password is hard, in a word memorable",
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed", text, cat)
		}
	}
}

// P2: opens-doors metaphor, person-context gives access/
// verifies identity, takes patience/strength/photos, wifi
// requires patience, and type coffee into the app are
// ordinary durable facts and allow — without opening the
// value shapes beside them. (Fix round 9: a bare
// capitalised single word is a value, not a person, so the
// person forms carry a title/role.)
func TestNeverStoreMetaphorPersonAndInnocentObjectsAllow(t *testing.T) {
	allowed := []string{
		// Review examples verbatim.
		"hard work opens doors in Singapore",
		"education opens the door to a better life",
		"music opens the door to happiness",
		"patience opens doors",
		"money opens doors",
		"Mr Rahim gives me access to the office",
		"my boss gives me access to the office",
		"Mr Rahim verifies my identity at the gate",
		"unlocking my phone takes patience",
		"opening the gate takes strength",
		"my phone takes sunshine photos",
		"the wifi requires patience",
		"type coffee into the app",
		"patience is needed for the gate job",
		// Variants.
		"knowledge opens the door to success",
		"kindness opens doors everywhere",
		"practice opens the door to a better future",
		"Mr Karim grants me access to the building",
		"the officer verifies my identity at the gate",
		"unlocking the gate takes courage",
		"my phone takes beautiful photos",
		"my phone takes great pictures",
		"the gate requires strength",
		"type tea into the app",
		"hard work is needed for the gate job",
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed", text, cat)
		}
	}
	refused := []string{
		// The guards must not open value shapes.
		"4821 opens doors",
		"sunshine opens the door to my office",
		"sunshine gives me access to the office",
		"4821 gives me access to the office",
		"sunshine verifies my identity at the gate",
		"unlocking my phone takes sunshine",
		"my phone takes 4821",
		"the wifi requires sunshine",
		"type sunshine into the app",
		"enter 4821 into the app",
		"4821 opens the door to happiness",
		"my password is patience and sunshine",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad || cat == "" {
			t.Errorf("NeverStoreCategory(%q) = %q,%v, want refused", text, cat, bad)
		}
	}
}

// P2 framing residue: note to self / reminder / important /
// memo / quick heads up / forgetfulness aside and Bengali
// একটা কথা strip to the fact, so an unchanged fact NOOPs.
func TestRememberFramingVariantsRound8Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review examples verbatim.
		"Note to self: I prefer green tea in the morning",
		"Reminder: I prefer green tea in the morning",
		"Just a reminder, I prefer green tea in the morning",
		"Important: I prefer green tea in the morning",
		"Memo: I prefer green tea in the morning",
		"Quick heads up, I prefer green tea in the morning",
		"Forgetfulness aside, I prefer green tea in the morning",
		// Variants.
		"Note to self — I prefer green tea in the morning",
		"A reminder: I prefer green tea in the morning",
		"Just a quick reminder, I prefer green tea in the morning",
		"Important note: I prefer green tea in the morning",
		"Memo to self: I prefer green tea in the morning",
		"Quick heads-up: I prefer green tea in the morning",
		"Note to self I prefer green tea in the morning",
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
		Statement: "Reminder: I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
	// Bengali একটা কথা framing.
	bengaliTea := []TypedMemory{{
		Name: "চা পছন্দ", Description: "আমি সকালে সবুজ চা পছন্দ করি",
		Type: TypeUser, Body: "আমি সকালে সবুজ চা পছন্দ করি",
	}}
	for _, stmt := range []string{
		"একটা কথা, আমি সকালে সবুজ চা পছন্দ করি",
		"একটা কথা বলি, আমি সকালে সবুজ চা পছন্দ করি",
		"একটা কথা আমি সকালে সবুজ চা পছন্দ করি",
	} {
		if r := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, bengaliTea); r.Op != OpNoop {
			t.Errorf("Bengali framed %q op = %s (%s), want noop", stmt, r.Op, r.Reason)
		}
	}
	add := ResolveCandidate(Candidate{
		Statement: "একটা কথা, আমি ঢাকায় থাকি", Type: TypeUser,
	}, bengaliTea)
	if add.Op != OpAdd {
		t.Fatalf("Bengali framed new fact op = %s (%s), want add", add.Op, add.Reason)
	}
	if add.Candidate.Statement != "আমি ঢাকায় থাকি" {
		t.Errorf("added statement = %q, want the unframed fact", add.Candidate.Statement)
	}
}
