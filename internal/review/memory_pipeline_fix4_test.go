package review

import (
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
)

// Fix round 4 (m-i1-review.md round-3 re-review, P1-1T): value-first
// and generic code-label candidates are refused at proposal time,
// end-to-end — they never reach a stored proposal or memory. An
// innocent predicate mention still proposes.
func TestProposeCandidatesRefusesValueFirstAndGenericCode(t *testing.T) {
	e, _ := newPipelineEngine(t)
	res, err := e.ProposeCandidates([]memory.Candidate{
		{Title: "Wifi", Statement: "sunshine is my wifi password", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "Gate", Statement: "my gate code is 4821", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 2},
		{Title: "Use", Statement: "use sunshine as my password", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 3},
		{Title: "Ops", Statement: "credentials are checked at the gate every morning", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 4},
	}, "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Proposals) != 1 || len(res.Refused) != 3 {
		t.Fatalf("proposals=%d refused=%+v, want 1 proposal and 3 refusals", len(res.Proposals), res.Refused)
	}
	for _, p := range res.Proposals {
		joined := p.Title + p.Description + p.Body + p.Preview
		if strings.Contains(joined, "sunshine") || strings.Contains(joined, "4821") {
			t.Fatalf("proposal embeds a secret: %q", joined)
		}
	}
}
