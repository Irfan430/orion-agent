package memory

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// Fix round 1 regression tests (m-i1-review.md). Probe examples are
// taken from the review verbatim where it gives them.

// P1-1: prose secrets/IDs must be refused; innocent facts that merely
// mention passwords/IDs must not be.
func TestNeverStoreProseSecrets(t *testing.T) {
	refused := []string{
		"my wifi password is BlueTiger42",
		"the password is hunter2secret",
		"password hunter2secret",
		"Remember my wifi password is BlueTiger42 please",
		"my bKash PIN is 4821",
		"otp code is 918273",
		"the verification code is 482913",
		"cvv 123",
		"my NID number is 1234567890123",
		"my passport number is A01234567",
		"my NRIC is S1234567A",
		"NRIC S1234567A on file",
		"my bank account number is 12345678901234",
		"IBAN DE89370400440532013000",
		"iban DE89 3704 0044 0532 0130 00",
		"card 4242.4242.4242.4242",
		"ssn 123 45 6789",
		"private key " + strings.Repeat("a1", 32),
		strings.Repeat("ab", 32), // bare 64-char hex
		"seed phrase abandon ability able about above absent absorb abstract absurd abuse access accident",
		"abandon ability able about above absent absorb abstract absurd abuse access accident",
		"BEGIN PRIVATE KEY MIIEvQIBADANBg",
		"my api key is abcdef123456",
		"the secret is correcthorsebatterystaple",
		"e-TIN is 123456789012",
		"driving licence number is DL12345678",
	}
	for _, text := range refused {
		if cat, bad := NeverStoreCategory(text); !bad || cat == "" {
			t.Errorf("NeverStoreCategory(%q) = %q,%v, want refused with category", text, cat, bad)
		}
	}
	allowed := []string{
		"Irfan prefers green tea in the morning",
		"the password is hard to remember, use a manager",
		"I changed my password yesterday",
		"my password manager is Bitwarden",
		"password policy requires twelve characters",
		"a PIN is required at checkout",
		"the otp is sent to my phone",
		"the cvv is on the back of the card",
		"my passport expires in 2028",
		"the NID office is in Sherpur",
		"my bank account is with DBBL",
		"the card is in my wallet",
		"I pinned the note about the meeting",
		"meeting on 2026-12-12 at 4242 words long",
		"order number 1234 5678 9012 shipped",
		"the seed phrase is stored offline",
		"I live in Kaki Bukit and work as a surveyor in Singapore",
		"git commit abc1234 fixed the deploy",
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Errorf("NeverStoreCategory(%q) = %q, want allowed (false positive)", text, cat)
		}
	}
}

// P1-4: "never forget" / "don't want to forget" is keep-this phrasing,
// never a DELETE.
func TestNeverForgetIsNotDelete(t *testing.T) {
	for _, stmt := range []string{
		"Never forget that I prefer green tea in the morning.",
		"I don't want to forget that I prefer green tea in the morning.",
		"Please never forget my tea preference: green tea in the morning.",
	} {
		cands := HeuristicExtractor{}.Extract([]SourceTurn{{Ref: 1, Role: "user", Content: stmt}})
		for _, c := range cands {
			res := ResolveCandidate(c, existingTea())
			if res.Op == OpDelete {
				t.Fatalf("%q extracted %+v resolved DELETE of %s, want keep", stmt, c, res.TargetSlug)
			}
		}
		// Also direct resolution of the verbatim statement.
		res := ResolveCandidate(Candidate{Statement: stmt, Type: TypeUser}, existingTea())
		if res.Op == OpDelete {
			t.Fatalf("verbatim %q resolved DELETE, want keep", stmt)
		}
	}
	// Genuine removal still deletes.
	res := ResolveCandidate(Candidate{Statement: "Forget that I prefer green tea in the morning", Type: TypeUser}, existingTea())
	if res.Op != OpDelete {
		t.Fatalf("imperative forget op = %s (%s), want delete", res.Op, res.Reason)
	}
}

