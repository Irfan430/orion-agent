package review

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/memory"
)

// Fix round 2 regression tests (m-i1-review.md re-review).

// P2: consolidation proposal must not embed a secret-shaped survivor
// name/slug; KeepHash is dedup substance so a changed survivor can be
// re-proposed after rejection instead of deduping forever.
func TestConsolidationSecretSurvivorRedactedAndKeepHashDedup(t *testing.T) {
	e, dir := newPipelineEngine(t)
	if err := e.Typed.Save(memory.TypedMemory{
		Name: "password = hunter2secret", Description: "Irfan prefers green tea in the morning",
		Type: memory.TypeUser, Body: "Irfan prefers green tea in the morning", Provenance: memory.ProvenanceUser,
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.Typed.Save(memory.TypedMemory{
		Name: "Morning tea", Description: "Irfan prefers green tea in the morning",
		Type: memory.TypeUser, Body: "Irfan prefers green tea in the morning", Provenance: memory.ProvenanceModelDerived,
	}); err != nil {
		t.Fatal(err)
	}
	res, err := e.ProposeConsolidation(time.Now().UTC(), 180*24*time.Hour)
	if err != nil || len(res.Proposals) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	p := res.Proposals[0]
	joined := p.Title + p.Description + p.Body + p.Preview
	if strings.Contains(joined, "hunter2secret") || strings.Contains(joined, "password-hunter2secret") {
		t.Fatalf("consolidation proposal embeds secret survivor name/slug:\n%s", joined)
	}
	// The structured keep_slug addressing field necessarily names
	// the survivor file; every human-readable field and the audit
	// log must be clean.
	proposalData, err := os.ReadFile(filepath.Join(dir, "review", "proposals", p.ID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(proposalData), "\n") {
		if strings.Contains(line, "hunter2secret") && !strings.Contains(line, `"keep_slug"`) {
			t.Fatalf("secret embedded outside structured keep_slug addressing: %s", line)
		}
	}
	logData, _ := os.ReadFile(filepath.Join(dir, "review", "review-log.jsonl"))
	if strings.Contains(string(logData), "hunter2secret") {
		t.Fatalf("secret embedded in audit log: %s", logData)
	}
	_ = dir

	// KeepHash dedup deadlock: survivor changes (source only, content
	// still an exact duplicate) -> apply refuses -> reject -> re-run
	// must store a fresh proposal, not dedupe against the rejected one.
	e2, _ := newPipelineEngine(t)
	seedTea(t, e2)
	if err := e2.Typed.Save(memory.TypedMemory{
		Name: "Morning tea", Description: "Irfan prefers green tea in the morning",
		Type: memory.TypeUser, Body: "Irfan prefers green tea in the morning", Provenance: memory.ProvenanceModelDerived,
	}); err != nil {
		t.Fatal(err)
	}
	res, err = e2.ProposeConsolidation(time.Now().UTC(), 180*24*time.Hour)
	if err != nil || len(res.Proposals) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	p = res.Proposals[0]
	keep, found, err := e2.Typed.Load(p.KeepSlug)
	if err != nil || !found {
		t.Fatalf("load survivor: found=%v err=%v", found, err)
	}
	keep.Source = "changed-source"
	keep.Confidence = 0.5
	if err := e2.Typed.Save(keep); err != nil {
		t.Fatal(err)
	}
	if _, err := e2.Apply(p.ID); err == nil {
		t.Fatal("apply succeeded although survivor changed since proposal")
	}
	if _, err := e2.Reject(p.ID); err != nil {
		t.Fatal(err)
	}
	res, err = e2.ProposeConsolidation(time.Now().UTC(), 180*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Proposals) != 1 || res.Deduped != 0 {
		t.Fatalf("re-proposal after survivor change = %+v deduped=%d, want one fresh proposal", res.Proposals, res.Deduped)
	}
}

// P2: update apply must not retain a secret-shaped previous body in
// history; a secret-shaped memory NAME refuses update with a clear
// delete-and-re-add path.
func TestUpdateApplyRedactsSecretHistory(t *testing.T) {
	e, dir := newPipelineEngine(t)
	if err := e.Typed.Save(memory.TypedMemory{
		Name: "Wifi note", Description: "wifi details", Type: memory.TypeUser,
		Body: "password = hunter2secret",
	}); err != nil {
		t.Fatal(err)
	}
	res, err := e.ProposeCandidates([]memory.Candidate{
		{Title: "Wifi note", Statement: "Irfan prefers green tea in the morning", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
	}, "sess-1")
	if err != nil || len(res.Proposals) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if _, err := e.Apply(res.Proposals[0].ID); err != nil {
		t.Fatalf("apply sanitising update: %v", err)
	}
	m, found, _ := e.Typed.Load("Wifi note")
	if !found || strings.Contains(m.Body+m.Description, "hunter2secret") {
		t.Fatalf("secret retained after update:\n%s", m.Body)
	}
	if !strings.Contains(strings.ToLower(m.Body), "redacted") {
		t.Fatalf("history should carry a redaction note, got:\n%s", m.Body)
	}
	if path := walkContains(t, dir, "hunter2secret"); path != "" {
		t.Fatalf("secret still persisted in %s after sanitising update", path)
	}

	// Secret-shaped name: update refuses, pointing at forget + re-add.
	e2, _ := newPipelineEngine(t)
	secretNamed := memory.TypedMemory{
		Name: "password = hunter2secret", Description: "wifi details", Type: memory.TypeUser, Body: "wifi details body",
	}
	if err := e2.Typed.Save(secretNamed); err != nil {
		t.Fatal(err)
	}
	p, _, err := e2.Store.Add(Proposal{
		Kind: KindMemory, Op: ProposalOpUpdate, TargetSlug: "password-hunter2secret",
		TargetHash: TargetHash(secretNamed), Title: "[redacted memory name]",
		Description: "Irfan prefers green tea in the morning", Body: "Irfan prefers green tea in the morning",
		Preview: "[redacted: current content withheld]", MemoryType: "user", Confidence: 0.9,
		Source: ProposalSourceMemoryPipeline,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = e2.Apply(p.ID)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "forget") {
		t.Fatalf("update of secret-named memory err = %v, want refusal pointing at forget/re-add", err)
	}
	if strings.Contains(err.Error(), "hunter2secret") {
		t.Fatalf("refusal error leaks the secret: %v", err)
	}
}

// P2: hand-edited Preview / delete provenance / stripped pipeline
// hashes are validated; legacy proposals without hashes still pass
// validation (the CLI warns instead).
func TestValidateHandEditedPreviewProvenanceAndPipelineHash(t *testing.T) {
	base := Proposal{
		Kind: KindMemory, Title: "Home", Description: "Irfan lives in Kaki Bukit",
		Body: "Irfan lives in Kaki Bukit", MemoryType: "user",
		SessionID: "sess-1", TurnRefs: []int{1}, Confidence: 0.9,
	}
	secretPreview := base
	secretPreview.Preview = "password = hunter2secret"
	if err := validateProposal(secretPreview, map[int]bool{1: true}, nil, nil); err == nil {
		t.Fatal("add proposal with secret-shaped Preview validated clean")
	}
	secretSessionDelete := Proposal{
		Kind: KindMemory, Op: ProposalOpDelete, TargetSlug: "tea-preference",
		Title: "Tea preference", Description: "Forget: tea", Body: "Forget this memory.",
		Preview: "description: tea", MemoryType: "user", Confidence: 1,
		Source: ProposalSourceMemoryPipeline, SessionID: "sk-abcdefghijklmnopqrstuvwxyz0123456789",
		TargetHash: strings.Repeat("a", 64),
	}
	if err := validateProposal(secretSessionDelete, nil, nil, nil); err == nil {
		t.Fatal("delete with secret-shaped session_id validated clean")
	}
	noHash := secretSessionDelete
	noHash.SessionID = ""
	noHash.TargetHash = ""
	if err := validateProposal(noHash, nil, nil, nil); err == nil {
		t.Fatal("pipeline delete without target_hash validated clean")
	}
	noPreview := secretSessionDelete
	noPreview.SessionID = ""
	noPreview.Preview = ""
	if err := validateProposal(noPreview, nil, nil, nil); err == nil {
		t.Fatal("pipeline delete without preview validated clean")
	}
	updateNoHash := Proposal{
		Kind: KindMemory, Op: ProposalOpUpdate, TargetSlug: "tea-preference",
		Title: "Tea preference", Description: "Irfan prefers black tea", Body: "Irfan prefers black tea",
		Preview: "description: green tea", MemoryType: "user", Confidence: 0.9,
		Source: ProposalSourceMemoryPipeline,
	}
	if err := validateProposal(updateNoHash, nil, nil, nil); err == nil {
		t.Fatal("pipeline update without target_hash validated clean")
	}
	// Legacy delete (no pipeline source, no hash/preview): validation
	// passes; the CLI warning is the guard.
	legacy := Proposal{
		Kind: KindMemory, Op: ProposalOpDelete, TargetSlug: "tea-preference",
		Title: "Tea preference", Description: "Forget: tea", Body: "Forget this memory.",
		MemoryType: "user", Confidence: 1, SessionID: "sess-1", TurnRefs: []int{1},
	}
	if err := validateProposal(legacy, map[int]bool{1: true}, nil, nil); err != nil {
		t.Fatalf("legacy delete should still validate: %v", err)
	}
	// Audit detail must not embed a secret-shaped slug.
	detail := proposalDetail(Proposal{
		Kind: KindMemory, Op: ProposalOpDelete, TargetSlug: "password-hunter2secret",
		Title: "[redacted memory name]",
	})
	if strings.Contains(detail, "hunter2secret") {
		t.Fatalf("audit detail leaks secret slug: %q", detail)
	}
}

// P2: a secret split via provenance fields (source/session) plus the
// statement is refused at propose time.
func TestSplitSecretViaProvenanceRefused(t *testing.T) {
	for _, tc := range []struct {
		name, session, source string
	}{
		{"via candidate source", "sess-1", "sk-abc123"},
		{"via session id", "sk-abc123", "heuristic"},
	} {
		e, dir := newPipelineEngine(t)
		res, err := e.ProposeCandidates([]memory.Candidate{
			{Title: "Home", Statement: "Irfan lives in Kaki Bukit def456ghi789", Type: memory.TypeUser,
				Confidence: 0.9, TurnRef: 1, Source: tc.source},
		}, tc.session)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Proposals) != 0 || len(res.Refused) != 1 {
			t.Fatalf("%s: proposals=%d refused=%+v, want refused", tc.name, len(res.Proposals), res.Refused)
		}
		if path := walkContains(t, dir, "def456ghi789"); path != "" {
			t.Fatalf("%s: split-secret fragment persisted in %s", tc.name, path)
		}
	}
}
