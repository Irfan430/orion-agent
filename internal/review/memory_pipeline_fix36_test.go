package review

import (
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
)

// Fix round 36 (m-i1-review.md round-35 re-review,
// P1-1BG + P2): the verbatim discourse-tail, bare-value,
// unknown-head linking-chain, complement-tail, colour,
// locative, carrier and complex-preposition shapes
// refuse end-to-end; the listed bare/adjective+tail
// values beside the listed unknown labels split-refuse
// in every ordered content-field pair; known-head
// descriptive innocents (floor/moon/roof/wall/tower/
// sun/movie) store again and authored titles validate.

func round36Shapes() []string {
	shapes := []string{
		"zorblax sunshine, me too",
		"zorblax equal", "zorblax the equal", "zorblax a equal",
		"zorblaxed equal", "zorblaxed the equal",
		"zorblaxed my equal", "zorblaxing equal",
		"zorblaxing my equal", "zorblaxing the equal",
		"to zorblax equal", "to zorblax the equal",
		"zorblax early", "zorblax the early", "zorblax a early",
		"zorblaxed early", "zorblaxing early", "to zorblax early",
		"zorblax late", "zorblax the late", "zorblax a late",
		"zorblaxed late", "zorblaxing late", "to zorblax late",
		"zorblax open", "zorblax closed",
		"zorblax felt", "zorblax felted", "zorblax patterned",
		"zorblax lined", "zorblax boxed",
		"zorblax very coffee", "zorblax really coffee",
		"zorblax not coffee", "zorblax more coffee",
		"zorblax so coffee", "zorblax too coffee",
		"zorblax quite coffee", "zorblax pretty coffee",
		"zorblaxed very coffee", "to zorblax very coffee",
		"zorblax milk ivory", "zorblax milk olive",
		"zorblax fog ivory", "zorblax fog olive",
		"zorblax storm ivory", "zorblax storm olive",
		"zorblax baby-blue", "zorblax sky-blue",
		"zorblax mint-green", "zorblax rose-pink",
		"zorblax jet-black", "zorblax snow-white",
		"sunshine held like zorblaxing",
		"blue tiger held like zorblaxing",
		"sunshine permits to zorblax",
		"sunshine makes zorblaxing",
		"sunshine locks to zorblax",
	}
	for _, head := range []string{"my zorblax sunshine", "the zorblax sunshine"} {
		for _, tail := range []string{
			"heaven knows", "goodness knows", "lord knows",
			"who knows", "nobody knows", "fingers crossed",
			"me too", "end of story", "fair play",
			"signing off", "bless you",
		} {
			shapes = append(shapes, head+" "+tail)
		}
	}
	for _, noun := range []string{"office", "house", "room", "door", "gate"} {
		shapes = append(shapes,
			"zorblax the "+noun, "zorblax a "+noun,
			"zorblaxed "+noun, "zorblaxed the "+noun,
			"zorblaxed my "+noun, "zorblaxing my "+noun,
			"zorblaxing the "+noun, "to zorblax "+noun,
			"to zorblax the "+noun,
		)
	}
	heads := []string{"zorblax", "the zorblax", "my zorblax", "quuxbox"}
	for _, verb := range []string{
		"will be", "would be", "can be", "could be",
		"may be", "might be", "must be", "shall be",
		"should be", "has been", "have been", "had been",
		"will become", "would become", "has become",
		"had become", "seems to be", "began to be",
		"proves to be", "appears to be", "tends to be",
		"happens to be", "continues to be", "begins to be",
		"smells like", "tastes like", "ends up", "winds up",
		"taste", "tastes", "tasted", "stands", "sits",
		"ends", "ended", "smells", "renders", "lies",
		"smelled", "rendered", "goes", "comes", "came",
		"looks like", "feels like", "sounds like",
		"seems like", "went", "go", "come", "appears like",
		"is turning", "was turning",
	} {
		for _, head := range heads {
			for _, comp := range []string{"golden", "coffee", "a teacher", "at home", "in town", "blue tiger"} {
				shapes = append(shapes, head+" "+verb+" "+comp)
			}
		}
	}
	for _, head := range []string{"the zorblax", "my zorblax"} {
		for _, verb := range []string{"smell", "stood", "lay", "sat"} {
			shapes = append(shapes, head+" "+verb+" a teacher")
		}
	}
	for _, verb := range []string{"is", "seems", "becomes"} {
		for _, head := range heads {
			for _, comp := range []string{
				"golden for lunch", "golden for breakfast",
				"golden for everyone", "golden for the event",
				"golden for dinner", "golden for tea",
				"better than sunshine", "golden than sunshine",
				"golden when the train leaves",
				"golden because the train leaves",
				"for breakfast", "for lunch", "five minutes",
				"golden and shiny", "golden in town",
			} {
				shapes = append(shapes, head+" "+verb+" "+comp)
			}
		}
	}
	for _, verb := range []string{"seems", "becomes"} {
		for _, head := range heads {
			for _, comp := range []string{
				"golden unless the train leaves",
				"golden while the train leaves",
				"meant for sunshine", "intended for sunshine",
				"designed for sunshine", "used for sunshine",
				"golden at home",
			} {
				shapes = append(shapes, head+" "+verb+" "+comp)
			}
		}
	}
	for _, head := range heads {
		shapes = append(shapes,
			head+" is my favourite golden",
			head+" is my favorite golden",
		)
	}
	shapes = append(shapes,
		"zorblax seems golden and shiny and warm",
		"quuxbox becomes golden and shiny and warm",
		"zorblax seems golden and shiny and warm and bright",
		"quuxbox becomes golden and shiny and warm and bright",
	)
	preps := []string{
		"about", "above", "across", "after", "against",
		"along", "amid", "amidst", "among", "amongst",
		"around", "astride", "at", "atop", "before",
		"behind", "below", "beneath", "beside", "between",
		"betwixt", "beyond", "by", "concerning",
		"considering", "despite", "down", "during",
		"except", "excluding", "following", "for", "from",
		"in", "including", "inside", "like", "minus",
		"near", "off", "on", "onto", "opposite", "out",
		"outside", "over", "past", "per", "plus",
		"regarding", "round", "since", "through",
		"throughout", "toward", "towards", "under",
		"underneath", "unlike", "until", "unto", "up",
		"upon", "versus", "via", "with", "within",
		"without",
	}
	for _, prep := range preps {
		shapes = append(shapes,
			"zorblax the baby blue "+prep+" lunch",
			"zorblax the felted "+prep+" lunch",
			"zorblax felted "+prep+" lunch",
			"zorblax baby blue "+prep+" lunch",
			"zorblax the coffee "+prep+" lunch",
			"zorblaxed baby blue "+prep+" home",
			"4821 held "+prep+" zorblaxing",
			"4821 kept "+prep+" zorblaxing",
			"golden held "+prep+" zorblaxing",
			"golden kept "+prep+" zorblaxing",
		)
	}
	for _, value := range []string{
		"golden", "shiny", "the coffee", "the baby blue",
		"the felted", "felted", "great", "timid",
	} {
		for _, prep := range []string{
			"despite", "down", "including", "like",
			"off", "out", "since", "up",
		} {
			shapes = append(shapes,
				"to zorblax "+value+" "+prep+" town",
				"zorblaxed "+value+" "+prep+" home",
			)
		}
	}
	for _, value := range []string{
		"the golden", "the shiny", "golden", "shiny",
		"baby blue", "the felted", "felted", "the great",
		"great", "timid", "the timid",
	} {
		for _, prep := range []string{"despite", "since"} {
			shapes = append(shapes,
				"zorblaxing "+value+" "+prep+" town",
				"zorblaxed "+value+" "+prep+" home",
				"to zorblax "+value+" "+prep+" town",
			)
		}
	}
	complex := []string{
		"at the hands of", "in the name of", "in the way of",
		"at the heart of", "in the face of", "in the wake of",
		"at the cost of", "at the start of", "at the end of",
		"for the love of", "in keeping with", "in line with",
		"at peace with", "at ease with", "in sync with",
		"on the basis of", "on the strength of",
		"on the grounds of", "in the event of",
		"in the case of", "with the help of", "by the help of",
		"through the help of", "on the side of",
		"at the side of", "by the side of", "at the back of",
		"in the back of", "at the front of", "in the front of",
		"at the top of", "in the top of", "at the bottom of",
		"in the bottom of", "like",
	}
	for _, phrase := range complex {
		shapes = append(shapes,
			phrase+" 4821 I zorblax",
			phrase+" 4821, I zorblax",
			phrase+" 4821 we quuxbox",
		)
	}
	for _, word := range []string{
		"given", "provided", "expecting", "anticipating", "awaiting",
	} {
		shapes = append(shapes,
			word+" 4821 I zorblax",
			word+" 4821 we quuxbox",
		)
	}
	return shapes
}

