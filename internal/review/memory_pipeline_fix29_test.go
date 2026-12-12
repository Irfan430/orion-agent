package review

import (
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
)

// Fix round 29 (m-i1-review.md round-28 re-review,
// P1-1AW + P3): the 44 verbatim structural shapes
// refuse end-to-end on the direct candidate path
// (no proposal, nothing in memory), ordinary
// innocents still store, and authored/hand-edited
// short-digit values beside a label refuse — only
// the strict provenance session field may carry
// the sess-<n> pattern.

func TestStructuralShapesEndToEndRound29(t *testing.T) {
	shapes := []string{
		// Fragment separators (19).
		"zorblax/sunshine",
		"zorblax / sunshine",
		"zorblax|sunshine",
		"zorblax | sunshine",
		"zorblax (sunshine)",
		"(zorblax) sunshine",
		"zorblax [sunshine]",
		"zorblax {sunshine}",
		"zorblax >> sunshine",
		"zorblax... sunshine",
		"zorblax. sunshine",
		"zorblax! sunshine",
		"zorblax? sunshine",
		"zorblax~sunshine",
		"zorblax+sunshine",
		"zorblax-sunshine",
		"zorblax--sunshine",
		"sunshine / my zorblax",
		"sunshine (my zorblax)",
		// Juxtaposition modifiers/tails (4).
		"zorblax thing sunshine",
		"old zorblax sunshine",
		"zorblax sunshine please",
		"zorblax sunshine ok",
		// Descriptive-mixed complements (5).
		"my zorblax is shiny sunshine",
		"my zorblax is sunshine shiny",
		"my zorblax is shiny warm sunshine",
		"my zorblax is favourite shiny sunshine",
		"my zorblax is shiny favourite sunshine",
		// Adverb/negation company (5).
		"my zorblax is sunshine now",
		"my zorblax is sunshine please",
		"my zorblax is not sunshine",
		"my zorblax is really sunshine",
		"my zorblax is just sunshine",
		// Verb/purpose (7).
		"she zorblaxed sunshine at me",
		"zorblax sunshine to me",
		"sunshine for zorblaxing",
		"sunshine to zorblax",
		"sunshine for zorblax",
		"sunshine so I can zorblax in",
		"sunshine so we zorblax inside",
		// That's-tails (4).
		"sunshine, that's my zorblax",
		"sunshine. That's the zorblax",
		"sunshine, it's the zorblax",
		"sunshine, that's it",
	}
	if len(shapes) != 44 {
		t.Fatalf("verbatim shapes = %d, want 44", len(shapes))
	}
	for _, stmt := range shapes {
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{
			{Statement: stmt, Type: memory.TypeUser,
				Confidence: 0.9, TurnRef: 1},
		}, "sess-1")
		if err != nil {
			t.Fatalf("direct %q: %v", stmt, err)
		}
		if len(res.Proposals) != 0 {
			t.Errorf("direct %q: proposals=%d, want refused",
				stmt, len(res.Proposals))
		}
		if mems, _ := e.Typed.List(); len(mems) != 0 {
			t.Errorf("direct %q: value reached memory %+v", stmt, mems)
		}
	}
}

func TestInnocentsStorableEndToEndRound29(t *testing.T) {
	for _, stmt := range []string{
		"the sky is clear",
		"the soup is hot",
		"my hands are cold",
		"the river is wide",
		"I prefer green tea in the morning",
		"she drinks coffee",
		"she gave coffee to me",
		"coffee to drink in the morning",
		"my zorblax is shiny",
		"my zorblax is not shiny",
		"coffee, that's the drink",
		"Morning tea",
		"green tea",
		"deploy notes",
		"hello sunshine",
		"a sunny morning",
	} {
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{
			{Statement: stmt, Type: memory.TypeUser,
				Confidence: 0.9, TurnRef: 1, Source: "user-stated"},
		}, "sess-1")
		if err != nil {
			t.Fatalf("%q: %v", stmt, err)
		}
		if len(res.Proposals) != 1 || len(res.Refused) != 0 {
			t.Fatalf("direct %q: proposals=%d refused=%+v, want 1 proposal",
				stmt, len(res.Proposals), res.Refused)
		}
		if _, err := e.Apply(res.Proposals[0].ID); err != nil {
			t.Fatalf("direct %q apply: %v", stmt, err)
		}
		mem, err := e.Typed.List()
		if err != nil || len(mem) != 1 ||
			!strings.Contains(mem[0].Body, stmt) {
			t.Fatalf("direct %q: memories=%+v err=%v, want stored",
				stmt, mem, err)
		}
	}
}

func TestShortDigitContentBesideLabelRound29(t *testing.T) {
	label := "my password hint is shiny"
	// Authored candidate titles beside the label
	// statement: short-digit and sess-pattern
	// mimics refuse; the same titles beside an
	// ordinary statement are the author's to use
	// only where the core scan allows them.
	for _, title := range []string{
		"4", "12", "sess-1", "sess-12", "sess-48",
		"session-48", "chat:12",
	} {
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{
			{Title: title, Statement: label, Type: memory.TypeUser,
				Confidence: 0.9, TurnRef: 1},
		}, "sess-1")
		if err != nil {
			t.Fatalf("title %q: %v", title, err)
		}
		if len(res.Proposals) != 0 {
			t.Errorf("candidate title=%q beside label: proposals=%d, want refused",
				title, len(res.Proposals))
		}
	}
	// Hand-edited content fields beside the label
	// body refuse at validate.
	base := Proposal{Kind: KindMemory, MemoryType: "user",
		TurnRefs: []int{1}, Confidence: 0.9, SessionID: "sess-1",
		Title: "a note", Description: "a note", Body: label}
	for _, value := range []string{
		"4", "12", "sess-1", "sess-12", "sess-48",
		"session-48", "chat:12",
	} {
		for _, set := range []func(*Proposal){
			func(p *Proposal) { p.Title = value },
			func(p *Proposal) { p.Description = value },
			func(p *Proposal) { p.Why = value },
			func(p *Proposal) { p.Rule = value },
			func(p *Proposal) { p.How = value },
			func(p *Proposal) { p.Preview = value },
		} {
			p := base
			set(&p)
			if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err == nil {
				t.Errorf("hand-edited content %q beside label validated clean, want refused", value)
			}
		}
	}
	// Only the strict provenance session field may
	// carry the sess-<n> pattern beside the label.
	for _, sess := range []string{"sess-1", "sess-12", "sess-48"} {
		p := base
		p.SessionID = sess
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err != nil {
			t.Errorf("session %q beside label refused: %v, want strict provenance relief", sess, err)
		}
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{
			{Statement: label, Type: memory.TypeUser,
				Confidence: 0.9, TurnRef: 1, Source: "user-stated"},
		}, sess)
		if err != nil || len(res.Proposals) != 1 {
			t.Errorf("candidate session %q beside label: proposals=%d err=%v, want stored",
				sess, len(res.Proposals), err)
		}
	}
}
