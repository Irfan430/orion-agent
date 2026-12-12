package room

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/model"
)

// fakeAgent is a scripted Agent: replies keyed by member name, in
// order; the last reply repeats. It records every call so tests can
// prove who was (and was not) asked, and what memory view they got.
type fakeAgent struct {
	replies   map[string][]Reply
	calls     []string
	maxTokens []int
	views     map[string][]string
}

func (f *fakeAgent) Reply(_ context.Context, m Member, _ []Message, prompt string, memoryView []string, maxTokens int) (Reply, error) {
	f.calls = append(f.calls, m.Name+":"+prompt)
	f.maxTokens = append(f.maxTokens, maxTokens)
	if f.views == nil {
		f.views = map[string][]string{}
	}
	f.views[m.Name] = append([]string(nil), memoryView...)
	rs := f.replies[m.Name]
	if len(rs) == 0 {
		return Reply{Content: "ANSWER: (no script)", Provider: m.Provider, Model: m.Model, Usage: model.Usage{TotalTokens: 10}}, nil
	}
	r := rs[0]
	if len(rs) > 1 {
		f.replies[m.Name] = rs[1:]
	}
	if r.Provider == "" {
		r.Provider = m.Provider
	}
	if r.Model == "" {
		r.Model = m.Model
	}
	return r, nil
}

func testRoom() Room {
	return Room{
		ID: "plan", TokenBudget: 1000,
		Members: []Member{
			{Name: "lead", Role: RoleLead, Provider: "ollama", Model: "lead-model", Persona: "You coordinate."},
			{Name: "scout", Role: RolePeer, Provider: "deepseek", Model: "peer-model", Persona: "You research."},
		},
	}
}

func newEngine(t *testing.T, agent Agent) (*Engine, *Store) {
	t.Helper()
	store := NewStore(filepath.Join(t.TempDir(), "rooms"))
	return &Engine{Store: store, Agent: agent, MemoryView: []string{"owner likes tea"}}, store
}

