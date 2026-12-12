package memory

import "testing"

// Fix round 5 regression tests (m-i1-review.md round-4 re-review).
// Structural inversions: containment NOOP is an outside-span
// ALLOWLIST (no qualifier denylist), never-store stems plural
// labels and judges lock/trailing/works-as shapes, public-code
// topic shapes allow without opening value shapes, and the
// remember-framing variants strip to the fact.

// P1-3U: containment NOOPs only when every token outside the
// contained span is allowlisted subject/framing grammar (subject
// pronoun/name, articles, copula, framing). Any other outside
// token — qualifier, modal, scope, anything — proposes UPDATE,
// never silent loss. Exact equality (qualifier on both sides)
// and clean subject-only containment still NOOP.
func TestNoopContainmentOutsideSpanAllowlist(t *testing.T) {
	qualified := []struct{ mem, stmt string }{
		// Review examples verbatim: unlisted modals/qualifiers.
		{"Irfan must drink green tea in the morning at home",
			"I drink green tea in the morning at home"},
		{"Irfan should drink green tea in the morning at home",
			"I drink green tea in the morning at home"},
		{"Irfan generally prefers green tea in the morning at home",
			"I prefer green tea in the morning at home"},
		{"Irfan normally prefers green tea in the morning at home",
			"I prefer green tea in the morning at home"},
		{"Irfan typically prefers green tea in the morning at home",
			"I prefer green tea in the morning at home"},
		{"Irfan supposedly prefers green tea in the morning at home",
			"I prefer green tea in the morning at home"},
		// Scope qualifiers after the span.
		{"Irfan prefers green tea in the morning at home only on Sundays",
			"I prefer green tea in the morning at home"},
		{"Irfan prefers green tea in the morning at home when sick",
			"I prefer green tea in the morning at home"},
		{"Irfan prefers green tea in the morning at home except on Fridays",
			"I prefer green tea in the morning at home"},
		// Aspect/intent wrappers before the span.
		{"Irfan is trying to drink green tea in the morning at home",
			"I drink green tea in the morning at home"},
		{"Irfan needs to drink green tea in the morning at home",
			"I drink green tea in the morning at home"},
		{"Irfan is supposed to drink green tea in the morning at home",
			"I drink green tea in the morning at home"},
		{"Irfan wishes to drink green tea in the morning at home",
			"I drink green tea in the morning at home"},
		// Fragment candidates past cessation/aversion wrappers.
		{"Irfan gave up drinking green tea in the morning at home",
			"drinking green tea in the morning at home"},
		{"Irfan has given up drinking green tea in the morning at home",
			"drinking green tea in the morning at home"},
		{"Irfan avoids drinking green tea in the morning at home",
			"drinking green tea in the morning at home"},
		{"Irfan refuses drinking green tea in the morning at home",
			"drinking green tea in the morning at home"},
		{"Irfan hates drinking green tea in the morning at home",
			"drinking green tea in the morning at home"},
		{"Irfan drank green tea in the morning at home in the past",
			"drank green tea in the morning at home"},
		{"Irfan tends to drink green tea in the morning at home",
			"drink green tea in the morning at home"},
		// Variant probes: any other outside token at all.
		{"Irfan definitely prefers green tea in the morning at home",
			"I prefer green tea in the morning at home"},
		{"Irfan prefers green tea in the morning at home nowadays",
			"I prefer green tea in the morning at home"},
		{"Irfan prefers green tea in the morning at home with ginger",
			"I prefer green tea in the morning at home"},
		{"Irfan has preferred green tea in the morning at home",
			"I prefer green tea in the morning at home"},
		{"Irfan shall drink green tea in the morning at home",
			"I drink green tea in the morning at home"},
		// Modal on the candidate side only is a changed fact.
		{"Irfan prefers green tea in the morning at home",
			"I must prefer green tea in the morning at home"},
		{"Irfan prefers green tea in the morning at home",
			"I will prefer green tea in the morning at home"},
		{"Irfan prefers green tea in the morning at home",
			"I generally prefer green tea in the morning at home"},
	}
	for _, tc := range qualified {
		mem := []TypedMemory{{Name: "Tea", Description: tc.mem, Type: TypeUser, Body: tc.mem}}
		res := ResolveCandidate(Candidate{Statement: tc.stmt, Type: TypeUser}, mem)
		if res.Op != OpUpdate {
			t.Errorf("qualified containment %q vs %q op = %s (%s), want update, never silent noop",
				tc.stmt, tc.mem, res.Op, res.Reason)
		}
	}
	// Clean containment: only the subject name/pronoun, articles
	// and copula outside the span still NOOPs.
	clean := []struct{ mem, stmt string }{
		{"Irfan prefers green tea in the morning", "prefers green tea in the morning"},
		{"Irfan prefers green tea in the morning", "I prefer green tea in the morning"},
		{"He prefers green tea in the morning", "prefers green tea in the morning"},
		{"The user prefers green tea in the morning", "I prefer green tea in the morning"},
		{"Note: Irfan prefers green tea in the morning", "I prefer green tea in the morning"},
		{"আমি সকালে সবুজ চা পছন্দ করি", "সকালে সবুজ চা পছন্দ করি"},
		// Qualifier/modal inside the span on both sides NOOPs.
		{"Irfan might prefer green tea in the morning at home",
			"might prefer green tea in the morning at home"},
		{"Irfan will prefer green tea in the morning at home",
			"I will prefer green tea in the morning at home"},
		{"Irfan must drink green tea in the morning at home",
			"I must drink green tea in the morning at home"},
		{"Irfan generally prefers green tea in the morning at home",
			"I generally prefer green tea in the morning at home"},
	}
	for _, tc := range clean {
		mem := []TypedMemory{{Name: "Tea", Description: tc.mem, Type: TypeUser, Body: tc.mem}}
		res := ResolveCandidate(Candidate{Statement: tc.stmt, Type: TypeUser}, mem)
		if res.Op != OpNoop {
			t.Errorf("clean containment %q vs %q op = %s (%s), want noop",
				tc.stmt, tc.mem, res.Op, res.Reason)
		}
	}
}

