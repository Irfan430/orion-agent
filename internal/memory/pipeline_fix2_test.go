package memory

import (
	"strings"
	"testing"
	"time"
)

// Fix round 2 regression tests (m-i1-review.md re-review).

// P1-1R: intervening words between label and value, multiword
// passphrases, passcode/pwd/secret-code labels, Bengali connectors
// and digits — refused. Innocent label mentions still allowed.
// Ambiguous label+value shapes refuse (safe direction).
func TestNeverStoreInterveningWordsAndPassphrases(t *testing.T) {
	refused := []string{
		"the password for the wifi is BlueTiger42",
		"the password of my router is BlueTiger42",
		"login password for gmail is BlueTiger42",
		"my bKash PIN for payments is 4821",
		"otp for login is 918273",
		"my wifi password is blue tiger 42",
		"the password is correct horse battery staple",
		"the password is blue tiger",
		"password - hunter2secret",
		"pwd is hunter2secret",
		"my passcode is 4821",
		"secret code is 4821",
		"my PIN is 48 21",
		"আমার পাসওয়ার্ড হলো hunter2secret",
		"আমার পিন হলো ৪৮২১",
		"password for wifi BlueTiger42",
		"pin for payments 4821",
		// P3 shapes from the re-review.
		"de89370400440532013000",
		"ssn 123.45.6789",
		"card number 4242/4242/4242/4242",
		"my work permit number is 12345678",
		// Mnemonic with one repeated word.
		"abandon ability able about above absent absorb abstract absurd abuse access abandon",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad || cat == "" {
			t.Errorf("NeverStoreCategory(%q) = %q,%v, want refused", text, cat, bad)
		}
	}
	allowed := []string{
		"the password for the wifi is hard to remember",
		"my password manager is Bitwarden",
		"password policy is strict for everyone",
		"the password is stored in a manager",
		"my wifi password is changed every month",
		"pin for payments is required at checkout",
		"secret code is required for login",
		"passcode is required to unlock the phone",
		"pwd is short for password",
		"my passport for travel expires in 2028",
		"my work permit is valid until 2027",
		"Irfan prefers green tea in the morning",
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed", text, cat)
		}
	}
}

// P1-2R: keep-phrasing variants never DELETE and never flip to UPDATE.
func TestKeepPhrasingVariantsNeverDeleteOrFlip(t *testing.T) {
	for _, stmt := range []string{
		"I never want to forget that I prefer green tea in the morning.",
		"Never ever forget that Irfan prefers green tea in the morning.",
		"Do not ever forget that Irfan prefers green tea in the morning.",
		"Don't ever forget that Irfan prefers green tea in the morning.",
		"I never ever want to forget that I prefer green tea in the morning.",
	} {
		res := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, existingTea())
		if res.Op != OpNoop {
			t.Errorf("verbatim %q op = %s (%s), want noop (keep, same fact)", stmt, res.Op, res.Reason)
		}
		for _, c := range (HeuristicExtractor{}).Extract([]SourceTurn{{Ref: 1, Role: "user", Content: stmt}}) {
			if r := ResolveCandidate(c, existingTea()); r.Op == OpDelete || r.Op == OpUpdate {
				t.Errorf("extracted %q from %q resolved %s, want keep", c.Statement, stmt, r.Op)
			}
		}
	}
	// A keep-framed NEW fact is an ADD, not a flip.
	res := ResolveCandidate(Candidate{Statement: "I never want to forget that I live in Kaki Bukit Singapore", Type: TypeUser}, existingTea())
	if res.Op != OpAdd {
		t.Fatalf("keep-framed new fact op = %s (%s), want add", res.Op, res.Reason)
	}
	// P3: "remember to forget" is removal intent, not keep framing.
	res = ResolveCandidate(Candidate{Title: "Tea preference", Statement: "remember to forget the old tea preference", Type: TypeUser}, existingTea())
	if res.Op != OpDelete {
		t.Fatalf("remember-to-forget op = %s (%s), want delete", res.Op, res.Reason)
	}
	for _, c := range (HeuristicExtractor{}).Extract([]SourceTurn{{Ref: 1, Role: "user", Content: "Remember to forget that I prefer green tea in the morning."}}) {
		if r := ResolveCandidate(c, existingTea()); r.Op != OpDelete {
			t.Fatalf("extracted remember-to-forget %q resolved %s, want delete", c.Statement, r.Op)
		}
	}
}

