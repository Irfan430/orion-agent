package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/subagent"
)

func waitOneDone(t *testing.T, mgr *subagent.Manager) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		for _, ts := range mgr.List() {
			if ts.Status == subagent.StatusDone {
				return ts.ID
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("child did not finish")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// F-09 (multitask S3): the per-chat swept set is persisted, so a
// daemon restart (a fresh App over the same data dir, with the
// Manager's reloaded finished tasks) does not charge the same task's
// tokens to the chat budget a second time. Each real charge writes
// exactly one ledger line.
func TestSweptSetSurvivesRestartAndLedgerWrittenOnce(t *testing.T) {
	dir := t.TempDir()
	a := testAppOnDir(t, dir)
	mgr := subagent.NewManagerWithExecutor(4, func(ctx context.Context, brief string) (string, subagent.Usage, error) {
		return "done", subagent.Usage{Tokens: 1500}, nil
	})
	a.Subagents = mgr
	if _, err := mgr.SpawnForChat(111, "work", time.Minute); err != nil {
		t.Fatalf("SpawnForChat: %v", err)
	}
	id := waitOneDone(t, mgr)
	cs, err := a.chatSessionFor(111)
	if err != nil {
		t.Fatalf("chatSessionFor: %v", err)
	}
	if got := a.sweepFinishedSubagents(cs, 111); got != 1500 {
		t.Fatalf("first sweep = %d, want 1500", got)
	}
	if got := a.sweepFinishedSubagents(cs, 111); got != 0 {
		t.Fatalf("second sweep = %d, want 0 (same process)", got)
	}

	chatDir := filepath.Join(dir, "chats", "111")
	sweptRaw, err := os.ReadFile(filepath.Join(chatDir, subagentSweptFile))
	if err != nil {
		t.Fatalf("swept set not persisted: %v", err)
	}
	var st sweptSubagentState
	if err := json.Unmarshal(sweptRaw, &st); err != nil || len(st.TaskIDs) != 1 || st.TaskIDs[0] != id {
		t.Fatalf("persisted swept set = %s (err %v), want the one task id %s", sweptRaw, err, id)
	}
	ledger := filepath.Join(chatDir, subagentLedgerFile)
	lines := func() []string {
		raw, err := os.ReadFile(ledger)
		if err != nil {
			return nil
		}
		var out []string
		for _, l := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			if l != "" {
				out = append(out, l)
			}
		}
		return out
	}
	got := lines()
	if len(got) != 1 {
		t.Fatalf("ledger lines = %d, want exactly 1 (%v)", len(got), got)
	}
	var entry subagentLedgerEntry
	if err := json.Unmarshal([]byte(got[0]), &entry); err != nil {
		t.Fatalf("ledger line not JSON: %v", err)
	}
	if entry.ChatID != 111 || entry.TaskID != id || entry.Tokens != 1500 {
		t.Errorf("ledger entry = %+v, want chat=111 task=%s tokens=1500", entry, id)
	}

	// Restart: new App, same data dir; the Manager's task list is
	// whatever the new process loaded (here the same finished task).
	b := testAppOnDir(t, dir)
	b.Subagents = mgr
	csB, err := b.chatSessionFor(111)
	if err != nil {
		t.Fatalf("chatSessionFor (restart): %v", err)
	}
	if csB.sweptSubagents[id] != true {
		t.Errorf("swept set not reloaded after restart: %v", csB.sweptSubagents)
	}
	if got := b.sweepFinishedSubagents(csB, 111); got != 0 {
		t.Errorf("sweep after restart = %d, want 0 (F-09: no re-charge)", got)
	}
	if l := lines(); len(l) != 1 {
		t.Errorf("ledger lines after restart sweep = %d, want still 1 (no second charge record)", len(l))
	}
}

// F-09: a fetch-charged task is still pending for the chat-budget
// sweep — the pinned F-A6-P2-6 semantics are untouched by the
// persisted swept set (a task the sweep never charged stays pending).
func TestFetchedTaskStillPendingForSweep(t *testing.T) {
	dir := t.TempDir()
	a := testAppOnDir(t, dir)
	mgr := subagent.NewManagerWithExecutor(4, func(ctx context.Context, brief string) (string, subagent.Usage, error) {
		return "done", subagent.Usage{Tokens: 700}, nil
	})
	a.Subagents = mgr
	if _, err := mgr.SpawnForChat(222, "work", time.Minute); err != nil {
		t.Fatalf("SpawnForChat: %v", err)
	}
	id := waitOneDone(t, mgr)
	// A fetch marks the task charged in the Manager (delivered set
	// charges the parent turn sink) — but the chat sweep has not
	// charged it yet, so it must still be pending and swept once.
	mgr.MarkCharged(id)
	if got := a.pendingSubagentTokens(222); got != 700 {
		t.Errorf("pendingSubagentTokens = %d, want 700 (fetch-charged task still pending for the chat budget)", got)
	}
	cs, err := a.chatSessionFor(222)
	if err != nil {
		t.Fatalf("chatSessionFor: %v", err)
	}
	if got := a.sweepFinishedSubagents(cs, 222); got != 700 {
		t.Errorf("sweep = %d, want 700", got)
	}
}

// S3a fix round 1 (Muse #1 P2-1): the persisted swept set keeps the
// NEWEST ids in insertion order, so it always covers the Manager's
// reloadable snapshot (newest 200 finished tasks) even after the chat
// has swept more than the cap; a restart sweep of a newest task is 0.
func TestSweptSetPersistsNewestIDsInOrder(t *testing.T) {
	dir := t.TempDir()
	a := testAppOnDir(t, dir)
	cs, err := a.chatSessionFor(333)
	if err != nil {
		t.Fatalf("chatSessionFor: %v", err)
	}
	total := subagentSweptCap + 25
	var ids []string
	a.chatsMu.Lock()
	if cs.sweptSubagents == nil {
		cs.sweptSubagents = map[string]bool{}
	}
	for i := 0; i < total; i++ {
		id := fmt.Sprintf("task-%05d", i)
		ids = append(ids, id)
		cs.sweptSubagents[id] = true
		cs.sweptOrder = append(cs.sweptOrder, id)
	}
	a.chatsMu.Unlock()
	a.saveSweptSubagents(cs, 333)

	raw, err := os.ReadFile(filepath.Join(dir, "chats", "333", subagentSweptFile))
	if err != nil {
		t.Fatalf("swept file: %v", err)
	}
	var st sweptSubagentState
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatalf("swept file not JSON: %v", err)
	}
	if len(st.TaskIDs) != subagentSweptCap {
		t.Fatalf("persisted ids = %d, want the cap %d", len(st.TaskIDs), subagentSweptCap)
	}
	wantFirst := ids[total-subagentSweptCap]
	if st.TaskIDs[0] != wantFirst || st.TaskIDs[len(st.TaskIDs)-1] != ids[total-1] {
		t.Errorf("persisted ids = [%s … %s], want newest %d in insertion order [%s … %s]",
			st.TaskIDs[0], st.TaskIDs[len(st.TaskIDs)-1], subagentSweptCap, wantFirst, ids[total-1])
	}
	// Restart: the newest task is still swept (no re-charge), the
	// oldest one (beyond the cap) is gone — by design.
	set, order, lerr := loadSweptSubagents(filepath.Join(dir, "chats", "333"))
	if lerr != nil {
		t.Fatalf("loadSweptSubagents: %v", lerr)
	}
	if !set[ids[total-1]] {
		t.Errorf("newest id %s missing from the reloaded swept set", ids[total-1])
	}
	if set[ids[0]] {
		t.Errorf("oldest id %s still persisted beyond the cap", ids[0])
	}
	if len(order) != subagentSweptCap || order[0] != wantFirst {
		t.Errorf("reloaded order len=%d first=%s, want file order (len %d, first %s)", len(order), order[0], subagentSweptCap, wantFirst)
	}
}

