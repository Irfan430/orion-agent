package memory

import "testing"

// Fix round 4 regression tests (m-i1-review.md round-3 re-review).

// P1-1T: never-store scans BOTH sides of a label. Value-first
// statements, generic "<modifier> code/key" labels, Bengali
// ওটিপি/গোপন কোড, and a trailing value after a comma/semicolon in
// the same statement all refuse. Innocent topic/predicate mentions
// (the P3 list) stay allowed.
func TestNeverStoreBidirectionalAndGenericLabels(t *testing.T) {
	refused := []string{
		// Review examples verbatim: value before the label.
		"sunshine is my wifi password",
		"4821 is my bKash PIN",
		"use sunshine as my password",
		"sunshine আমার পাসওয়ার্ড",
		// Generic modifier code/key labels.
		"my gate code is 4821",
		"my security code is 123",
		"the door code is 4821",
		"my unlock code is 4821",
		"the confirmation code is 918273",
		"wifi key is sunshine",
		// Bengali labels.
		"আমার ওটিপি হলো ৯১৮২৭৩",
		"আমার গোপন কোড হলো ৪৮২১",
		// Comma/semicolon does not shield a trailing value.
		"my password is hard, sunshine",
		"otp is sent to my phone, 918273",
		// Variant probes: other value-first shapes.
		"blue tiger is my password",
		"sunshine is the password",
		"918273 is my otp",
		"sunshine as my password",
		"I set sunshine as my wifi password",
		"use 4821 as my gate code",
		"4821 is my gate code",
		"sunshine is my wifi key",
		"৪৮২১ আমার পিন",
		"sunshine হলো আমার পাসওয়ার্ড",
		"আমার গেট কোড হলো ৪৮২১",
		"the wifi key is sunshine tiger",
		"my locker code is sunshine",
		"building entry code 4821",
		"my password is hard; sunshine",
		"my password is hard, blue tiger",
		"otp is sent to my phone; it is 918273",
		"the password is required, sunshine",
		"credentials are checked at the gate, sunshine",
		"my PIN is 4 digits long, 4821",
		"sunshine, my password",
		"the code for the gate is 4821",
		"4821 gate code",
		"918273 otp",
		"my password is hard; the value is sunshine",
		"the password, sunshine, is hard to remember",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad || cat == "" {
			t.Errorf("NeverStoreCategory(%q) = %q,%v, want refused", text, cat, bad)
		}
	}
	allowed := []string{
		// P3 innocent topic/predicate mentions.
		"credentials are checked at the gate every morning",
		"access code panel is broken near the door",
		"password reset email arrived this morning",
		"credentials expire every ninety days",
		"otp arrives by sms within a minute",
		// Other innocent probes from the review.
		"my password manager subscription renews in June",
		"secret santa is Rahim this year",
		"my passport photo is in the drawer",
		"my password is stored in Bitwarden",
		"a PIN is required, 4 digits",
		"আমার পাসওয়ার্ড ভুলে গেছি",
		// Value-first innocent shapes: no value stated.
		"Bitwarden is my password manager",
		"what is my password",
		"this is my password",
		"the gate code panel is broken",
		"the door code is required to enter",
		"wifi key is required to connect",
		"my house key is lost",
		"the spare key is with the neighbour",
		"আমার ওটিপি আসে এসএমএসে",
		"credentials are checked at the gate, every morning",
		"otp is sent to my phone, it arrives in a minute",
		"my password is hard to remember, I wrote it in my notebook",
		"the source code is available on GitHub",
		"the dress code is formal for the event",
		"my car key is with Rahim",
		"credentials are checked at the gate, the gate is busy",
		"Note: my password is hard to remember",
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed", text, cat)
		}
	}
}

