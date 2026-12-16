package review

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
	"github.com/irfan/orion/internal/model"
)

type fakeProvider struct {
	calls   int
	lastReq model.ChatRequest
	reply   string
	usage   model.Usage
	err     error
	model   string // ModelName for M-H5 same-route tests; "" = unnamed
}

func (f *fakeProvider) Name() string      { return "fake" }
func (f *fakeProvider) ModelName() string { return f.model }
func (f *fakeProvider) Chat(ctx context.Context, req model.ChatRequest) (*model.ChatResponse, error) {
	f.calls++
	f.lastReq = req
	if f.err != nil {
		return nil, f.err
	}
	return &model.ChatResponse{
		Message: model.Message{Role: "assistant", Content: f.reply},
		Usage:   f.usage,
	}, nil
}
func (f *fakeProvider) Stream(ctx context.Context, req model.ChatRequest, fn func(string) error) (*model.ChatResponse, error) {
	return f.Chat(ctx, req)
}

func signalSession() Session {
	return Session{ID: "sess-1", Turns: []Turn{
		{Ref: 1, Role: "user", Content: "Please remember: I always prefer short Bengali replies."},
		{Ref: 2, Role: "assistant", Content: "Understood."},
		{Ref: 3, Role: "user", Content: "And never dump raw tool output at me."},
		{Ref: 4, Role: "assistant", Content: "Noted."},
		{Ref: 5, Role: "user", Content: "What is the weather today?"},
		{Ref: 6, Role: "assistant", Content: "Sunny."},
	}}
}

const oneProposalReply = `{"proposals":[{"kind":"feedback","title":"Short Bengali replies","description":"Reply style preference","body":"Reply short, in Bengali, never raw tool dumps.","rule":"Reply short and in Bengali; never dump raw tool output.","why":"The owner asked for this explicitly.","how":"Summarise tool results in a few Bengali lines.","save_kind":"correction","confidence":0.9,"turn_refs":[1,3]}]}`

func newEngine(t *testing.T, p model.Provider, s Settings) (*Engine, string) {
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
	e := &Engine{
		Settings:  s,
		Provider:  p,
		Store:     store,
		Typed:     typed,
		SkillsDir: filepath.Join(dir, "skills"),
	}
	return e, dir
}

func enabledSettings() Settings {
	return Settings{Enabled: true, TokenBudget: 4000, MinTurns: 3}
}

// Opt-in gate: disabled means no model call, no proposal, and the
// run is still recorded in the review log.
func TestRunDisabledNeverCallsModel(t *testing.T) {
	fake := &fakeProvider{reply: oneProposalReply}
	e, dir := newEngine(t, fake, Settings{Enabled: false, TokenBudget: 4000, MinTurns: 3})
	res, err := e.Run(context.Background(), signalSession())
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != OutcomeDisabled {
		t.Fatalf("outcome = %q, want %q", res.Outcome, OutcomeDisabled)
	}
	if fake.calls != 0 {
		t.Fatalf("provider called %d times while disabled", fake.calls)
	}
	log := readLog(t, dir)
	if len(log) != 1 || log[0].Outcome != OutcomeDisabled || log[0].TokensUsed != 0 {
		t.Fatalf("log = %+v, want one disabled entry with 0 tokens", log)
	}
}

// Min-turns gate: too-short sessions never reach the model.
func TestRunBelowMinTurnsSkipsModel(t *testing.T) {
	fake := &fakeProvider{reply: oneProposalReply}
	e, _ := newEngine(t, fake, enabledSettings())
	sess := Session{ID: "s", Turns: []Turn{
		{Ref: 1, Role: "user", Content: "remember I always prefer tea"},
		{Ref: 2, Role: "assistant", Content: "ok"},
	}}
	res, err := e.Run(context.Background(), sess)
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != OutcomeSkippedMinTurns || fake.calls != 0 {
		t.Fatalf("outcome=%q calls=%d, want skipped_min_turns/0", res.Outcome, fake.calls)
	}
}

