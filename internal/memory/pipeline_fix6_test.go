package memory

import "testing"

// Fix round 6 regression tests (m-i1-review.md round-5 re-review).
// Containment NOOP requires subject/possessive identity to match
// (I<->Irfan equivalence only), never-store judges value-verb and
// comma-so trailing shapes, public codes allow digit shapes only,
// the Bengali lock-screen label refuses, and the remember-framing
// / innocent-mention P2s behave.

// P1-3V: a subject or possessive outside (or inside) the contained
// span must MATCH the candidate's — allowlisted is not enough. A
// different person's fact proposes UPDATE, never silent NOOP; the
// owner's I<->Irfan pair (and user/owner/আমি) still NOOPs, and a
// subjectless fragment still NOOPs against its memory.
func TestNoopContainmentSubjectPossessiveMatch(t *testing.T) {
	changed := []struct{ mem, stmt string }{
		// Review examples verbatim: different subject, both ways.
		{"Alice prefers green tea in the morning at home",
			"I prefer green tea in the morning at home"},
		{"Mother prefers green tea in the morning at home",
			"I prefer green tea in the morning at home"},
		{"He prefers green tea in the morning at home",
			"I prefer green tea in the morning at home"},
		{"Irfan prefers green tea in the morning at home",
			"He prefers green tea in the morning at home"},
		{"Irfan prefers green tea in the morning at home",
			"Alice prefers green tea in the morning at home"},
		{"I prefer green tea in the morning at home",
			"Mother prefers green tea in the morning at home"},
		// Possessive mismatch, both directions.
		{"Irfan prefers green tea in the morning at his home",
			"I prefer green tea in the morning at home"},
		{"Irfan prefers green tea in the morning at home",
			"I prefer green tea in the morning at his home"},
		{"Irfan prefers green tea in the morning at her home",
			"I prefer green tea in the morning at my home"},
		// Variant probes: other pronouns, object pronouns,
		// demonstratives, Bengali subject.
		{"She prefers green tea in the morning at home",
			"I prefer green tea in the morning at home"},
		{"They prefer green tea in the morning at home",
			"We prefer green tea in the morning at home"},
		{"Alice gave him the book yesterday morning at home",
			"Alice gave me the book yesterday morning at home"},
		{"Irfan prefers this tea in the morning at home",
			"I prefer that tea in the morning at home"},
		{"সে সকালে সবুজ চা পছন্দ করে",
			"আমি সকালে সবুজ চা পছন্দ করি"},
	}
	for _, tc := range changed {
		mem := []TypedMemory{{Name: "Tea", Description: tc.mem, Type: TypeUser, Body: tc.mem}}
		res := ResolveCandidate(Candidate{Statement: tc.stmt, Type: TypeUser}, mem)
		if res.Op != OpUpdate {
			t.Errorf("subject/possessive mismatch %q vs %q op = %s (%s), want update, never silent noop",
				tc.stmt, tc.mem, res.Op, res.Reason)
		}
	}
	clean := []struct{ mem, stmt string }{
		// Owner equivalence, both directions.
		{"Irfan prefers green tea in the morning at home",
			"I prefer green tea in the morning at home"},
		{"I prefer green tea in the morning at home",
			"Irfan prefers green tea in the morning at home"},
		{"The user prefers green tea in the morning at home",
			"I prefer green tea in the morning at home"},
		{"আমি সকালে সবুজ চা পছন্দ করি",
			"Irfan সকালে সবুজ চা পছন্দ করি"},
		// Same other subject / same possessive NOOPs.
		{"Alice prefers green tea in the morning at home",
			"Alice prefers green tea in the morning at home"},
		{"He prefers green tea in the morning at his home",
			"He prefers green tea in the morning at his home"},
		{"Irfan prefers green tea in the morning at my home",
			"I prefer green tea in the morning at my home"},
		// Subjectless fragment still NOOPs (no subject asserted).
		{"Alice prefers green tea in the morning at home",
			"prefers green tea in the morning at home"},
		{"He prefers green tea in the morning at home",
			"prefers green tea in the morning at home"},
	}
	for _, tc := range clean {
		mem := []TypedMemory{{Name: "Tea", Description: tc.mem, Type: TypeUser, Body: tc.mem}}
		res := ResolveCandidate(Candidate{Statement: tc.stmt, Type: TypeUser}, mem)
		if res.Op != OpNoop {
			t.Errorf("matched subject %q vs %q op = %s (%s), want noop",
				tc.stmt, tc.mem, res.Op, res.Reason)
		}
	}
}

