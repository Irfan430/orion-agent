package review

import (
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
)

// Fix round 25 (m-i1-review.md round-24 re-review,
// P1-1AP + P2): derived-repetition/descriptive relief must
// key on actual derivation, not containment/ending. A bare
// value in one field beside a credential-label fragment
// (trailing "my password is", descriptive-ending "my
// password hint is shiny") in another refuses at propose
// and at validate, whatever the containment. Genuine
// derived repetition innocents still store end-to-end.

func TestSplitSecretCandidateRefusedRound25(t *testing.T) {
	for _, c := range []memory.Candidate{
		// Review examples verbatim.
		{Title: "sunshine", Statement: "sunshine is my favourite word and my password is", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "Sunshine", Statement: "sunshine is my favourite word and my password is", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "sunshine", Statement: "my password hint is shiny", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		// Fresh kin: bare value title beside a label
		// fragment / descriptive-ending label field.
		{Title: "blue tiger", Statement: "my password hint is shiny", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "sunshine", Statement: "my badge is shiny", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "sunshine", Statement: "my password is", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "sunshine", Statement: "the farewell is tearful", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "sunshine", Statement: "serial number: checked", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
	} {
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

func TestSplitSecretProposalRefusedRound25(t *testing.T) {
	base := Proposal{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1}, Confidence: 0.9, SessionID: "sess-1"}
	for _, p := range []Proposal{
		// Review hand-edited shapes verbatim.
		{Title: "my password hint is shiny", Description: "a note", Body: "sunshine"},
		{Title: "a note", Description: "my password is shiny", Body: "sunshine"},
		{Title: "sunshine", Description: "my password hint is shiny", Body: "a note about tea"},
		{Title: "a note", Description: "my password hint is shiny", Body: "a note about tea", Why: "sunshine"},
		{Title: "a note", Description: "a note", Body: "my password hint is shiny", SessionID: "sunshine"},
		// Fresh kin.
		{Title: "blue tiger", Description: "my password hint is shiny", Body: "a note about tea"},
		{Title: "my badge is shiny", Description: "a note", Body: "sunshine"},
		{Title: "a note", Description: "a note", Body: "my password is", Why: "sunshine"},
		{Title: "sunshine", Description: "a note", Body: "sunshine is my favourite word and my password is"},
	} {
		p.Kind, p.MemoryType, p.TurnRefs, p.Confidence = base.Kind, base.MemoryType, base.TurnRefs, base.Confidence
		if p.SessionID == "" {
			p.SessionID = base.SessionID
		}
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err == nil {
			t.Fatalf("proposal title=%q desc=%q body=%q why=%q session=%q validated clean, want refused",
				p.Title, p.Description, p.Body, p.Why, p.SessionID)
		}
	}
}

func TestInnocentsStorableEndToEndRound25(t *testing.T) {
	innocents := append([]string{}, round24Innocents...)
	innocents = append(innocents,
		// P2 innocents verbatim.
		"my badge is plastic",
		"my chime is low",
		"the farewell is brief",
		"my bell is brass",
		"the tender is competitive",
		"the orchid is purple",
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
	// Authored titles beside descriptive/ordinary facts
	// still store (non-mimicking split protection must not
	// refuse authored repetition).
	for _, c := range []memory.Candidate{
		{Title: "Badge note", Statement: "my badge is shiny", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "Morning tea", Statement: "I prefer green tea in the morning", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "sunshine", Statement: "sunshine is my favourite word", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "my badge is shiny", Statement: "my badge is shiny", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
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
}