// P1-1U: plural labels stem, lock labels are credential labels,
// a comma-and trailing fragment is still a trailing value, and
// value-first works/serves/functions/acts-as (plus pass phrase,
// login-is, bare code/key-is value shapes) refuse.
func TestNeverStorePluralLockTrailingWorksAs(t *testing.T) {
	refused := []string{
		// Review examples verbatim: plural labels.
		"my passwords are sunshine",
		"my pins are 4821",
		"my otps are 918273",
		"gate codes are 4821",
		"wifi keys are sunshine",
		"passwords: sunshine",
		// Lock labels.
		"my screen lock is 4821",
		"my lock screen is 4821",
		"my pattern lock is 4821",
		"my unlock pattern is 4821",
		"my phone lock is 4821",
		// Comma-and trailing values.
		"my password is hard, and sunshine",
		"my password is hard, and it is sunshine",
		"otp is sent to my phone, and 918273",
		// Value-first works-as and friends.
		"sunshine works as my wifi password",
		"4821 works as my gate code",
		"sunshine serves as my password",
		"sunshine functions as my password",
		"sunshine acts as my password",
		// Other review shapes.
		"sunshine, that is my password",
		"my password? sunshine",
		"my pass phrase is sunshine tiger",
		"my login is sunshine",
		"sunshine দিয়ে আমার পাসওয়ার্ড",
		"my code is sunshine",
		"the key is sunshine",
		// Variant probes.
		"my passcodes are 4821",
		"my passphrases are sunshine tiger",
		"api keys are sunshine",
		"access tokens are sunshine",
		"seed phrases are sunshine tiger",
		"screen locks are 4821",
		"my screen-lock is 4821",
		"my lock pattern is zigzag",
		"my password is hard; and sunshine",
		"my password is hard, but sunshine",
		"my password is hard and sunshine",
		"otp is sent to my phone, and it is 918273",
		"sunshine work as my password",
		"4821 serves as my pin",
		"my pass-phrase is sunshine",
		"seed-phrase is sunshine tiger",
		"my gmail login is sunshine",
		"login: sunshine",
		"the code is 4821",
		"my key is sunshine tiger",
		"আমার কোড হলো sunshine",
		"sunshine হিসেবে আমার পাসওয়ার্ড",
		"sunshine is used for my password",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad || cat == "" {
			t.Errorf("NeverStoreCategory(%q) = %q,%v, want refused", text, cat, bad)
		}
	}
	allowed := []string{
		// Innocent neighbours of the new shapes.
		"my passwords are hard to remember",
		"my screen lock is enabled",
		"the lock screen is broken",
		"my password is hard, and I wrote it in my notebook",
		"credentials are checked at the gate, and every morning",
		"otp is sent to my phone, and it arrives in a minute",
		"the gate code works at the entrance",
		"my login is required for the app",
		"the login page is broken",
		"the code is available on GitHub",
		"the key is in the drawer",
		"what is my password? I forget it often",
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed", text, cat)
		}
	}
}

