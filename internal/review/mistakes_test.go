package review

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
)

// M-D4 (P3-3): deterministic mistake ledger. The exit check from the
// plan: the same drift injected twice from distinct sessions creates
// exactly one feedback proposal; once creates none; a third distinct
// occurrence still leaves one proposal, with count=3.

func driftFinding(source string) Finding {
	return Finding{
		Kind:    "drift",
		Subject: "deploy-notes",
		Rule:    "Do not rely on memory \"deploy-notes\" without re-verifying its references (flag:--old-flag) against the current tree.",
		Source:  source,
	}
}

func newLedger(t *testing.T) (*Ledger, *Store, string) {
	t.Helper()
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := NewLedger(store)
	if err != nil {
		t.Fatal(err)
	}
	return ledger, store, dir
}

func pendingProposals(t *testing.T, store *Store) []Proposal {
	t.Helper()
	all, err := store.List("")
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func TestMistakeOnceCreatesNoProposal(t *testing.T) {
	ledger, store, _ := newLedger(t)
	res, err := ledger.Record(driftFinding("session:a"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 1 || res.Proposed || res.ProposalID != "" {
		t.Fatalf("first occurrence: got %+v, want count=1, no proposal", res)
	}
	if got := pendingProposals(t, store); len(got) != 0 {
		t.Fatalf("proposals after one occurrence = %d, want 0", len(got))
	}
}

func TestMistakeTwiceDistinctSessionsCreatesOneFeedbackProposal(t *testing.T) {
	ledger, store, _ := newLedger(t)
	if _, err := ledger.Record(driftFinding("session:a")); err != nil {
		t.Fatal(err)
	}
	res, err := ledger.Record(driftFinding("session:b"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 2 || !res.Proposed || res.ProposalID == "" {
		t.Fatalf("second distinct occurrence: got %+v, want count=2 and a proposal", res)
	}
	all := pendingProposals(t, store)
	if len(all) != 1 {
		t.Fatalf("proposals = %d, want exactly 1", len(all))
	}
	p := all[0]
	if p.ID != res.ProposalID || p.Kind != KindFeedback || p.Status != StatusPending {
		t.Fatalf("proposal = %+v, want pending feedback with id %s", p, res.ProposalID)
	}
	if p.Source != ProposalSourceMistakeLedger || p.Fingerprint != res.Fingerprint {
		t.Fatalf("proposal provenance source=%q fingerprint=%q, want %q/%q",
			p.Source, p.Fingerprint, ProposalSourceMistakeLedger, res.Fingerprint)
	}
	if p.OccurrenceCount != 2 || len(p.Occurrences) != 2 ||
		p.Occurrences[0] != "session:a" || p.Occurrences[1] != "session:b" {
		t.Fatalf("proposal occurrences = %v (count %d), want [session:a session:b] count 2",
			p.Occurrences, p.OccurrenceCount)
	}
	if len(p.TurnRefs) != 0 {
		t.Fatalf("ledger proposal turn_refs = %v, want none (occurrence refs are the provenance)", p.TurnRefs)
	}
	if p.Confidence != 0.7 {
		t.Fatalf("confidence at count=2 = %v, want 0.7", p.Confidence)
	}
	if p.Rule == "" || p.Why == "" || p.How == "" {
		t.Fatalf("feedback proposal missing rule/why/how: %+v", p)
	}
}

func TestMistakeSameSessionRepeatsCountOnceThirdDistinctUpdatesCount(t *testing.T) {
	ledger, store, _ := newLedger(t)
	for i := 0; i < 3; i++ {
		res, err := ledger.Record(driftFinding("session:a"))
		if err != nil {
			t.Fatal(err)
		}
		if res.Count != 1 {
			t.Fatalf("same-session repeat %d: count = %d, want 1", i, res.Count)
		}
		if i > 0 && res.NewSource {
			t.Fatalf("same-session repeat %d reported as new source", i)
		}
	}
	if got := pendingProposals(t, store); len(got) != 0 {
		t.Fatalf("proposals after same-session repeats = %d, want 0", len(got))
	}
	if _, err := ledger.Record(driftFinding("session:b")); err != nil {
		t.Fatal(err)
	}
	res, err := ledger.Record(driftFinding("session:c"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 3 || res.Proposed {
		t.Fatalf("third distinct occurrence: got %+v, want count=3, no new proposal", res)
	}
	all := pendingProposals(t, store)
	if len(all) != 1 {
		t.Fatalf("proposals after third occurrence = %d, want still 1", len(all))
	}
	p := all[0]
	if p.OccurrenceCount != 3 || len(p.Occurrences) != 3 {
		t.Fatalf("proposal count = %d occurrences %v, want 3/3", p.OccurrenceCount, p.Occurrences)
	}
	if p.Confidence != 0.8 {
		t.Fatalf("confidence at count=3 = %v, want 0.8 (scales with count)", p.Confidence)
	}
	if p.Status != StatusPending {
		t.Fatalf("proposal status = %s, want pending", p.Status)
	}
}

func TestMistakeFingerprintNormalisesCaseAndWhitespace(t *testing.T) {
	ledger, store, _ := newLedger(t)
	a := driftFinding("session:a")
	b := Finding{
		Kind:    "  DRIFT ",
		Subject: "Deploy-Notes",
		Rule:    "do   not rely on memory \"deploy-notes\" without\nre-verifying its references (flag:--old-flag) against the current tree.",
		Source:  "session:b",
	}
	if MistakeFingerprint(a.Kind, a.Subject, a.Rule) != MistakeFingerprint(b.Kind, b.Subject, b.Rule) {
		t.Fatal("fingerprints differ for case/whitespace variants of the same finding")
	}
	if _, err := ledger.Record(a); err != nil {
		t.Fatal(err)
	}
	res, err := ledger.Record(b)
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 2 || !res.Proposed {
		t.Fatalf("normalised repeat: got %+v, want count=2 with proposal", res)
	}
	if got := pendingProposals(t, store); len(got) != 1 {
		t.Fatalf("proposals = %d, want 1", len(got))
	}
}

func TestMistakeDifferentRuleIsDifferentMistake(t *testing.T) {
	ledger, store, _ := newLedger(t)
	a := driftFinding("session:a")
	b := driftFinding("session:b")
	b.Rule = "Do not rely on memory \"deploy-notes\" without re-verifying its references (file:gone.go) against the current tree."
	for _, f := range []Finding{a, b} {
		res, err := ledger.Record(f)
		if err != nil {
			t.Fatal(err)
		}
		if res.Count != 1 || res.Proposed {
			t.Fatalf("distinct mistake: got %+v, want count=1 no proposal", res)
		}
	}
	if got := pendingProposals(t, store); len(got) != 0 {
		t.Fatalf("proposals = %d, want 0", len(got))
	}
}

func TestMistakeRejectedSuppressedUntilCountDoubles(t *testing.T) {
	ledger, store, _ := newLedger(t)
	engine := &Engine{Store: store}
	if _, err := ledger.Record(driftFinding("session:a")); err != nil {
		t.Fatal(err)
	}
	res, err := ledger.Record(driftFinding("session:b"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Reject(res.ProposalID); err != nil {
		t.Fatal(err)
	}
	// Third distinct occurrence: rejected at count=2, 3 < 4, suppressed.
	res, err = ledger.Record(driftFinding("session:c"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 3 || res.Proposed || res.Suppressed == "" {
		t.Fatalf("post-reject occurrence: got %+v, want count=3 suppressed", res)
	}
	if got := pendingProposals(t, store); len(got) != 1 {
		t.Fatalf("proposals after suppressed repeat = %d, want 1 (the rejected one)", len(got))
	}
	// Fourth: count doubled since rejection (2 -> 4), re-propose once.
	res, err = ledger.Record(driftFinding("session:d"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 4 || !res.Proposed {
		t.Fatalf("doubled occurrence: got %+v, want count=4 and a fresh proposal", res)
	}
	all := pendingProposals(t, store)
	if len(all) != 2 {
		t.Fatalf("proposals after doubling = %d, want 2 (rejected + new pending)", len(all))
	}
	var pending []Proposal
	for _, p := range all {
		if p.Status == StatusPending {
			pending = append(pending, p)
		}
	}
	if len(pending) != 1 || pending[0].ID != res.ProposalID || pending[0].OccurrenceCount != 4 {
		t.Fatalf("pending after doubling = %+v, want the new proposal at count 4", pending)
	}
	// Fifth: updates the new pending proposal, no third proposal.
	res, err = ledger.Record(driftFinding("session:e"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 5 || res.Proposed {
		t.Fatalf("fifth occurrence: got %+v, want count=5 no new proposal", res)
	}
	if got := pendingProposals(t, store); len(got) != 2 {
		t.Fatalf("proposals after fifth = %d, want 2", len(got))
	}
}

func TestMistakeAppliedNeverReproposed(t *testing.T) {
	ledger, store, dir := newLedger(t)
	typed, err := memory.NewTypedStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	engine := &Engine{Store: store, Typed: typed}
	if _, err := ledger.Record(driftFinding("session:a")); err != nil {
		t.Fatal(err)
	}
	res, err := ledger.Record(driftFinding("session:b"))
	if err != nil {
		t.Fatal(err)
	}
	applied, err := engine.Apply(res.ProposalID)
	if err != nil {
		t.Fatal(err)
	}
	if applied.Status != StatusApplied || applied.AppliedTarget == "" {
		t.Fatalf("applied = %+v, want applied with target", applied)
	}
	// The feedback memory the owner approved now exists.
	if _, found, err := typed.Load(applied.Title); err != nil || !found {
		t.Fatalf("applied feedback memory not in typed store: found=%v err=%v", found, err)
	}
	for _, src := range []string{"session:c", "session:d", "session:e", "session:f"} {
		res, err = ledger.Record(driftFinding(src))
		if err != nil {
			t.Fatal(err)
		}
		if res.Proposed {
			t.Fatalf("occurrence %s after apply proposed again: %+v", src, res)
		}
	}
	if got := pendingProposals(t, store); len(got) != 1 {
		t.Fatalf("proposals after apply + repeats = %d, want 1", len(got))
	}
}

func TestMistakeLedgerPersistsAcrossReopen(t *testing.T) {
	ledger, _, dir := newLedger(t)
	if _, err := ledger.Record(driftFinding("session:a")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "review", "mistake-ledger.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("ledger file mode = %o, want 600", info.Mode().Perm())
	}
	store2, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	ledger2, err := NewLedger(store2)
	if err != nil {
		t.Fatal(err)
	}
	// Same source after reopen still counts once; a distinct one proposes.
	res, err := ledger2.Record(driftFinding("session:a"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 1 || res.NewSource {
		t.Fatalf("same source after reopen: got %+v, want count=1 not new", res)
	}
	res, err = ledger2.Record(driftFinding("session:b"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 2 || !res.Proposed {
		t.Fatalf("distinct source after reopen: got %+v, want count=2 proposed", res)
	}
}

func TestMistakeCorruptLedgerIsAnErrorNotAWipe(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "review", "mistake-ledger.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewLedger(store); err == nil {
		t.Fatal("corrupt ledger opened without error")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "{not json" {
		t.Fatalf("corrupt ledger was modified: %q", data)
	}
}

func TestMistakeInvalidFindingRejected(t *testing.T) {
	ledger, store, _ := newLedger(t)
	for _, f := range []Finding{
		{Kind: "", Subject: "x", Rule: "y", Source: "session:a"},
		{Kind: "drift", Subject: " ", Rule: "y", Source: "session:a"},
		{Kind: "drift", Subject: "x", Rule: "", Source: "session:a"},
		{Kind: "drift", Subject: "x", Rule: "y", Source: "  "},
	} {
		if _, err := ledger.Record(f); err == nil {
			t.Fatalf("invalid finding %+v recorded without error", f)
		}
	}
	if got := pendingProposals(t, store); len(got) != 0 {
		t.Fatalf("proposals from invalid findings = %d, want 0", len(got))
	}
}

func TestMistakeConfidenceCapsWithCount(t *testing.T) {
	ledger, store, _ := newLedger(t)
	for i := 0; i < 8; i++ {
		if _, err := ledger.Record(driftFinding("session:" + string(rune('a'+i)))); err != nil {
			t.Fatal(err)
		}
	}
	all := pendingProposals(t, store)
	if len(all) != 1 {
		t.Fatalf("proposals = %d, want 1", len(all))
	}
	if all[0].OccurrenceCount != 8 || all[0].Confidence != 0.95 {
		t.Fatalf("count=%d confidence=%v, want 8 / 0.95 cap", all[0].OccurrenceCount, all[0].Confidence)
	}
	if !strings.Contains(all[0].Why, "distinct") {
		t.Fatalf("why does not explain distinct-source counting: %q", all[0].Why)
	}
}