// P1-1V: value-verb shapes ("4821 unlocks my phone", "sunshine
// logs me into the wifi"), comma-so trailing values, a word value
// after a public-code label, and the Bengali lock-screen label
// all refuse.
func TestNeverStoreValueVerbTrailingPublicCodeBengaliLock(t *testing.T) {
	refused := []string{
		// Review examples verbatim.
		"my password is hard, so sunshine",
		"4821 unlocks my phone",
		"4821 opens the gate",
		"sunshine logs me into the wifi",
		"sunshine gets me into the wifi",
		"my postal code is sunshine",
		"আমার লক স্ক্রিন হলো ৪৮২১",
		// Variant probes: access verbs and objects.
		"sunshine unlocks my phone",
		"4821 unlocks the door",
		"sunshine opens my account",
		"4821 lets me into the building",
		"sunshine signs me into gmail",
		"sunshine logs me in",
		"4821 gets me in",
		"use 4821 to unlock my phone",
		"enter sunshine to log into the wifi",
		"4821 is what unlocks my phone",
		"blue tiger unlocks my phone",
		"sunshine signs me in to gmail",
		"sunshine logs me in to the wifi",
		"4821 grants me access",
		"sunshine gives me access to the building",
		"my phone unlocks with 4821",
		"the gate opens with sunshine",
		"unlock my phone with 4821",
		// Comma-so / conjunction trailing variants.
		"my password is hard, so it is sunshine",
		"otp is sent to my phone, so 918273",
		"my password is hard so sunshine",
		"my password is hard, then sunshine",
		// Public code: word values refuse, digit shapes only.
		"the zip code is sunshine",
		"the area code is sunshine",
		"sunshine is my postal code",
		"my postal code is hard, sunshine",
		"my postal code is sunshine42",
		// Bengali lock labels.
		"আমার স্ক্রিন লক হলো ৪৮২১",
		"আমার প্যাটার্ন লক হলো zigzag",
		"লক স্ক্রিন ৪৮২১",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad || cat == "" {
			t.Errorf("NeverStoreCategory(%q) = %q,%v, want refused", text, cat, bad)
		}
	}
	allowed := []string{
		// Innocent neighbours of the value-verb shapes.
		"the key opens the gate",
		"my key unlocks the door",
		"the cafe opens at nine in the morning",
		"coffee gets me going in the morning",
		"the bus gets me into the city by nine",
		"face recognition unlocks my phone",
		"the door opens with a creak",
		"my phone unlocks with face recognition",
		"the gate opens with a key",
		// Public codes keep their digit shapes.
		"my postal code is 140171",
		"the zip code is 90210",
		"140171 is my postal code",
		"postal codes are six digits here",
		"my postal code is 140171, Dhaka",
		// Comma-so full clauses allow.
		"my password is hard, so I wrote it in my notebook",
		"otp is sent to my phone, so it arrives in a minute",
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed", text, cat)
		}
	}
}

// P2: innocent lock/pass-phrase/login mentions allow — lock
// screen notifications, pattern lock turned on, pass phrases
// safer, login username shape — without opening value shapes.
func TestNeverStoreInnocentLockPassPhraseLoginUsername(t *testing.T) {
	allowed := []string{
		// Review examples verbatim.
		"lock screen shows notifications",
		"pattern lock is turned on",
		"pass phrases are safer than passwords",
		"my login is irfan420x",
		// Variant probes.
		"the lock screen shows the time",
		"my screen lock is turned on",
		"pattern lock is on",
		"passphrases are stronger than passwords",
		"pass phrases are much safer than passwords",
		"passwords are safer with a manager",
		"my gmail login is irfan420x",
		"login: irfan420x",
		"irfan420x is my login",
		"আমার লক স্ক্রিনে নোটিফিকেশন দেখায়",
		"লক স্ক্রিন চালু আছে",
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed", text, cat)
		}
	}
	refused := []string{
		// The allows must not open value shapes.
		"lock screen shows 4821",
		"my pattern lock is 4821",
		"pattern lock is turned on with 4821",
		"my pass phrase is sunshine tiger",
		"my login is sunshine",
		"my login is 4821",
		"my login is BlueTiger42",
		"login: sunshine",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad || cat == "" {
			t.Errorf("NeverStoreCategory(%q) = %q,%v, want refused", text, cat, bad)
		}
	}
}

// P2: remember/keep framing variants strip to the fact, so an
// unchanged fact NOOPs and a new fact is added unframed.
func TestRememberFramingVariantsRound6Noop(t *testing.T) {
	for _, stmt := range []string{
		"Just so you know, I prefer green tea in the morning",
		"For the record, I prefer green tea in the morning",
		"Please note I prefer green tea in the morning",
		"Note I prefer green tea in the morning",
		"I'd be lost if I forgot that I prefer green tea in the morning",
		"I would be lost if I forgot I prefer green tea in the morning",
		"Forgetting that I prefer green tea in the morning is not an option",
		"Forgetting I prefer green tea in the morning isn't an option",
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
	// Framed changed fact still updates, carrying the fact only.
	res := ResolveCandidate(Candidate{
		Statement: "Just so you know, I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
	// Bengali মনে রাখবে framing: NOOP against the Bengali fact,
	// and a new fact is added without the framing.
	bengaliTea := []TypedMemory{{
		Name: "চা পছন্দ", Description: "আমি সকালে সবুজ চা পছন্দ করি",
		Type: TypeUser, Body: "আমি সকালে সবুজ চা পছন্দ করি",
	}}
	for _, stmt := range []string{
		"মনে রাখবে, আমি সকালে সবুজ চা পছন্দ করি",
		"মনে রাখবে আমি সকালে সবুজ চা পছন্দ করি",
		"মনে রাখবেন, আমি সকালে সবুজ চা পছন্দ করি",
	} {
		if r := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, bengaliTea); r.Op != OpNoop {
			t.Errorf("Bengali framed %q op = %s (%s), want noop", stmt, r.Op, r.Reason)
		}
	}
	add := ResolveCandidate(Candidate{
		Statement: "মনে রাখবে, আমি ঢাকায় থাকি", Type: TypeUser,
	}, bengaliTea)
	if add.Op != OpAdd {
		t.Fatalf("Bengali framed new fact op = %s (%s), want add", add.Op, add.Reason)
	}
	if add.Candidate.Statement != "আমি ঢাকায় থাকি" {
		t.Errorf("added statement = %q, want the unframed fact", add.Candidate.Statement)
	}
}
