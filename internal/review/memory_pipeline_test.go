package review

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/memory"
)

// M-I1: the memory write pipeline proposes; only the owner's Apply
// writes. These tests pin that no candidate — add, update, delete,
// forget, consolidation — touches a typed memory before approval,
// and that duplicates and secrets never become proposals at all.

func newPipelineEngine(t *testing.T) (*Engine, string) {
	t.Helper()
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	typed, err := memory.NewTypedStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	return &Engine{Store: store, Typed: typed}, dir
}

func seedTea(t *testing.T, e *Engine) {
	t.Helper()
	err := e.Typed.Save(memory.TypedMemory{
		Name: "Tea preference", Description: "Irfan prefers green tea in the morning",
		Type: memory.TypeUser, Body: "Irfan prefers green tea in the morning",
		Provenance: memory.ProvenanceUser,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestProposeCandidatesNeverWritesBeforeApproval(t *testing.T) {
	e, dir := newPipelineEngine(t)
	seedTea(t, e)
	res, err := e.ProposeCandidates([]memory.Candidate{
		{Title: "Home", Statement: "Irfan lives in Kaki Bukit, Singapore", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 2},
		{Title: "Tea preference", Statement: "Irfan prefers black tea in the morning", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 3},
		{Statement: "Irfan prefers green tea in the morning", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 4},
	}, "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	// ADD + UPDATE proposed; the duplicate is NOOP, not a proposal.
	if len(res.Proposals) != 2 {
		t.Fatalf("proposals = %+v, want add+update only", res.Proposals)
	}
	ops := map[string]bool{}
	for _, p := range res.Proposals {
		ops[p.Op] = true
		if p.Status != StatusPending {
			t.Fatalf("proposal %s status %s, want pending", p.ID, p.Status)
		}
	}
	if !ops[ProposalOpAdd] || !ops[ProposalOpUpdate] {
		t.Fatalf("ops = %v, want add and update", ops)
	}
	// Nothing applied: no Home memory, tea still green.
	if _, found, _ := e.Typed.Load("Home"); found {
		t.Fatal("ADD proposal wrote a memory before owner approval")
	}
	tea, found, _ := e.Typed.Load("Tea preference")
	if !found || !strings.Contains(tea.Body, "green tea") {
		t.Fatalf("UPDATE proposal changed the memory before approval: %+v", tea)
	}
	// Audit log appended with the counts.
	logData, err := os.ReadFile(filepath.Join(dir, "review", "review-log.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(logData), `"event":"memory-pipeline"`) ||
		!strings.Contains(string(logData), `"noop":1`) {
		t.Fatalf("audit log missing pipeline counts:\n%s", logData)
	}
	// Proposal files are 0600.
	entries, _ := os.ReadDir(filepath.Join(dir, "review", "proposals"))
	for _, entry := range entries {
		info, _ := entry.Info()
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("proposal file %s mode %o, want 600", entry.Name(), info.Mode().Perm())
		}
	}
}

func TestApplyUpdateAndDeleteProposals(t *testing.T) {
	e, _ := newPipelineEngine(t)
	seedTea(t, e)
	res, err := e.ProposeCandidates([]memory.Candidate{
		{Title: "Tea preference", Statement: "Irfan prefers black tea in the morning", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
	}, "sess-1")
	if err != nil || len(res.Proposals) != 1 {
		t.Fatalf("res = %+v err = %v", res, err)
	}
	applied, err := e.Apply(res.Proposals[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if applied.Status != StatusApplied {
		t.Fatalf("status = %s, want applied", applied.Status)
	}
	tea, found, _ := e.Typed.Load("Tea preference")
	if !found || !strings.Contains(tea.Body, "black tea") {
		t.Fatalf("after update apply: %+v", tea)
	}
	if !strings.Contains(tea.Body, "green tea") {
		t.Fatalf("update lost the previous version (history must be kept):\n%s", tea.Body)
	}
	if tea.Provenance != memory.ProvenanceModelDerived {
		t.Fatalf("provenance = %q, want model-derived (approval does not launder origin)", tea.Provenance)
	}

	// Removal candidate → DELETE proposal → apply removes it.
	res, err = e.ProposeCandidates([]memory.Candidate{
		{Statement: "Irfan no longer prefers black tea in the morning", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 2},
	}, "sess-2")
	if err != nil || len(res.Proposals) != 1 || res.Proposals[0].Op != ProposalOpDelete {
		t.Fatalf("delete res = %+v err = %v", res, err)
	}
	if _, found, _ := e.Typed.Load("Tea preference"); !found {
		t.Fatal("DELETE proposal removed the memory before approval")
	}
	if _, err := e.Apply(res.Proposals[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := e.Typed.Load("Tea preference"); found {
		t.Fatal("memory still present after delete apply")
	}
}

func TestProposeCandidatesRefusesNeverStoreAndDerivable(t *testing.T) {
	e, dir := newPipelineEngine(t)
	res, err := e.ProposeCandidates([]memory.Candidate{
		{Title: "Key", Statement: "the api key is sk-abcdefghijklmnopqrstuvwxyz0123456789", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 1},
		{Title: "Layout", Statement: "the repo has a cmd/ directory", Type: memory.TypeProject, Confidence: 0.9, TurnRef: 2},
		{Title: "Home", Statement: "Irfan lives in Kaki Bukit", Type: memory.TypeUser, Confidence: 0.9, TurnRef: 3},
	}, "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Proposals) != 1 || len(res.Refused) != 2 {
		t.Fatalf("proposals=%d refused=%+v, want 1 proposal and 2 refusals", len(res.Proposals), res.Refused)
	}
	// The secret must not appear anywhere on disk: not in a
	// proposal, not in the audit log (category only).
	err = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "sk-abcdefghijklmnopqrstuvwxyz") {
			t.Fatalf("secret persisted in %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A hand-edited or model-written proposal carrying a secret is
// refused at apply time too (defence in depth), even if it somehow
// reached the store.
func TestApplyRefusesNeverStoreProposal(t *testing.T) {
	e, _ := newPipelineEngine(t)
	stored, _, err := e.Store.Add(Proposal{
		Kind: KindMemory, Title: "Key", Description: "a key",
		Body: "password = hunter2secret", MemoryType: "user",
		SessionID: "sess-x", TurnRefs: []int{1}, Confidence: 0.9,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Apply(stored.ID); err == nil {
		t.Fatal("apply of a never-store proposal succeeded")
	}
	if _, found, _ := e.Typed.Load("Key"); found {
		t.Fatal("secret memory was written")
	}
}

func TestProposeForgetBySlugAndQuery(t *testing.T) {
	e, _ := newPipelineEngine(t)
	seedTea(t, e)
	if err := e.Typed.Save(memory.TypedMemory{
		Name: "Tea shop", Description: "Favourite tea shop near work",
		Type: memory.TypeReference, Body: "Tea shop near work",
	}); err != nil {
		t.Fatal(err)
	}
	// Ambiguous query: preview lists both, propose refuses to guess.
	preview, err := e.ForgetPreview("tea")
	if err != nil || len(preview) != 2 {
		t.Fatalf("preview = %+v err = %v, want 2", preview, err)
	}
	if _, err := e.ProposeForget("tea"); err == nil {
		t.Fatal("ambiguous forget proposed a deletion instead of asking")
	}
	if _, err := e.ProposeForget("nothing matches this"); err == nil {
		t.Fatal("forget with no match proposed something")
	}
	// Exact slug: one DELETE proposal, still owner-gated.
	p, err := e.ProposeForget("tea-preference")
	if err != nil {
		t.Fatal(err)
	}
	if p.Op != ProposalOpDelete || p.TargetSlug != "tea-preference" || p.Status != StatusPending {
		t.Fatalf("forget proposal = %+v", p)
	}
	if _, found, _ := e.Typed.Load("Tea preference"); !found {
		t.Fatal("forget deleted before owner approval")
	}
	if _, err := e.Apply(p.ID); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := e.Typed.Load("Tea preference"); found {
		t.Fatal("memory present after forget apply")
	}
	if _, found, _ := e.Typed.Load("Tea shop"); !found {
		t.Fatal("forget removed the wrong memory")
	}
}

func TestProposeConsolidationProposalsOnly(t *testing.T) {
	e, _ := newPipelineEngine(t)
	seedTea(t, e)
	if err := e.Typed.Save(memory.TypedMemory{
		Name: "Morning tea", Description: "Irfan prefers green tea in the morning",
		Type: memory.TypeUser, Body: "Irfan prefers green tea in the morning",
	}); err != nil {
		t.Fatal(err)
	}
	res, err := e.ProposeConsolidation(time.Now().UTC(), 180*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Proposals) != 1 || res.Proposals[0].Op != ProposalOpDelete {
		t.Fatalf("consolidation proposals = %+v, want one delete", res.Proposals)
	}
	// Both memories still exist until the owner applies.
	list, _ := e.Typed.List()
	if len(list) != 2 {
		t.Fatalf("consolidation deleted before approval: %d memories left", len(list))
	}
	// Re-running does not re-propose the same deletion.
	res2, err := e.ProposeConsolidation(time.Now().UTC(), 180*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(res2.Proposals) != 0 || res2.Deduped != 1 {
		t.Fatalf("second consolidation = %+v, want deduped", res2)
	}
}

// A model reply cannot forge an update/delete operation or the
// pipeline's trust label: parseProposals clears both, so model
// proposals stay adds the owner approves one by one.
func TestModelReplyCannotForgePipelineOp(t *testing.T) {
	reply := `{"proposals":[{"kind":"memory","op":"delete","target_slug":"tea-preference","source":"memory-pipeline","title":"Tea","description":"tea","body":"Irfan likes tea","memory_type":"user","confidence":0.9,"turn_refs":[1]}]}`
	sess := Session{ID: "s", Turns: []Turn{{Ref: 1, Role: "user", Content: "I like tea, remember that"}}}
	valid, dropped, err := parseProposals(reply, sess, nil)
	if err != nil || dropped != 0 || len(valid) != 1 {
		t.Fatalf("valid=%+v dropped=%d err=%v", valid, dropped, err)
	}
	if valid[0].Op != "" || valid[0].TargetSlug != "" || valid[0].Source != "" {
		t.Fatalf("model forged pipeline fields: %+v", valid[0])
	}
}

// Round 39 end-to-end: the normalisation-variant families refuse
// on the candidate path, in hand-edited proposals across every
// op/kind and content field, and at apply time.
func TestNeverStoreRound39VariantsEndToEnd(t *testing.T) {
	variants := []string{
		"PaSsWoRd is sunshine42",
		"APIKEY is sunshine42",
		"api keys are sunshine42",
		"api key2 is sunshine42",
		"apikey is sunshine42",
		"pass-word is sunshine42",
		"পাসওয়ার্ডে sunshine42 আছে",
		"কার্ড নম্বরগুলো 4242",
		"pass\u200bword is sunshine42",
		"wifi key is sunshine42",
		"security code is 918273",
		"4242:4242:4242:4242",
		"JBSWY3DPEHPK3PXP",
		"legal winner thank year wave sausage worth useful legal winner thank yellow",
	}

	// Candidate path: no proposal is created for any variant,
	// including the split-field plural title.
	e, _ := newPipelineEngine(t)
	var candidates []memory.Candidate
	for i, v := range variants {
		candidates = append(candidates, memory.Candidate{
			Statement: v, Type: memory.TypeUser, Confidence: 0.9, TurnRef: i + 1,
		})
	}
	candidates = append(candidates, memory.Candidate{
		Title: "api keys", Statement: "sunshine42 is the value",
		Type: memory.TypeUser, Confidence: 0.9, TurnRef: len(variants) + 1,
	})
	res, err := e.ProposeCandidates(candidates, "sess-r39")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Proposals) != 0 || len(res.Refused) != len(candidates) {
		t.Fatalf("proposals=%d refused=%d, want 0/%d",
			len(res.Proposals), len(res.Refused), len(candidates))
	}

	// Hand-edited proposals: every op/kind, variant injected
	// into each content field in turn. The innocent base must
	// validate clean first, so the refusal is the gate.
	bases := map[string]Proposal{
		"add": {
			Kind: KindMemory, Op: ProposalOpAdd, Title: "Tea preference",
			Description: "tea", Body: "Irfan prefers green tea",
			MemoryType: "user", Confidence: 0.9, TurnRefs: []int{1},
		},
		"update": {
			Kind: KindMemory, Op: ProposalOpUpdate, Title: "Tea preference",
			Description: "tea", Body: "Irfan prefers green tea",
			MemoryType: "user", Confidence: 0.9, TurnRefs: []int{1},
			TargetSlug: "tea-preference",
		},
		"delete": {
			Kind: KindMemory, Op: ProposalOpDelete, Title: "Tea preference",
			Description: "tea", Body: "Irfan prefers green tea",
			MemoryType: "user", Confidence: 0.9, TurnRefs: []int{1},
			TargetSlug: "tea-preference",
		},
		"feedback": {
			Kind: KindFeedback, Title: "Reply style",
			Rule: "keep replies short", Why: "owner asked",
			How: "answer in one line", Confidence: 0.9, TurnRefs: []int{1},
		},
		"skill": {
			Kind: KindSkill, Title: "Tea skill", Description: "makes tea",
			Body: "boil water and steep", Tools: []string{"shell_exec"},
			Confidence: 0.9, TurnRefs: []int{1},
		},
	}
	validRefs := map[int]bool{1: true}
	for name, base := range bases {
		if err := validateProposal(base, validRefs, nil, nil); err != nil {
			t.Fatalf("%s: innocent base does not validate: %v", name, err)
		}
		for _, variant := range variants {
			fields := []func(*Proposal){
				func(p *Proposal) { p.Title = variant },
				func(p *Proposal) { p.Description = variant },
				func(p *Proposal) { p.Body = variant },
				func(p *Proposal) { p.Rule = variant },
				func(p *Proposal) { p.Why = variant },
				func(p *Proposal) { p.How = variant },
				func(p *Proposal) { p.Preview = variant },
			}
			if base.Kind == KindSkill {
				fields = append(fields, func(p *Proposal) {
					p.Tools = []string{variant}
				})
			}
			for fi, set := range fields {
				p := base
				set(&p)
				err := validateProposal(p, validRefs, nil, nil)
				if err == nil || !strings.Contains(err.Error(), "never-store") {
					t.Errorf("%s field %d variant %q: err=%v, want never-store refusal",
						name, fi, variant, err)
				}
			}
		}
	}

	// Apply path: a hand-edited stored proposal carrying a
	// variant (split across title/body) is refused at apply.
	stored, _, err := e.Store.Add(Proposal{
		Kind: KindMemory, Title: "api keys", Description: "a note",
		Body: "sunshine42 is the value", MemoryType: "user",
		SessionID: "sess-r39", TurnRefs: []int{1}, Confidence: 0.9,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Apply(stored.ID); err == nil {
		t.Fatal("apply of a round-39 variant proposal succeeded")
	}
	if _, found, _ := e.Typed.Load("api keys"); found {
		t.Fatal("variant memory was written")
	}
}
