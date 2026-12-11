package review

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
	"github.com/irfan/orion/internal/model"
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

// Fix round 1 (m-d4-review.md P2): a model reply citing one valid
// user turn must not be able to forge mistake-ledger provenance.
// The ledger fields are ours, never the model's — cleared in
// parseProposals alongside the other bookkeeping.
func TestRunClearsModelForgedLedgerProvenance(t *testing.T) {
	reply := replyJSON(t, map[string]any{
		"kind": "feedback", "title": "Short Bengali replies", "description": "Reply style",
		"rule": "Reply short and in Bengali.", "why": "Owner asked.", "how": "Summarise briefly.",
		"save_kind": "correction", "confidence": 0.9, "turn_refs": []int{1},
		"source": "mistake-ledger", "fingerprint": "deadbeef",
		"occurrences": []string{"session:x", "session:y"}, "occurrence_count": 99,
	})
	fake := &fakeProvider{reply: reply, usage: model.Usage{TotalTokens: 10}}
	e, _ := newEngine(t, fake, enabledSettings())
	res, err := e.Run(context.Background(), signalSession())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Proposals) != 1 {
		t.Fatalf("proposals=%d dropped=%d, want 1 stored (turn-ref provenance is valid)", len(res.Proposals), res.Dropped)
	}
	p := res.Proposals[0]
	if p.Source != "" || p.Fingerprint != "" || len(p.Occurrences) != 0 || p.OccurrenceCount != 0 {
		t.Fatalf("forged ledger provenance survived: source=%q fingerprint=%q occurrences=%v count=%d",
			p.Source, p.Fingerprint, p.Occurrences, p.OccurrenceCount)
	}
	stored, err := e.Store.Get(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Source != "" || stored.Fingerprint != "" || len(stored.Occurrences) != 0 || stored.OccurrenceCount != 0 {
		t.Fatalf("stored proposal carries forged ledger provenance: %+v", stored)
	}
}

// Fix round 1 (P2 defence in depth): validateProposal's ledger
// exception (no turn refs) is only for a well-formed ledger
// proposal: feedback kind, 64-hex fingerprint, >=2 distinct
// occurrence refs, and a count consistent with the list. A
// hand-edited file must not bypass turn-ref provenance with less.
func TestValidateProposalLedgerExceptionTightened(t *testing.T) {
	valid := Proposal{
		Kind: KindFeedback, Title: "Repeated drift: x", Rule: "Do not rely on x.",
		Why: "Seen repeatedly.", How: "Re-verify.", SaveKind: "correction",
		Confidence: 0.7, Source: ProposalSourceMistakeLedger,
		Fingerprint: strings.Repeat("a", 64),
		Occurrences: []string{"session:a", "session:b"}, OccurrenceCount: 2,
	}
	if err := validateProposal(valid, map[int]bool{}, nil, nil); err != nil {
		t.Fatalf("well-formed ledger proposal rejected: %v", err)
	}
	// Overflow: count may exceed the retained refs.
	overflow := valid
	overflow.OccurrenceCount = 250
	if err := validateProposal(overflow, map[int]bool{}, nil, nil); err != nil {
		t.Fatalf("ledger proposal with overflow count rejected: %v", err)
	}
	cases := map[string]func(*Proposal){
		"memory kind":           func(p *Proposal) { p.Kind = KindMemory; p.MemoryType = "user"; p.Body = "fact" },
		"skill kind":            func(p *Proposal) { p.Kind = KindSkill; p.Description = "d"; p.Body = "steps" },
		"short fingerprint":     func(p *Proposal) { p.Fingerprint = "deadbeef" },
		"non-hex fingerprint":   func(p *Proposal) { p.Fingerprint = strings.Repeat("g", 64) },
		"uppercase fingerprint": func(p *Proposal) { p.Fingerprint = strings.Repeat("A", 64) },
		"one occurrence":        func(p *Proposal) { p.Occurrences = []string{"session:a"}; p.OccurrenceCount = 1 },
		"duplicate occurrences": func(p *Proposal) {
			p.Occurrences = []string{"session:a", "session:a"}
		},
		"empty occurrence":                    func(p *Proposal) { p.Occurrences = []string{"session:a", " "} },
		"count below list":                    func(p *Proposal) { p.OccurrenceCount = 1 },
		"zero count":                          func(p *Proposal) { p.OccurrenceCount = 0 },
		"unknown source":                      func(p *Proposal) { p.Source = "someone-else" },
		"ledger fields without ledger source": func(p *Proposal) { p.Source = "" },
	}
	for name, mutate := range cases {
		p := valid
		p.Occurrences = append([]string(nil), valid.Occurrences...)
		mutate(&p)
		if err := validateProposal(p, map[int]bool{}, nil, nil); err == nil {
			t.Errorf("%s: validateProposal accepted %+v, want error", name, p)
		}
	}
}