// The M-E7 exit proof: room created, lead routes a sub-question to
// the peer, peer answers, lead synthesises; transcript + budget
// recorded durably with per-message provenance.
func TestRoomLeadAssignsPeerAnswersLeadSynthesises(t *testing.T) {
	agent := &fakeAgent{replies: map[string][]Reply{
		"lead": {
			{Content: "ASSIGN @scout: what is 2+2?", Usage: model.Usage{PromptTokens: 40, CompletionTokens: 10, TotalTokens: 50}},
			{Content: "ANSWER: scout says 4, so the answer is 4.", Usage: model.Usage{PromptTokens: 60, CompletionTokens: 15, TotalTokens: 75}},
		},
		"scout": {
			{Content: "2+2 = 4.", Usage: model.Usage{PromptTokens: 30, CompletionTokens: 5, TotalTokens: 35}},
		},
	}}
	eng, store := newEngine(t, agent)
	created, err := eng.Create(testRoom())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.Status != StatusOpen || created.Depth != 1 {
		t.Fatalf("created = %+v, want open depth-1 room", created)
	}
	// Router member auto-added, model-free.
	var router *Member
	for i := range created.Members {
		if created.Members[i].Role == RoleRouter {
			router = &created.Members[i]
		}
	}
	if router == nil || router.Provider != "" || router.Model != "" {
		t.Fatalf("router member = %+v, want auto-added model-free router", router)
	}

	res, err := eng.Say(context.Background(), "plan", "what is 2+2?")
	if err != nil {
		t.Fatalf("Say: %v", err)
	}
	if !strings.Contains(res.Final, "answer is 4") {
		t.Fatalf("Final = %q, want lead synthesis", res.Final)
	}
	if len(agent.calls) != 3 || !strings.HasPrefix(agent.calls[0], "lead:") ||
		!strings.HasPrefix(agent.calls[1], "scout:") || !strings.HasPrefix(agent.calls[2], "lead:") {
		t.Fatalf("calls = %v, want lead -> scout -> lead", agent.calls)
	}
	// Isolated read-only memory view reached both agents.
	if len(agent.views["lead"]) != 1 || len(agent.views["scout"]) != 1 {
		t.Fatalf("memory views = %v, want snapshot for each agent", agent.views)
	}

	room, msgs, err := store.Get("plan")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if room.TokensUsed != 160 {
		t.Fatalf("TokensUsed = %d, want 160 (50+35+75)", room.TokensUsed)
	}
	kinds := []string{}
	for _, m := range msgs {
		kinds = append(kinds, m.Kind)
	}
	want := "user,route,assign,answer,synthesis"
	if strings.Join(kinds, ",") != want {
		t.Fatalf("transcript kinds = %v, want %s", kinds, want)
	}
	// Provenance: every agent message names agent, model, tokens.
	for _, m := range msgs {
		if m.Kind == KindAnswer && (m.Agent != "scout" || m.Model != "peer-model" || m.TotalTokens != 35) {
			t.Fatalf("answer provenance = %+v", m)
		}
		if m.Kind == KindRoute && (m.Agent != "router" || m.TotalTokens != 0 || m.Model != "") {
			t.Fatalf("route provenance = %+v, want model-free router, 0 tokens", m)
		}
	}
	// Durable files are 0600 in a 0700 dir.
	for _, name := range []string{"plan.json", "plan.jsonl"} {
		fi, err := os.Stat(filepath.Join(store.Dir(), name))
		if err != nil {
			t.Fatalf("stat %s: %v", name, err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode = %o, want 600", name, fi.Mode().Perm())
		}
	}
	if fi, _ := os.Stat(store.Dir()); fi.Mode().Perm() != 0o700 {
		t.Fatalf("rooms dir mode = %o, want 700", fi.Mode().Perm())
	}
}

func TestRoomBudgetExhaustionStopsCleanly(t *testing.T) {
	agent := &fakeAgent{replies: map[string][]Reply{
		"lead":  {{Content: "ASSIGN @scout: dig deep", Usage: model.Usage{TotalTokens: 600}}},
		"scout": {{Content: "deep answer", Usage: model.Usage{TotalTokens: 600}}},
	}}
	eng, store := newEngine(t, agent)
	r := testRoom()
	r.TokenBudget = 1000
	if _, err := eng.Create(r); err != nil {
		t.Fatalf("Create: %v", err)
	}
	res, err := eng.Say(context.Background(), "plan", "go")
	if err != nil {
		t.Fatalf("Say: %v (budget stop must be clean, not an error)", err)
	}
	if res.Stopped != "budget" {
		t.Fatalf("Stopped = %q, want budget", res.Stopped)
	}
	// Lead (600) + peer (600) = 1200 >= 1000: synthesis never runs.
	// (The fake ignores its completion cap; a real provider is
	// capped at remaining-minus-prompt-estimate per call.)
	if len(agent.calls) != 2 {
		t.Fatalf("calls = %v, want lead+peer only", agent.calls)
	}
	room, msgs, err := store.Get("plan")
	if err != nil {
		t.Fatal(err)
	}
	if room.Status != StatusBudgetExhausted || room.TokensUsed != 1200 {
		t.Fatalf("room = %+v, want budget_exhausted at 1200 tokens", room)
	}
	if last := msgs[len(msgs)-1]; last.Kind != KindSystem || !strings.Contains(last.Content, "budget") {
		t.Fatalf("last transcript message = %+v, want budget system note", last)
	}
	// A stopped room refuses further work without calling any agent.
	if _, err := eng.Say(context.Background(), "plan", "more"); !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("second Say err = %v, want ErrBudgetExhausted", err)
	}
	if len(agent.calls) != 2 {
		t.Fatalf("calls after stop = %v, want no new agent calls", agent.calls)
	}
}

func TestRoomRouterMentionRoutesDirectlyToPeer(t *testing.T) {
	agent := &fakeAgent{replies: map[string][]Reply{
		"scout": {{Content: "peer view", Usage: model.Usage{TotalTokens: 10}}},
		"lead":  {{Content: "ANSWER: synthesis of peer view", Usage: model.Usage{TotalTokens: 10}}},
	}}
	eng, _ := newEngine(t, agent)
	if _, err := eng.Create(testRoom()); err != nil {
		t.Fatal(err)
	}
	res, err := eng.Say(context.Background(), "plan", "@scout what do you think?")
	if err != nil {
		t.Fatalf("Say: %v", err)
	}
	if len(agent.calls) != 2 || !strings.HasPrefix(agent.calls[0], "scout:") || !strings.HasPrefix(agent.calls[1], "lead:") {
		t.Fatalf("calls = %v, want scout -> lead (router is deterministic, no model call)", agent.calls)
	}
	if !strings.Contains(res.Final, "synthesis") {
		t.Fatalf("Final = %q", res.Final)
	}
	// Deterministic router unit behaviour.
	if target, _ := Route("hello @scout", testRoom().Members); target != "scout" {
		t.Fatalf("Route mention = %q, want scout", target)
	}
	if target, _ := Route("hello all", testRoom().Members); target != "lead" {
		t.Fatalf("Route default = %q, want lead", target)
	}
	if target, _ := Route("@nobody hi", testRoom().Members); target != "lead" {
		t.Fatalf("Route unknown mention = %q, want lead fallback", target)
	}
}