// Signal pre-filter: a long but signal-free session costs no model call.
func TestRunNoSignalSkipsModel(t *testing.T) {
	fake := &fakeProvider{reply: oneProposalReply}
	e, dir := newEngine(t, fake, enabledSettings())
	sess := Session{ID: "s", Turns: []Turn{
		{Ref: 1, Role: "user", Content: "what time is it in Singapore?"},
		{Ref: 2, Role: "assistant", Content: "It is noon."},
		{Ref: 3, Role: "user", Content: "and in Dhaka?"},
		{Ref: 4, Role: "assistant", Content: "10am."},
		{Ref: 5, Role: "user", Content: "thanks, that is all for now"},
		{Ref: 6, Role: "assistant", Content: "Any time."},
	}}
	res, err := e.Run(context.Background(), sess)
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != OutcomeSkippedNoSignal || fake.calls != 0 {
		t.Fatalf("outcome=%q calls=%d, want skipped_no_signal/0", res.Outcome, fake.calls)
	}
	if log := readLog(t, dir); len(log) != 1 || log[0].Outcome != OutcomeSkippedNoSignal {
		t.Fatalf("log = %+v", log)
	}
}

// Happy path + no-silent-apply: a proposal is stored pending with
// provenance/confidence/dedup hash, and NOTHING is written to typed
// memory or the skills dir until the owner applies it.
func TestRunStoresPendingProposalWithoutApplying(t *testing.T) {
	fake := &fakeProvider{reply: oneProposalReply, usage: model.Usage{PromptTokens: 300, CompletionTokens: 80, TotalTokens: 380}}
	e, dir := newEngine(t, fake, enabledSettings())
	res, err := e.Run(context.Background(), signalSession())
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != OutcomeProposals || len(res.Proposals) != 1 {
		t.Fatalf("res = %+v", res)
	}
	p := res.Proposals[0]
	if p.Status != StatusPending || p.Kind != KindFeedback || p.Confidence != 0.9 {
		t.Fatalf("proposal = %+v", p)
	}
	if p.SessionID != "sess-1" || len(p.TurnRefs) != 2 || p.TurnRefs[0] != 1 || p.TurnRefs[1] != 3 {
		t.Fatalf("provenance = %q %v", p.SessionID, p.TurnRefs)
	}
	if p.DedupHash == "" || p.ID == "" {
		t.Fatalf("missing id/hash: %+v", p)
	}
	if res.TokensUsed != 380 {
		t.Fatalf("tokens = %d, want 380 (provider-reported)", res.TokensUsed)
	}
	// No silent apply: typed memories and skills stay empty.
	if entries, _ := os.ReadDir(filepath.Join(dir, "memories")); len(entries) != 0 {
		t.Fatalf("typed memory written without owner approval: %v", entries)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "skills")); len(entries) != 0 {
		t.Fatalf("skill written without owner approval: %v", entries)
	}
	log := readLog(t, dir)
	if len(log) != 1 || log[0].Outcome != OutcomeProposals || log[0].Proposals != 1 || log[0].TokensUsed != 380 {
		t.Fatalf("log = %+v", log)
	}
}

// Dedup: reviewing the same session again stores no second copy.
func TestRunDedupesIdenticalProposals(t *testing.T) {
	fake := &fakeProvider{reply: oneProposalReply, usage: model.Usage{TotalTokens: 10}}
	e, _ := newEngine(t, fake, enabledSettings())
	if _, err := e.Run(context.Background(), signalSession()); err != nil {
		t.Fatal(err)
	}
	res, err := e.Run(context.Background(), signalSession())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Proposals) != 0 || res.Deduped != 1 {
		t.Fatalf("second run proposals=%d deduped=%d, want 0/1", len(res.Proposals), res.Deduped)
	}
	all, err := e.Store.List("")
	if err != nil || len(all) != 1 {
		t.Fatalf("stored = %d, err=%v; want exactly 1", len(all), err)
	}
}

// Hard budget: estimated prompt tokens + MaxTokens never exceed the
// per-review budget, even for a huge session.
func TestRunRespectsHardTokenBudget(t *testing.T) {
	fake := &fakeProvider{reply: `{"proposals":[]}`, usage: model.Usage{TotalTokens: 5}}
	e, _ := newEngine(t, fake, Settings{Enabled: true, TokenBudget: 900, MinTurns: 3})
	var turns []Turn
	for i := 1; i <= 30; i++ {
		role := "user"
		if i%2 == 0 {
			role = "assistant"
		}
		content := strings.Repeat("remember this always matters a lot ", 60)
		turns = append(turns, Turn{Ref: i, Role: role, Content: content})
	}
	res, err := e.Run(context.Background(), Session{ID: "big", Turns: turns})
	if err != nil {
		t.Fatal(err)
	}
	if fake.calls == 1 {
		prompt := 0
		for _, m := range fake.lastReq.Messages {
			prompt += model.CountTokens(m.Content)
		}
		if prompt+fake.lastReq.MaxTokens > 900 {
			t.Fatalf("prompt est %d + max_tokens %d exceeds budget 900", prompt, fake.lastReq.MaxTokens)
		}
		if res.Outcome != OutcomeNone {
			t.Fatalf("outcome = %q, want none", res.Outcome)
		}
	} else if res.Outcome != OutcomeSkippedBudget {
		t.Fatalf("calls=%d outcome=%q, want a bounded call or skipped_budget", fake.calls, res.Outcome)
	}
}

