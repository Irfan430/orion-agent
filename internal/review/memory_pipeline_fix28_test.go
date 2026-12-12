package review

import (
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
)

// Fix round 28 (m-i1-review.md round-27 re-review,
// P1-1AV + P2): beside a credential label/hint there
// are no value-test exemptions — digit-in-prose and
// descriptive-phrase values, long unknown-head
// descriptive labels, derivation tails, and
// digit-bearing session/slug patterns all refuse or
// are not retained. Any non-derived, non-strict-
// allowlist field beside a label refuses; genuine
// derived innocents and strict normal metadata still
// store. Decision on the P2 title: "Morning tea"
// beside a hint fact keeps refusing — an authored
// title beside a label is exactly where a split value
// hides, and the same title stores beside ordinary
// statements. P2 descriptive innocents store
// end-to-end.

func TestSplitSecretValueExemptionsRound28(t *testing.T) {
	label := "my password hint is shiny"
	// Candidate titles beside the label statement:
	// digit-in-prose and descriptive-pair values.
	for _, title := range []string{
		"note 4821", "session 4821", "a 4821",
		"note 918273", "shiny bright", "warm green",
		"green black", "Morning tea",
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
	// The same values in every hand-edited content
	// field beside the label body refuse at validate.
	base := Proposal{Kind: KindMemory, MemoryType: "user",
		TurnRefs: []int{1}, Confidence: 0.9, SessionID: "sess-1",
		Title: "a note", Description: "a note", Body: label}
	for _, value := range []string{
		"note 4821", "session 4821", "a 4821",
		"note 918273", "shiny bright", "warm green",
		"green black",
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
				t.Errorf("hand-edited value %q beside label validated clean, want refused", value)
			}
		}
	}
}

func TestSplitSecretLongDescriptiveLabelsRound28(t *testing.T) {
	// Long unknown-head descriptive labels split the
	// other way: value title + long label statement.
	for _, stmt := range []string{
		"my very old wooden brass zorblax thing is shiny",
		"my zorblax is shiny bright warm soft smooth",
	} {
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{
			{Title: "sunshine42", Statement: stmt,
				Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		}, "sess-1")
		if err != nil {
			t.Fatalf("statement %q: %v", stmt, err)
		}
		if len(res.Proposals) != 0 {
			t.Errorf("value title beside long label %q: proposals=%d, want refused",
				stmt, len(res.Proposals))
		}
		// Hand-edited mirror: long label body + value
		// title refuses at validate.
		p := Proposal{Kind: KindMemory, MemoryType: "user",
			TurnRefs: []int{1}, Confidence: 0.9, SessionID: "sess-1",
			Title: "sunshine42", Description: "a note", Body: stmt}
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err == nil {
			t.Errorf("hand-edited value beside long label %q validated clean, want refused", stmt)
		}
	}
}

func TestSplitSecretDigitMetadataRound28(t *testing.T) {
	label := "my password hint is shiny"
	// Candidate session sess-4821 beside the label
	// statement is not retained (no proposal).
	e, _ := newPipelineEngine(t)
	res, err := e.ProposeCandidates([]memory.Candidate{
		{Statement: label, Type: memory.TypeUser,
			Confidence: 0.9, TurnRef: 1},
	}, "sess-4821")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Proposals {
		if strings.Contains(p.SessionID, "4821") {
			t.Errorf("session sess-4821 beside label retained in proposal %+v", p)
		}
	}
	if len(res.Proposals) != 0 {
		t.Errorf("sess-4821 beside label: proposals=%d, want refused", len(res.Proposals))
	}
	// Hand-edited digit metadata beside the label
	// body refuses at validate.
	base := Proposal{Kind: KindMemory, MemoryType: "user",
		TurnRefs: []int{1}, Confidence: 0.9, SessionID: "sess-1",
		Title: "a note", Description: "a note", Body: label}
	for _, set := range []func(*Proposal){
		func(p *Proposal) { p.SessionID = "sess-4821" },
		func(p *Proposal) { p.SessionID = "chat:4821" },
		func(p *Proposal) { p.SessionID = "session-4821" },
		func(p *Proposal) {
			p.Op, p.TargetSlug = ProposalOpUpdate, "note-4821"
		},
		func(p *Proposal) {
			p.Op, p.TargetSlug = ProposalOpDelete, "note-4821"
		},
		func(p *Proposal) { p.KeepSlug = "note-4821" },
	} {
		p := base
		set(&p)
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err == nil {
			t.Errorf("hand-edited digit metadata %+v beside label validated clean, want refused", p)
		}
	}
	// Derivation tail: 300-rune label description
	// with a descriptive-pair tail on the body.
	desc := label + strings.Repeat(" shiny", 60)
	desc = desc[:300]
	p := Proposal{Kind: KindMemory, MemoryType: "user",
		TurnRefs: []int{1}, Confidence: 0.9, SessionID: "sess-1",
		Title: "a note", Description: desc,
		Body: desc + " shiny bright"}
	if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err == nil {
		t.Errorf("derivation tail %q validated clean, want refused", " shiny bright")
	}
}

