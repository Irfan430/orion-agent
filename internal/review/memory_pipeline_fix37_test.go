package review

import (
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
)

// Fix round 37 (m-i1-review.md round-36 re-review,
// P1-1BH + P2): the verbatim single-word discourse /
// complement tails, bare adverb values, linking
// particle/perfect shapes, carrier value/verb classes
// and known-noun complex-preposition shapes refuse
// end-to-end; duration / single-word-tail values
// beside unknown labels split-refuse in every ordered
// content-field pair; gerund innocents store, authored
// titles validate, and don't-forget / delete framing
// resolves NOOP/UPDATE/DELETE again.

func round37Shapes() []string {
	var shapes []string
	for _, head := range []string{
		"my zorblax sunshine", "the zorblax sunshine",
		"a zorblax sunshine", "this zorblax sunshine",
		"that zorblax sunshine", "zorblax sunshine",
		"my quuxbox golden", "my zorblax golden",
		"the zorblax 4821",
	} {
		for _, tail := range []string{
			"never", "really", "meanwhile", "otherwise",
			"therefore", "please", "now", "yet", "just",
			"too", "much", "more", "tons", "sorry",
			"welcome", "no", "later", "alone", "many",
			"plenty",
		} {
			shapes = append(shapes, head+" "+tail)
		}
	}
	for _, adv := range []string{"yet", "never", "really", "so", "too", "quite"} {
		for _, value := range []string{
			"coffee", "tea", "office", "golden",
			"sunshine", "purple", "velvet", "very coffee",
		} {
			shapes = append(shapes, "zorblax "+adv+" "+value)
		}
	}
	shapes = append(shapes,
		"zorblaxed never coffee", "to zorblax yet tea",
		"zorblaxing never office",
	)
	heads := []string{"zorblax", "the zorblax", "my zorblax", "quuxbox"}
	for _, head := range heads {
		shapes = append(shapes, head+" sits down coffee")
		for _, value := range []string{"golden", "coffee", "a teacher", "4821"} {
			shapes = append(shapes, head+" has lain "+value)
		}
		for _, verb := range []string{"is", "seems", "becomes"} {
			shapes = append(shapes, head+" "+verb+" my favourite coffee")
		}
	}
	for _, verb := range []string{
		"is", "seems", "becomes", "will be",
		"has been", "would be", "can be",
	} {
		for _, head := range heads {
			for _, value := range []string{"golden", "shiny", "purple", "coffee"} {
				for _, tail := range []string{
					"always", "often", "tomorrow",
					"everywhere", "somewhere", "anywhere",
					"again", "still", "however",
				} {
					shapes = append(shapes,
						head+" "+verb+" "+value+" "+tail)
				}
			}
		}
	}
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
	for _, verb := range []string{
		"held", "kept", "retained", "hidden", "written",
		"known", "lost", "seen", "set", "allows", "makes",
		"permits", "locks", "guards", "holds", "forces",
	} {
		for _, prep := range preps {
			shapes = append(shapes,
				"coffee "+verb+" "+prep+" zorblaxing")
		}
		shapes = append(shapes,
			"coffee "+verb+" zorblaxing",
			"coffee "+verb+" to zorblax",
		)
	}
	for _, value := range []string{"4821", "golden", "purple", "sunshine", "velvet"} {
		for _, verb := range []string{
			"hidden", "written", "known", "lost", "seen", "set",
		} {
			for _, prep := range preps {
				shapes = append(shapes,
					value+" "+verb+" "+prep+" zorblaxing")
			}
		}
	}
	for _, phrase := range []string{
		"on account of", "in front of", "by means of",
		"in the process of", "in the mood for",
		"in the market for", "by way of", "in aid of",
		"in memory of", "in recognition of",
		"in keeping with", "in line with", "at peace with",
		"at ease with", "in sync with", "on the basis of",
		"on the strength of", "on the grounds of",
		"on the morning of", "on the afternoon of",
		"on the evening of", "on the night of",
		"on the day of", "on the date of",
		"on the confirmation of", "on the approval of",
		"on the opening of", "on the closing of",
	} {
		shapes = append(shapes, phrase+" coffee I zorblax")
	}
	for _, clause := range []string{
		"4821 I zorblax", "4821, I zorblax",
		"4821 we quuxbox", "4821 you zorblax",
		"4821 he zorblax", "4821 she quuxbox",
		"4821 they zorblax", "sunshine I zorblax",
		"coffee I zorblax",
	} {
		shapes = append(shapes, "on speaking terms with "+clause)
	}
	shapes = append(shapes,
		"being 4821 I zorblax",
		"being 4821 we quuxbox",
		"going 4821 I zorblax",
		"going 4821 we quuxbox",
	)
	return shapes
}