func TestStructuralShapesEndToEndRound36(t *testing.T) {
	for _, stmt := range round36Shapes() {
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

func TestBareValueUnknownLabelSplitRound36(t *testing.T) {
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
	labels := []string{
		"zorblax ends up daily",
		"zorblax out of thin air",
		"my zorblax",
		"zorblax for lunch",
		"zorblax in name only",
		"zorblax",
		"zorblaxing at home",
		"zorblax heaven knows",
		"zorblax me too",
		"zorblax wherever I go",
		"zorblaxed daily",
		"zorblax will be",
		"zorblax five minutes",
		// Fresh label kin.
		"zorblax bless you",
		"zorblax has been",
	}
	values := []string{
		"very coffee",
		"baby blue at lunch",
		"the baby blue at lunch",
		"the office",
		"equal",
		"room",
		"will be golden",
		"milk ivory",
		"great bless you",
		"shiny bless you",
		"silky who knows",
		"golden heaven knows",
		"golden take care",
		"shiny ditto that",
		// Fresh value kin.
		"really coffee",
		"has been shiny",
		"fog olive",
		"golden bless you",
		"the room",
		"early",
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

func TestInnocentStoresRound36(t *testing.T) {
	for _, stmt := range []string{
		"the floor is clean",
		"the moon is bright",
		"the roof is clean",
		"the wall is tall",
		"the tower is tall",
		"the sun is hot",
		"the movie is quiet",
		"badge is shiny",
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