// Empty model result records outcome=none (Orion Core parity, but logged).
func TestRunNoneOutcomeLogged(t *testing.T) {
	fake := &fakeProvider{reply: `{"proposals":[]}`, usage: model.Usage{TotalTokens: 42}}
	e, dir := newEngine(t, fake, enabledSettings())
	res, err := e.Run(context.Background(), signalSession())
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != OutcomeNone || len(res.Proposals) != 0 {
		t.Fatalf("res = %+v", res)
	}
	log := readLog(t, dir)
	if len(log) != 1 || log[0].Outcome != OutcomeNone || log[0].TokensUsed != 42 {
		t.Fatalf("log = %+v", log)
	}
}

// Invalid proposals (bad kind, invented turn refs, confidence out of
// range) are dropped, never stored.
func TestRunDropsInvalidProposals(t *testing.T) {
	reply := `{"proposals":[
		{"kind":"nonsense","title":"X","body":"Y","confidence":0.9,"turn_refs":[1]},
		{"kind":"memory","title":"Invented","body":"Z","memory_type":"user","confidence":0.9,"turn_refs":[999]},
		{"kind":"memory","title":"Overconfident","body":"Z","memory_type":"user","confidence":1.7,"turn_refs":[1]},
		{"kind":"memory","title":"Feedback in disguise","body":"Z","memory_type":"feedback","confidence":0.9,"turn_refs":[1]}
	]}`
	fake := &fakeProvider{reply: reply, usage: model.Usage{TotalTokens: 10}}
	e, _ := newEngine(t, fake, enabledSettings())
	res, err := e.Run(context.Background(), signalSession())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Proposals) != 0 || res.Dropped != 4 {
		t.Fatalf("proposals=%d dropped=%d, want 0/4", len(res.Proposals), res.Dropped)
	}
	if all, _ := e.Store.List(""); len(all) != 0 {
		t.Fatalf("invalid proposals stored: %+v", all)
	}
}

// Unparseable model output: error outcome, nothing stored, log records it.
func TestRunUnparseableReply(t *testing.T) {
	fake := &fakeProvider{reply: "sure! here are my thoughts...", usage: model.Usage{TotalTokens: 7}}
	e, dir := newEngine(t, fake, enabledSettings())
	res, err := e.Run(context.Background(), signalSession())
	if err == nil {
		t.Fatal("want error for unparseable reply")
	}
	if res.Outcome != OutcomeError {
		t.Fatalf("outcome = %q", res.Outcome)
	}
	if all, _ := e.Store.List(""); len(all) != 0 {
		t.Fatalf("stored %+v", all)
	}
	if log := readLog(t, dir); len(log) != 1 || log[0].Outcome != OutcomeError || log[0].TokensUsed != 7 {
		t.Fatalf("log = %+v", log)
	}
}

// Owner apply (feedback): goes through NewFeedbackMemory + TypedStore;
// a second apply is refused; reject after apply is refused.
func TestApplyFeedbackProposal(t *testing.T) {
	fake := &fakeProvider{reply: oneProposalReply, usage: model.Usage{TotalTokens: 10}}
	e, dir := newEngine(t, fake, enabledSettings())
	res, err := e.Run(context.Background(), signalSession())
	if err != nil {
		t.Fatal(err)
	}
	id := res.Proposals[0].ID
	applied, err := e.Apply(id)
	if err != nil {
		t.Fatal(err)
	}
	if applied.Status != StatusApplied || applied.AppliedTarget == "" {
		t.Fatalf("applied = %+v", applied)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "memories"))
	if len(entries) != 1 {
		t.Fatalf("memories = %v, want 1 file", entries)
	}
	data, err := os.ReadFile(filepath.Join(dir, "memories", entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"type: feedback", "Why:", "How to apply:"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("memory file missing %q:\n%s", want, data)
		}
	}
	if _, err := e.Apply(id); err == nil {
		t.Fatal("second apply must be refused")
	}
	if _, err := e.Reject(id); err == nil {
		t.Fatal("reject after apply must be refused")
	}
}

