package review

import (
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
)

// Fix round 24 (m-i1-review.md round-23 re-review, P2):
// descriptive innocents must be storable end-to-end, not
// just scan-allowed — the derived title/description/body
// repetition must not re-trigger never-store at proposal
// validation. Secret shapes still refuse before proposal
// on both paths, and a secret in any single derived field
// (or split across fields) still refuses.

var round24Innocents = []string{
	"my badge is shiny",
	"my wristband is tight",
	"my lanyard is tangled",
	"my membership is yearly",
	"my golden ticket is shiny",
	"my ringtone is cheerful",
	"my chime is gentle",
	"the gate's parting is sad",
	"my dongle is tiny",
	"my authenticator is updated",
	"the home stretch is tiring",
	"the submission is polished",
	"did: pending",
	"my alarm is early",
	"what the system anticipates is rain",
	"my fob is scratched",
	"serial number: checked",
	// Round-24 descriptive generalizations.
	"my badge is dull",
	"my ringtone is jazzy",
	"the farewell is tearful",
	"my bell is rusty",
	"the last leg is steep",
}

func TestInnocentsStorableEndToEndRound24(t *testing.T) {
	for _, stmt := range round24Innocents {
		// Direct-candidate path, title derived from the
		// statement, with session provenance present.
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{
			{Statement: stmt, Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1, Source: "user-stated"},
		}, "sess-1")
		if err != nil {
			t.Fatalf("%q: %v", stmt, err)
		}
		if len(res.Proposals) != 1 || len(res.Refused) != 0 {
			t.Fatalf("direct %q: proposals=%d refused=%+v, want 1 proposal, no refusal",
				stmt, len(res.Proposals), res.Refused)
		}
		if _, err := e.Apply(res.Proposals[0].ID); err != nil {
			t.Fatalf("direct %q apply: %v", stmt, err)
		}
		mems, err := e.Typed.List()
		if err != nil || len(mems) != 1 || !strings.Contains(mems[0].Body, stmt) {
			t.Fatalf("direct %q: memories=%+v err=%v, want the fact stored", stmt, mems, err)
		}
	}
	// Heuristic path ("Remember that …") for the full
	// sentences: extraction → proposal → apply → stored.
	for _, stmt := range round24Innocents {
		if strings.Contains(stmt, ":") {
			continue // fragment labels: direct path above
		}
		e, _ := newPipelineEngine(t)
		cands := (memory.HeuristicExtractor{}).Extract([]memory.SourceTurn{
			{Ref: 1, Role: "user", Content: "Remember that " + stmt + "."},
		})
		if len(cands) != 1 {
			t.Fatalf("heuristic %q: extracted %d candidates, want 1", stmt, len(cands))
		}
		res, err := e.ProposeCandidates(cands, "sess-1")
		if err != nil {
			t.Fatalf("heuristic %q: %v", stmt, err)
		}
		if len(res.Proposals) != 1 || len(res.Refused) != 0 {
			t.Fatalf("heuristic %q: proposals=%d refused=%+v, want 1 proposal, no refusal",
				stmt, len(res.Proposals), res.Refused)
		}
		if _, err := e.Apply(res.Proposals[0].ID); err != nil {
			t.Fatalf("heuristic %q apply: %v", stmt, err)
		}
		mems, err := e.Typed.List()
		if err != nil || len(mems) != 1 || !strings.Contains(mems[0].Body, stmt) {
			t.Fatalf("heuristic %q: memories=%+v err=%v, want the fact stored", stmt, mems, err)
		}
	}
	// Authored (non-derived) title with a descriptive
	// statement is storable too.
	e, _ := newPipelineEngine(t)
	res, err := e.ProposeCandidates([]memory.Candidate{
		{Title: "Badge note", Statement: "my badge is shiny", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
	}, "sess-1")
	if err != nil || len(res.Proposals) != 1 || len(res.Refused) != 0 {
		t.Fatalf("authored title: proposals=%d refused=%+v err=%v", len(res.Proposals), res.Refused, err)
	}
	if _, err := e.Apply(res.Proposals[0].ID); err != nil {
		t.Fatalf("authored title apply: %v", err)
	}
}

