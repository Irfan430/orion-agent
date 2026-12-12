package review

import (
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
)

// Fix round 26 (m-i1-review.md round-25 re-review,
// P1-1AR + P2): the cross-field split check must key on
// the credential label a field sits beside, not on a
// narrow bare-value shape. Beside a credential-label/hint
// fragment, ANY non-derived field content that could
// carry the value refuses — digits, hyphens, long token
// runs, meta-word padding, *-id suffixes, colon shapes,
// descriptive words. Label kin pwd/combination/combo
// count; SaveKind is a checked field. Genuine derived
// innocents, authored innocent titles and metadata with
// normal values still store end-to-end.

func TestSplitSecretCandidateRefusedRound26(t *testing.T) {
	for _, c := range []memory.Candidate{
		// Review examples verbatim: value shapes the
		// narrow bare-value check evaded.
		{Title: "sunshine42", Statement: "my password hint is shiny"},
		{Title: "blue-tiger7", Statement: "my password hint is shiny"},
		{Title: "blue tiger moon river stone", Statement: "my password hint is shiny"},
		{Title: "sunshine word", Statement: "my password hint is shiny"},
		{Title: "note sunshine", Statement: "my password hint is shiny"},
		{Title: "rapid", Statement: "my password hint is shiny"},
		{Title: "sun:shine", Statement: "my password hint is shiny"},
		{Title: "4821", Statement: "my pin hint is shiny"},
		{Title: "shiny", Statement: "my password hint is bright"},
		// Label kin outside the old word list.
		{Title: "sunshine", Statement: "my pwd hint is shiny"},
		{Title: "sunshine", Statement: "my combination is shiny"},
		{Title: "sunshine", Statement: "the combo is shiny"},
		// Fresh kin: other shapes beside label kin.
		{Title: "sunshine42", Statement: "my pwd hint is shiny"},
		{Title: "4821", Statement: "my combination is shiny"},
		{Title: "blue tiger moon river stone", Statement: "the combo is shiny"},
		{Title: "a note about tea", Statement: "my password hint is shiny"},
		{Title: "sunshine", Statement: "my combo hint is shiny"},
		{Title: "Blue Tiger", Statement: "my password hint is shiny"},
		{Title: "sunshine", Statement: "my passwd is shiny"},
	} {
		c.Type, c.Confidence, c.TurnRef = memory.TypeUser, 0.9, 1
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{c}, "sess-1")
		if err != nil {
			t.Fatalf("candidate %+v: %v", c, err)
		}
		if len(res.Proposals) != 0 || len(res.Refused) != 1 {
			t.Fatalf("candidate title=%q stmt=%q: proposals=%d refused=%+v, want refused, no proposal",
				c.Title, c.Statement, len(res.Proposals), res.Refused)
		}
		if mems, _ := e.Typed.List(); len(mems) != 0 {
			t.Fatalf("candidate title=%q stmt=%q: split secret reached memory %+v", c.Title, c.Statement, mems)
		}
	}
}

func TestSplitSecretProposalRefusedRound26(t *testing.T) {
	base := Proposal{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1}, Confidence: 0.9, SessionID: "sess-1"}
	for _, p := range []Proposal{
		// Review hand-edited shapes verbatim.
		{Title: "my password hint is shiny", Description: "a note", Body: "4821"},
		{Title: "my pin hint is shiny", Description: "a note", Body: "4821"},
		{Title: "my password hint is shiny", Description: "a note", Body: "sunshine42"},
		{Title: "my password hint is shiny", Description: "a note", Body: "blue tiger moon river stone"},
		{Title: "my password hint is shiny", Description: "a note", Body: "sunshine word"},
		{Title: "my pwd hint is shiny", Description: "a note", Body: "sunshine"},
		{Title: "my combination is shiny", Description: "a note", Body: "sunshine"},
		{Title: "a note", Description: "a note", Body: "my password hint is shiny", SaveKind: "sunshine"},
		// Fresh kin: value shapes in other fields.
		{Title: "a note", Description: "a note", Body: "my combo is shiny", Why: "sunshine42"},
		{Title: "a note", Description: "a note", Body: "my pwd hint is shiny", SaveKind: "blue-tiger7"},
		{Title: "the combo is shiny", Description: "a note", Body: "note sunshine"},
		{Title: "a note", Description: "my password hint is shiny", Body: "rapid"},
		{Title: "a note", Description: "a note", Body: "my combo is shiny", SaveKind: "sunshine"},
		{Title: "a note", Description: "a note", Body: "my password hint is shiny", Source: "sunshine"},
		{Title: "a note", Description: "a note", Body: "my password hint is shiny", SessionID: "sunshine42"},
	} {
		p.Kind, p.MemoryType, p.TurnRefs, p.Confidence = base.Kind, base.MemoryType, base.TurnRefs, base.Confidence
		if p.SessionID == "" {
			p.SessionID = base.SessionID
		}
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err == nil {
			t.Fatalf("proposal title=%q desc=%q body=%q why=%q savekind=%q validated clean, want refused",
				p.Title, p.Description, p.Body, p.Why, p.SaveKind)
		}
	}
}

func TestInnocentsStorableEndToEndRound26(t *testing.T) {
	innocents := append([]string{}, round24Innocents...)
	innocents = append(innocents,
		// P2 innocents verbatim.
		"the candid is honest",
		"my security key is black",
		"my badge is plastic",
		"I prefer green tea in the morning",
	)
	for _, stmt := range innocents {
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
	// Authored innocent titles and metadata with normal
	// values still store: derived title, authored title,
	// title = statement, favourite-word title.
	for _, c := range []memory.Candidate{
		{Title: "Badge note", Statement: "my badge is shiny", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "Morning tea", Statement: "I prefer green tea in the morning", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "sunshine", Statement: "sunshine is my favourite word", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "my badge is shiny", Statement: "my badge is shiny", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "Tea preference", Statement: "I prefer green tea in the morning", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1, Source: "user-stated"},
	} {
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{c}, "sess-1")
		if err != nil || len(res.Proposals) != 1 || len(res.Refused) != 0 {
			t.Fatalf("authored title=%q stmt=%q: proposals=%d refused=%+v err=%v, want stored",
				c.Title, c.Statement, len(res.Proposals), res.Refused, err)
		}
		if _, err := e.Apply(res.Proposals[0].ID); err != nil {
			t.Fatalf("authored title=%q apply: %v", c.Title, err)
		}
	}
	// A descriptive credential-hint fact with only
	// derived fields and normal metadata validates:
	// title/description/body derived from the statement,
	// session/source identifiers, normal SaveKind.
	p := Proposal{
		Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
		Confidence: 0.9, SessionID: "sess-1",
		Title:           "my password hint is shiny",
		Description:     "my password hint is shiny",
		Body:            "my password hint is shiny",
		Source:          ProposalSourceMemoryPipeline,
		CandidateSource: "user-stated",
		SaveKind:        "correction",
	}
	if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err != nil {
		t.Fatalf("derived hint fact with normal metadata refused: %v", err)
	}
}
