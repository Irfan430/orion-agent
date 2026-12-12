package room

// Fix round 1 (M-E7 review P2s + cheap P3s): hard budget bound,
// crash-consistent accounting, store integrity edges, memory
// snapshot cap, List resilience.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/model"
)

// P2: the budget is a hard bound. A call whose prompt estimate
// cannot fit the remaining budget is refused BEFORE the agent is
// called, and charging uses max(Total, Prompt+Completion) so a
// partial/lying usage report cannot under-charge.
func TestRoomHardBudgetRefusesOversizedPromptAndChargesMax(t *testing.T) {
	// Prompt estimate (transcript+memory+system) exceeds a tiny
	// budget: no agent call at all, clean budget stop.
	agent := &fakeAgent{replies: map[string][]Reply{
		"lead": {{Content: "ANSWER: hi", Usage: model.Usage{TotalTokens: 10}}},
	}}
	eng, store := newEngine(t, agent)
	r := testRoom()
	r.TokenBudget = 100
	if _, err := eng.Create(r); err != nil {
		t.Fatal(err)
	}
	res, err := eng.Say(context.Background(), "plan", "go")
	if err != nil {
		t.Fatalf("Say: %v (budget stop must be clean)", err)
	}
	if res.Stopped != "budget" || len(agent.calls) != 0 {
		t.Fatalf("res.Stopped=%q calls=%v, want budget stop with zero agent calls", res.Stopped, agent.calls)
	}
	room, _, err := store.Get("plan")
	if err != nil {
		t.Fatal(err)
	}
	if room.Status != StatusBudgetExhausted {
		t.Fatalf("status = %q, want budget_exhausted", room.Status)
	}

	// Lying usage: Total=10 but Prompt+Completion=350 on a 400
	// budget. Charge 350; the peer call then cannot fit its prompt
	// estimate in the remaining 50 and is refused pre-call.
	agent2 := &fakeAgent{replies: map[string][]Reply{
		"lead":  {{Content: "ASSIGN @scout: dig", Usage: model.Usage{PromptTokens: 300, CompletionTokens: 50, TotalTokens: 10}}},
		"scout": {{Content: "dug", Usage: model.Usage{TotalTokens: 10}}},
	}}
	eng2, store2 := newEngine(t, agent2)
	r2 := testRoom()
	r2.TokenBudget = 400
	if _, err := eng2.Create(r2); err != nil {
		t.Fatal(err)
	}
	res2, err := eng2.Say(context.Background(), "plan", "go")
	if err != nil {
		t.Fatalf("Say: %v", err)
	}
	if res2.Stopped != "budget" || len(agent2.calls) != 1 {
		t.Fatalf("Stopped=%q calls=%v, want budget stop after lead only", res2.Stopped, agent2.calls)
	}
	room2, _, err := store2.Get("plan")
	if err != nil {
		t.Fatal(err)
	}
	if room2.TokensUsed != 350 {
		t.Fatalf("TokensUsed = %d, want 350 = max(Total, Prompt+Completion)", room2.TokensUsed)
	}
	// The agent was handed a completion cap that fits the budget:
	// remaining (400) minus the prompt estimate, never the whole
	// remaining budget on top of the prompt.
	if len(agent2.maxTokens) != 1 || agent2.maxTokens[0] <= 0 || agent2.maxTokens[0] >= 400 {
		t.Fatalf("maxTokens handed to agent = %v, want one cap in (0,400)", agent2.maxTokens)
	}
}

