package review

import (
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
)

// Fix round 30 (m-i1-review.md round-29 re-review,
// P1-1AX/P1-1AY + P2 + P3): the 20 verbatim tail/
// purpose shapes refuse end-to-end; a hand-edited
// unknown-label split refuses like the candidate
// path in every content-field pair; consumption
// innocents store again; a single-char SessionID
// beside a label refuses; keep: framing NOOPs.

func TestStructuralShapesEndToEndRound30(t *testing.T) {
	shapes := []string{
		"zorblax sunshine now",
		"zorblax sunshine always",
		"zorblax sunshine still",
		"zorblax sunshine already",
		"zorblaxed sunshine",
		"zorblaxed sunshine daily",
		"sunshine to zorblax with",
		"sunshine in order to zorblax",
		"sunshine for when I zorblax",
		"sunshine when zorblaxing",
		"sunshine while zorblaxing",
		"sunshine helps me zorblax",
		"sunshine lets me zorblax",
		"using sunshine for zorblaxing",
		"sunshine is for zorblaxing",
		"sunshine is to zorblax",
		"sunshine is for zorblax",
		"sunshine was for zorblaxing",
		"sunshine (that's my zorblax)",
		"my zorblax is shiny 4821",
	}
	if len(shapes) != 20 {
		t.Fatalf("verbatim shapes = %d, want 20", len(shapes))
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

func TestUnknownLabelSplitHandEditedRound30(t *testing.T) {
	setters := []struct {
		name string
		set  func(*Proposal, string)
	}{
		{"title", func(p *Proposal, v string) { p.Title = v }},
		{"description", func(p *Proposal, v string) { p.Description = v }},
		{"body", func(p *Proposal, v string) { p.Body = v }},
		{"why", func(p *Proposal, v string) { p.Why = v }},
		{"rule", func(p *Proposal, v string) { p.Rule = v }},
		{"how", func(p *Proposal, v string) { p.How = v }},
		{"preview", func(p *Proposal, v string) { p.Preview = v }},
	}
	base := Proposal{Kind: KindMemory, MemoryType: "user",
		TurnRefs: []int{1}, Confidence: 0.9, SessionID: "sess-1",
		Title: "a note", Description: "a note", Body: "a note"}
	// Unknown label in one content field, bare value
	// in another: every ordered pair refuses.
	for _, label := range []string{"my zorblax", "zorblax"} {
		for _, value := range []string{"sunshine", "4821", "4"} {
			for i, lf := range setters {
				for j, vf := range setters {
					if i == j {
						continue
					}
					p := base
					lf.set(&p, label)
					vf.set(&p, value)
					if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err == nil {
						t.Errorf("label %q in %s + value %q in %s validated clean, want refused",
							label, lf.name, value, vf.name)
					}
				}
			}
		}
	}
	// Multiword value in Preview beside the label.
	for _, lf := range setters[:6] {
		p := base
		lf.set(&p, "my zorblax")
		p.Preview = "blue tiger"
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err == nil {
			t.Errorf("label in %s + preview blue tiger validated clean, want refused", lf.name)
		}
	}
	// Multiword unknown-label title beside a value-
	// complement statement body.
	for _, title := range []string{
		"Morning zorblax notes", "zorblax morning notes",
	} {
		p := base
		p.Title = title
		p.Body = "the weather is sunshine"
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err == nil {
			t.Errorf("title %q + weather body validated clean, want refused", title)
		}
	}
	// Genuine derived innocents and authored innocent
	// titles beside ordinary facts still validate —
	// including the choicereplacement splice case.
	for _, p := range []Proposal{
		{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-1",
			Title: "Editor choice", Description: "Replacement",
			Body: "Prefers Zed for Go work."},
		{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-1",
			Title: "Morning tea",
			Description: "I prefer green tea in the morning",
			Body:        "I prefer green tea in the morning"},
		{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-1",
			Title: "I prefer green",
			Description: "I prefer green tea in the morning",
			Body:        "I prefer green tea in the morning"},
		{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-1",
			Title: "Deploy notes", Description: "a note",
			Body: "the deploy finished before noon"},
		{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-1",
			Title: "Weather notes", Description: "a note",
			Body: "the weather is sunshine"},
	} {
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err != nil {
			t.Errorf("innocent title %q refused: %v, want validated", p.Title, err)
		}
	}
}

func TestConsumptionSessionFramingRound30(t *testing.T) {
	// P2 consumption innocents store end-to-end.
	for _, stmt := range []string{
		"I bought rice and eggs",
		"she bought rice and eggs",
		"I ate rice and eggs",
		"we bought tea and sugar",
		"she made tea and toast",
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
	// P3: single-char SessionID beside a label
	// refuses at validate; beside an ordinary
	// statement it still validates.
	label := Proposal{Kind: KindMemory, MemoryType: "user",
		TurnRefs: []int{1}, Confidence: 0.9,
		Title: "a note", Description: "a note",
		Body: "my password hint is shiny"}
	for _, sess := range []string{"4", "a", "x"} {
		p := label
		p.SessionID = sess
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err == nil {
			t.Errorf("session %q beside label validated clean, want refused", sess)
		}
		p.Body = "I prefer green tea in the morning"
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err != nil {
			t.Errorf("session %q beside ordinary statement refused: %v", sess, err)
		}
	}
	// Candidate single-char session sanitises to
	// empty rather than being retained beside a
	// label statement.
	e, _ := newPipelineEngine(t)
	res, err := e.ProposeCandidates([]memory.Candidate{
		{Statement: "my password hint is shiny", Type: memory.TypeUser,
			Confidence: 0.9, TurnRef: 1, Source: "user-stated"},
	}, "4")
	if err != nil || len(res.Proposals) != 1 ||
		res.Proposals[0].SessionID != "" {
		t.Errorf("candidate session 4: proposals=%+v err=%v, want 1 with empty session",
			res.Proposals, err)
	}
	// P3 framing: keep: <same fact> NOOPs, a changed
	// fact UPDATEs, keep never DELETEs.
	e2, _ := newPipelineEngine(t)
	seed, err := e2.ProposeCandidates([]memory.Candidate{
		{Statement: "I prefer green tea in the morning",
			Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1,
			Source: "user-stated"},
	}, "sess-1")
	if err != nil || len(seed.Proposals) != 1 {
		t.Fatalf("seed: proposals=%d err=%v", len(seed.Proposals), err)
	}
	if _, err := e2.Apply(seed.Proposals[0].ID); err != nil {
		t.Fatalf("seed apply: %v", err)
	}
	keep, err := e2.ProposeCandidates([]memory.Candidate{
		{Statement: "keep: I prefer green tea in the morning",
			Type: memory.TypeUser, Confidence: 0.9, TurnRef: 2,
			Source: "user-stated"},
	}, "sess-1")
	if err != nil {
		t.Fatalf("keep: %v", err)
	}
	if len(keep.Proposals) != 0 || len(keep.Resolutions) != 1 ||
		keep.Resolutions[0].Op != memory.OpNoop {
		t.Errorf("keep same fact: proposals=%d resolutions=%+v, want NOOP",
			len(keep.Proposals), keep.Resolutions)
	}
	changed, err := e2.ProposeCandidates([]memory.Candidate{
		{Statement: "keep: I prefer black tea in the evening",
			Type: memory.TypeUser, Confidence: 0.9, TurnRef: 3,
			Source: "user-stated"},
	}, "sess-1")
	if err != nil {
		t.Fatalf("changed: %v", err)
	}
	if len(changed.Resolutions) != 1 ||
		changed.Resolutions[0].Op == memory.OpDelete ||
		changed.Resolutions[0].Op == memory.OpNoop {
		t.Errorf("keep changed fact: resolutions=%+v, want UPDATE/ADD, never DELETE/NOOP",
			changed.Resolutions)
	}
}