// P1-3R: token-subset NOOP must not lose preference/comparative/role
// reversals or body-negated facts. When in doubt, UPDATE.
func TestResolveRelationReversalsNotNoop(t *testing.T) {
	cases := []struct {
		name string
		mem  TypedMemory
		stmt string
	}{
		{"preference flip",
			TypedMemory{Name: "Tea", Description: "Irfan prefers green tea over black tea in the morning", Type: TypeUser,
				Body: "Irfan prefers green tea over black tea in the morning"},
			"Irfan prefers black tea in the morning"},
		{"comparative reversal",
			TypedMemory{Name: "Tea", Description: "Irfan likes green tea more than coffee every morning", Type: TypeUser,
				Body: "Irfan likes green tea more than coffee every morning"},
			"Irfan likes coffee more than green tea every morning"},
		{"role reversal",
			TypedMemory{Name: "Book", Description: "Alice gave Bob the book yesterday morning", Type: TypeUser,
				Body: "Alice gave Bob the book yesterday morning"},
			"Bob gave Alice the book yesterday"},
		{"body negation",
			TypedMemory{Name: "Tea", Description: "Tea preference", Type: TypeUser,
				Body: "Irfan does not drink green tea in the morning at home"},
			"Irfan drinks green tea in the morning at home"},
	}
	for _, tc := range cases {
		res := ResolveCandidate(Candidate{Statement: tc.stmt, Type: TypeUser}, []TypedMemory{tc.mem})
		if res.Op != OpUpdate {
			t.Errorf("%s: op = %s (%s), want update (not silent noop)", tc.name, res.Op, res.Reason)
		}
	}
	// Exact comparative statement still NOOPs.
	mem := []TypedMemory{{Name: "Tea", Description: "Irfan likes green tea more than coffee every morning", Type: TypeUser,
		Body: "Irfan likes green tea more than coffee every morning"}}
	if res := ResolveCandidate(Candidate{Statement: "Irfan likes green tea more than coffee every morning", Type: TypeUser}, mem); res.Op != OpNoop {
		t.Fatalf("exact comparative op = %s (%s), want noop", res.Op, res.Reason)
	}
}