// P2: public-code topic shapes allow (postal/zip/area/country
// code, house-key material, password expiry) without opening
// credential value shapes.
func TestNeverStorePublicCodeTopicShapes(t *testing.T) {
	allowed := []string{
		// Review examples verbatim.
		"my postal code is 140171",
		"the zip code is 90210",
		"the area code is 415",
		"the country code is 880",
		"my house key is brass",
		"my password expires next month",
		"otp validity is five minutes",
		"গেট কোড প্যানেল ভাঙা",
		// Variant probes.
		"postal codes are six digits here",
		"the calling code is 880",
		"my spare key is steel",
		"the car key is metal",
		"my password expires this week",
		"the otp is valid for five minutes",
		"password validity is ninety days",
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed", text, cat)
		}
	}
	refused := []string{
		// The topic allow must not open value shapes.
		"my gate code is 4821",
		"wifi key is brass",
		"my house key is sunshine",
		"my password expires next month is sunshine",
		"the area code panel code is 4821",
		"my postal password is sunshine",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad || cat == "" {
			t.Errorf("NeverStoreCategory(%q) = %q,%v, want refused", text, cat, bad)
		}
	}
}

// P2: remember-framing variants (help me remember, note that,
// খেয়াল রেখো) strip to the fact, so an unchanged fact NOOPs.
func TestRememberFramingVariantsNoop(t *testing.T) {
	for _, stmt := range []string{
		"Help me remember that I prefer green tea in the morning",
		"Please help me remember that I prefer green tea in the morning",
		"Note that I prefer green tea in the morning",
		"Note: I prefer green tea in the morning",
	} {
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
	// Framed changed fact still updates.
	if res := ResolveCandidate(Candidate{
		Statement: "Note that I prefer black tea in the morning", Type: TypeUser,
	}, existingTea()); res.Op != OpUpdate {
		t.Fatalf("note-framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}

	bengaliTea := []TypedMemory{{
		Name: "চা পছন্দ", Description: "আমি সকালে সবুজ চা পছন্দ করি",
		Type: TypeUser, Body: "আমি সকালে সবুজ চা পছন্দ করি",
	}}
	for _, stmt := range []string{
		"খেয়াল রেখো, আমি সকালে সবুজ চা পছন্দ করি",
		"খেয়াল রাখো, আমি সকালে সবুজ চা পছন্দ করি",
		"খেয়াল রেখো যে আমি সকালে সবুজ চা পছন্দ করি",
	} {
		res := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, bengaliTea)
		if res.Op != OpNoop {
			t.Errorf("Bengali keep %q op = %s (%s), want noop", stmt, res.Op, res.Reason)
		}
		for _, c := range (HeuristicExtractor{}).Extract([]SourceTurn{{Ref: 1, Role: "user", Content: stmt + "।"}}) {
			if r := ResolveCandidate(c, bengaliTea); r.Op == OpDelete || r.Op == OpUpdate {
				t.Errorf("extracted %q from %q resolved %s, want keep/noop", c.Statement, stmt, r.Op)
			}
		}
	}
}