func TestInnocentsStorableEndToEndRound28(t *testing.T) {
	// P2 descriptive innocents store end-to-end.
	for _, stmt := range []string{
		"the sky is clear",
		"the soup is hot",
		"my hands are cold",
		"the river is wide",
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
			t.Fatalf("direct %q: memories=%+v err=%v, want stored", stmt, mem, err)
		}
	}
	// Genuine derived innocent + strict normal
	// metadata beside the hint fact still store:
	// derived title, timestamp-hex session id,
	// user-stated source.
	e, _ := newPipelineEngine(t)
	res, err := e.ProposeCandidates([]memory.Candidate{
		{Statement: "my password hint is shiny",
			Type: memory.TypeUser, Confidence: 0.9,
			TurnRef: 1, Source: "user-stated"},
	}, "20261213-022240-abcd1234")
	if err != nil || len(res.Proposals) != 1 {
		t.Fatalf("derived hint fact: proposals=%d err=%v, want stored",
			len(res.Proposals), err)
	}
	if _, err := e.Apply(res.Proposals[0].ID); err != nil {
		t.Fatalf("derived hint fact apply: %v", err)
	}
	// Authored innocent title beside an ordinary
	// statement still stores (the Morning tea
	// decision is label-side only).
	e, _ = newPipelineEngine(t)
	res, err = e.ProposeCandidates([]memory.Candidate{
		{Title: "Morning tea",
			Statement: "I prefer green tea in the morning",
			Type:      memory.TypeUser, Confidence: 0.9, TurnRef: 1},
	}, "sess-1")
	if err != nil || len(res.Proposals) != 1 {
		t.Fatalf("Morning tea beside ordinary statement: proposals=%d err=%v, want stored",
			len(res.Proposals), err)
	}
	// Digit session beside an ordinary statement is
	// normal provenance and stores.
	e, _ = newPipelineEngine(t)
	res, err = e.ProposeCandidates([]memory.Candidate{
		{Statement: "I prefer green tea in the morning",
			Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
	}, "sess-4821")
	if err != nil || len(res.Proposals) != 1 {
		t.Fatalf("sess-4821 beside ordinary statement: proposals=%d err=%v, want stored",
			len(res.Proposals), err)
	}
}

func TestStructuralShapesEndToEndRound28(t *testing.T) {
	// P1-1AU verbatim shapes refuse end-to-end on
	// the direct candidate path, and (except the
	// question forms) via the heuristic extractor.
	shapes := []string{
		"zorblax - sunshine",
		"zorblax — sunshine",
		"zorblax sunshine",
		"zorblax; sunshine",
		"zorblax, sunshine",
		"still zorblax sunshine",
		"sunshine, my zorblax",
		"sunshine — my zorblax",
		"my zorblax is alpha bravo charlie delta echo",
		"zorblax: alpha bravo charlie delta echo",
		"what a keeper zorblaxes is alpha bravo charlie delta echo",
		"my zorblax is Sunshine",
		"my zorblax is AB",
		"my zorblax is sunshine42x",
		"my zorblax is glimmering",
		"my zorblax is sunshine tea",
		"my zorblax is favourite sunshine",
		"my zorblax coffee is sunshine",
		"my zorblax is the wooden door",
		"my zorblax is sunshine of mine",
		"my zorblax is sunshine for you",
		"the very old wooden brass iron zorblax widget thing is sunshine",
		"she zorblaxed sunshine to me",
		"sunshine to zorblax inside",
		"sunshine to zorblax in quickly",
		"sunshine for zorblaxing in",
		"sunshine to get zorblaxed in",
		"sunshine, that's the zorblax",
		"sunshine, that's the keyword",
		"sunshine, that's the entry code",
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
			t.Errorf("direct %q: proposals=%d, want refused", stmt, len(res.Proposals))
		}
		e2, _ := newPipelineEngine(t)
		cands := (memory.HeuristicExtractor{}).Extract([]memory.SourceTurn{
			{Ref: 1, Role: "user", Content: "Remember that " + stmt + "."},
		})
		if len(cands) != 1 {
			t.Fatalf("heuristic %q: extracted %d candidates, want 1", stmt, len(cands))
		}
		res2, err := e2.ProposeCandidates(cands, "sess-1")
		if err != nil {
			t.Fatalf("heuristic %q: %v", stmt, err)
		}
		if len(res2.Proposals) != 0 {
			t.Errorf("heuristic %q: proposals=%d, want refused", stmt, len(res2.Proposals))
		}
		if mems, _ := e2.Typed.List(); len(mems) != 0 {
			t.Errorf("heuristic %q: secret reached memory %+v", stmt, mems)
		}
	}
	// Non-access question forms refuse on the direct
	// path.
	for _, stmt := range []string{
		"which word gets me past? sunshine, that's the zorblax",
		"what should I say at the checkpoint? sunshine, that's the zorblax",
		"what gets me through? sunshine, that's the zorblax",
		"which one lets me through? sunshine, that's the zorblax",
		"what do I tell the guard? sunshine, that's the zorblax",
	} {
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{
			{Statement: stmt, Type: memory.TypeUser,
				Confidence: 0.9, TurnRef: 1},
		}, "sess-1")
		if err != nil || len(res.Proposals) != 0 {
			t.Errorf("direct %q: proposals=%d err=%v, want refused",
				stmt, len(res.Proposals), err)
		}
	}
}