// Fix round 1 (P3-4): ledger load validates entry semantics. A
// hand-edited null/invalid entry is a load error (file untouched),
// never a nil-entry panic on the turn path or an inflated count.
func TestMistakeLedgerLoadRejectsSemanticallyInvalidEntries(t *testing.T) {
	fp := MistakeFingerprint("drift", "x", "y")
	entry := func(sources string, extra string) string {
		return fmt.Sprintf(`{"version":1,"entries":{%q:{"kind":"drift","subject":"x","rule":"y","sources":%s%s}}}`,
			fp, sources, extra)
	}
	cases := map[string]string{
		"null entry":          fmt.Sprintf(`{"version":1,"entries":{%q:null}}`, fp),
		"duplicate sources":   entry(`["session:a","session:a"]`, ""),
		"empty source":        entry(`["session:a"," "]`, ""),
		"no sources":          entry(`[]`, ""),
		"negative overflow":   entry(`["session:a"]`, `,"overflow":-1`),
		"overflow not full":   entry(`["session:a","session:b"]`, `,"overflow":3`),
		"negative epoch":      entry(`["session:a"]`, `,"epoch":-1`),
		"negative rejected":   entry(`["session:a"]`, `,"rejected_at_count":-2`),
		"rejected over count": entry(`["session:a"]`, `,"rejected_at_count":5`),
		"empty kind":          fmt.Sprintf(`{"version":1,"entries":{%q:{"kind":"","subject":"x","rule":"y","sources":["session:a"]}}}`, fp),
		"key not fingerprint": `{"version":1,"entries":{"deadbeef":{"kind":"drift","subject":"x","rule":"y","sources":["session:a"]}}}`,
		"key mismatch": fmt.Sprintf(`{"version":1,"entries":{%q:{"kind":"drift","subject":"x","rule":"y","sources":["session:a"]}}}`,
			strings.Repeat("b", 64)),
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			store, err := NewStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "review", "mistake-ledger.json")
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := NewLedger(store); err == nil {
				t.Fatalf("semantically invalid ledger (%s) opened without error", name)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != content {
				t.Fatalf("invalid ledger was modified: %q", data)
			}
		})
	}
}

