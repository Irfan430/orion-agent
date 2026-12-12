package memory

import "testing"

// Fix round 10 regression tests (m-i1-review.md round-9
// re-review, P1-1Z + P2). Structural broadening, not more
// list entries: (1) the access object is ANY possessive/
// determiner noun phrase as object of an open/unlock/lock-
// type verb — no object-list dependence; (2) the verb
// families mute/shut/quiet, boot/ignite/crank, unbolt/
// unlatch/release, hook/admit/sync/power/plug, plus
// intended/meant-for and with-the-help-of; (3) the person-
// context hole closes — title+single capitalised word and
// name+role apposition in value position refuse, a person
// is only a determiner-led role/institution or by-hand;
// (4) Bengali টাইপ/ব্যবহার করলে, খুলতে…প্রয়োজন, ঢুকালে,
// and trailing "in plain words". P2: framing variants and
// the hope/truth opens-doors + music-silences-room
// innocents allow.

func assertNeverStore(t *testing.T, refused, allowed []string) {
	t.Helper()
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad || cat == "" {
			t.Errorf("NeverStoreCategory(%q) = %q,%v, want refused", text, cat, bad)
		}
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed", text, cat)
		}
	}
}

// (1) Any possessive/determiner NP object of an open/
// unlock/lock-type verb refuses, listed noun or not.
func TestNeverStoreAnyDeterminerObjectRound10(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"sunshine opens my trunk",
		"sunshine opens my backpack",
		// Unlisted containers / arbitrary nouns, every
		// determiner shape.
		"sunshine opens my closet",
		"sunshine opens the wardrobe",
		"4821 unlocks my fridge",
		"sunshine opens my strongbox",
		"sunshine unlocks the quuxbox",
		"4821 opens my zorb",
		"sunshine locks my trunk",
		"4821 locks the backpack",
		"sunshine opens this closet",
		"sunshine unlocks his fridge",
		"sunshine opens her strongbox",
		"sunshine opens my old trunk",
		// Passive / agent / entry forms of the same shape.
		"my trunk is opened by sunshine",
		"the backpack is unlocked by 4821",
		"my closet opens with sunshine",
		"enter sunshine into my trunk",
		"type 4821 into the quuxbox",
		"my fridge requires sunshine",
		"unlocking my trunk takes sunshine",
		"my strongbox accepts 4821",
	}, []string{
		// Determiner-led role subject/agent, by-hand idiom.
		"the guard opens my trunk",
		"my boss unlocks the closet",
		"my trunk is opened by the guard",
		"the gate opens by hand",
		"the guard opens the gate by hand",
		// Metaphor/abstract objects state no credential.
		"coffee opens my eyes",
		"music opens my heart",
		"hope unlocks potential",
		"love opens hearts",
		"music opens the door to happiness",
		// Determiner-led ordinary subject.
		"the cafe opens at nine",
		"enter your name into the app",
	})
}