func TestRoomPerAgentStepCapStopsRound(t *testing.T) {
	agent := &fakeAgent{replies: map[string][]Reply{
		"lead":  {{Content: "ASSIGN @scout: q", Usage: model.Usage{TotalTokens: 10}}},
		"scout": {{Content: "a", Usage: model.Usage{TotalTokens: 10}}},
	}}
	eng, store := newEngine(t, agent)
	r := testRoom()
	r.Members[0].StepCap = 1 // lead may speak once per round: no synthesis
	if _, err := eng.Create(r); err != nil {
		t.Fatal(err)
	}
	res, err := eng.Say(context.Background(), "plan", "go")
	if err != nil {
		t.Fatalf("Say: %v", err)
	}
	if res.Stopped != "step_cap" || len(agent.calls) != 2 {
		t.Fatalf("res = %+v calls = %v, want step_cap stop after lead+peer", res, agent.calls)
	}
	room, _, err := store.Get("plan")
	if err != nil {
		t.Fatal(err)
	}
	if room.Status != StatusOpen {
		t.Fatalf("status = %q, want open (step cap stops the round, not the room)", room.Status)
	}
}

func TestRoomValidationAndDepth(t *testing.T) {
	eng, _ := newEngine(t, &fakeAgent{})
	bad := []Room{
		{ID: "../escape", Members: testRoom().Members},
		{ID: "x", Members: []Member{{Name: "a", Role: RoleLead, Provider: "p", Model: "m"}, {Name: "b", Role: RoleLead, Provider: "p", Model: "m"}}}, // two leads, no peer
		{ID: "x", Members: []Member{{Name: "lead", Role: RoleLead, Provider: "p", Model: "m"}}},                                                      // no peer
		{ID: "x", Members: []Member{{Name: "lead", Role: RoleLead, Provider: "p", Model: "m"}, {Name: "lead", Role: RolePeer, Provider: "p", Model: "m"}}},
		{ID: "x", Members: []Member{{Name: "lead", Role: RoleLead, Provider: "p", Model: "m"}, {Name: "s", Role: RolePeer, Provider: "p", Model: "m"}, {Name: "router", Role: RoleRouter, Provider: "p", Model: "m"}}},
		{ID: "x", TokenBudget: -5, Members: testRoom().Members},
		{ID: "x", Members: []Member{{Name: "lead", Role: RoleLead, Provider: "p", Model: "m"}, {Name: "router", Role: RolePeer, Provider: "p", Model: "m"}, {Name: "rtr", Role: RoleRouter}}}, // router name reserved unconditionally
		{ID: "x", TokensUsed: -1, Members: testRoom().Members},
	}
	for i, r := range bad {
		if _, err := eng.Create(r); err == nil {
			t.Errorf("bad room %d (%+v) created, want validation error", i, r.ID)
		}
	}
	if _, err := eng.Create(testRoom()); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Create(testRoom()); err == nil {
		t.Fatal("duplicate room id created, want error")
	}
	// Depth 1: a room cannot spawn rooms.
	if err := eng.SpawnRoom("plan", testRoom()); !errors.Is(err, ErrDepth) {
		t.Fatalf("SpawnRoom err = %v, want ErrDepth", err)
	}
}

func TestRoomToolCallsRefusedNotExecuted(t *testing.T) {
	agent := &fakeAgent{replies: map[string][]Reply{
		"lead": {{Content: "", ToolCalls: []model.ToolCall{{ID: "1", Name: "shell_exec", Arguments: "{}"}}, Usage: model.Usage{TotalTokens: 10}}},
	}}
	eng, store := newEngine(t, agent)
	if _, err := eng.Create(testRoom()); err != nil {
		t.Fatal(err)
	}
	_, err := eng.Say(context.Background(), "plan", "run something")
	if !errors.Is(err, ErrToolRefused) {
		t.Fatalf("Say err = %v, want ErrToolRefused (rooms offer no tools; approval gate untouched)", err)
	}
	_, msgs, gerr := store.Get("plan")
	if gerr != nil {
		t.Fatal(gerr)
	}
	found := false
	for _, m := range msgs {
		if m.Kind == KindSystem && strings.Contains(m.Content, "tool") {
			found = true
		}
	}
	if !found {
		t.Fatalf("transcript = %+v, want recorded tool refusal", msgs)
	}
}

func TestRoomStoreListAndCorruptTranscript(t *testing.T) {
	eng, store := newEngine(t, &fakeAgent{})
	if _, err := eng.Create(testRoom()); err != nil {
		t.Fatal(err)
	}
	rooms, err := store.List()
	if err != nil || len(rooms) != 1 || rooms[0].ID != "plan" {
		t.Fatalf("List = %+v, %v", rooms, err)
	}
	if err := os.WriteFile(filepath.Join(store.Dir(), "plan.jsonl"), []byte("{not json}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Get("plan"); err == nil {
		t.Fatal("corrupt transcript read without error")
	}
	if _, _, err := store.Get("missing"); err == nil {
		t.Fatal("missing room read without error")
	}
}
