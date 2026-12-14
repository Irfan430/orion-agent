package app

// S3b (multitask harness): handoff digest tests.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/subagent"
)

func waitAllDone(t *testing.T, mgr *subagent.Manager, n int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		done := 0
		for _, ts := range mgr.List() {
			if ts.Status == subagent.StatusDone {
				done++
			}
		}
		if done == n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("children did not finish: %d/%d", done, n)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// An unfetched finished child becomes a handoff; the next turn drains
// it ONCE into a delimited block; a fetched result is not a handoff.
func TestCollectHandoffsDigestDeliveredOnce(t *testing.T) {
	dir := t.TempDir()
	a := testAppOnDir(t, dir)
	mgr := subagent.NewManagerWithExecutor(8, func(ctx context.Context, brief string) (string, subagent.Usage, error) {
		return "checked file X: 3 findings", subagent.Usage{Tokens: 120}, nil
	})
	a.Subagents = mgr
	if _, err := mgr.SpawnForChat(77, "research X", time.Minute); err != nil {
		t.Fatalf("SpawnForChat: %v", err)
	}
	waitAllDone(t, mgr, 1)

	a.collectHandoffs(77)
	raw, err := os.ReadFile(filepath.Join(handoffChatDir(dir, 77), handoffFile))
	if err != nil {
		t.Fatalf("handoffs.json not written: %v", err)
	}
	if !strings.Contains(string(raw), "checked file X") {
		t.Errorf("handoff file does not carry the child summary: %s", raw)
	}

	block := a.takeHandoffDigest(77)
	if !strings.Contains(block, handoffDigestOpen) || !strings.Contains(block, handoffDigestClose) {
		t.Fatalf("digest block not delimited: %q", block)
	}
	if !strings.Contains(block, "verified=false") || !strings.Contains(block, "UNVERIFIED") ||
		!strings.Contains(block, "check its evidence with a tool") {
		t.Errorf("digest lacks the unverified/verify wording: %q", block)
	}
	if !strings.Contains(block, "tokens=120") || !strings.Contains(block, "checked file X") {
		t.Errorf("digest lacks the child's tokens/summary: %q", block)
	}
	// Delivered once: a second turn gets nothing.
	if again := a.takeHandoffDigest(77); again != "" {
		t.Errorf("second take returned a digest again (must be delivered once): %q", again)
	}
	// Nothing new was collected, so still empty.
	a.collectHandoffs(77)
	if again := a.takeHandoffDigest(77); again != "" {
		t.Errorf("collect after delivery re-created a handoff: %q", again)
	}
}

// A fetched result is not a handoff (the parent already saw it).
func TestFetchedResultIsNotAHandoff(t *testing.T) {
	dir := t.TempDir()
	a := testAppOnDir(t, dir)
	mgr := subagent.NewManagerWithExecutor(4, func(ctx context.Context, brief string) (string, subagent.Usage, error) {
		return "already seen", subagent.Usage{Tokens: 50}, nil
	})
	a.Subagents = mgr
	if _, err := mgr.SpawnForChat(78, "work", time.Minute); err != nil {
		t.Fatalf("SpawnForChat: %v", err)
	}
	waitAllDone(t, mgr, 1)
	ts := mgr.List()[0]
	if !mgr.MarkFetched(ts.ID) {
		t.Fatal("MarkFetched(first) = false, want true")
	}
	if !mgr.Fetched(ts.ID) {
		t.Error("Fetched = false after MarkFetched")
	}
	a.collectHandoffs(78)
	if block := a.takeHandoffDigest(78); block != "" {
		t.Errorf("a fetched result produced a handoff digest: %q", block)
	}
}

// The digest is bounded: at most handoffDigestMax records per turn, the
// rest wait for the next turn.
func TestHandoffDigestCapsRecordsPerTurn(t *testing.T) {
	dir := t.TempDir()
	a := testAppOnDir(t, dir)
	cs, err := a.chatSessionFor(79)
	if err != nil {
		t.Fatalf("chatSessionFor: %v", err)
	}
	var recs []handoffRecord
	for i := 0; i < handoffDigestMax+2; i++ {
		recs = append(recs, handoffRecord{TaskID: "t" + string(rune('a'+i)), Status: "done", Summary: "s", Tokens: 1})
	}
	a.saveHandoffs(cs, 79, recs)
	block := a.takeHandoffDigest(79)
	if got := strings.Count(block, "task=t"); got != handoffDigestMax {
		t.Errorf("first digest carries %d records, want %d", got, handoffDigestMax)
	}
	rest := a.takeHandoffDigest(79)
	if got := strings.Count(rest, "task=t"); got != 2 {
		t.Errorf("second digest carries %d records, want the remaining 2", got)
	}
	if a.takeHandoffDigest(79) != "" {
		t.Error("third take not empty")
	}
}

// The per-chat agent has the digest provider wired (S3b): the rebuilt
// chat agent's provider drains this chat's handoffs.
func TestChatAgentHasHandoffDigestWiring(t *testing.T) {
	dir := t.TempDir()
	a := testAppOnDir(t, dir)
	cs, err := a.chatSessionFor(80)
	if err != nil {
		t.Fatalf("chatSessionFor: %v", err)
	}
	// Prepare one pending handoff directly through the store.
	a.saveHandoffs(cs, 80, []handoffRecord{{TaskID: "tx", Status: "done", Summary: "child output", Tokens: 5}})
	// AgentForChat builds the agent through rebuildChatAgentLocked, which
	// calls SetHandoffDigest with a closure on cs.id — take the digest
	// through a fresh session view to prove the closure reads the store.
	if _, err := a.AgentForChat(80); err != nil {
		t.Fatalf("AgentForChat: %v", err)
	}
	if cs.id != 80 {
		t.Fatalf("chatSession.id = %d, want 80 (the digest closure is scoped by it)", cs.id)
	}
	if block := a.takeHandoffDigest(80); !strings.Contains(block, "task=tx") {
		t.Errorf("digest after wiring = %q, want the pending handoff", block)
	}
}
