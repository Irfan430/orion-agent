package memory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The duplicate-fact suite (M-I1 exit gate): the same fact must
// never be stored twice, a changed fact must UPDATE the memory it
// changes, a removal must DELETE it, and a genuinely new fact must
// ADD. Resolution is deterministic — no model call decides this.

func existingTea() []TypedMemory {
	return []TypedMemory{{
		Name:        "Tea preference",
		Description: "Irfan prefers green tea in the morning",
		Type:        TypeUser,
		Body:        "Irfan prefers green tea in the morning.\n\n(Proposed by background review; approved by the owner.)",
		Provenance:  ProvenanceModelDerived,
	}}
}

func TestResolveDuplicateFactIsNoop(t *testing.T) {
	cases := []struct {
		name string
		stmt string
	}{
		{"identical", "Irfan prefers green tea in the morning"},
		{"identical with period and case", "irfan prefers green tea in the morning."},
		{"contained in body", "prefers green tea in the morning"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := ResolveCandidate(Candidate{Statement: tc.stmt, Type: TypeUser}, existingTea())
			if res.Op != OpNoop {
				t.Fatalf("op = %s (%s, sim %.2f), want noop for duplicate fact", res.Op, res.Reason, res.Similarity)
			}
			if res.TargetSlug != "tea-preference" {
				t.Fatalf("target = %q, want tea-preference", res.TargetSlug)
			}
		})
	}
}

func TestResolveChangedFactIsUpdate(t *testing.T) {
	cases := []struct {
		name string
		stmt string
	}{
		{"changed value", "Irfan prefers black tea in the morning"},
		// Reordering is not identity (fix round 3): NOOP is exact
		// ordered equality or ordered containment only, so a
		// reordered statement proposes UPDATE for the owner.
		{"reordered", "In the morning Irfan prefers green tea"},
		{"negation flip", "Irfan does not prefer green tea in the morning"},
		{"refinement adds detail", "Irfan prefers green tea in the morning with ginger and no sugar"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := ResolveCandidate(Candidate{Statement: tc.stmt, Type: TypeUser}, existingTea())
			if res.Op != OpUpdate {
				t.Fatalf("op = %s (%s, sim %.2f), want update", res.Op, res.Reason, res.Similarity)
			}
			if res.TargetSlug != "tea-preference" {
				t.Fatalf("target = %q, want tea-preference", res.TargetSlug)
			}
		})
	}
}

func TestResolveRemovalIsDelete(t *testing.T) {
	res := ResolveCandidate(Candidate{
		Statement: "Irfan no longer prefers green tea in the morning",
		Type:      TypeUser,
	}, existingTea())
	if res.Op != OpDelete || res.TargetSlug != "tea-preference" {
		t.Fatalf("res = %+v, want delete of tea-preference", res)
	}
	// A removal with nothing matching deletes nothing: NOOP, never
	// a DELETE proposal against an unrelated memory.
	res = ResolveCandidate(Candidate{
		Statement: "Irfan no longer rides a bicycle to work",
		Type:      TypeUser,
	}, existingTea())
	if res.Op != OpNoop {
		t.Fatalf("unmatched removal op = %s, want noop", res.Op)
	}
}

func TestResolveNewFactIsAdd(t *testing.T) {
	res := ResolveCandidate(Candidate{
		Statement: "Irfan lives in Kaki Bukit, Singapore",
		Type:      TypeUser,
	}, existingTea())
	if res.Op != OpAdd || res.TargetSlug != "" {
		t.Fatalf("res = %+v, want add with no target", res)
	}
	res = ResolveCandidate(Candidate{Statement: "Irfan lives in Singapore", Type: TypeUser}, nil)
	if res.Op != OpAdd {
		t.Fatalf("empty store op = %s, want add", res.Op)
	}
}

func TestResolveSameTitleChangedBodyIsUpdate(t *testing.T) {
	res := ResolveCandidate(Candidate{
		Title:     "Tea preference",
		Statement: "Coffee only, strong and black",
		Type:      TypeUser,
	}, existingTea())
	if res.Op != OpUpdate || res.TargetSlug != "tea-preference" {
		t.Fatalf("res = %+v, want update of tea-preference (same title = same fact slot)", res)
	}
}