// P1-5: false NOOPs lose changed facts. When in doubt, UPDATE.
func TestResolveFalseNoopGuards(t *testing.T) {
	// History containment: current fact is black tea, history holds
	// green; re-asserting green is a revert (UPDATE), not a NOOP.
	reverted := []TypedMemory{{
		Name: "Tea preference", Description: "Irfan prefers black tea in the morning",
		Type: TypeUser,
		Body: "Irfan prefers black tea in the morning\n\n## History\n\nPrevious version:\nIrfan prefers green tea in the morning",
	}}
	if res := ResolveCandidate(Candidate{Statement: "Irfan prefers green tea in the morning", Type: TypeUser}, reverted); res.Op != OpUpdate {
		t.Fatalf("history revert op = %s (%s), want update", res.Op, res.Reason)
	}
	// Slug path: same-title negation flip must not NOOP.
	long := []TypedMemory{{
		Name: "Tea preference", Description: "Irfan drinks green tea every morning at home before leaving for work in Singapore daily",
		Type: TypeUser, Body: "Irfan drinks green tea every morning at home before leaving for work in Singapore daily",
	}}
	res := ResolveCandidate(Candidate{Title: "Tea preference", Statement: "Irfan never drinks green tea every morning at home before leaving for work in Singapore daily", Type: TypeUser}, long)
	if res.Op != OpUpdate {
		t.Fatalf("slug negation flip op = %s (%s sim %.2f), want update", res.Op, res.Reason, res.Similarity)
	}
	// Slug path: same-title refinement must not NOOP.
	res = ResolveCandidate(Candidate{Title: "Tea preference", Statement: "Irfan prefers green tea in the morning with ginger", Type: TypeUser}, existingTea())
	if res.Op != OpUpdate {
		t.Fatalf("slug refinement op = %s (%s), want update", res.Op, res.Reason)
	}
	// A "not" elsewhere in the body must not defeat the flip check.
	bodyNot := []TypedMemory{{
		Name: "Tea preference", Description: "Irfan prefers green tea in the morning",
		Type: TypeUser, Body: "Irfan prefers green tea in the morning. He does not like coffee.",
	}}
	res = ResolveCandidate(Candidate{Statement: "Irfan does not prefer green tea in the morning", Type: TypeUser}, bodyNot)
	if res.Op != OpUpdate {
		t.Fatalf("flip with body-not op = %s (%s), want update", res.Op, res.Reason)
	}
	// Short subset statement against a long body is not identity.
	res = ResolveCandidate(Candidate{Statement: "drinks green tea", Type: TypeUser}, long)
	if res.Op == OpNoop {
		t.Fatalf("short subset NOOPed against long body (%s)", res.Reason)
	}
	// One changed content word in a long statement is an update.
	res = ResolveCandidate(Candidate{Title: "Tea preference", Statement: "Irfan drinks green tea every morning at home before leaving for work in Malaysia daily", Type: TypeUser}, long)
	if res.Op != OpUpdate {
		t.Fatalf("one-word change op = %s (%s sim %.2f), want update", res.Op, res.Reason, res.Similarity)
	}
	// Exact duplicate still NOOPs (guard against overcorrection).
	res = ResolveCandidate(Candidate{Title: "Tea preference", Statement: "Irfan prefers green tea in the morning", Type: TypeUser}, existingTea())
	if res.Op != OpNoop {
		t.Fatalf("exact duplicate op = %s (%s), want noop", res.Op, res.Reason)
	}
}

// P2-5: batch resolutions must not dangle: ADD+DELETE cancels,
// ADD+UPDATE collapses to one ADD, DELETE+re-ADD collapses to UPDATE.
func TestResolveBatchCollapsesDependentOps(t *testing.T) {
	res := ResolveBatch([]Candidate{
		{Title: "Home", Statement: "Irfan lives in Kaki Bukit", Type: TypeUser},
		{Statement: "Irfan no longer lives in Kaki Bukit", Type: TypeUser},
	}, nil)
	for i, r := range res {
		if r.Op == OpAdd || r.Op == OpDelete {
			t.Fatalf("add+delete batch res[%d] = %s, want both cancelled to noop: %+v", i, r.Op, res)
		}
	}
	res = ResolveBatch([]Candidate{
		{Title: "Tea preference", Statement: "Irfan prefers green tea in the morning", Type: TypeUser},
		{Title: "Tea preference", Statement: "Irfan prefers black tea in the morning", Type: TypeUser},
	}, nil)
	adds := 0
	for _, r := range res {
		if r.Op == OpAdd {
			adds++
			if !strings.Contains(r.Candidate.Statement, "black tea") {
				t.Fatalf("collapsed add carries %q, want final black-tea statement", r.Candidate.Statement)
			}
		}
		if r.Op == OpUpdate || r.Op == OpDelete {
			t.Fatalf("add+update batch left dependent %s: %+v", r.Op, res)
		}
	}
	if adds != 1 {
		t.Fatalf("add+update batch adds = %d, want exactly 1: %+v", adds, res)
	}
	res = ResolveBatch([]Candidate{
		{Statement: "Irfan no longer prefers green tea in the morning", Type: TypeUser},
		{Title: "Tea preference", Statement: "Irfan prefers black tea in the morning", Type: TypeUser},
	}, existingTea())
	updates := 0
	for _, r := range res {
		if r.Op == OpDelete || r.Op == OpAdd {
			t.Fatalf("delete+re-add batch left order-dependent %s: %+v", r.Op, res)
		}
		if r.Op == OpUpdate {
			updates++
		}
	}
	if updates != 1 {
		t.Fatalf("delete+re-add updates = %d, want 1: %+v", updates, res)
	}
}

