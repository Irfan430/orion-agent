package review

// M-I3 fix round 2 probes: every proposal-status writer under the
// decision lock (ledger pending-update, Store.Add), bounded
// decision-lock wait, run lock only after the cheap gates.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func countAuditDecisions(t *testing.T, dir, id string) int {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "review", "review-log.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, id) &&
			(strings.Contains(line, `"event":"apply"`) || strings.Contains(line, `"event":"reject"`)) {
			n++
		}
	}
	return n
}

// P1a: Ledger.Record (pending-proposal provenance update) racing
// the owner's Reject must never resurrect the denied proposal to
// pending. Fresh Store/Engine for the rejecter, as CLI vs daemon.
func TestConcurrentLedgerRecordVsRejectNeverResurrects(t *testing.T) {
	for i := 0; i < 60; i++ {
		dir := t.TempDir()
		store, err := NewStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		ledger, err := NewLedger(store)
		if err != nil {
			t.Fatal(err)
		}
		f := driftFinding("session:a")
		if _, err := ledger.Record(f); err != nil {
			t.Fatal(err)
		}
		f.Source = "session:b"
		res, err := ledger.Record(f)
		if err != nil || !res.Proposed {
			t.Fatalf("iter %d: setup record = %+v err %v, want proposed", i, res, err)
		}
		id := res.ProposalID
		rejectEng := fix1Engine(t, dir)
		start := make(chan struct{})
		var wg sync.WaitGroup
		var recErr, rejErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			f3 := driftFinding("session:c")
			_, recErr = ledger.Record(f3)
		}()
		go func() { defer wg.Done(); <-start; _, rejErr = rejectEng.Reject(id) }()
		close(start)
		wg.Wait()
		if rejErr != nil {
			t.Fatalf("iter %d: reject error = %v, want success (exactly one decision)", i, rejErr)
		}
		if recErr != nil {
			t.Fatalf("iter %d: record error = %v, want nil (suppressed or updated)", i, recErr)
		}
		got, err := store.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != StatusRejected {
			t.Fatalf("iter %d: status = %q, want rejected — Deny was resurrected by Ledger.Record", i, got.Status)
		}
		if n := countAuditDecisions(t, dir, id); n != 1 {
			t.Fatalf("iter %d: audit decisions = %d, want exactly 1", i, n)
		}
	}
}

// P1b: two concurrent Store.Add of the same substance (fresh
// Stores, cross-process) with the owner's Deny landing between
// them must never resurrect the denied proposal: the second
// Add's stale list must not overwrite the rejection.
func TestConcurrentAddVsRejectNeverResurrects(t *testing.T) {
	for i := 0; i < 60; i++ {
		dir := t.TempDir()
		p := Proposal{
			Kind: KindMemory, Title: fmt.Sprintf("Prefers option %d", i),
			Description: "preference", Body: "The user prefers this option.",
			MemoryType: "user", SessionID: "sess-1", TurnRefs: []int{1},
			Confidence: 0.9,
		}
		stores := make([]*Store, 2)
		for j := range stores {
			s, err := NewStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			stores[j] = s
		}
		var wg sync.WaitGroup
		ids := make(chan string, 2)
		for j := 0; j < 2; j++ {
			wg.Add(1)
			go func(s *Store) {
				defer wg.Done()
				stored, _, err := s.Add(p)
				if err != nil {
					t.Errorf("iter %d: Add error = %v", i, err)
					return
				}
				ids <- stored.ID
			}(stores[j])
		}
		// Deny as soon as the proposal exists, racing the second Add.
		rejectEng := fix1Engine(t, dir)
		var id string
		deadline := time.Now().Add(5 * time.Second)
		for id == "" && time.Now().Before(deadline) {
			if all, err := stores[0].List(""); err == nil && len(all) > 0 {
				id = all[0].ID
			}
		}
		if id == "" {
			t.Fatalf("iter %d: proposal never appeared", i)
		}
		if _, err := rejectEng.Reject(id); err != nil {
			t.Fatalf("iter %d: reject error = %v, want success", i, err)
		}
		wg.Wait()
		close(ids)
		for got := range ids {
			if got != id {
				t.Fatalf("iter %d: Add returned %s, want the one proposal %s", i, got, id)
			}
		}
		got, err := stores[0].Get(id)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != StatusRejected {
			t.Fatalf("iter %d: status = %q, want rejected — Deny was resurrected by Store.Add", i, got.Status)
		}
		if n := countAuditDecisions(t, dir, id); n != 1 {
			t.Fatalf("iter %d: audit decisions = %d, want exactly 1", i, n)
		}
	}
}

// P3: the decision lock wait is bounded and honest — a wedged
// holder must not hang a card tap / CLI decide forever.
func TestDecisionLockWaitIsBounded(t *testing.T) {
	dir := t.TempDir()
	s1, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	s2, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := s1.LockDecision()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	old := decisionLockTimeout
	decisionLockTimeout = 100 * time.Millisecond
	defer func() { decisionLockTimeout = old }()
	start := time.Now()
	_, err = s2.LockDecision()
	if err == nil {
		t.Fatal("second LockDecision succeeded while held; want bounded-wait error")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("LockDecision waited %v, want bounded (~100ms in test)", elapsed)
	}
	if !strings.Contains(err.Error(), "decision lock") {
		t.Fatalf("error = %v, want honest decision-lock message", err)
	}
}

// P3: the run lock is taken only after the enabled/min-turns
// gates — a disabled or too-short run must not report busy (or
// block a real run) just because another run holds the lock.
func TestRunLockAfterCheapGates(t *testing.T) {
	dir := t.TempDir()
	holder, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	unlock, ok, err := holder.TryLockRun()
	if err != nil || !ok {
		t.Fatalf("TryLockRun = ok %v err %v", ok, err)
	}
	defer unlock()

	disabled := fix1Engine(t, dir)
	disabled.Settings.Enabled = false
	res, err := disabled.Run(context.Background(), signalSession())
	if err != nil || res.Outcome != OutcomeDisabled {
		t.Fatalf("disabled Run under held run lock = %+v err %v, want disabled", res, err)
	}

	short := fix1Engine(t, dir)
	res, err = short.Run(context.Background(), Session{ID: "s", Turns: []Turn{
		{Ref: 1, Role: "user", Content: "hi"},
	}})
	if err != nil || res.Outcome != OutcomeSkippedMinTurns {
		t.Fatalf("min-turns Run under held run lock = %+v err %v, want skipped_min_turns", res, err)
	}
}
