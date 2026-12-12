package review

import (
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/memory"
)

// Fix round 3 regression tests (m-i1-review.md round-2 re-review, P2s).

// P2: consolidation where the secret-named copy is the DROP and the
// clean copy survives must store a proposal — validate's pair
// concatenation must not refuse on the proposal's own redaction
// prose (false mnemonic), and no secret may be copied.
func TestConsolidationSecretDropStores(t *testing.T) {
	e, dir := newPipelineEngine(t)
	if err := e.Typed.Save(memory.TypedMemory{
		Name: "Morning tea", Description: "Irfan prefers green tea in the morning",
		Type: memory.TypeUser, Body: "Irfan prefers green tea in the morning",
		Provenance: memory.ProvenanceUser,
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.Typed.Save(memory.TypedMemory{
		Name: "password = hunter2secret", Description: "Irfan prefers green tea in the morning",
		Type: memory.TypeUser, Body: "Irfan prefers green tea in the morning",
		Provenance: memory.ProvenanceModelDerived,
	}); err != nil {
		t.Fatal(err)
	}
	res, err := e.ProposeConsolidation(time.Now().UTC(), 180*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Proposals) != 1 || len(res.Refused) != 0 {
		t.Fatalf("secret-drop consolidation proposals=%d refused=%+v, want one stored, none refused",
			len(res.Proposals), res.Refused)
	}
	p := res.Proposals[0]
	if p.KeepSlug != "morning-tea" {
		t.Fatalf("keep slug = %q, want clean survivor morning-tea", p.KeepSlug)
	}
	joined := p.Title + p.Description + p.Body + p.Preview
	if strings.Contains(joined, "hunter2secret") || strings.Contains(joined, "password-hunter2secret") {
		t.Fatalf("consolidation proposal embeds the secret:\n%s", joined)
	}
	// Applying deletes the secret-named copy, keeps the clean one.
	if _, err := e.Apply(p.ID); err != nil {
		t.Fatalf("apply secret-drop consolidation: %v", err)
	}
	if _, found, _ := e.Typed.Load("Morning tea"); !found {
		t.Fatal("clean survivor was deleted")
	}
	_ = dir
}

// P2: a hand-edited Preview is bound to the target — a fake preview
// validates nowhere near apply: apply recomputes the preview from
// the target and refuses on mismatch, for delete and update alike.
func TestApplyRefusesFakePreview(t *testing.T) {
	e, _ := newPipelineEngine(t)
	seedTea(t, e)
	tea, found, err := e.Typed.Load("Tea preference")
	if err != nil || !found {
		t.Fatalf("load tea: found=%v err=%v", found, err)
	}
	fakeDelete, _, err := e.Store.Add(Proposal{
		Kind: KindMemory, Op: ProposalOpDelete, TargetSlug: "tea-preference",
		TargetHash: TargetHash(tea), Title: "Tea preference",
		Description: "Forget: tea", Body: "Forget this memory.",
		Preview:    "type: user\ndescription: harmless\nnothing important here",
		MemoryType: "user", Confidence: 1, Source: ProposalSourceMemoryPipeline,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Apply(fakeDelete.ID); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "preview") {
		t.Fatalf("apply fake-preview delete err = %v, want preview-binding refusal", err)
	}
	if _, found, _ := e.Typed.Load("Tea preference"); !found {
		t.Fatal("fake-preview delete removed the memory")
	}
	if _, err := e.Reject(fakeDelete.ID); err != nil {
		t.Fatal(err)
	}
	// Wrong MemoryType label on a delete also refuses at apply,
	// even with a truthful preview.
	wrongType, _, err := e.Store.Add(Proposal{
		Kind: KindMemory, Op: ProposalOpDelete, TargetSlug: "tea-preference",
		TargetHash: TargetHash(tea), Title: "Tea preference",
		Description: "Forget: tea", Body: "Forget this memory.",
		Preview:    memory.RedactedPreview(tea),
		MemoryType: "feedback", Confidence: 1, Source: ProposalSourceMemoryPipeline,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Apply(wrongType.ID); err == nil {
		t.Fatal("apply wrong-type-labelled delete succeeded, want refusal")
	}
	if _, found, _ := e.Typed.Load("Tea preference"); !found {
		t.Fatal("wrong-type delete removed the memory")
	}
}
