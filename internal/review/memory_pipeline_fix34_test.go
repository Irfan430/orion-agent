package review

import (
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
)

// Fix round 34 (m-i1-review.md round-33 re-review,
// P1-1BE): the 141 verbatim discourse-tail, bare-
// adjective, locative, carrier and complex-
// preposition shapes refuse end-to-end; a bare
// material-adjective value ("golden") beside any
// unknown label split-refuses in every ordered
// content-field pair; descriptive/ordinary
// innocents still store and authored titles still
// validate.

func TestStructuralShapesEndToEndRound34(t *testing.T) {
	shapes := []string{
		"zorblax sunshine when it comes down to it",
		"zorblax sunshine not to mention",
		"zorblax sunshine side by side",
		"zorblax sunshine back to back",
		"zorblax sunshine come rain or shine",
		"zorblax sunshine out of thin air",
		"zorblax sunshine to say nothing of it",
		"zorblax sunshine, to say nothing of it",
		"zorblax sunshine need I say more",
		"zorblax sunshine fact of the matter",
		"quuxbox blue tiger side by side",
		"quuxbox blue tiger back to back",
		"zorblax 4821 whatever it takes",
		"zorblax 4821 off the record",
		"zorblax 4821 long and short of it",
		"zorblaxed the felted",
		"to zorblax the felted",
		"zorblaxed the sparkly",
		"to zorblax the sparkly",
		"zorblaxing my sparkly",
		"zorblaxed the matte",
		"to zorblax the matte",
		"zorblaxing my matte",
		"zorblaxed the shiny",
		"to zorblax the shiny",
		"zorblaxing my shiny",
		"zorblaxed the woolly",
		"to zorblax the woolly",
		"zorblaxing my woolly",
		"zorblaxed the humid",
		"to zorblax the humid",
		"zorblaxing my humid",
		"zorblaxed humid",
		"to zorblax humid",
		"zorblax the silky",
		"zorblax the velvety",
		"zorblax the fluffy",
		"zorblax the sparkly",
		"zorblax the glittery",
		"zorblax the matte",
		"zorblax the glossy",
		"zorblax the shiny",
		"zorblax the fuzzy",
		"zorblax the woolly",
		"zorblax the cottony",
		"zorblax the papery",
		"zorblax the rubbery",
		"zorblax the leathery",
		"zorblax the glassy",
		"zorblax the stony",
		"zorblax the rocky",
		"zorblax the sandy",
		"zorblax the dusty",
		"zorblax the muddy",
		"zorblax the snowy",
		"zorblax the frosty",
		"zorblax the misty",
		"zorblax the foggy",
		"zorblax the cloudy",
		"zorblax the stormy",
		"zorblax the sunny",
		"zorblax the rainy",
		"zorblax the windy",
		"zorblax the balmy",
		"zorblax the muggy",
		"zorblax the humid",
		"zorblax the varnish",
		"zorblax the mahogany",
		"zorblax the cherry",
		"zorblax the ebony",
		"zorblax the burgundy",
		"to zorblax sky blue",
		"zorblaxed olive green",
		"zorblaxing olive green",
		"zorblaxed snow white",
		"zorblaxing snow white",
		"to zorblax snow white",
		"zorblaxed off white",
		"zorblaxing off white",
		"zorblaxing the golden at school",
		"zorblaxing the golden in town",
		"zorblaxing the golden near home",
		"zorblaxing the golden during lunch",
		"zorblaxing the golden after dinner",
		"zorblaxed the sunshine after dinner",
		"zorblaxing my blue tiger after dinner",
		"to zorblax a sunshine after dinner",
		"zorblaxing the golden with friends",
		"zorblaxing the golden for lunch",
		"zorblaxing the golden at the market",
		"zorblaxing the golden in the city",
		"zorblaxing the golden on the bus",
		"zorblaxing the golden on the train",
		"zorblaxing the golden at the station",
		"zorblaxing the golden in bed",
		"zorblaxing the golden in the afternoon",
		"zorblaxing the golden in winter",
		"zorblaxing the golden in summer",
		"zorblaxing the golden at the office",
		"zorblaxing the golden in the garden",
		"zorblaxing the golden at the park",
		"zorblaxing the golden in the village",
		"zorblaxing the golden in my room",
		"zorblaxing the golden in the kitchen",
		"zorblaxing the golden in the bathroom",
		"zorblaxing the golden behind the house",
		"zorblaxing the golden in front of the house",
		"zorblaxing the golden across the street",
		"zorblaxing the golden over the bridge",
		"zorblaxing the golden inside the house",
		"zorblaxing the golden in secret",
		"zorblaxing the golden in private",
		"zorblaxing the golden for an hour",
		"zorblaxing the golden before breakfast",
		"sunshine seems afraid to zorblax",
		"sunshine is content to zorblax",
		"sunshine seems content to zorblax",
		"sunshine signs off zorblaxing",
		"sunshine logs off zorblaxing",
		"in the wake of sunshine I zorblax",
		"at the cost of sunshine I zorblax",
		"at the start of sunshine I zorblax",
		"at the end of sunshine I zorblax",
		"for the love of sunshine I zorblax",
		"in keeping with the sunshine I zorblax",
		"in keeping with blue tiger we quuxbox",
		"in the wake of the sunshine I zorblax",
		"in the wake of sunshine, I zorblax",
		"at the cost of the sunshine I zorblax",
		"at the start of the sunshine I zorblax",
		"at the end of the sunshine I zorblax",
		"at the end of sunshine, I zorblax",
		"at the end of blue tiger we quuxbox",
		"for the love of the sunshine I zorblax",
		"for the love of sunshine, I zorblax",
		"facing the sunshine I zorblax",
		"following the sunshine I zorblax",
		"concerning the sunshine I zorblax",
		"regarding my sunshine they zorblax",
		"respecting the sunshine I zorblax",
		"supposing the sunshine I zorblax",
	}
	if len(shapes) != 141 {
		t.Fatalf("verbatim shapes = %d, want 141", len(shapes))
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

func TestGoldenUnknownLabelSplitRound34(t *testing.T) {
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
	// Review verbatim labels that validated beside
	// the bare "golden" value, plus 17/18-word
	// label kin.
	labels := []string{
		"being ready to zorblax",
		"zorblax ends up daily",
		"zorblax when the train leaves",
		"zorblax before the bus arrives",
		"zorblax once I wake up",
		"zorblax like sunshine",
		"zorblaxed in the garden",
		"zorblax in name only",
		"zorblax at home daily",
		"zorblax mind you",
		"zorblax generally speaking",
		"zorblax by and large",
		"zorblax wherever I go",
		"zorblax after I take the bus",
		"zorblax until the shop opens",
		"morning afternoon evening night zorblax notes daily weekly monthly yearly today tomorrow yesterday monday tuesday wednesday thursday",
		"morning afternoon evening night zorblax notes daily weekly monthly yearly today tomorrow yesterday monday tuesday wednesday thursday friday",
		// Fresh label kin.
		"zorblaxing at home",
		"my zorblax",
		"zorblax",
	}
	values := []string{
		"golden",
		// Fresh bare-adjective value kin.
		"shiny", "silky", "the golden", "sky blue",
		"golden at home", "golden side by side",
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

func TestInnocentStoresRound34(t *testing.T) {
	for _, stmt := range []string{
		"badge is shiny",
		"my badge is shiny",
		"the gate is steel",
		"meditating daily keeps me calm",
		"the train arrives at 7",
		"I take the bus home",
		"coffee is ready to drink",
		"given coffee I wake",
		"we visited the market on sunday",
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
	// Authored/derived titles beside ordinary facts
	// still validate; normal metadata retained.
	for _, p := range []Proposal{
		{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-12",
			Title: "Editor choice", Description: "Replacement",
			Body: "Prefers Zed for Go work."},
		{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-12",
			Title:       "Morning tea",
			Description: "I prefer green tea in the morning",
			Body:        "I prefer green tea in the morning"},
		{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-12",
			Title: "Deploy notes", Description: "a note",
			Body: "the deploy finished before noon"},
		{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-12",
			Title: "Weather notes", Description: "a note",
			Body: "the weather is sunshine"},
		{Kind: KindMemory, MemoryType: "user", TurnRefs: []int{1},
			Confidence: 0.9, SessionID: "sess-12",
			Title: "Sleeping early", Description: "a note",
			Body: "sleeping early helps me wake"},
	} {
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err != nil {
			t.Errorf("innocent title %q refused: %v, want validated", p.Title, err)
		}
	}
}