// P2: zero reported usage is charged an estimate of the FULL sent
// prompt (transcript + memory snapshot + system), not just the
// task string.
func TestRoomZeroUsageEstimateCountsFullPrompt(t *testing.T) {
	agent := &fakeAgent{replies: map[string][]Reply{
		"lead": {{Content: "ANSWER: ok", Usage: model.Usage{}}},
	}}
	eng, store := newEngine(t, agent)
	eng.MemoryView = []string{strings.Repeat("fact ", 800)} // ~4KB fact, capped per-fact
	if _, err := eng.Create(testRoom()); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Say(context.Background(), "plan", "go"); err != nil {
		t.Fatal(err)
	}
	room, msgs, err := store.Get("plan")
	if err != nil {
		t.Fatal(err)
	}
	// Old estimate was (len("go")+len("ANSWER: ok"))/4+1 = 4. The
	// full prompt includes the (capped) memory fact + system +
	// transcript, so the charge must be in the hundreds.
	if room.TokensUsed < 400 {
		t.Fatalf("TokensUsed = %d, want >=400 (full-prompt estimate)", room.TokensUsed)
	}
	for _, m := range msgs {
		if m.Kind == KindSynthesis && (!m.Estimated || m.PromptTokens <= 0) {
			t.Fatalf("synthesis provenance = %+v, want estimated with prompt tokens", m)
		}
	}
}

// P2: accounting is crash-consistent. Get reconciles TokensUsed
// from the transcript sum (max of meta/transcript) and derives
// exhausted status; negative TokensUsed is invalid everywhere.
func TestRoomReconcileTokensUsedOnGet(t *testing.T) {
	eng, store := newEngine(t, &fakeAgent{})
	created, err := eng.Create(testRoom()) // budget 1000
	if err != nil {
		t.Fatal(err)
	}
	// Crash window: transcript ahead of metadata (meta says 0).
	msgs := []Message{{Seq: 1, Kind: KindAnswer, Agent: "scout", Content: "a", TotalTokens: 900}}
	if err := store.Save(created, msgs); err != nil {
		t.Fatal(err)
	}
	room, _, err := store.Get("plan")
	if err != nil {
		t.Fatal(err)
	}
	if room.TokensUsed != 900 || room.Status != StatusOpen {
		t.Fatalf("room = %+v, want reconciled 900/open", room)
	}
	// Transcript sum past budget: status reconciles to exhausted
	// even though metadata still says open/10.
	created.TokensUsed = 10
	msgs[0].TotalTokens = 1500
	if err := store.Save(created, msgs); err != nil {
		t.Fatal(err)
	}
	room, _, err = store.Get("plan")
	if err != nil {
		t.Fatal(err)
	}
	if room.TokensUsed != 1500 || room.Status != StatusBudgetExhausted {
		t.Fatalf("room = %+v, want reconciled 1500/budget_exhausted", room)
	}
	// Negative TokensUsed: rejected on Save/Create and on read-back
	// of a hand-edited metadata file.
	neg := created
	neg.TokensUsed = -5000
	if err := store.Save(neg, msgs); err == nil {
		t.Fatal("Save with TokensUsed=-5000 succeeded, want error")
	}
	neg.ID = "negroom"
	if err := store.Create(neg); err == nil {
		t.Fatal("Create with TokensUsed=-5000 succeeded, want error")
	}
	meta := filepath.Join(store.Dir(), "plan.json")
	data, err := os.ReadFile(meta)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(data), `"tokens_used": 10`, `"tokens_used": -5000`, 1)
	if edited == string(data) {
		t.Fatalf("meta edit did not apply:\n%s", data)
	}
	if err := os.WriteFile(meta, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Get("plan"); err == nil {
		t.Fatal("Get with hand-edited TokensUsed=-5000 succeeded, want error")
	}
}