// Within one batch the second copy of a fact resolves against the
// first: duplicate-in-batch is NOOP, and changed-in-batch collapses
// with the pending ADD into a single ADD carrying the final
// statement (fix round 1, P2-5: no proposal may dangle on another
// proposal's apply order), so a batch can never propose the same
// fact twice.
func TestResolveBatchDuplicatesWithinBatch(t *testing.T) {
	cands := []Candidate{
		{Title: "Tea preference", Statement: "Irfan prefers green tea in the morning", Type: TypeUser},
		{Title: "Tea preference", Statement: "Irfan prefers green tea in the morning", Type: TypeUser},
		{Title: "Tea preference", Statement: "Irfan prefers black tea in the morning", Type: TypeUser},
		{Title: "Home", Statement: "Irfan lives in Kaki Bukit", Type: TypeUser},
	}
	res := ResolveBatch(cands, nil)
	want := []ResolutionOp{OpNoop, OpNoop, OpAdd, OpAdd}
	if len(res) != len(want) {
		t.Fatalf("got %d resolutions, want %d", len(res), len(want))
	}
	for i, w := range want {
		if res[i].Op != w {
			t.Fatalf("res[%d].Op = %s (%s), want %s", i, res[i].Op, res[i].Reason, w)
		}
	}
	if !strings.Contains(res[2].Candidate.Statement, "black tea") || res[2].Candidate.Title != "Tea preference" {
		t.Fatalf("collapsed add = %+v, want final black-tea statement under the original title", res[2].Candidate)
	}
}

func TestNeverStoreCategory(t *testing.T) {
	refused := []struct{ name, text, category string }{
		{"openai-style key", "the key is sk-abcdefghijklmnopqrstuvwxyz0123456789", "credential"},
		{"password assignment", "remember password = hunter2secret", "credential"},
		{"api key assignment", "api_key: abcdefgh12345678", "credential"},
		{"private key", "-----BEGIN RSA PRIVATE KEY-----\nMIIB", "credential"},
		{"jwt", "token eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV", "credential"},
		{"credit card", "card 4242 4242 4242 4242 expires soon", "credit-card"},
		{"ssn", "ssn 123-45-6789 on file", "government-id"},
	}
	for _, tc := range refused {
		t.Run("refuse/"+tc.name, func(t *testing.T) {
			cat, bad := NeverStoreCategory(tc.text)
			if !bad || cat != tc.category {
				t.Fatalf("NeverStoreCategory = %q,%v want %q,true", cat, bad, tc.category)
			}
		})
	}
	allowed := []string{
		"Irfan prefers green tea in the morning",
		// Round 38: a label lexeme refuses whatever the syntax,
		// so innocent mentions of one are NOT in this list; the
		// corpora live in pipeline_neverstore_test.go.
		"the parcel is shipping tomorrow",
		"meeting on 2026-12-12 at 4242 words long",
		"order number 1234 5678 shipped yesterday",
	}
	for _, text := range allowed {
		if cat, bad := NeverStoreCategory(text); bad {
			t.Fatalf("NeverStoreCategory(%q) = %q, want allowed", text, cat)
		}
	}
}

func TestHeuristicExtractorUserTurnsOnly(t *testing.T) {
	turns := []SourceTurn{
		{Ref: 1, Role: "assistant", Content: "Remember that I prefer green tea."},
		{Ref: 2, Role: "user", Content: "Remember that I prefer green tea in the morning. The weather is nice."},
		{Ref: 3, Role: "user", Content: "We decided to use Go for the core. মনে রাখো আমি সকালে চা পছন্দ করি।"},
		{Ref: 4, Role: "user", Content: "ok thanks"},
	}
	cands := HeuristicExtractor{}.Extract(turns)
	if len(cands) != 3 {
		t.Fatalf("got %d candidates %+v, want 3", len(cands), cands)
	}
	if cands[0].TurnRef != 2 || !strings.Contains(cands[0].Statement, "prefer green tea") {
		t.Fatalf("cand[0] = %+v, want user turn 2 tea preference without the remember-prefix", cands[0])
	}
	if strings.HasPrefix(strings.ToLower(cands[0].Statement), "remember") {
		t.Fatalf("statement kept the remember prefix: %q", cands[0].Statement)
	}
	if cands[1].Type != TypeProject {
		t.Fatalf("decision candidate type = %s, want project", cands[1].Type)
	}
	for _, c := range cands {
		if c.Confidence <= 0 || c.Confidence > 1 || c.Title == "" {
			t.Fatalf("candidate missing confidence/title: %+v", c)
		}
	}
	// Deterministic: same input, same output.
	again := HeuristicExtractor{}.Extract(turns)
	if len(again) != len(cands) || again[0].Statement != cands[0].Statement {
		t.Fatalf("extraction not deterministic: %+v vs %+v", again, cands)
	}
}