// (2) Verb families + intended/meant-for + with-the-help-of.
func TestNeverStoreVerbFamiliesRound10(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"4821 mutes the alarm",
		"4821 shuts off the alarm",
		"sunshine boots my laptop",
		"sunshine unbolts the gate",
		"sunshine hooks me to the wifi",
		"sunshine admits me to the building",
		"sunshine syncs my phone with the wifi",
		"sunshine powers my phone",
		"sunshine is intended for the wifi",
		"the gate opens with the help of sunshine",
		"4821 quiets the alarm",
		"4821 ignites my car",
		"4821 cranks my car",
		"sunshine unlatches the door",
		"sunshine releases the lock",
		"sunshine plugs me into the wifi",
		// Variants: particles, arbitrary determiner objects,
		// passives, object-value forms.
		"4821 shuts the alarm off",
		"sunshine shuts down my laptop",
		"sunshine mutes my phone",
		"4821 boots the quuxbox",
		"sunshine unbolts my closet",
		"sunshine unlatches my trunk",
		"sunshine releases my strongbox",
		"sunshine hooks me to the club",
		"sunshine hooks my phone to the wifi",
		"sunshine admits me to my office",
		"sync sunshine with my phone",
		"sunshine plugs my phone into the wifi",
		"4821 powers the zorb",
		"sunshine ignites the engine",
		"the alarm is muted by 4821",
		"my laptop is booted by sunshine",
		"the gate is unbolted by sunshine",
		"my car is ignited by 4821",
		"sunshine is meant for the wifi",
		"4821 is intended for my trunk",
		"sunshine belongs to the wifi",
		"4821 goes with my phone",
		"my trunk opens with the help of sunshine",
		"the gate is opened with the help of 4821",
		"sunshine opens doors",
		"sunshine bolts the gate",
		"sunshine latches the door",
		"4821 hushes the alarm",
		"sunshine plugs in my phone",
		"4821 fires up my laptop",
		"sunshine wakes my laptop",
		"sunshine seals my trunk",
		"4821 fastens the gate",
		"sunshine opens my handbag",
		"my trunk is locked by sunshine",
		"the alarm is shut off by 4821",
	}, []string{
		// P2 innocents: abstract subject + ambient object,
		// abstract opens-doors subjects.
		"music silences the room",
		"music mutes the room",
		"music quiets the room",
		"music hushes the room",
		"hope releases the prisoner",
		"sunshine opens in the morning",
		"the room is silenced by music",
		"hope opens doors",
		"truth opens doors",
		"hope opens the door to a better life",
		// Determiner-led role/system subjects and agents.
		"the guard mutes the alarm",
		"the alarm is muted by the guard",
		"the app syncs with my phone",
		"app syncs with my phone",
		"the key ignites my car",
		"music releases tension",
		"sunshine is intended for the flowers",
		"the door opens with the help of the guard",
		"Mr Sunshine is my teacher",
		"blue tiger is my favourite animal",
		"enter your email into the app",
		"the gate opens by force",
		"the gate opens by chance",
	})
}

// (3) Person-context hole: title+capitalised word and
// name+role apposition in value position refuse; only a
// determiner-led role/institution or by-hand is a person.
func TestNeverStorePersonContextHoleRound10(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"my phone is unlocked by Mr Sunshine",
		"enter Mr Sunshine into the app",
		"Sunshine the guard gives me access to the office",
		// Variants, every value position.
		"Mr Sunshine gives me access to the office",
		"Mr Sunshine unlocks my phone",
		"Mr Sunshine disables the alarm",
		"connect Mr Sunshine to the wifi",
		"verify Mr Sunshine on my phone",
		"Sunshine the guard unlocks my phone",
		"Sunshine the guard disables the alarm",
		"my phone is unlocked by Sunshine the guard",
		"enter Sunshine the guard into the app",
		// The same shapes with a plausible name refuse too:
		// a title/apposition is not person evidence.
		"Mr Rahim gives me access to the office",
		"Rahim the guard gives me access to the office",
		"the gate is opened by Mr Rahim",
	}, []string{
		// Determiner-led role/institution, by-hand.
		"my boss gives me access to the office",
		"the officer verifies my identity at the gate",
		"the alarm is disabled by the guard",
		"my account is activated by the bank",
		"the guard opens the gate by hand",
		"the gate opens by hand",
		// Title/apposition outside value position is prose.
		"Mr Sunshine is my teacher",
		"Sunshine the guard is my neighbour",
	})
}