// S3a fix round 1 (Muse #1 P2-2): the sweep claim is atomic under one
// lock — concurrent sweeps of the same chat charge a task exactly once.
func TestConcurrentSweepsChargeOnce(t *testing.T) {
	dir := t.TempDir()
	a := testAppOnDir(t, dir)
	mgr := subagent.NewManagerWithExecutor(64, func(ctx context.Context, brief string) (string, subagent.Usage, error) {
		return "done", subagent.Usage{Tokens: 10}, nil
	})
	a.Subagents = mgr
	const n = 30
	for i := 0; i < n; i++ {
		if _, err := mgr.SpawnForChat(444, "work", time.Minute); err != nil {
			t.Fatalf("SpawnForChat: %v", err)
		}
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		done := 0
		for _, ts := range mgr.List() {
			if ts.Status == subagent.StatusDone {
				done++
			}
		}
		if done == n {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("children did not finish: %d/%d", done, n)
		}
		time.Sleep(2 * time.Millisecond)
	}
	cs, err := a.chatSessionFor(444)
	if err != nil {
		t.Fatalf("chatSessionFor: %v", err)
	}
	const workers = 4
	results := make(chan int, workers)
	for w := 0; w < workers; w++ {
		go func() { results <- a.sweepFinishedSubagents(cs, 444) }()
	}
	total := 0
	for w := 0; w < workers; w++ {
		total += <-results
	}
	if total != n*10 {
		t.Errorf("concurrent sweep total = %d, want %d (charged once across all workers)", total, n*10)
	}
}