func TestConsolidationPlanDuplicatesAndStale(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	existing := []TypedMemory{
		{Name: "Tea preference", Description: "Irfan prefers green tea in the morning", Type: TypeUser,
			Body: "Irfan prefers green tea in the morning", UpdatedAt: now.Add(-time.Hour)},
		{Name: "Morning tea", Description: "Irfan prefers green tea in the morning", Type: TypeUser,
			Body: "Irfan prefers green tea in the morning", UpdatedAt: now.Add(-48 * time.Hour)},
		{Name: "Old project", Description: "Migration finishes next week", Type: TypeProject,
			Body: "Migration finishes next week", UpdatedAt: now.Add(-200 * 24 * time.Hour)},
		{Name: "Drifted ref", Description: "Board at example", Type: TypeReference,
			Body: "Board at example", UpdatedAt: now, Stale: true},
		{Name: "Home", Description: "Irfan lives in Kaki Bukit", Type: TypeUser,
			Body: "Irfan lives in Kaki Bukit", UpdatedAt: now.Add(-300 * 24 * time.Hour)},
	}
	findings := ConsolidationPlan(existing, now, 180*24*time.Hour)
	byDrop := map[string]ConsolidationFinding{}
	for _, f := range findings {
		byDrop[f.DropSlug] = f
	}
	dup, ok := byDrop["morning-tea"]
	if !ok || dup.Kind != "exact-duplicate" || dup.KeepSlug != "tea-preference" {
		t.Fatalf("duplicate finding = %+v (all %+v), want morning-tea dropped keeping newer tea-preference", dup, findings)
	}
	if f, ok := byDrop["old-project"]; !ok || f.Kind != "stale" {
		t.Fatalf("old project finding = %+v, want stale", f)
	}
	if f, ok := byDrop["drifted-ref"]; !ok || f.Kind != "stale" {
		t.Fatalf("drifted finding = %+v, want stale", f)
	}
	if _, ok := byDrop["home"]; ok {
		t.Fatalf("durable user fact flagged stale by age alone: %+v", findings)
	}
	if _, ok := byDrop["tea-preference"]; ok {
		t.Fatalf("survivor also dropped: %+v", findings)
	}
}

func TestConsolidationDueSchedule(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	if ConsolidationDue(now.Add(-time.Hour), now, 30*24*time.Hour, 50) {
		t.Fatal("ran an hour ago with a 30d interval: not due")
	}
	if !ConsolidationDue(now.Add(-31*24*time.Hour), now, 30*24*time.Hour, 50) {
		t.Fatal("31d since last run: due")
	}
	if !ConsolidationDue(time.Time{}, now, 30*24*time.Hour, 50) {
		t.Fatal("never ran and memories exist: due")
	}
	if ConsolidationDue(time.Time{}, now, 30*24*time.Hour, 0) {
		t.Fatal("no memories: never due")
	}
}

func TestFindForgetTargets(t *testing.T) {
	existing := append(existingTea(),
		TypedMemory{Name: "Home", Description: "Irfan lives in Kaki Bukit", Type: TypeUser, Body: "Irfan lives in Kaki Bukit"},
		TypedMemory{Name: "Tea shop", Description: "Favourite tea shop near work", Type: TypeReference, Body: "Tea shop near work"},
	)
	if got := FindForgetTargets(existing, "tea-preference"); len(got) != 1 || got[0].Name != "Tea preference" {
		t.Fatalf("by slug = %+v, want exactly Tea preference", got)
	}
	if got := FindForgetTargets(existing, "Kaki Bukit"); len(got) != 1 || got[0].Name != "Home" {
		t.Fatalf("by query = %+v, want exactly Home", got)
	}
	if got := FindForgetTargets(existing, "tea"); len(got) != 2 {
		t.Fatalf("ambiguous query = %+v, want 2 candidates for disambiguation", got)
	}
	if got := FindForgetTargets(existing, "nonexistent topic"); len(got) != 0 {
		t.Fatalf("no match = %+v, want empty", got)
	}
	if got := FindForgetTargets(existing, "  "); len(got) != 0 {
		t.Fatalf("empty query = %+v, want empty (never match everything)", got)
	}
}

func TestTypedStoreFootprint(t *testing.T) {
	dir := t.TempDir()
	ts, err := NewTypedStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []TypedMemory{
		{Name: "Tea preference", Description: "Irfan prefers green tea", Type: TypeUser, Body: "Irfan prefers green tea in the morning"},
		{Name: "Deploy", Description: "Deploy on Fridays", Type: TypeProject, Body: "Deploy the bot on Fridays after tests"},
	} {
		if err := ts.Save(m); err != nil {
			t.Fatal(err)
		}
	}
	fp, err := ts.Footprint()
	if err != nil {
		t.Fatal(err)
	}
	if fp.Count != 2 || fp.Bytes <= 0 || fp.EstTokens <= 0 {
		t.Fatalf("footprint = %+v, want 2 memories with bytes and tokens", fp)
	}
	var diskBytes int64
	entries, _ := os.ReadDir(filepath.Join(dir, "memories"))
	for _, e := range entries {
		info, _ := e.Info()
		diskBytes += info.Size()
	}
	if fp.Bytes != diskBytes {
		t.Fatalf("footprint bytes = %d, want on-disk %d", fp.Bytes, diskBytes)
	}
	if fp.ByType[TypeUser].Count != 1 || fp.ByType[TypeProject].Count != 1 {
		t.Fatalf("by-type = %+v, want 1 user + 1 project", fp.ByType)
	}
	if s := fp.String(); !strings.Contains(s, "2 memories") || !strings.Contains(s, "tokens") {
		t.Fatalf("footprint summary = %q", s)
	}
}