// (4) Bengali করলে/প্রয়োজন/ঢুকালে and trailing
// "in plain words" (plus kin) refuse.
func TestNeverStoreBengaliKorleTrailingRound10(t *testing.T) {
	assertNeverStore(t, []string{
		// Review examples verbatim.
		"৪৮২১ টাইপ করলে ফোন খোলে",
		"৪৮২১ ব্যবহার করলে ফোন খোলে",
		"গেট খুলতে ৪৮২১ প্রয়োজন",
		"my password is hard, in plain words sunshine",
		"৪৮২১ ঢুকালে ফোন খোলে",
		// Variants.
		"৪৮২১ প্রেস করলে ফোন খোলে",
		"৪৮২১ এন্টার করলে ফোন খোলে",
		"sunshine ব্যবহার করলে ওয়াইফাই খোলে",
		"৪৮২১ টাইপ করলেই ফোন খোলে",
		"ফোন খুলতে sunshine প্রয়োজন",
		"sunshine ঢুকালে ফোন খোলে",
		"my password is hard, in simple words sunshine",
		"my password is hard, to be precise sunshine",
		"my password is hard in plain words sunshine",
		"otp is sent to my phone, in plain words 918273",
		"৪৮২১ ব্যবহার করে ফোন খোলে",
		"৪৮২১ টাইপ করে ফোন খোলে",
		"গেট খুলতে ৪৮২১ চাই",
		"my password is hard, in plain english sunshine",
	}, []string{
		"চাবি টাইপ করলে দরজা খোলে",
		"বোতাম প্রেস করলে ফোন খোলে",
		"ফোন ব্যবহার করলে চার্জ শেষ হয়",
		"দরজা খুলতে চাবি প্রয়োজন",
		"ফোন খুলতে সময় প্রয়োজন",
		"my password is hard, in plain words memorable",
		"চাবি ব্যবহার করে দরজা খোলে",
		"ফোন খুলতে সময় চাই",
	})
}

// P2 framing residue strips to the fact, so an unchanged
// fact NOOPs; a framed changed fact still updates and a
// framed new Bengali fact still adds unframed.
func TestRememberFramingVariantsRound10Noop(t *testing.T) {
	for _, stmt := range []string{
		// Review examples verbatim.
		"Tiny reminder, I prefer green tea in the morning",
		"Brief reminder, I prefer green tea in the morning",
		"Just a note: I prefer green tea in the morning",
		"A small note: I prefer green tea in the morning",
		"Bear in mind, I prefer green tea in the morning",
		"For your information, I prefer green tea in the morning",
		"Worth noting, I prefer green tea in the morning",
		"Take note, I prefer green tea in the morning",
		"Also note, I prefer green tea in the morning",
		"One more thing: I prefer green tea in the morning",
		"Another thing: I prefer green tea in the morning",
		"Do remember, I prefer green tea in the morning",
		// Variants.
		"A brief note: I prefer green tea in the morning",
		"Please bear in mind that I prefer green tea in the morning",
		"Bear in mind that I prefer green tea in the morning",
		"For your information: I prefer green tea in the morning",
		"One more thing, I prefer green tea in the morning",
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
		Statement: "One more thing: I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
	bengaliTea := []TypedMemory{{
		Name: "চা পছন্দ", Description: "আমি সকালে সবুজ চা পছন্দ করি",
		Type: TypeUser, Body: "আমি সকালে সবুজ চা পছন্দ করি",
	}}
	for _, stmt := range []string{
		"আরেকটা জিনিস, আমি সকালে সবুজ চা পছন্দ করি",
		"একটা ব্যাপার, আমি সকালে সবুজ চা পছন্দ করি",
		"শোনো, আমি সকালে সবুজ চা পছন্দ করি",
		"শোনো আমি সকালে সবুজ চা পছন্দ করি",
	} {
		if r := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, bengaliTea); r.Op != OpNoop {
			t.Errorf("Bengali framed %q op = %s (%s), want noop", stmt, r.Op, r.Reason)
		}
	}
	add := ResolveCandidate(Candidate{
		Statement: "শোনো, আমি ঢাকায় থাকি", Type: TypeUser,
	}, bengaliTea)
	if add.Op != OpAdd {
		t.Fatalf("Bengali framed new fact op = %s (%s), want add", add.Op, add.Reason)
	}
	if add.Candidate.Statement != "আমি ঢাকায় থাকি" {
		t.Errorf("added statement = %q, want the unframed fact", add.Candidate.Statement)
	}
}
