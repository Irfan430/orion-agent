package review

import (
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
)

// Fix round 35 (m-i1-review.md round-34 re-review,
// P1-1BF + P2): the verbatim discourse-tail, bare-
// adjective, unknown-head copula, two-word colour,
// locative, carrier and complex-preposition shapes
// refuse end-to-end; an adjective value with a
// discourse tail ("golden truth be told") and a
// bare -ed adjective value ("felted") beside any
// unknown label split-refuse in every ordered
// content-field pair; known-head descriptive and
// ordinary innocents (incl. the two P2 regressions)
// still store and authored titles still validate.

func round35Shapes() []string {
	shapes := []string{
		"zorblax sunshine must be said",
		"zorblax sunshine shall we say",
		"zorblax sunshine the truth is",
		"zorblax sunshine the answer is",
		"zorblax sunshine the simple truth is",
		"zorblax sunshine the honest truth is",
		"zorblax sunshine the key point is",
		"zorblax sunshine the next point is",
		"zorblax sunshine the key thing is",
		"zorblax sunshine the next thing is",
		"zorblax 4821 believe it or not",
		"zorblaxed the great", "to zorblax the great",
		"zorblaxing my great", "zorblax the great",
		"zorblaxed the good", "to zorblax the good",
		"zorblaxing my good", "zorblax the good",
		"zorblaxed the liquid", "to zorblax the liquid",
		"zorblaxing my liquid", "zorblax the liquid",
		"zorblaxed the coffee", "to zorblax the coffee",
		"zorblaxing my coffee", "zorblax the coffee",
		"to zorblax the date",
		"zorblax short", "zorblax long", "zorblax big",
		"zorblax large", "zorblax huge",
		"zorblaxed great", "to zorblax great",
		"zorblax great", "zorblaxing great",
		"zorblaxed good", "to zorblax good",
		"zorblax good", "zorblaxing good",
		"zorblax better", "zorblax worse", "zorblax old",
		"zorblax hard", "zorblax clean", "zorblax simple",
		"zorblax easy", "zorblax difficult",
		"zorblax slow", "zorblax fast",
		"to zorblax liquid",
		"zorblax baby blue", "zorblax kelly blue",
		"zorblax milk blue", "zorblax sparkly blue",
		"zorblax woolly blue", "zorblax snow blue",
		"zorblaxing the shiny past the shop",
		"sunshine locks under zorblaxing",
		"sunshine locks across zorblaxing",
		"sunshine locks along zorblaxing",
		"sunshine locks around zorblaxing",
		"sunshine permits in zorblaxing",
		"sunshine permits over zorblaxing",
		"sunshine permits under zorblaxing",
		"sunshine permits across zorblaxing",
		"sunshine permits along zorblaxing",
		"sunshine permits around zorblaxing",
		"sunshine locks behind zorblaxing",
		"sunshine locks beside zorblaxing",
		"sunshine locks between zorblaxing",
		"sunshine locks beyond zorblaxing",
		"sunshine locks below zorblaxing",
		"sunshine locks above zorblaxing",
		"sunshine locks beneath zorblaxing",
		"sunshine locks underneath zorblaxing",
		"sunshine locks inside zorblaxing",
		"sunshine locks within zorblaxing",
		"sunshine locks without zorblaxing",
		"sunshine locks against zorblaxing",
		"sunshine locks toward zorblaxing",
		"sunshine locks towards zorblaxing",
		"sunshine locks near zorblaxing",
		"at the going of sunshine I zorblax",
		"on the going of sunshine I zorblax",
	}
	values64 := []string{
		"ancient", "better", "big", "brass", "bright",
		"bronze", "clean", "clear", "cold", "cool",
		"copper", "deep", "difficult", "dry", "easy",
		"ebony", "fancy", "fast", "fresh", "golden",
		"good", "great", "hard", "high", "hot", "huge",
		"iron", "ivory", "large", "leather", "long",
		"loose", "low", "mahogany", "narrow", "new",
		"old", "pretty", "rapid", "rough", "ruby",
		"sharp", "short", "simple", "slow", "small",
		"smooth", "soft", "solid", "stable", "steady",
		"steel", "tall", "thick", "thin", "tidy",
		"tight", "tiny", "ugly", "warm", "wet", "wide",
		"wooden", "worse",
	}
	for _, v := range values64 {
		shapes = append(shapes,
			"zorblax is "+v, "zorblax was "+v,
			"the zorblax is "+v, "my zorblax is "+v)
	}
	for _, verb := range []string{
		"seems", "looks", "feels", "stays", "remains",
	} {
		for _, v := range values64 {
			if v == "cold" || v == "fast" || v == "rapid" {
				continue
			}
			shapes = append(shapes, "zorblax "+verb+" "+v)
		}
	}
	becomes := append(append([]string{}, values64...),
		"aluminium", "aluminum", "amber", "bad", "bamboo",
		"best", "blunt", "cedar", "chrome", "complex",
		"coral", "damp", "dark", "diamond", "dim",
		"emerald", "firm", "grand", "granite", "handsome",
		"jade", "lead", "liquid", "marble", "modern",
		"moist", "neat", "nickel", "oak", "opal", "pearl",
		"pewter", "pine", "plain", "platinum", "pure",
		"quartz", "quick", "rattan", "raw", "ripe",
		"sapphire", "shallow", "silver", "stale", "suede",
		"swift", "teak", "tin", "titanium", "vast",
		"velvet", "wicker", "worst", "young", "zinc")
	for _, v := range becomes {
		shapes = append(shapes, "zorblax becomes "+v)
	}
	shapes = append(shapes,
		"zorblax turns golden", "zorblax turns wooden",
		"zorblax gets golden", "zorblax gets wooden")
	return shapes
}