// P1-3T: ordered containment must not NOOP past a qualifier outside
// the contained span (used to/might/stopped/quit/sometimes/will…):
// the owner re-asserting a lapsed/uncertain/stopped fact gets an
// UPDATE proposal, never silent loss. Exact equality and clean
// containment still NOOP.
func TestNoopContainmentQualifierGuard(t *testing.T) {
	qualified := []struct{ mem, stmt string }{
		// Review examples verbatim.
		{"Irfan used to prefer green tea in the morning at home",
			"I prefer green tea in the morning at home"},
		{"Irfan might prefer green tea in the morning at home",
			"I prefer green tea in the morning at home"},
		{"Irfan stopped drinking green tea in the morning at home",
			"drinking green tea in the morning at home"},
		{"Irfan quit drinking green tea in the morning at home",
			"drinking green tea in the morning at home"},
		// Variant qualifiers, before and after the span.
		{"Irfan formerly preferred green tea in the morning at home",
			"preferred green tea in the morning at home"},
		{"Irfan previously preferred green tea in the morning at home",
			"preferred green tea in the morning at home"},
		{"Irfan sometimes prefers green tea in the morning at home",
			"prefers green tea in the morning at home"},
		{"Irfan rarely prefers green tea in the morning at home",
			"prefers green tea in the morning at home"},
		{"Irfan prefers green tea in the morning at home sometimes",
			"prefers green tea in the morning at home"},
		{"Irfan maybe prefers green tea in the morning at home",
			"prefers green tea in the morning at home"},
		{"Irfan will prefer green tea in the morning at home",
			"prefer green tea in the morning at home"},
		{"Irfan would prefer green tea in the morning at home",
			"prefer green tea in the morning at home"},
		{"Irfan plans to prefer green tea in the morning at home",
			"prefer green tea in the morning at home"},
		{"Irfan no longer prefers green tea in the morning at home",
			"prefers green tea in the morning at home"},
		// Modal on the candidate side is a changed fact too.
		{"Irfan prefers green tea in the morning at home",
			"I will prefer green tea in the morning at home"},
	}
	for _, tc := range qualified {
		mem := []TypedMemory{{Name: "Tea", Description: tc.mem, Type: TypeUser, Body: tc.mem}}
		res := ResolveCandidate(Candidate{Statement: tc.stmt, Type: TypeUser}, mem)
		if res.Op != OpUpdate {
			t.Errorf("qualified containment %q vs %q op = %s (%s), want update, never silent noop",
				tc.stmt, tc.mem, res.Op, res.Reason)
		}
	}
	// Exact equality still NOOPs, qualifier included on both sides.
	for _, stmt := range []string{
		"Irfan used to prefer green tea in the morning at home",
		"Irfan prefers green tea in the morning",
	} {
		mem := []TypedMemory{{Name: "Tea", Description: stmt, Type: TypeUser, Body: stmt}}
		if res := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, mem); res.Op != OpNoop {
			t.Errorf("exact %q op = %s (%s), want noop", stmt, res.Op, res.Reason)
		}
	}
	// Clean containment (only the subject outside the span) NOOPs.
	if res := ResolveCandidate(Candidate{
		Statement: "prefers green tea in the morning", Type: TypeUser,
	}, existingTea()); res.Op != OpNoop {
		t.Fatalf("clean containment op = %s (%s), want noop", res.Op, res.Reason)
	}
	// Qualifier inside the span on both sides NOOPs.
	mem := []TypedMemory{{Name: "Tea", Description: "Irfan might prefer green tea in the morning at home",
		Type: TypeUser, Body: "Irfan might prefer green tea in the morning at home"}}
	if res := ResolveCandidate(Candidate{
		Statement: "might prefer green tea in the morning at home", Type: TypeUser,
	}, mem); res.Op != OpNoop {
		t.Fatalf("qualifier-inside containment op = %s (%s), want noop", res.Op, res.Reason)
	}
}

