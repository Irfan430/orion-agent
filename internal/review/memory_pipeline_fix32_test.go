package review

import (
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
)

// Fix round 32 (m-i1-review.md round-31 re-review,
// P1-1BB/P1-1BC + P2): the 71 verbatim tail/
// participle/carrier/fronted/prepositional/bracket/
// status-digit shapes refuse end-to-end; participle-
// phrase and clause-shaped unknown labels split-
// refuse beside every value shape in every ordered
// content-field pair; the known-head status innocent
// stores again and authored/derived/gerund titles
// beside ordinary facts still validate.

func TestStructuralShapesEndToEndRound32(t *testing.T) {
	shapes := []string{
		"zorblax sunshine in short",
		"zorblax sunshine in the end",
		"zorblax sunshine come what may",
		"zorblax sunshine in brief",
		"zorblax sunshine in practice",
		"zorblax sunshine in theory",
		"zorblax sunshine in reality",
		"zorblax sunshine in truth",
		"zorblax sunshine no matter what",
		"zorblaxed what sunshine",
		"zorblaxed which sunshine",
		"zorblaxed whose sunshine",
		"zorblaxed the blue",
		"zorblaxed the red",
		"zorblaxed a blue",
		"zorblaxed my red",
		"to zorblax the sunshine",
		"to zorblax sunshine",
		"to zorblax my sunshine",
		"to zorblax a blue tiger",
		"sunshine serves to zorblax",
		"sunshine serves for zorblaxing",
		"sunshine works to zorblax",
		"sunshine acts to zorblax",
		"sunshine functions to zorblax",
		"sunshine in the hope of zorblaxing",
		"sunshine in the hope to zorblax",
		"sunshine the moment I zorblax",
		"sunshine the instant I zorblax",
		"sunshine the second I zorblax",
		"sunshine the minute I zorblax",
		"after zorblaxing, sunshine",
		"before zorblaxing, sunshine",
		"until zorblaxing, sunshine",
		"to zorblax, sunshine",
		"for zorblaxing, sunshine",
		"by using sunshine I zorblax",
		"through sunshine I zorblax",
		"via sunshine I zorblax",
		"thanks to sunshine I zorblax",
		"because of sunshine I zorblax",
		"owing to sunshine I zorblax",
		"by sunshine I zorblax",
		"from sunshine I zorblax",
		"on sunshine I zorblax",
		"in sunshine I zorblax",
		"under sunshine I zorblax",
		"over sunshine I zorblax",
		"against sunshine I zorblax",
		"sunshine (this remains my zorblax)",
		"sunshine (this stays my zorblax)",
		"sunshine (this seems my zorblax)",
		"sunshine (this looks like my zorblax)",
		"sunshine (this works as my zorblax)",
		"blue tiger (this remains my quuxbox)",
		"sunshine (this becomes my zorblax)",
		"sunshine (this turned into my zorblax)",
		"sunshine (this feels like my zorblax)",
		"sunshine (this sounds like my zorblax)",
		"my zorblax is live 4821",
		"my zorblax is live now 4821",
		"my zorblax went live 4821",
		"my zorblax stays open 4821",
		"my zorblax remains open 4821",
		"my zorblax seems open 4821",
		"my zorblax looks open 4821",
		"my zorblax becomes open 4821",
		"my zorblax feels open 4821",
		"my zorblax sounds open 4821",
		"4821 my zorblax is open",
		"4821, my zorblax is open",
	}
	if len(shapes) != 71 {
		t.Fatalf("verbatim shapes = %d, want 71", len(shapes))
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

func TestUnknownLabelSplitHandEditedRound32(t *testing.T) {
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
	// Review verbatim participle-phrase/clause label
	// shapes beside every value shape, in every
	// ordered content pair.
	labels := []string{
		"having zorblaxed",
		"having zorblaxed daily",
		"zorblaxed in the morning",
		"zorblaxing at home",
		"zorblaxing in the morning",
		"zorblaxed at home",
		"I zorblax daily in the morning",
		"being zorblaxed",
		"this is my zorblax",
		"that was my zorblax",
		"zorblax before work",
		"zorblax after sleeping",
		"zorblax when I wake",
		"zorblax for me",
		"zorblax for the morning",
		"zorblax in the morning",
		"zorblax at home",
		// Long/pronoun/clause labels beside the
		// weather value shape.
		"he zorblax",
		"we zorblax",
		"you zorblax",
		"she zorblax",
		"it zorblax",
		"I zorblaxed daily",
		"zorblax and I",
		"when I zorblax",
		"if I zorblax",
		"what I zorblax",
		"how I zorblax",
		"where I zorblax",
		"the thing I zorblax",
		"the one I zorblax",
		"my zorblax is shiny",
		"morning afternoon evening night zorblax notes daily weekly monthly yearly today",
		// Fresh kin shapes.
		"zorblaxing before work",
		"zorblaxed for me",
		"after zorblaxing",
		"to zorblax daily",
	}
	values := []string{
		"sunshine", "4821", "the sunshine",
		"weather is sunshine", "blue tiger",
		"sunshine daily",
		// Fresh value kin.
		"the blue tiger", "my sunshine",
		"sunshine now", "shiny sunshine",
	}
	for _, label := range labels {
		for _, value := range values {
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
}

func TestKnownHeadStatusAndTitlesRound32(t *testing.T) {
	// P2 innocent stores end-to-end.
	for _, stmt := range []string{
		"the shop is open 9",
		"the shop stays open 9",
		"sleeping early helps me wake",
		"walking daily keeps me fit",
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
	// Authored/derived/gerund titles beside ordinary
	// facts still validate.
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
		{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-1",
			Title: "Sleeping early", Description: "a note",
			Body: "sleeping early helps me wake"},
		{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-1",
			Title: "Walking daily", Description: "a note",
			Body: "walking daily keeps me fit"},
		{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-1",
			Title: "Breakfast", Description: "a note",
			Body: "I prefer green tea in the morning"},
	} {
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err != nil {
			t.Errorf("innocent title %q refused: %v, want validated", p.Title, err)
		}
	}
}
