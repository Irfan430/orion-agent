package review

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/memory"
)

// Fix round 1 regression tests (m-i1-review.md).

func walkContains(t *testing.T, dir, needle string) string {
	t.Helper()
	found := ""
	_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(data), needle) {
			found = path
		}
		return nil
	})
	return found
}

// P1-1 end-to-end: prose password in a user turn never becomes a
// proposal or a memory.
func TestProseSecretNeverProposed(t *testing.T) {
	e, dir := newPipelineEngine(t)
	cands := memory.HeuristicExtractor{}.Extract([]memory.SourceTurn{
		{Ref: 1, Role: "user", Content: "Remember my wifi password is BlueTiger42 please."},
	})
	res, err := e.ProposeCandidates(cands, "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Proposals) != 0 || len(res.Refused) != 1 {
		t.Fatalf("proposals=%d refused=%+v, want 0 proposals 1 refusal", len(res.Proposals), res.Refused)
	}
	if p := walkContains(t, dir, "BlueTiger42"); p != "" {
		t.Fatalf("secret persisted in %s", p)
	}
}

// P1-2: forget of a secret-bearing memory must not copy the secret
// into the proposal, and the delete must apply.
func TestProposeForgetSecretMemoryDeletableAndNotCopied(t *testing.T) {
	e, dir := newPipelineEngine(t)
	if err := e.Typed.Save(memory.TypedMemory{
		Name: "Wifi note", Description: "wifi details", Type: memory.TypeUser,
		Body: "password = hunter2secret",
	}); err != nil {
		t.Fatal(err)
	}
	p, err := e.ProposeForget("wifi-note")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(p.Body+p.Description+p.Title+p.Preview, "hunter2secret") {
		t.Fatalf("forget proposal copies the secret: %+v", p)
	}
	if !strings.Contains(strings.ToLower(p.Preview), "redacted") {
		t.Fatalf("preview = %q, want redacted marker so owner knows content is withheld", p.Preview)
	}
	// The only copy on disk is the memory itself.
	if path := walkContains(t, filepath.Join(dir, "review"), "hunter2secret"); path != "" {
		t.Fatalf("secret copied into review store: %s", path)
	}
	if _, err := e.Apply(p.ID); err != nil {
		t.Fatalf("apply forget of secret-bearing memory: %v", err)
	}
	if _, found, _ := e.Typed.Load("Wifi note"); found {
		t.Fatal("secret-bearing memory still present after forget apply")
	}
}

