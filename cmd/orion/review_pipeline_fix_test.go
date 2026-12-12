package main

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
	"github.com/irfan/orion/internal/review"
)

// P1-3 (m-i1-review.md): the owner signature must be informed. List
// shows op/target/source and old vs new content for update/delete,
// and never claims apply will refuse for an update/delete proposal.
func TestReviewListShowsOpTargetAndOldVsNew(t *testing.T) {
	dataDir := writeReviewConfig(t, ``)
	typed, err := memory.NewTypedStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := typed.Save(memory.TypedMemory{
		Name: "Tea preference", Description: "Irfan prefers green tea in the morning",
		Type: memory.TypeUser, Body: "Irfan prefers green tea in the morning",
		Provenance: memory.ProvenanceUser,
	}); err != nil {
		t.Fatal(err)
	}
	if err := typed.Save(memory.TypedMemory{
		Name: "Old note", Description: "An old note", Type: memory.TypeUser, Body: "old note body",
	}); err != nil {
		t.Fatal(err)
	}
	store, err := review.NewStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	engine := &review.Engine{Store: store, Typed: typed}
	if _, err := engine.ProposeCandidates([]memory.Candidate{
		{Title: "Tea preference", Statement: "Irfan prefers black tea in the morning", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1, Source: "heuristic"},
	}, "sess-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.ProposeForget("old-note"); err != nil {
		t.Fatal(err)
	}

	out, _, err := captureOutput(func() error { return cmdReview(context.Background(), []string{"list"}) })
	if err != nil {
		t.Fatalf("review list: %v", err)
	}
	for _, want := range []string{
		"UPDATE", "tea-preference", "memory-pipeline",
		"green tea", "black tea", // old vs new
		"DELETE", "old-note",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("list output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "apply will refuse") {
		t.Fatalf("list misleadingly claims update/delete apply will refuse:\n%s", out)
	}
}
