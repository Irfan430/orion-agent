package memory

import (
	"testing"
	"time"
)

// Fix round 3 regression tests (m-i1-review.md round-2 re-review).
// The three P1 classes are structural now, not phrasing enumerations.

// P1-1S: any value-like token within a bounded window after a
// credential/ID label refuses, whatever introducer words intervene
// (set to / now / the / becomes / হলো / হবে / Bengali suffixes).
// Innocent only when clearly no value: label as modifier/topic, or
// a predicate mention (manager/policy/expires/required/sent/valid).
func TestNeverStoreStructuralValueWindow(t *testing.T) {
	refused := []string{
		// Review examples verbatim.
		"the password is set to BlueTiger42",
		"the password is set to sunshine",
		"my bKash PIN is set to 4821",
		"my PIN is now 4821",
		"otp code is now 918273",
		"my password has been set to sunshine",
		"my password is the blue tiger",
		"my password is a blue tiger",
		"my access code is 4821",
		"my login credentials are irfan sunshine",
		"recovery key is sunshine tiger",
		"আমার পাসওয়ার্ডটি হলো hunter2secret",
		"আমার পাসওয়ার্ডটা হলো sunshine",
		"পাসওয়ার্ড হবে sunshine",
		// Variant probes: other introducers, labels, suffixes.
		"the password becomes sunshine",
		"the password became sunshine tiger",
		"my password was changed to sunshine",
		"the wifi password is currently sunshine",
		"password now sunshine",
		"my login code is 4821",
		"login code sunshine",
		"access code sunshine tiger",
		"my credentials are sunshine",
		"credentials sunshine tiger",
		"recovery key sunshine",
		"আমার পিনটা হলো ৪৮২১",
		"পিনটি হবে 4821",
		"আমার পাসওয়ার্ড এখন sunshine",
		`my password is "hard"`,
		"the password is set to hard sunshine",
		"my passport number is set to A01234567",
		"my NID is now 1234567890123",
		"my bank account is set to 12345678901234",
		"the token is now sunshine",
		"my secret is the blue tiger",
		"password will be sunshine",
		"password should be sunshine",
		"otp sent to my phone is 918273",
		"password stored in manager is sunshine",
		"credentials for gmail are irfan sunshine",
		"access code for the gate is 4821",
		"my PIN has been changed to 4821",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad || cat == "" {
			t.Errorf("NeverStoreCategory(%q) = %q,%v, want refused", text, cat, bad)
		}
	}
	allowed := []string{
		// Clearly no value: modifier/topic/predicate mentions.
		"my password manager is Bitwarden",
		"password policy is strict for everyone",
		"the password is hard to remember",
		"the password for the wifi is hard to remember",
		"password is set by the admin",
		"my PIN is 4 digits long",
		"the token is valid until Friday",
		"my passport is valid until 2028",
		"my passport expires in 2028",
		"a PIN is required at checkout",
		"the otp is sent to my phone",
		"secret code is required for login",
		"credentials are required for login",
		"access code is required to enter",
		"আমার পাসওয়ার্ড মনে নেই",
		// P3 adjectival secret.
		"my secret recipe is grandmas spice mix",
		"the secret ingredient is ginger",
		"secret santa gift is a book",
		"token expires tomorrow",
		"credentials expired yesterday",
		"access code is sent by sms",
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed", text, cat)
		}
	}
}

// P1-2S: forget preceded within a window by any negator or aversion
// verb is never removal and never a flip. Removal is only the bare
// imperative / no-longer shape with no negator/aversion in window.
func TestKeepPhrasingStructuralNegatorWindow(t *testing.T) {
	keep := []string{
		"I can't afford to forget that I prefer green tea in the morning",
		"I cannot afford to forget that I prefer green tea in the morning",
		"I would hate to forget that I prefer green tea in the morning",
		"I mustn't forget that I prefer green tea in the morning",
		"I shouldn't forget that I prefer green tea in the morning",
		"Don't let me forget that I prefer green tea in the morning",
		"I am afraid to forget that I prefer green tea in the morning",
		"I dread forgetting that I prefer green tea in the morning",
		"I never in my life want to forget that I prefer green tea in the morning",
		"আমি ভুলতে চাই না যে আমি সকালে সবুজ চা পছন্দ করি",
		"I could never forget that I prefer green tea in the morning",
		"I refuse to forget that I prefer green tea in the morning",
		"I am scared of forgetting that I prefer green tea in the morning",
	}
	for _, stmt := range keep {
		res := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, existingTea())
		if res.Op == OpDelete || res.Op == OpUpdate {
			t.Errorf("keep %q resolved %s (%s), want noop/add, never delete/flip", stmt, res.Op, res.Reason)
		}
		for _, c := range (HeuristicExtractor{}).Extract([]SourceTurn{{Ref: 1, Role: "user", Content: stmt + "."}}) {
			if r := ResolveCandidate(c, existingTea()); r.Op == OpDelete || r.Op == OpUpdate {
				t.Errorf("extracted %q from %q resolved %s, want keep", c.Statement, stmt, r.Op)
			}
		}
	}
	// Keep-framed changed fact still updates (the fact, not the framing).
	res := ResolveCandidate(Candidate{
		Statement: "I can't afford to forget that I prefer black tea in the morning", Type: TypeUser,
	}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("keep-framed changed fact op = %s (%s), want update", res.Op, res.Reason)
	}
	// Bare imperative / no-longer removal still deletes.
	for _, stmt := range []string{
		"Forget that I prefer green tea in the morning",
		"Please forget that I prefer green tea in the morning",
		"I want to forget that I prefer green tea in the morning",
		"I no longer prefer green tea in the morning",
		"Remove my green tea preference in the morning",
	} {
		res := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, existingTea())
		if res.Op != OpDelete {
			t.Errorf("removal %q op = %s (%s), want delete", stmt, res.Op, res.Reason)
		}
	}
	// Negated remove/delete is keep, not removal.
	for _, stmt := range []string{
		"Never delete my green tea preference in the morning",
		"I don't want to remove my green tea preference in the morning",
	} {
		res := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, existingTea())
		if res.Op == OpDelete {
			t.Errorf("negated removal %q resolved delete, want keep", stmt)
		}
	}
}

