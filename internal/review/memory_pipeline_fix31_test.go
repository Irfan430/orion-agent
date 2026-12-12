package review

import (
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
)

// Fix round 31 (m-i1-review.md round-30 re-review,
// P1-1AZ/P1-1BA + P2): the 74 verbatim tail/
// participle/purpose/bracket/status-digit shapes
// refuse end-to-end; pronoun-subject, bare-participle
// and over-long unknown labels split-refuse in every
// ordered content-field pair; gerund-subject
// enablement innocents store again.

func TestStructuralShapesEndToEndRound31(t *testing.T) {
	shapes := []string{
		"zorblax sunshine instead",
		"zorblax sunshine otherwise",
		"zorblax sunshine meanwhile",
		"zorblax sunshine yet",
		"zorblax sunshine hence",
		"zorblax sunshine thus",
		"zorblax sunshine therefore",
		"zorblax sunshine nevertheless",
		"zorblax sunshine nonetheless",
		"zorblax sunshine moreover",
		"zorblax sunshine furthermore",
		"zorblax sunshine besides",
		"zorblax sunshine regardless",
		"zorblax sunshine whenever",
		"zorblax sunshine instead now",
		"zorblax sunshine yet still",
		"zorblax sunshine meanwhile now",
		"zorblax sunshine otherwise now",
		"zorblaxed the sunshine",
		"zorblaxed my sunshine",
		"zorblaxed the blue tiger",
		"zorblaxed a sunshine",
		"zorblaxed this sunshine",
		"zorblaxed that sunshine",
		"zorblaxed our sunshine",
		"zorblaxed your sunshine",
		"zorblaxed his sunshine",
		"zorblaxed her sunshine",
		"zorblaxed their sunshine",
		"sunshine in order for me to zorblax",
		"sunshine for me to zorblax",
		"sunshine for you to zorblax",
		"sunshine for us to zorblax",
		"sunshine to help me zorblax",
		"sunshine to help you zorblax",
		"sunshine to let me zorblax",
		"sunshine to enable me to zorblax",
		"sunshine with which to zorblax",
		"sunshine with which I zorblax",
		"sunshine by which I zorblax",
		"sunshine through which I zorblax",
		"sunshine after zorblaxing",
		"sunshine before zorblaxing",
		"sunshine during zorblaxing",
		"sunshine upon zorblaxing",
		"sunshine if zorblaxing",
		"sunshine unless zorblaxing",
		"sunshine until zorblaxing",
		"sunshine since zorblaxing",
		"sunshine as zorblaxing",
		"sunshine after I zorblax",
		"sunshine before I zorblax",
		"sunshine if I zorblax",
		"sunshine unless I zorblax",
		"sunshine until I zorblax",
		"sunshine since I zorblax",
		"sunshine as I zorblax",
		"sunshine once I zorblax",
		"with sunshine I zorblax",
		"with sunshine you zorblax",
		"with sunshine we zorblax",
		"using sunshine I zorblax",
		"sunshine (this one's my zorblax)",
		"sunshine (that one's my zorblax)",
		"sunshine (this one is my zorblax)",
		"sunshine (its my zorblax)",
		"my zorblax is open 4821",
		"my zorblax is broken 4821",
		"my zorblax is written 4821",
		"my zorblax is closed 4821",
		"my zorblax is locked 4821",
		"my zorblax is hidden 4821",
		"my zorblax is forgotten 4821",
		"my zorblax is frozen 4821",
	}
	if len(shapes) != 74 {
		t.Fatalf("verbatim shapes = %d, want 74", len(shapes))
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

func TestUnknownLabelSplitHandEditedRound31(t *testing.T) {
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
	// Review verbatim label shapes (pronoun subject,
	// bare participle, 9-word label) beside every
	// value shape, in every ordered content pair.
	labels := []string{
		"I zorblax",
		"zorblaxed",
		"morning afternoon evening zorblax notes daily weekly monthly yearly",
		// Fresh kin shapes.
		"she zorblaxed",
		"they zorblax daily",
		"zorblaxed notes",
		"morning afternoon evening night zorblax notes daily weekly monthly yearly",
	}
	for _, label := range labels {
		for _, value := range []string{"sunshine", "4821", "blue tiger"} {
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
	// Authored innocent titles beside ordinary facts
	// and derived innocents still validate.
	for _, p := range []Proposal{
		{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-1",
			Title: "Editor choice", Description: "Replacement",
			Body: "Prefers Zed for Go work."},
		{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-1",
			Title:       "Morning tea",
			Description: "I prefer green tea in the morning",
			Body:        "I prefer green tea in the morning"},
		{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-1",
			Title:       "I prefer green",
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
		{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-1",
			Title: "Weekly review", Description: "a note",
			Body: "I prefer green tea in the morning"},
		{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-1",
			Title: "Travel plans", Description: "a note",
			Body: "I prefer green tea in the morning"},
	} {
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err != nil {
			t.Errorf("innocent title %q refused: %v, want validated", p.Title, err)
		}
	}
}

func TestGerundEnablementStoreRound31(t *testing.T) {
	for _, stmt := range []string{
		"sleeping early helps me wake",
		"walking daily keeps me fit",
		"sleeping early helps me wake up",
		"drinking tea helps me relax",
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
	// Value-first enablement still refuses end-to-end.
	e, _ := newPipelineEngine(t)
	res, err := e.ProposeCandidates([]memory.Candidate{
		{Statement: "sunshine helps me zorblax", Type: memory.TypeUser,
			Confidence: 0.9, TurnRef: 1},
	}, "sess-1")
	if err != nil || len(res.Proposals) != 0 {
		t.Errorf("value-first enablement: proposals=%d err=%v, want refused",
			len(res.Proposals), err)
	}
}