// S3a fix round 2 (Muse #1 probe: 13/30 persisted under concurrent
// sweeps): the sweep's save is serialised across snapshot + write +
// rename, so two concurrent sweeps can never let an older snapshot's
// rename land last and drop the newer ids from disk. Loops the probe:
// 30 finished tasks, 4 concurrent sweeps per round, then the persisted
// file (and a reload) must hold EVERY swept id.
func TestConcurrentSweepsPersistEverySweptID(t *testing.T) {
	const (
		n       = 30
		workers = 4
		rounds  = 12
	)
	for iter := 0; iter < rounds; iter++ {
		dir := t.TempDir()
		a := testAppOnDir(t, dir)
		mgr := subagent.NewManagerWithExecutor(64, func(ctx context.Context, brief string) (string, subagent.Usage, error) {
			return "done", subagent.Usage{Tokens: 10}, nil
		})
		a.Subagents = mgr
		for i := 0; i < n; i++ {
			if _, err := mgr.SpawnForChat(555, "work", time.Minute); err != nil {
				t.Fatalf("round %d: SpawnForChat: %v", iter, err)
			}
		}
		deadline := time.Now().Add(10 * time.Second)
		for {
			done := 0
			for _, ts := range mgr.List() {
				if ts.Status == subagent.StatusDone {
					done++
				}
			}
			if done == n {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("round %d: children did not finish: %d/%d", iter, done, n)
			}
			time.Sleep(2 * time.Millisecond)
		}
		cs, err := a.chatSessionFor(555)
		if err != nil {
			t.Fatalf("round %d: chatSessionFor: %v", iter, err)
		}
		var wg sync.WaitGroup
		results := make(chan int, workers)
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() { defer wg.Done(); results <- a.sweepFinishedSubagents(cs, 555) }()
		}
		wg.Wait()
		close(results)
		total := 0
		for r := range results {
			total += r
		}
		if total != n*10 {
			t.Fatalf("round %d: concurrent sweep total = %d, want %d (charged once)", iter, total, n*10)
		}
		chatDir := filepath.Join(dir, "chats", "555")
		raw, err := os.ReadFile(filepath.Join(chatDir, subagentSweptFile))
		if err != nil {
			t.Fatalf("round %d: swept file: %v", iter, err)
		}
		var st sweptSubagentState
		if err := json.Unmarshal(raw, &st); err != nil {
			t.Fatalf("round %d: swept file not JSON: %v", iter, err)
		}
		if len(st.TaskIDs) != n {
			t.Fatalf("round %d: persisted swept ids = %d, want all %d (a stale save overwrote a newer one)", iter, len(st.TaskIDs), n)
		}
		set, order, lerr := loadSweptSubagents(chatDir)
		if lerr != nil {
			t.Fatalf("round %d: loadSweptSubagents: %v", iter, lerr)
		}
		if len(order) != n || len(set) != n {
			t.Fatalf("round %d: reloaded swept set = %d ids (order %d), want %d", iter, len(set), len(order), n)
		}
		for _, ts := range mgr.List() {
			if !set[ts.ID] {
				t.Fatalf("round %d: task %s missing from the reloaded swept set (would be re-charged after restart)", iter, ts.ID)
			}
		}
	}
}