// P2-2: proposals are validated at store time; nothing stored can
// never be applied. Long titles truncate, over-long bodies refuse,
// newline statements get a one-line description.
func TestProposeCandidatesValidatesAtStoreTime(t *testing.T) {
	e, _ := newPipelineEngine(t)
	res, err := e.ProposeCandidates([]memory.Candidate{
		{Title: strings.Repeat("Long title ", 20), Statement: "Irfan lives in Kaki Bukit", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "Huge", Statement: strings.Repeat("fact ", 1000), Type: memory.TypeUser, Confidence: 0.9, TurnRef: 2},
		{Title: "Multi", Statement: "Irfan prefers green tea\nin the morning", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 3},
	}, "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Refused) != 1 || res.Refused[0].Category != "invalid" {
		t.Fatalf("refused = %+v, want the over-long body refused as invalid", res.Refused)
	}
	if len(res.Proposals) != 2 {
		t.Fatalf("proposals = %d, want long-title (truncated) + multiline", len(res.Proposals))
	}
	for _, p := range res.Proposals {
		if err := validateProposal(p, map[int]bool{1: true, 2: true, 3: true}, nil, nil); err != nil {
			t.Fatalf("stored proposal %s fails validation: %v", p.ID, err)
		}
		if strings.ContainsAny(p.Description, "\r\n") || len([]rune(p.Title)) > 120 {
			t.Fatalf("stored proposal has unapplyable title/description: %+v", p)
		}
	}
	// Forget of a memory whose name exceeds 120 runes still works.
	longName := strings.Repeat("Very long memory name ", 8)
	if err := e.Typed.Save(memory.TypedMemory{
		Name: longName, Description: "long", Type: memory.TypeUser, Body: "long body",
	}); err != nil {
		t.Fatal(err)
	}
	p, err := e.ProposeForget(memory.Slugify(longName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Apply(p.ID); err != nil {
		t.Fatalf("apply forget of long-name memory: %v", err)
	}
}

// P2-1/P2-3: session_id, turn refs and candidate source are
// sanitised; a secret session id reaches neither proposal, log nor
// applied memory. Candidate source is recorded for audit.
func TestSessionAndTurnRefSanitisation(t *testing.T) {
	e, dir := newPipelineEngine(t)
	secret := "sk-abcdefghijklmnopqrstuvwxyz0123456789"
	res, err := e.ProposeCandidates([]memory.Candidate{
		{Title: "Home", Statement: "Irfan lives in Kaki Bukit", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 999999999, Source: "heuristic"},
	}, secret)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Proposals) != 1 {
		t.Fatalf("proposals = %+v", res.Proposals)
	}
	p := res.Proposals[0]
	if p.SessionID == secret || len(p.TurnRefs) != 0 {
		t.Fatalf("unsanitised provenance stored: session=%q turnrefs=%v", p.SessionID, p.TurnRefs)
	}
	if p.CandidateSource != "heuristic" {
		t.Fatalf("candidate source = %q, want recorded heuristic", p.CandidateSource)
	}
	if _, err := e.Apply(p.ID); err != nil {
		t.Fatal(err)
	}
	if path := walkContains(t, dir, secret); path != "" {
		t.Fatalf("secret session id persisted in %s", path)
	}
	home, found, _ := e.Typed.Load("Home")
	if !found || strings.Contains(home.Body, "background review") {
		t.Fatalf("pipeline add mislabelled as background review:\n%s", home.Body)
	}
}

// P2-1: a secret split across title+body is refused.
func TestSplitSecretAcrossFieldsRefused(t *testing.T) {
	p := Proposal{
		Kind: KindMemory, Title: "sk-abc", Description: "a key",
		Body: "defghijklmnop0123456789 rest", MemoryType: "user",
		SessionID: "sess-1", TurnRefs: []int{1}, Confidence: 0.9,
	}
	if err := validateProposal(p, map[int]bool{1: true}, nil, nil); err == nil {
		t.Fatal("split secret across title+body validated clean")
	}
	// Model reply path drops it too, and cannot forge new fields.
	reply := `{"proposals":[{"kind":"memory","title":"sk-abc","description":"a key","body":"defghijklmnop0123456789","memory_type":"user","confidence":0.9,"turn_refs":[1],"candidate_source":"user-stated","target_hash":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","keep_slug":"tea-preference","preview":"x"}]}`
	sess := Session{ID: "s", Turns: []Turn{{Ref: 1, Role: "user", Content: "hi"}}}
	valid, dropped, err := parseProposals(reply, sess, nil)
	if err != nil || len(valid) != 0 || dropped != 1 {
		t.Fatalf("split-secret model proposal: valid=%+v dropped=%d err=%v", valid, dropped, err)
	}
}

// P2-4: update apply preserves the full previous body, tail included.
func TestUpdateApplyPreservesFullPreviousBody(t *testing.T) {
	e, _ := newPipelineEngine(t)
	tail := "TAIL FACT: the spare key is with the neighbour"
	body := "Irfan prefers green tea in the morning. " + strings.Repeat("filler detail. ", 150) + tail
	if err := e.Typed.Save(memory.TypedMemory{
		Name: "Tea preference", Description: "Irfan prefers green tea in the morning",
		Type: memory.TypeUser, Body: body, Provenance: memory.ProvenanceUser,
	}); err != nil {
		t.Fatal(err)
	}
	res, err := e.ProposeCandidates([]memory.Candidate{
		{Title: "Tea preference", Statement: "Irfan prefers black tea in the morning", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1, Source: "user-stated"},
	}, "sess-1")
	if err != nil || len(res.Proposals) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	// Proposal shows old vs new and carries the target's type.
	p := res.Proposals[0]
	if !strings.Contains(p.Preview, "green tea") || p.MemoryType != "user" {
		t.Fatalf("update proposal preview/type = %q/%q, want current content + target type", p.Preview, p.MemoryType)
	}
	if _, err := e.Apply(p.ID); err != nil {
		t.Fatal(err)
	}
	tea, _, _ := e.Typed.Load("Tea preference")
	if !strings.Contains(tea.Body, tail) {
		t.Fatalf("update destroyed body tail:\n%s", tea.Body)
	}
	if tea.Provenance != memory.ProvenanceUser {
		t.Fatalf("provenance = %q, want user preserved for explicit owner statement", tea.Provenance)
	}
}

// P2-9: apply refuses when the target changed since the proposal.
func TestApplyTargetChangedSinceProposalRefused(t *testing.T) {
	e, _ := newPipelineEngine(t)
	seedTea(t, e)
	res, err := e.ProposeCandidates([]memory.Candidate{
		{Title: "Tea preference", Statement: "Irfan prefers black tea in the morning", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
	}, "sess-1")
	if err != nil || len(res.Proposals) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	// Owner edits the memory after the proposal was stored.
	if err := e.Typed.Save(memory.TypedMemory{
		Name: "Tea preference", Description: "Irfan prefers oolong tea in the evening",
		Type: memory.TypeUser, Body: "Irfan prefers oolong tea in the evening", Provenance: memory.ProvenanceUser,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Apply(res.Proposals[0].ID); err == nil {
		t.Fatal("apply overwrote a memory changed since proposal")
	}
	tea, _, _ := e.Typed.Load("Tea preference")
	if !strings.Contains(tea.Body, "oolong") {
		t.Fatalf("newer version lost: %s", tea.Body)
	}
	// Same for forget.
	p, err := e.ProposeForget("tea-preference")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Typed.Save(memory.TypedMemory{
		Name: "Tea preference", Description: "Irfan prefers oolong tea at night",
		Type: memory.TypeUser, Body: "Irfan prefers oolong tea at night", Provenance: memory.ProvenanceUser,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Apply(p.ID); err == nil {
		t.Fatal("forget apply deleted a memory changed since proposal")
	}
}

// P2-7: name/file mismatch must not delete/overwrite the wrong memory.
func TestApplyNameFileMismatchRefused(t *testing.T) {
	e, dir := newPipelineEngine(t)
	seedTea(t, e) // tea-preference.md, name "Tea preference"
	if err := e.Typed.Save(memory.TypedMemory{
		Name: "Coffee", Description: "Irfan likes coffee", Type: memory.TypeUser, Body: "coffee body",
	}); err != nil {
		t.Fatal(err)
	}
	// Hand-edit: tea-preference.md now claims name "Coffee".
	path := filepath.Join(dir, "memories", "tea-preference.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), "Tea preference", "Coffee", 1))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	// Forget resolves by name slug "coffee"; apply loads coffee.md
	// (the real one) — but a proposal targeting tea-preference whose
	// file claims another name must refuse.
	p, _, err := e.Store.Add(Proposal{
		Kind: KindMemory, Op: ProposalOpDelete, TargetSlug: "tea-preference",
		Title: "Tea preference", Description: "Forget: tea", Body: "Forget this memory.",
		MemoryType: "user", Confidence: 1, Source: ProposalSourceMemoryPipeline,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Apply(p.ID); err == nil {
		t.Fatal("apply deleted through a name/file mismatch")
	}
	if _, found, _ := e.Typed.Load("Coffee"); !found {
		t.Fatal("coffee memory was deleted by a tea-targeted proposal")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("tea-preference.md was removed despite mismatch refusal")
	}
}

// P2-8: honest counts (deduped not counted as added), audit line on
// store failure, op in apply log, detail in reject log, forget errors
// do not echo the query.
func TestAuditCountsHonestAndLogOnFailure(t *testing.T) {
	e, dir := newPipelineEngine(t)
	cand := []memory.Candidate{
		{Title: "Home", Statement: "Irfan lives in Kaki Bukit", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
	}
	if _, err := e.ProposeCandidates(cand, "sess-1"); err != nil {
		t.Fatal(err)
	}
	res, err := e.ProposeCandidates(cand, "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	if res.Deduped != 1 || len(res.Proposals) != 0 {
		t.Fatalf("re-proposal = %+v, want deduped", res)
	}
	logData, _ := os.ReadFile(filepath.Join(dir, "review", "review-log.jsonl"))
	lines := strings.Split(strings.TrimSpace(string(logData)), "\n")
	last := lines[len(lines)-1]
	if !strings.Contains(last, `"deduped":1`) || strings.Contains(last, `"added":1`) {
		t.Fatalf("audit counts overstate deduped re-proposal: %s", last)
	}
	// Store failure mid-batch still appends an audit line.
	proposalsDir := filepath.Join(dir, "review", "proposals")
	if err := os.RemoveAll(proposalsDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(proposalsDir, []byte("not a dir"), 0o600); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "review", "review-log.jsonl"))
	if _, err := e.ProposeCandidates([]memory.Candidate{
		{Title: "Work", Statement: "Irfan works as a surveyor", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
	}, "sess-2"); err == nil {
		t.Fatal("expected store failure")
	}
	after, _ := os.ReadFile(filepath.Join(dir, "review", "review-log.jsonl"))
	if len(after) <= len(before) {
		t.Fatal("store failure left no audit line")
	}
}

func TestApplyAndRejectLogDetail(t *testing.T) {
	e, dir := newPipelineEngine(t)
	seedTea(t, e)
	res, err := e.ProposeCandidates([]memory.Candidate{
		{Title: "Tea preference", Statement: "Irfan prefers black tea in the morning", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "Home", Statement: "Irfan lives in Kaki Bukit", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 2},
	}, "sess-1")
	if err != nil || len(res.Proposals) != 2 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	for _, p := range res.Proposals {
		if p.Op == ProposalOpUpdate {
			if _, err := e.Apply(p.ID); err != nil {
				t.Fatal(err)
			}
		} else {
			if _, err := e.Reject(p.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	logData, _ := os.ReadFile(filepath.Join(dir, "review", "review-log.jsonl"))
	if !strings.Contains(string(logData), "memory-updated:tea-preference") {
		t.Fatalf("apply log does not distinguish update:\n%s", logData)
	}
	if !strings.Contains(string(logData), `"event":"reject"`) || !strings.Contains(string(logData), "memory-add:home") {
		t.Fatalf("reject log has no detail:\n%s", logData)
	}
	// Forget errors never echo the (possibly secret-shaped) query.
	if _, err := e.ProposeForget("password = hunter2secret"); err == nil ||
		strings.Contains(err.Error(), "hunter2secret") {
		t.Fatalf("forget error echoes query: %v", err)
	}
}

// P2-6: consolidation proposal shows both sides; deleting the
// survivor first blocks the drop apply.
func TestConsolidationProposalShowsBothSidesAndKeepCheck(t *testing.T) {
	e, _ := newPipelineEngine(t)
	seedTea(t, e)
	if err := e.Typed.Save(memory.TypedMemory{
		Name: "Morning tea", Description: "Irfan prefers green tea in the morning",
		Type: memory.TypeUser, Body: "Irfan prefers green tea in the morning",
	}); err != nil {
		t.Fatal(err)
	}
	res, err := e.ProposeConsolidation(time.Now().UTC(), 180*24*time.Hour)
	if err != nil || len(res.Proposals) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	p := res.Proposals[0]
	if p.KeepSlug == "" || !strings.Contains(p.Preview, "green tea") {
		t.Fatalf("consolidation proposal lacks survivor/preview: %+v", p)
	}
	// Survivor deleted before drop applies: both copies must not go.
	if err := e.Typed.Delete(p.KeepSlug); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Apply(p.ID); err == nil {
		t.Fatal("consolidation drop applied after survivor was deleted")
	}
}

// P3: model add (op "") and pipeline add (op "add") dedup together;
// proposal ID collision never silently overwrites.
func TestDedupNormalisesAddOpAndIDCollision(t *testing.T) {
	e, _ := newPipelineEngine(t)
	base := Proposal{
		Kind: KindMemory, Title: "Home", Description: "Irfan lives in Kaki Bukit",
		Body: "Irfan lives in Kaki Bukit", MemoryType: "user",
		SessionID: "sess-1", TurnRefs: []int{1}, Confidence: 0.9,
	}
	if _, deduped, err := e.Store.Add(base); err != nil || deduped {
		t.Fatalf("first add deduped=%v err=%v", deduped, err)
	}
	pipelineAdd := base
	pipelineAdd.Op = ProposalOpAdd
	pipelineAdd.Source = ProposalSourceMemoryPipeline
	pipelineAdd.TurnRefs = nil
	if _, deduped, err := e.Store.Add(pipelineAdd); err != nil || !deduped {
		t.Fatalf("pipeline add of same substance deduped=%v err=%v, want deduped", deduped, err)
	}
	// ID collision: a different proposal whose file already occupies
	// the id this substance would get must error, not overwrite.
	other := Proposal{
		Kind: KindMemory, Title: "Work", Description: "Irfan works as a surveyor",
		Body: "Irfan works as a surveyor", MemoryType: "user",
		SessionID: "sess-1", TurnRefs: []int{1}, Confidence: 0.9,
	}
	id := "rev-" + dedupHashFor(other)[:24]
	occupant := `{"id":"` + id + `","kind":"memory","title":"Occupant","body":"occupant","memory_type":"user","session_id":"s","turn_refs":[1],"confidence":0.9,"dedup_hash":"` + strings.Repeat("0", 64) + `","status":"pending","created_at":"2026-01-01T00:00:00Z"}` + "\n"
	path := filepath.Join(e.Store.Dir(), "proposals", id+".json")
	if err := os.WriteFile(path, []byte(occupant), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.Store.Add(other); err == nil {
		t.Fatal("ID collision silently overwrote the occupant proposal")
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "Occupant") {
		t.Fatal("occupant proposal file was overwritten")
	}
}