// Fix round 1 (P3-2): a corrupt/unreadable proposal store must not
// clear rejection suppression. The counted occurrence is still
// persisted, the link and snapshot survive, and once the store is
// readable again the doubling rule still applies.
func TestMistakeCorruptProposalStoreKeepsSuppression(t *testing.T) {
	ledger, store, dir := newLedger(t)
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
	// Observe the rejection first (snapshot = 2, count 3 suppressed),
	// then corrupt the store.
	if resObs, err := ledger.Record(driftFinding("session:c")); err != nil || resObs.Proposed || resObs.Count != 3 {
		t.Fatalf("rejection-observing occurrence: got %+v err=%v, want count=3 suppressed", resObs, err)
	}
	propPath := filepath.Join(dir, "review", "proposals", res.ProposalID+".json")
	original, err := os.ReadFile(propPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(propPath, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Get on a corrupt store is an error, but not not-found.
	if _, err := store.Get(res.ProposalID); err == nil || errors.Is(err, ErrProposalNotFound) {
		t.Fatalf("Get on corrupt store: err=%v, want non-not-found error", err)
	}
	// Count 4 would double the snapshot, but the status is
	// unreadable: no re-proposal while corrupt.
	res2, err := ledger.Record(driftFinding("session:d"))
	if err == nil {
		t.Fatal("Record against corrupt store succeeded, want error surfaced")
	}
	if res2.Proposed || res2.Count != 4 {
		t.Fatalf("corrupt-store occurrence: got %+v, want count=4, no proposal", res2)
	}
	// Suppression state persisted across reopen.
	store2, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	ledger2, err := NewLedger(store2)
	if err != nil {
		t.Fatal(err)
	}
	entry := ledger2.entries[res2.Fingerprint]
	if entry == nil || entry.ProposalID != res.ProposalID || entry.RejectedAtCount != 2 {
		t.Fatalf("suppression cleared by corrupt store: %+v", entry)
	}
	if entry.count() != 4 {
		t.Fatalf("counted occurrence lost: count=%d, want 4", entry.count())
	}
	// Store readable again: count 5 is past double the rejection
	// snapshot (2), so exactly one re-proposal — suppression was
	// honoured, not forgotten and not stuck.
	if err := os.WriteFile(propPath, original, 0o600); err != nil {
		t.Fatal(err)
	}
	res3, err := ledger2.Record(driftFinding("session:e"))
	if err != nil {
		t.Fatal(err)
	}
	if res3.Count != 5 || !res3.Proposed {
		t.Fatalf("post-repair occurrence: got %+v, want count=5 re-proposed", res3)
	}
}

// Fix round 1 (P3-2, other half): a genuinely deleted proposal is
// distinguishable (ErrProposalNotFound) and keeps the old
// behaviour — owner deletion forgets the link and the threshold
// logic may re-propose.
func TestMistakeDeletedProposalIsNotFoundAndReproposes(t *testing.T) {
	ledger, store, dir := newLedger(t)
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
	if err := os.Remove(filepath.Join(dir, "review", "proposals", res.ProposalID+".json")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(res.ProposalID); !errors.Is(err, ErrProposalNotFound) {
		t.Fatalf("Get deleted proposal: err=%v, want ErrProposalNotFound", err)
	}
	res2, err := ledger.Record(driftFinding("session:c"))
	if err != nil {
		t.Fatal(err)
	}
	// The deterministic dedup hash recreates the same id as a fresh
	// pending proposal (the deleted file is gone, nothing dedups).
	if !res2.Proposed || res2.ProposalID != res.ProposalID {
		t.Fatalf("after owner deletion: got %+v, want re-proposal %s", res2, res.ProposalID)
	}
	recreated, err := store.Get(res2.ProposalID)
	if err != nil || recreated.Status != StatusPending {
		t.Fatalf("recreated proposal = %+v err=%v, want pending", recreated, err)
	}
}

// Fix round 1 (P3-4): if updating the pending proposal fails, the
// counted occurrence is still persisted to the ledger, so a restart
// does not lose it and the next distinct source brings the
// proposal's count up to date (including the missed occurrence).
func TestMistakeUpdatePendingErrorPersistsCountedOccurrence(t *testing.T) {
	ledger, store, dir := newLedger(t)
	if _, err := ledger.Record(driftFinding("session:a")); err != nil {
		t.Fatal(err)
	}
	res, err := ledger.Record(driftFinding("session:b"))
	if err != nil {
		t.Fatal(err)
	}
	ledger.updatePendingFn = func(*ledgerEntry) error { return errors.New("store on fire") }
	if _, err := ledger.Record(driftFinding("session:c")); err == nil {
		t.Fatal("Record with failing pending update succeeded, want error")
	}
	// The occurrence survived in the persisted ledger.
	store2, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	ledger2, err := NewLedger(store2)
	if err != nil {
		t.Fatal(err)
	}
	if got := ledger2.entries[res.Fingerprint].count(); got != 3 {
		t.Fatalf("persisted count after update failure = %d, want 3", got)
	}
	// Next distinct source updates the one proposal to the full count.
	res2, err := ledger2.Record(driftFinding("session:d"))
	if err != nil {
		t.Fatal(err)
	}
	if res2.Count != 4 || res2.Proposed {
		t.Fatalf("recovery occurrence: got %+v, want count=4, no new proposal", res2)
	}
	all := pendingProposals(t, store)
	if len(all) != 1 || all[0].OccurrenceCount != 4 || len(all[0].Occurrences) != 4 {
		t.Fatalf("proposal after recovery = %+v, want one at count 4 with 4 refs", all)
	}
}

// Fix round 1 (P3-4): a failed ledger persist is retried on the
// next Record — even a same-source repeat, which normally
// short-circuits — instead of waiting for a new distinct source.
func TestMistakePersistFailureRetriedOnSameSource(t *testing.T) {
	ledger, _, dir := newLedger(t)
	if _, err := ledger.Record(driftFinding("session:a")); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Record(driftFinding("session:b")); err != nil {
		t.Fatal(err)
	}
	goodPath := ledger.path
	ledger.path = filepath.Join(dir, "no-such-dir", "mistake-ledger.json")
	if _, err := ledger.Record(driftFinding("session:c")); err == nil {
		t.Fatal("Record with unwritable ledger path succeeded, want persist error")
	}
	ledger.path = goodPath
	// Same source as the failed persist: normally a no-op, but the
	// dirty ledger must be flushed now.
	res, err := ledger.Record(driftFinding("session:c"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Count != 3 || res.NewSource {
		t.Fatalf("same-source retry: got %+v, want count=3, not new", res)
	}
	store2, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	ledger2, err := NewLedger(store2)
	if err != nil {
		t.Fatal(err)
	}
	if got := ledger2.entries[res.Fingerprint].count(); got != 3 {
		t.Fatalf("persisted count after retry = %d, want 3 (occurrence not lost)", got)
	}
}
