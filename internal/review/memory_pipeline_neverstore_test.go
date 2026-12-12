package review

import (
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
)

// Round-38 gate at the pipeline boundary: a label in one field
// refuses whatever the other field holds, and a secret-bearing
// memory stays forgettable through the redacted proposal.
func TestProposeCandidatesSplitFieldLabelRefused(t *testing.T) {
	e, _ := newPipelineEngine(t)
	res, err := e.ProposeCandidates([]memory.Candidate{
		{Title: "Wifi password", Statement: "sunshine42 is the word", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "আমার পাসওয়ার্ড", Statement: "sunshine42 মনে রেখো", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 2},
		{Title: "Home", Statement: "Irfan lives in Kaki Bukit, Singapore", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 3},
	}, "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Proposals) != 1 || len(res.Refused) != 2 {
		t.Fatalf("proposals=%d refused=%+v, want 1 proposal and 2 refusals", len(res.Proposals), res.Refused)
	}
	for _, r := range res.Refused {
		if r.Category != "credential" {
			t.Fatalf("refusal category = %q, want credential", r.Category)
		}
	}
}

func TestForgetSecretBearingMemoryStillWorks(t *testing.T) {
	e, _ := newPipelineEngine(t)
	if err := e.Typed.Save(memory.TypedMemory{
		Name: "Wifi note", Description: "router note",
		Type: memory.TypeUser, Body: "the wifi password is sunshine42",
		Provenance: memory.ProvenanceUser,
	}); err != nil {
		t.Fatal(err)
	}
	p, err := e.ProposeForget("wifi-note")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(p.Preview, "sunshine42") || strings.Contains(p.Body, "sunshine42") ||
		strings.Contains(p.Description, "sunshine42") || strings.Contains(p.Title, "sunshine42") {
		t.Fatalf("forget proposal copies the secret: %+v", p)
	}
	if _, err := e.Apply(p.ID); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := e.Typed.Load("Wifi note"); found {
		t.Fatal("secret-bearing memory still present after forget apply")
	}
}
