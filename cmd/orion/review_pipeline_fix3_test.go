package main

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
	"github.com/irfan/orion/internal/review"
)

// Fix round 3 (m-i1-review.md round-2 re-review, P2): the CLI must
// not render hand-edited secret-shaped fields verbatim, and a
// stored preview that does not match the target is marked
// unverified with the recomputed current content shown instead.
func TestReviewListRedactsSecretFieldsAndFakePreview(t *testing.T) {
	dataDir := writeReviewConfig(t, ``)
	typed, err := memory.NewTypedStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	tea := memory.TypedMemory{
		Name: "Tea preference", Description: "Irfan prefers green tea in the morning",
		Type: memory.TypeUser, Body: "Irfan prefers green tea in the morning",
		Provenance: memory.ProvenanceUser,
	}
	if err := typed.Save(tea); err != nil {
		t.Fatal(err)
	}
	store, err := review.NewStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	// Hand-edited proposal: secret-shaped fields + fake preview.
	if _, _, err := store.Add(review.Proposal{
		Kind: review.KindMemory, Op: review.ProposalOpDelete, TargetSlug: "tea-preference",
		TargetHash:  review.TargetHash(tea),
		Title:       "password = hunter2secret",
		Description: "Forget: password = hunter2secret",
		Body:        "Forget this memory. password = hunter2secret",
		Preview:     "type: user\ndescription: harmless\nnothing important here",
		MemoryType:  "user", Confidence: 1,
		Source:    review.ProposalSourceMemoryPipeline,
		SessionID: "sk-abcdefghijklmnopqrstuvwxyz0123456789",
	}); err != nil {
		t.Fatal(err)
	}
	out, _, err := captureOutput(func() error { return cmdReview(context.Background(), []string{"list"}) })
	if err != nil {
		t.Fatalf("review list: %v", err)
	}
	if strings.Contains(out, "hunter2secret") || strings.Contains(out, "sk-abcdefghijklmnopqrstuvwxyz") {
		t.Fatalf("list rendered secret-shaped fields verbatim:\n%s", out)
	}
	if strings.Contains(out, "nothing important here") {
		t.Fatalf("list rendered the fake preview as current content:\n%s", out)
	}
	for _, want := range []string{"redacted", "preview", "does not match", "green tea"} {
		if !strings.Contains(strings.ToLower(out), want) {
			t.Fatalf("list output missing %q:\n%s", want, out)
		}
	}
}
