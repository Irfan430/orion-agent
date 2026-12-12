package review

import (
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
)

// Fix round 33 (m-i1-review.md round-32 re-review,
// P1-1BD + P2): the 46 verbatim discourse-tail,
// material-adjective, locative, carrier-adjective
// and complex-preposition shapes refuse end-to-end;
// the four gerund-subject / ordinary clause-time
// innocents store again.

func TestStructuralShapesEndToEndRound33(t *testing.T) {
	shapes := []string{
		"zorblax sunshine in the long run",
		"zorblax sunshine needless to say",
		"zorblax sunshine on second thought",
		"zorblax sunshine when all is said and done",
		"zorblax sunshine in name only",
		"zorblax sunshine so to speak",
		"zorblax sunshine in the second place",
		"zorblax sunshine in the short run",
		"zorblax sunshine needless to mention",
		"zorblax sunshine when all is said",
		"zorblax sunshine in name",
		"zorblax sunshine so to say",
		"zorblaxed the golden",
		"to zorblax the golden",
		"zorblaxing my golden",
		"zorblaxed the wooden",
		"zorblaxed the bronze",
		"zorblaxed the copper",
		"to zorblax the bronze",
		"zorblaxing my bronze",
		"zorblaxing the sunshine at home",
		"zorblaxed the sunshine at home",
		"to zorblax the sunshine at home",
		"zorblaxing my sunshine at home",
		"sunshine ends up zorblaxing",
		"sunshine is ready to zorblax",
		"sunshine is set to zorblax",
		"sunshine is bound to zorblax",
		"sunshine is free to zorblax",
		"sunshine is happy to zorblax",
		"sunshine is slow to zorblax",
		"sunshine winds up zorblaxing",
		"at the back of sunshine I zorblax",
		"given sunshine I zorblax",
		"like sunshine I zorblax",
		"bar sunshine I zorblax",
		"away from sunshine I zorblax",
		"given the sunshine I zorblax",
		"like my sunshine I zorblax",
		"bar the sunshine I zorblax",
		"away from my sunshine I zorblax",
		"at the front of sunshine I zorblax",
		"at the side of sunshine I zorblax",
		"at the top of sunshine I zorblax",
		"at the bottom of sunshine I zorblax",
		"at the heart of sunshine I zorblax",
	}
	if len(shapes) != 46 {
		t.Fatalf("verbatim shapes = %d, want 46", len(shapes))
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

func TestInnocentClauseStoresRound33(t *testing.T) {
	for _, stmt := range []string{
		"stretching daily keeps me flexible",
		"praying daily keeps me calm",
		"the train leaves at 7",
		"I take the bus to work",
		"jogging daily keeps me healthy",
		"the bus arrives at 7",
		"I take the train to work",
		"the shop is open 9",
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