// P2 (re-review): near-duplicate fires without numeric tokens when one
// copy is a subset of the other, and does not fire on a one-token
// substitution (weekday) even with a shared number. Exact-duplicate
// must not drop the copy carrying distinct history; survivor rank puts
// type (feedback guidance) above provenance; Reason/preview redact
// secret-shaped names and slugs.
func TestConsolidationNearDuplicateBothDirections(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	// Subset copy, no numeric tokens anywhere: near-duplicate fires.
	subset := []TypedMemory{
		{Name: "Deploy A", Description: "deploy process run tests push staging check journal polling errors carefully", Type: TypeProject, UpdatedAt: now,
			Body: "deploy process run tests push staging check journal polling errors carefully tonight"},
		{Name: "Deploy B", Description: "deploy process run tests push staging check journal polling errors", Type: TypeProject, UpdatedAt: now.Add(-time.Hour),
			Body: "deploy process run tests push staging check journal polling errors carefully"},
	}
	if f := ConsolidationPlan(subset, now, 180*24*time.Hour); len(f) != 1 || f[0].Kind != "near-duplicate" {
		t.Fatalf("subset near-duplicate (no numerics) findings = %+v, want one near-duplicate", f)
	}
	// Weekday substitution with a shared number: distinct fact, no drop.
	weekday := []TypedMemory{
		{Name: "Deploy Mon", Description: "deploy the bot every Monday morning after checking the journal polling errors in 2026", Type: TypeProject, UpdatedAt: now,
			Body: "deploy the bot every Monday morning after checking the journal polling errors in 2026 carefully"},
		{Name: "Deploy Tue", Description: "deploy the bot every Tuesday morning after checking the journal polling errors in 2026", Type: TypeProject, UpdatedAt: now.Add(-time.Hour),
			Body: "deploy the bot every Tuesday morning after checking the journal polling errors in 2026 carefully"},
	}
	if f := ConsolidationPlan(weekday, now, 180*24*time.Hour); len(f) != 0 {
		t.Fatalf("weekday-substitution memories proposed for drop: %+v", f)
	}
	// Exact current content, but one copy's history holds a distinct
	// old fact: that copy must never be the drop.
	history := []TypedMemory{
		{Name: "Tea A", Description: "Irfan prefers green tea in the morning", Type: TypeUser, UpdatedAt: now,
			Body: "Irfan prefers green tea in the morning\n\n## History\n\nPrevious version:\nIrfan lived in Dhaka with his family"},
		{Name: "Tea B", Description: "Irfan prefers green tea in the morning", Type: TypeUser, UpdatedAt: now.Add(time.Hour),
			Body: "Irfan prefers green tea in the morning"},
	}
	for _, f := range ConsolidationPlan(history, now, 180*24*time.Hour) {
		if f.DropSlug == "tea-a" {
			t.Fatalf("copy carrying distinct history proposed as drop: %+v", f)
		}
	}
	// Survivor: feedback guidance (model-derived) beats a user note
	// (user provenance) — type outranks provenance.
	typed := []TypedMemory{
		{Name: "Style rule", Description: "Always reply in Bengali", Type: TypeFeedback, Provenance: ProvenanceModelDerived,
			Body: "Always reply in Bengali\nWhy: owner preference\nHow to apply: every reply", UpdatedAt: now.Add(-48 * time.Hour)},
		{Name: "Style note", Description: "Always reply in Bengali", Type: TypeUser, Provenance: ProvenanceUser,
			Body: "Always reply in Bengali\nWhy: owner preference\nHow to apply: every reply", UpdatedAt: now},
	}
	f := ConsolidationPlan(typed, now, 180*24*time.Hour)
	if len(f) != 1 || f[0].KeepSlug != "style-rule" || f[0].DropSlug != "style-note" {
		t.Fatalf("survivor = %+v, want feedback guidance kept over user-provenance note", f)
	}
	// Secret-shaped survivor name: Reason and preview carry neither
	// the secret nor its slug.
	secretNamed := []TypedMemory{
		{Name: "password = hunter2secret", Description: "Irfan prefers green tea in the morning", Type: TypeUser,
			Provenance: ProvenanceUser, Body: "Irfan prefers green tea in the morning", UpdatedAt: now},
		{Name: "Morning tea", Description: "Irfan prefers green tea in the morning", Type: TypeUser,
			Provenance: ProvenanceModelDerived, Body: "Irfan prefers green tea in the morning", UpdatedAt: now.Add(-time.Hour)},
	}
	f = ConsolidationPlan(secretNamed, now, 180*24*time.Hour)
	if len(f) != 1 {
		t.Fatalf("secret-named duplicate findings = %+v, want one", f)
	}
	if strings.Contains(f[0].Reason, "hunter2secret") || strings.Contains(f[0].Reason, "password-hunter2secret") {
		t.Fatalf("consolidation Reason leaks secret name: %q", f[0].Reason)
	}
	preview := RedactedPreview(secretNamed[0])
	if strings.Contains(preview, "hunter2secret") || strings.Contains(preview, "password-hunter2secret") {
		t.Fatalf("redacted preview leaks secret/slug: %q", preview)
	}
	if !strings.Contains(preview, "user") {
		t.Fatalf("redacted preview should still show the memory type: %q", preview)
	}
}