// P2 store integrity: Save/Create validate the ID (no traversal
// outside the store dir), a missing transcript is an error (not
// silently empty), and an oversize transcript line is rejected on
// save instead of bricking every later Get.
func TestRoomStoreIntegrityEdges(t *testing.T) {
	eng, store := newEngine(t, &fakeAgent{})
	created, err := eng.Create(testRoom())
	if err != nil {
		t.Fatal(err)
	}
	evil := created
	evil.ID = "../evil"
	if err := store.Save(evil, nil); err == nil {
		t.Fatal("Save with ID ../evil succeeded, want error")
	}
	if err := store.Create(evil); err == nil {
		t.Fatal("Create with ID ../evil succeeded, want error")
	}
	if _, err := os.Stat(filepath.Join(store.Dir(), "..", "evil.json")); !os.IsNotExist(err) {
		t.Fatalf("traversal wrote outside store dir (stat err = %v)", err)
	}
	// Oversize line: rejected on save, prior transcript intact.
	big := []Message{{Seq: 1, Kind: KindAnswer, Agent: "scout", Content: strings.Repeat("x", 2<<20)}}
	if err := store.Save(created, big); err == nil {
		t.Fatal("Save with 2MiB transcript line succeeded, want error")
	}
	if _, msgs, err := store.Get("plan"); err != nil || len(msgs) != 0 {
		t.Fatalf("Get after rejected save = %d msgs, %v; want intact empty transcript", len(msgs), err)
	}
	// Missing transcript: error, not empty history.
	if err := os.Remove(filepath.Join(store.Dir(), "plan.jsonl")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Get("plan"); err == nil || !strings.Contains(err.Error(), "transcript") {
		t.Fatalf("Get with missing transcript err = %v, want transcript error", err)
	}
}

// P3: one corrupt room must not break List; corrupt rooms are
// reported inline via ListEntries.
func TestRoomListSkipsAndReportsCorruptRoom(t *testing.T) {
	eng, store := newEngine(t, &fakeAgent{})
	if _, err := eng.Create(testRoom()); err != nil {
		t.Fatal(err)
	}
	other := testRoom()
	other.ID = "broken"
	if _, err := eng.Create(other); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.Dir(), "broken.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	rooms, err := store.List()
	if err != nil || len(rooms) != 1 || rooms[0].ID != "plan" {
		t.Fatalf("List = %+v, %v; want just plan, no error", rooms, err)
	}
	entries, err := store.ListEntries()
	if err != nil || len(entries) != 2 {
		t.Fatalf("ListEntries = %+v, %v; want 2 entries", entries, err)
	}
	var corrupt *ListEntry
	for i := range entries {
		if entries[i].ID == "broken" {
			corrupt = &entries[i]
		}
	}
	if corrupt == nil || corrupt.Err == nil {
		t.Fatalf("entries = %+v, want broken reported with Err", entries)
	}
}

// Bounds on say text, reply content and the memory snapshot so a
// single round's prompt/transcript sizes are capped (feeds the
// hard budget + line cap).
func TestRoomSayReplyAndMemorySizeBounds(t *testing.T) {
	agent := &fakeAgent{replies: map[string][]Reply{
		"lead": {{Content: "ANSWER: " + strings.Repeat("y", 200<<10), Usage: model.Usage{TotalTokens: 10}}},
	}}
	eng, store := newEngine(t, agent)
	eng.MemoryView = []string{strings.Repeat("a", 100<<10), strings.Repeat("b", 100<<10)}
	if _, err := eng.Create(testRoom()); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Say(context.Background(), "plan", strings.Repeat("z", 64<<10)); err == nil {
		t.Fatal("oversize say text accepted, want error")
	}
	if len(agent.calls) != 0 {
		t.Fatalf("calls = %v, want none for oversize say", agent.calls)
	}
	res, err := eng.Say(context.Background(), "plan", "go")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Final) > MaxReplyBytes {
		t.Fatalf("Final = %d bytes, want <= %d (reply truncated)", len(res.Final), MaxReplyBytes)
	}
	_, msgs, err := store.Get("plan")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range msgs {
		if len(m.Content) > MaxReplyBytes {
			t.Fatalf("transcript %s content = %d bytes, want <= %d", m.Kind, len(m.Content), MaxReplyBytes)
		}
	}
	total := 0
	for _, f := range agent.views["lead"] {
		if len(f) > MaxFactBytes {
			t.Fatalf("memory fact = %d bytes, want <= %d", len(f), MaxFactBytes)
		}
		total += len(f)
	}
	if total > MaxMemoryViewBytes {
		t.Fatalf("memory snapshot = %d bytes, want <= %d", total, MaxMemoryViewBytes)
	}
}