// P2: remember-framing of an unchanged fact NOOPs like keep-framing
// (want/must-remember, forgetting-would-be-terrible), and Bengali
// removal/keep shapes are recognised with the fact extracted.
func TestRememberFramingAndBengaliFraming(t *testing.T) {
	remember := []string{
		"I want to remember that I prefer green tea in the morning",
		"I must remember that I prefer green tea in the morning",
		"I need to remember that I prefer green tea in the morning",
		"I should remember that I prefer green tea in the morning",
		"Forgetting that I prefer green tea in the morning would be terrible",
		"Forgetting I prefer green tea in the morning would be awful",
		"It would be terrible to forget that I prefer green tea in the morning",
		"Remind me that I prefer green tea in the morning",
	}
	for _, stmt := range remember {
		// existingTea says "Irfan prefers…"; the framed fact is
		// "I prefer…" — containment after framing strip must NOOP,
		// never UPDATE the memory into the framed sentence.
		res := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, existingTea())
		if res.Op != OpNoop {
			t.Errorf("remember-framed %q op = %s (%s), want noop", stmt, res.Op, res.Reason)
		}
		for _, c := range (HeuristicExtractor{}).Extract([]SourceTurn{{Ref: 1, Role: "user", Content: stmt + "."}}) {
			if r := ResolveCandidate(c, existingTea()); r.Op == OpDelete || r.Op == OpUpdate {
				t.Errorf("extracted %q from %q resolved %s, want keep/noop", c.Statement, stmt, r.Op)
			}
		}
	}
	// Remember-framed changed fact still updates.
	if res := ResolveCandidate(Candidate{
		Statement: "I want to remember that I prefer black tea in the morning", Type: TypeUser,
	}, existingTea()); res.Op != OpUpdate {
		t.Fatalf("remember-framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}

	bengaliTea := []TypedMemory{{
		Name: "চা পছন্দ", Description: "আমি সকালে সবুজ চা পছন্দ করি",
		Type: TypeUser, Body: "আমি সকালে সবুজ চা পছন্দ করি",
	}}
	// Bengali removal deletes the Bengali fact.
	for _, stmt := range []string{
		"ভুলে যাও যে আমি সকালে সবুজ চা পছন্দ করি",
		"ভুলে যাও, আমি সকালে সবুজ চা পছন্দ করি",
		"আমি ভুলতে চাই যে আমি সকালে সবুজ চা পছন্দ করি",
	} {
		if res := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, bengaliTea); res.Op != OpDelete {
			t.Errorf("Bengali removal %q op = %s (%s), want delete", stmt, res.Op, res.Reason)
		}
		for _, c := range (HeuristicExtractor{}).Extract([]SourceTurn{{Ref: 1, Role: "user", Content: stmt + "।"}}) {
			if r := ResolveCandidate(c, bengaliTea); r.Op != OpDelete {
				t.Errorf("extracted %q from %q resolved %s, want delete", c.Statement, stmt, r.Op)
			}
		}
	}
	// Bengali keep NOOPs, never deletes or rewrites.
	for _, stmt := range []string{
		"আমি ভুলে যেতে চাই না, আমি সকালে সবুজ চা পছন্দ করি",
		"আমি ভুলতে চাই না যে আমি সকালে সবুজ চা পছন্দ করি",
		"মনে রাখো, আমি সকালে সবুজ চা পছন্দ করি",
		"আমি মনে রাখতে চাই যে আমি সকালে সবুজ চা পছন্দ করি",
	} {
		if res := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, bengaliTea); res.Op != OpNoop {
			t.Errorf("Bengali keep %q op = %s (%s), want noop", stmt, res.Op, res.Reason)
		}
		for _, c := range (HeuristicExtractor{}).Extract([]SourceTurn{{Ref: 1, Role: "user", Content: stmt + "।"}}) {
			if r := ResolveCandidate(c, bengaliTea); r.Op == OpDelete || r.Op == OpUpdate {
				t.Errorf("extracted %q from %q resolved %s, want keep/noop", c.Statement, stmt, r.Op)
			}
		}
	}
}