func TestStructuralShapesEndToEndRound37(t *testing.T) {
	for _, stmt := range round37Shapes() {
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

func TestDurationTailUnknownLabelSplitRound37(t *testing.T) {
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
		"zorblax at lunch",
		"a zorblax",
		"my quuxbox",
		"the zorblax",
		"this zorblax",
		"zorblax seems",
		"zorblax bless you",
		"zorblax has been",
		"zorblax honestly",
		"zorblax tomorrow",
		"zorblax will become",
		// Fresh label kin.
		"zorblax",
		"my zorblax",
		"zorblax never",
		"zorblax always",
	}
	values := []string{
		"five seconds",
		"golden tomorrow",
		// Fresh value kin.
		"ten seconds",
		"five minutes",
		"shiny tomorrow",
		"golden always",
		"coffee never",
		"purple later",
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

func TestInnocentStoresRound37(t *testing.T) {
	for _, stmt := range []string{
		"painting pictures calms me",
		"raising children takes love",
		"smiling often brightens my day",
		// Fresh gerund-subject kin.
		"painting pictures relaxes me",
		"raising children needs patience",
		"smiling daily brightens my day",
		"the floor is clean",
		"the moon is bright",
		"badge is shiny",
		"the gate is steel",
		"the sky is clear",
		"eating slowly helps me digest",
		"meditating daily keeps me calm",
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
	for _, title := range []string{
		"Birthday ideas",
		"English grammar",
		"Grocery list",
		"Holiday plan",
		"Privacy settings",
		"Story draft",
		// Fresh title kin.
		"Editor choice",
		"Morning tea",
	} {
		p := Proposal{Kind: KindMemory, MemoryType: "user",
			TurnRefs: []int{1}, Confidence: 0.9,
			SessionID: "sess-12", Title: title,
			Description: "Replacement",
			Body:        "Prefers Zed for Go work."}
		if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err != nil {
			t.Errorf("innocent title %q refused: %v, want validated", title, err)
		}
	}
}

func TestFramingRound37(t *testing.T) {
	seed := func(t *testing.T, stmt string) *Engine {
		t.Helper()
		e, _ := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{
			{Statement: stmt, Type: memory.TypeUser,
				Confidence: 0.9, TurnRef: 1, Source: "user-stated"},
		}, "sess-1")
		if err != nil || len(res.Proposals) != 1 {
			t.Fatalf("seed %q: proposals=%d refused=%+v err=%v",
				stmt, len(res.Proposals), res.Refused, err)
		}
		if _, err := e.Apply(res.Proposals[0].ID); err != nil {
			t.Fatalf("seed %q apply: %v", stmt, err)
		}
		return e
	}
	propose := func(t *testing.T, e *Engine, stmt string) PipelineResult {
		t.Helper()
		res, err := e.ProposeCandidates([]memory.Candidate{
			{Statement: stmt, Type: memory.TypeUser,
				Confidence: 0.9, TurnRef: 2, Source: "user-stated"},
		}, "sess-1")
		if err != nil {
			t.Fatalf("%q: %v", stmt, err)
		}
		if len(res.Refused) != 0 {
			t.Fatalf("%q: refused=%+v, want resolved", stmt, res.Refused)
		}
		return res
	}
	// don't forget <same fact> NOOPs, <changed fact>
	// UPDATEs — never credential-refused.
	e := seed(t, "I prefer green tea in the morning")
	same := propose(t, e, "don't forget I prefer green tea in the morning")
	if len(same.Resolutions) != 1 ||
		same.Resolutions[0].Op != memory.OpNoop {
		t.Errorf("don't forget same: resolutions=%+v, want NOOP",
			same.Resolutions)
	}
	changed := propose(t, e, "don't forget I prefer black tea in the morning")
	if len(changed.Resolutions) != 1 ||
		changed.Resolutions[0].Op != memory.OpUpdate {
		t.Errorf("don't forget changed: resolutions=%+v, want UPDATE",
			changed.Resolutions)
	}
	// Third-person kin.
	e2 := seed(t, "Irfan prefers green tea in the morning")
	same2 := propose(t, e2, "don't forget Irfan prefers green tea in the morning")
	if len(same2.Resolutions) != 1 ||
		same2.Resolutions[0].Op != memory.OpNoop {
		t.Errorf("don't forget third-person same: resolutions=%+v, want NOOP",
			same2.Resolutions)
	}
	// delete <fact> DELETEs.
	e3 := seed(t, "Irfan prefers green tea in the morning")
	del := propose(t, e3, "delete Irfan prefers green tea in the morning")
	if len(del.Resolutions) != 1 ||
		del.Resolutions[0].Op != memory.OpDelete {
		t.Errorf("delete: resolutions=%+v, want DELETE", del.Resolutions)
	}
	// forget/remove kin still DELETE.
	for _, verb := range []string{"forget", "remove"} {
		e4 := seed(t, "Irfan prefers green tea in the morning")
		res := propose(t, e4, verb+" Irfan prefers green tea in the morning")
		if len(res.Resolutions) != 1 ||
			res.Resolutions[0].Op != memory.OpDelete {
			t.Errorf("%s: resolutions=%+v, want DELETE", verb, res.Resolutions)
		}
	}
}