// Owner apply (memory): stored as model-derived provenance — the
// review loop never launders model text into user provenance.
func TestApplyMemoryProposalKeepsModelDerivedProvenance(t *testing.T) {
	reply := `{"proposals":[{"kind":"memory","title":"Editor choice","description":"Preferred editor","body":"Prefers Zed for Go work.","memory_type":"user","confidence":0.8,"turn_refs":[1]}]}`
	fake := &fakeProvider{reply: reply, usage: model.Usage{TotalTokens: 10}}
	e, dir := newEngine(t, fake, enabledSettings())
	res, err := e.Run(context.Background(), signalSession())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Apply(res.Proposals[0].ID); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "memories"))
	if len(entries) != 1 {
		t.Fatalf("memories = %v", entries)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "memories", entries[0].Name()))
	if !strings.Contains(string(data), "model-derived") {
		t.Fatalf("provenance not model-derived:\n%s", data)
	}
}

// Owner apply (skill): writes a parseable skill file; refuses to
// overwrite an existing skill of the same slug.
func TestApplySkillProposalAndNoOverwrite(t *testing.T) {
	reply := `{"proposals":[{"kind":"skill","title":"Deploy Checklist","description":"Steps before every deploy","body":"1. Run tests.\n2. Check the journal.","tools":["shell_exec"],"confidence":0.85,"turn_refs":[1,3]}]}`
	fake := &fakeProvider{reply: reply, usage: model.Usage{TotalTokens: 10}}
	e, dir := newEngine(t, fake, enabledSettings())
	res, err := e.Run(context.Background(), signalSession())
	if err != nil {
		t.Fatal(err)
	}
	applied, err := e.Apply(res.Proposals[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(applied.AppliedTarget)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "# Deploy Checklist") || !strings.Contains(string(data), "shell_exec") {
		t.Fatalf("skill file:\n%s", data)
	}
	// A second, different proposal with the same title must not clobber.
	p2 := Proposal{
		Kind: KindSkill, Title: "Deploy Checklist", Description: "Other",
		Body: "Different steps.", Confidence: 0.5, SessionID: "sess-2", TurnRefs: []int{1},
	}
	stored, deduped, err := e.Store.Add(p2)
	if err != nil || deduped {
		t.Fatalf("add p2: deduped=%v err=%v", deduped, err)
	}
	if _, err := e.Apply(stored.ID); err == nil {
		t.Fatal("apply over existing skill must be refused")
	}
	data2, _ := os.ReadFile(filepath.Join(dir, "skills", "deploy-checklist.md"))
	if string(data2) != string(data) {
		t.Fatal("existing skill was overwritten")
	}
	// Still pending after the refused apply — owner can reject it.
	got, err := e.Store.Get(stored.ID)
	if err != nil || got.Status != StatusPending {
		t.Fatalf("p2 status = %q err=%v, want pending", got.Status, err)
	}
}

// Reject: marks rejected, writes nothing anywhere.
func TestRejectProposal(t *testing.T) {
	fake := &fakeProvider{reply: oneProposalReply, usage: model.Usage{TotalTokens: 10}}
	e, dir := newEngine(t, fake, enabledSettings())
	res, err := e.Run(context.Background(), signalSession())
	if err != nil {
		t.Fatal(err)
	}
	rejected, err := e.Reject(res.Proposals[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if rejected.Status != StatusRejected {
		t.Fatalf("status = %q", rejected.Status)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "memories")); len(entries) != 0 {
		t.Fatalf("reject wrote memory: %v", entries)
	}
	if _, err := e.Apply(res.Proposals[0].ID); err == nil {
		t.Fatal("apply after reject must be refused")
	}
	pending, err := e.Store.List(StatusPending)
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending = %v err=%v", pending, err)
	}
}

// Signal detection is deterministic and covers Bengali corrections.
func TestDetectSignals(t *testing.T) {
	turns := []Turn{
		{Ref: 1, Role: "user", Content: "মনে রাখো, সবসময় বাংলায় উত্তর দিবা"},
		{Ref: 2, Role: "assistant", Content: "ঠিক আছে"},
	}
	if got := DetectSignals(turns); len(got) == 0 {
		t.Fatal("Bengali remember/always signal not detected")
	}
	plain := []Turn{{Ref: 1, Role: "user", Content: "what is 2+2?"}}
	if got := DetectSignals(plain); len(got) != 0 {
		t.Fatalf("plain question signalled: %v", got)
	}
}

func readLog(t *testing.T, dir string) []LogEntry {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "review", "review-log.jsonl"))
	if err != nil {
		t.Fatalf("read review log: %v", err)
	}
	var out []LogEntry
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var e LogEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("bad log line %q: %v", line, err)
		}
		out = append(out, e)
	}
	return out
}