// P1-3S: NOOP only on exact ordered token equality (normalised) or
// strict ordered (contiguous) containment with negation parity.
// Anything merely similar — reordered, role-reversed — proposes
// UPDATE for the owner. No relation-marker list.
func TestNoopOnlyExactOrderedOrContainment(t *testing.T) {
	reversals := []struct{ mem, stmt string }{
		{"Alice hired Bob for the Singapore office yesterday morning",
			"Bob hired Alice for the Singapore office yesterday morning"},
		{"Alice is the mother of Bob in Dhaka city",
			"Bob is the mother of Alice in Dhaka city"},
		{"Irfan works for Rahim in Singapore every day",
			"Rahim works for Irfan in Singapore every day"},
		{"Alice beat Bob at chess yesterday evening",
			"Bob beat Alice at chess yesterday evening"},
		{"Mother lives in Dhaka with father now",
			"Father lives in Dhaka with mother now"},
		{"Dhaka is north of Khulna in Bangladesh",
			"Khulna is north of Dhaka in Bangladesh"},
		// Plain reordering is not identity either.
		{"Irfan prefers green tea in the morning",
			"In the morning Irfan prefers green tea"},
	}
	for _, tc := range reversals {
		mem := []TypedMemory{{Name: "Fact", Description: tc.mem, Type: TypeUser, Body: tc.mem}}
		res := ResolveCandidate(Candidate{Statement: tc.stmt, Type: TypeUser}, mem)
		if res.Op != OpUpdate {
			t.Errorf("reversal %q vs %q op = %s (%s), want update, never silent noop",
				tc.stmt, tc.mem, res.Op, res.Reason)
		}
	}
	// Exact ordered equality still NOOPs.
	if res := ResolveCandidate(Candidate{
		Statement: "Alice hired Bob for the Singapore office yesterday morning", Type: TypeUser,
	}, []TypedMemory{{Name: "Fact", Description: "Alice hired Bob for the Singapore office yesterday morning",
		Type: TypeUser, Body: "Alice hired Bob for the Singapore office yesterday morning"}}); res.Op != OpNoop {
		t.Fatalf("exact ordered op = %s (%s), want noop", res.Op, res.Reason)
	}
	// Strict ordered containment still NOOPs.
	if res := ResolveCandidate(Candidate{
		Statement: "prefers green tea in the morning", Type: TypeUser,
	}, existingTea()); res.Op != OpNoop {
		t.Fatalf("ordered containment op = %s (%s), want noop", res.Op, res.Reason)
	}
	// Containment with flipped negation is not NOOP.
	mem := []TypedMemory{{Name: "Tea", Description: "Tea preference", Type: TypeUser,
		Body: "Irfan does not drink green tea in the morning at home"}}
	if res := ResolveCandidate(Candidate{
		Statement: "drinks green tea in the morning at home", Type: TypeUser,
	}, mem); res.Op == OpNoop {
		t.Fatalf("negation-flipped containment NOOPed (%s)", res.Reason)
	}
}

// P2: near-duplicate consolidation is order-sensitive — a
// role-reversed body is a distinct fact, not a duplicate drop.
func TestConsolidationNearDuplicateOrderSensitive(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	reversed := []TypedMemory{
		{Name: "Hiring A", Description: "Alice hired Bob for the Singapore office role yesterday morning",
			Type: TypeUser, Provenance: ProvenanceUser, UpdatedAt: now,
			Body: "Alice hired Bob for the Singapore office role yesterday morning after the interview"},
		{Name: "Hiring B", Description: "Bob hired Alice for the Singapore office role yesterday morning",
			Type: TypeUser, Provenance: ProvenanceModelDerived, UpdatedAt: now.Add(-time.Hour),
			Body: "Bob hired Alice for the Singapore office role yesterday morning after the interview"},
	}
	if f := ConsolidationPlan(reversed, now, 180*24*time.Hour); len(f) != 0 {
		t.Fatalf("role-reversed memories proposed as near-duplicate drop: %+v", f)
	}
}