// P2-6: consolidation must not drop distinct facts; survivor choice is
// provenance/type-aware; drift-stale never drops user/feedback.
func TestConsolidationDistinctFactsSurvive(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	// Same description, different bodies with distinct details.
	sameDesc := []TypedMemory{
		{Name: "Deploy A", Description: "Deploy process", Type: TypeProject, UpdatedAt: now,
			Body: "Deploy process: run tests, push to staging, check the journal for polling errors"},
		{Name: "Deploy B", Description: "Deploy process", Type: TypeProject, UpdatedAt: now.Add(-time.Hour),
			Body: "Deploy process: tag the release, notify the group, watch the error rate for an hour"},
	}
	if f := ConsolidationPlan(sameDesc, now, 180*24*time.Hour); len(f) != 0 {
		t.Fatalf("same-description distinct bodies proposed for drop: %+v", f)
	}
	// Near-identical except the date: distinct facts.
	dates := []TypedMemory{
		{Name: "Meeting A", Description: "Team meeting on 2026-12-12 in the office with the whole crew", Type: TypeProject, UpdatedAt: now,
			Body: "Team meeting on 2026-12-12 in the office with the whole crew"},
		{Name: "Meeting B", Description: "Team meeting on 2026-12-13 in the office with the whole crew", Type: TypeProject, UpdatedAt: now.Add(-time.Hour),
			Body: "Team meeting on 2026-12-13 in the office with the whole crew"},
	}
	if f := ConsolidationPlan(dates, now, 180*24*time.Hour); len(f) != 0 {
		t.Fatalf("date-differing memories proposed for drop: %+v", f)
	}
	// Survivor: user-provenance feedback guidance beats a newer
	// model-derived copy.
	dup := []TypedMemory{
		{Name: "Style rule", Description: "Always reply in Bengali", Type: TypeFeedback, Provenance: ProvenanceUser,
			Body: "Always reply in Bengali\nWhy: owner preference\nHow to apply: every reply", UpdatedAt: now.Add(-48 * time.Hour)},
		{Name: "Style note", Description: "Always reply in Bengali", Type: TypeUser, Provenance: ProvenanceModelDerived,
			Body: "Always reply in Bengali\nWhy: owner preference\nHow to apply: every reply", UpdatedAt: now},
	}
	f := ConsolidationPlan(dup, now, 180*24*time.Hour)
	if len(f) != 1 || f[0].DropSlug != "style-note" || f[0].KeepSlug != "style-rule" {
		t.Fatalf("survivor choice = %+v, want feedback/user copy kept", f)
	}
	// Drift-stale user/feedback memories are never proposed for drop.
	stale := []TypedMemory{
		{Name: "Home", Description: "Irfan lives in Kaki Bukit", Type: TypeUser, Body: "x", Stale: true, UpdatedAt: now},
		{Name: "Rule", Description: "Reply in Bengali", Type: TypeFeedback, Body: "x", Stale: true, UpdatedAt: now},
		{Name: "Board", Description: "Board at example", Type: TypeReference, Body: "x", Stale: true, UpdatedAt: now},
	}
	f = ConsolidationPlan(stale, now, 180*24*time.Hour)
	if len(f) != 1 || f[0].DropSlug != "board" {
		t.Fatalf("drift-stale findings = %+v, want only the reference memory", f)
	}
}

// P3: forget substring matching must respect word boundaries; exact
// slug collisions are ambiguous, not first-wins.
func TestFindForgetTargetsWordBoundaries(t *testing.T) {
	existing := []TypedMemory{
		{Name: "Food", Description: "Irfan likes steak", Type: TypeUser, Body: "Irfan likes steak"},
	}
	if got := FindForgetTargets(existing, "tea"); len(got) != 0 {
		t.Fatalf("query tea matched steak memory: %+v", got)
	}
	colliding := []TypedMemory{
		{Name: "Tea preference", Description: "green", Type: TypeUser, Body: "green"},
		{Name: "Tea Preference!", Description: "black", Type: TypeUser, Body: "black"},
	}
	if got := FindForgetTargets(colliding, "tea-preference"); len(got) != 2 {
		t.Fatalf("slug collision = %+v, want both for disambiguation", got)
	}
}

// P3: Slugify truncation must not split a UTF-8 rune.
func TestSlugifyRuneSafeTruncation(t *testing.T) {
	slug := Slugify(strings.Repeat("চা", 80))
	if !utf8.ValidString(slug) {
		t.Fatalf("slug is invalid UTF-8: %q", slug)
	}
	if len([]rune(slug)) > 100 {
		t.Fatalf("slug %d runes, want <=100", len([]rune(slug)))
	}
}