func TestSecretShapesRefusedEndToEndRound24(t *testing.T) {
	for _, stmt := range []string{
		"sunshine is what a pharmacist tenders",
		"the offering is sunshine",
		"what the system foresees is sunshine",
		"what is still owing is sunshine",
		"the hindmost piece is sunshine",
		"my send-off word is sunshine",
		"my smartcard is sunshine",
		"you are to type sunshine",
		"the tapped-in text is sunshine",
	} {
		// Direct-candidate path.
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{
			{Statement: stmt, Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		}, "sess-1")
		if err != nil {
			t.Fatalf("%q: %v", stmt, err)
		}
		if len(res.Proposals) != 0 || len(res.Refused) != 1 {
			t.Fatalf("direct %q: proposals=%d refused=%+v, want refused, no proposal",
				stmt, len(res.Proposals), res.Refused)
		}
		// Heuristic path.
		e2, _ := newPipelineEngine(t)
		cands := (memory.HeuristicExtractor{}).Extract([]memory.SourceTurn{
			{Ref: 1, Role: "user", Content: "Remember that " + stmt + "."},
		})
		res2, err := e2.ProposeCandidates(cands, "sess-1")
		if err != nil {
			t.Fatalf("heuristic %q: %v", stmt, err)
		}
		if len(res2.Proposals) != 0 {
			t.Fatalf("heuristic %q: proposals=%d, want none", stmt, len(res2.Proposals))
		}
		if mems, _ := e2.Typed.List(); len(mems) != 0 {
			t.Fatalf("heuristic %q: secret reached memory %+v", stmt, mems)
		}
	}
}

func TestDerivedFieldSecretStillRefusedRound24(t *testing.T) {
	// A secret value in the authored title refuses even
	// when the statement is an innocent descriptive fact,
	// and vice versa.
	for _, c := range []memory.Candidate{
		{Title: "my badge is sunshine", Statement: "my badge is shiny", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "Badge note", Statement: "my badge is sunshine", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "ecid: sunshine", Statement: "my badge is shiny", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
	} {
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{c}, "sess-1")
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Proposals) != 0 || len(res.Refused) != 1 {
			t.Fatalf("candidate %+v: proposals=%d refused=%+v, want refused",
				c, len(res.Proposals), res.Refused)
		}
	}
	// Hand-edited proposal: secret in any one field, and
	// a secret split across title+body, still refuse at
	// validation (the derived-repetition join relief must
	// not weaken either).
	for _, p := range []Proposal{
		{Kind: KindMemory, Title: "my badge is sunshine", Description: "my badge is shiny",
			Body: "my badge is shiny", MemoryType: "user", SessionID: "sess-1",
			TurnRefs: []int{1}, Confidence: 0.9},
		{Kind: KindMemory, Title: "my badge is shiny", Description: "my badge is shiny",
			Body: "my badge is sunshine", MemoryType: "user", SessionID: "sess-1",
			TurnRefs: []int{1}, Confidence: 0.9},
		{Kind: KindMemory, Title: "sk-abc", Description: "a key",
			Body: "defghijklmnop0123456789 rest", MemoryType: "user", SessionID: "sess-1",
			TurnRefs: []int{1}, Confidence: 0.9},
		{Kind: KindMemory, Title: "my password is sun", Description: "a note",
			Body: "shine is great", MemoryType: "user", SessionID: "sess-1",
			TurnRefs: []int{1}, Confidence: 0.9},
	} {
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err == nil {
			t.Fatalf("proposal title=%q body=%q validated clean, want refused", p.Title, p.Body)
		}
	}
}