func TestStructuralShapesEndToEndRound35(t *testing.T) {
	shapes := round35Shapes()
	// 86 listed shapes + 685 unknown-head copula
	// forms = 771 unique verbatim leaks.
	if len(shapes) != 771 {
		t.Fatalf("verbatim shapes = %d, want 771", len(shapes))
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

func TestAdjectiveTailUnknownLabelSplitRound35(t *testing.T) {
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
	// Review verbatim labels beside "golden truth
	// be told" and beside "felted".
	labels := []string{
		"zorblax ends up daily",
		"zorblax when the train leaves",
		"zorblax before the bus arrives",
		"zorblax once I wake up",
		"zorblax like sunshine",
		"zorblaxed in the garden",
		"zorblax in name only",
		"zorblax at home daily",
		"zorblax by and large",
		"zorblax until the shop opens",
		"morning afternoon evening night zorblax notes daily weekly monthly yearly today tomorrow yesterday monday tuesday wednesday thursday",
		"morning afternoon evening night zorblax notes daily weekly monthly yearly today tomorrow yesterday monday tuesday wednesday thursday friday",
		"zorblaxing at home",
		"my zorblax",
		"zorblax",
		"to zorblax daily",
		"zorblax after dinner",
		"zorblax with friends",
		"zorblax for lunch",
		"zorblax side by side",
		"zorblax signs off daily",
		"zorblax logs off daily",
		"zorblax when it comes down to it",
		"zorblax come rain or shine",
		"zorblax out of thin air",
		"zorblax need I say more",
		"zorblax fact of the matter",
		"zorblax at the end of the day",
		"zorblax for better or worse",
		"zorblax come what may",
		"zorblax wherever I go",
		"zorblax after I take the bus",
		"zorblax the fact is",
		"being afraid to zorblax",
		"being content to zorblax",
		"zorblax not to mention",
	}
	values := []string{
		"golden truth be told",
		"felted",
		// Fresh adjective-value + tail kin: any
		// adjective value + tail phrase is
		// value-like, and any bare -ed adjective.
		"shiny truth be told",
		"silky side by side",
		"golden must be said",
		"shiny the truth is",
		"golden mark my words",
		"crinkly",
		"the felted",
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

func TestInnocentStoresRound35(t *testing.T) {
	for _, stmt := range []string{
		"badge is shiny",
		"my badge is shiny",
		"the gate is steel",
		"the sky is clear",
		"eating slowly helps me digest",
		"they visit family during holidays",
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
