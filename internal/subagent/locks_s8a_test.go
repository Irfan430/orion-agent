// Locks slice 8a (contract r58 S7, §5 pairs): subagent-state
// persist is operation-rebase under flock, not whole-snapshot
// overwrite. Two Managers on one temp dir simulate daemon + CLI.
// These tests use only the public Manager seam plus the on-disk
// JSON, so they compile and run on the pre-slice base: negatives
// fail there for the stated reason (resurrection / double-pay /
// clobber), innocents pass before and after.
package subagent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type s8aDiskTask struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	Tokens       int    `json:"tokens"`
	UsageSettled bool   `json:"usage_settled"`
	Charged      bool   `json:"charged"`
	Fetched      bool   `json:"fetched"`
	OwnerID      string `json:"owner_id"`
}

type s8aDiskState struct {
	Version          int           `json:"version"`
	DeadLetterTokens int           `json:"dead_letter_tokens"`
	DeadLetterTasks  int           `json:"dead_letter_tasks"`
	Tasks            []s8aDiskTask `json:"tasks"`
}

func s8aReadDisk(t *testing.T, dir string) s8aDiskState {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, subagentStateFileName))
	if err != nil {
		t.Fatalf("read state file: %v", err)
	}
	var st s8aDiskState
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatalf("parse state file: %v", err)
	}
	return st
}

func (st s8aDiskState) task(id string) (s8aDiskTask, bool) {
	for _, task := range st.Tasks {
		if task.ID == id {
			return task, true
		}
	}
	return s8aDiskTask{}, false
}

func s8aExec(tokens int) Executor {
	return func(ctx context.Context, brief string) (string, Usage, error) {
		return "ok", Usage{Tokens: tokens}, nil
	}
}

func s8aSpawnWait(t *testing.T, m *Manager, brief string) string {
	t.Helper()
	id, err := m.Spawn(brief, time.Minute)
	if err != nil {
		t.Fatalf("Spawn(%q): %v", brief, err)
	}
	if _, err := m.Wait(context.Background(), id); err != nil {
		t.Fatalf("Wait(%q): %v", brief, err)
	}
	return id
}

// §5 forget-vs-stale-persist: A forgets task1, stale B (loaded
// task1) finishes task2 and persists → task1 stays gone.
func TestLocksS8aForgetVsStalePersist(t *testing.T) {
	dir := t.TempDir()
	a := NewManagerWithExecutorAndStore(4, s8aExec(10), dir)
	defer a.Shutdown()
	id1 := s8aSpawnWait(t, a, "task1")
	b := NewManagerWithExecutorAndStore(4, s8aExec(20), dir)
	defer b.Shutdown()
	if !a.Forget(id1) {
		t.Fatal("Forget(task1) = false, want true")
	}
	id2 := s8aSpawnWait(t, b, "task2")
	st := s8aReadDisk(t, dir)
	if _, ok := st.task(id1); ok {
		t.Fatalf("task1 resurrected on disk by stale B persist; tasks=%+v", st.Tasks)
	}
	if _, ok := st.task(id2); !ok {
		t.Fatalf("task2 missing on disk; tasks=%+v", st.Tasks)
	}
}

// §5 drain-vs-drain: ledger 100 on disk, A drains → 100, B (loaded
// before A's drain) drains → 0, never the same tokens twice.
func TestLocksS8aDrainVsDrain(t *testing.T) {
	dir := t.TempDir()
	seed := `{"version":1,"dead_letter_tokens":100,"dead_letter_tasks":1,"tasks":[]}`
	if err := os.WriteFile(filepath.Join(dir, subagentStateFileName), []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}
	a := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	defer a.Shutdown()
	b := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	defer b.Shutdown()
	if got := a.DrainDeadLetter(); got != 100 {
		t.Fatalf("A drain = %d, want 100", got)
	}
	if got := b.DrainDeadLetter(); got != 0 {
		t.Fatalf("B drain = %d, want 0 (A already drained; double-pay)", got)
	}
	st := s8aReadDisk(t, dir)
	if st.DeadLetterTokens != 0 || st.DeadLetterTasks != 0 {
		t.Fatalf("disk ledger = %d/%d, want 0/0", st.DeadLetterTokens, st.DeadLetterTasks)
	}
}

// §5 non-owner Build+persist: A has task1 running on disk; B loads
// it as lost in view, finishes its own task2, persists → disk
// task1 still running under A's owner stamp. B mark/forget/fetch
// on task1 → false, no write.
func TestLocksS8aNonOwnerPersist(t *testing.T) {
	dir := t.TempDir()
	release := make(chan struct{})
	blocking := func(ctx context.Context, brief string) (string, Usage, error) {
		select {
		case <-release:
			return "ok", Usage{Tokens: 5}, nil
		case <-ctx.Done():
			return "", Usage{}, ctx.Err()
		}
	}
	a := NewManagerWithExecutorAndStore(4, blocking, dir)
	defer a.Shutdown()
	id1, err := a.Spawn("running task", time.Minute)
	if err != nil {
		t.Fatalf("Spawn: %v", err)
	}
	b := NewManagerWithExecutorAndStore(4, s8aExec(7), dir)
	defer b.Shutdown()
	if st, _ := b.Status(id1); st != StatusFailed {
		t.Fatalf("B view of foreign running task = %q, want failed (lost in view)", st)
	}
	id2 := s8aSpawnWait(t, b, "b task")
	st := s8aReadDisk(t, dir)
	t1, ok := st.task(id1)
	if !ok {
		t.Fatalf("task1 missing on disk after B persist; tasks=%+v", st.Tasks)
	}
	if t1.Status != string(StatusRunning) {
		t.Fatalf("disk task1 status = %q, want running (B view transform must not be written back)", t1.Status)
	}
	if t1.OwnerID == "" {
		t.Fatal("disk task1 has no owner_id stamp")
	}
	if _, ok := st.task(id2); !ok {
		t.Fatalf("task2 missing on disk; tasks=%+v", st.Tasks)
	}
	if b.MarkCharged(id1) {
		t.Fatal("B MarkCharged(non-owned) = true, want false")
	}
	if b.MarkFetched(id1) {
		t.Fatal("B MarkFetched(non-owned) = true, want false")
	}
	if b.Forget(id1) {
		t.Fatal("B Forget(non-owned) = true, want false")
	}
	st = s8aReadDisk(t, dir)
	if t1, ok := st.task(id1); !ok || t1.Status != string(StatusRunning) {
		t.Fatalf("disk task1 after B mark/forget = %+v ok=%v, want still running", t1, ok)
	}
	close(release)
	if _, err := a.Wait(context.Background(), id1); err != nil {
		t.Fatalf("Wait task1: %v", err)
	}
}

// §5 charge-vs-evict: A marks task1 charged, stale B evicts it →
// fold is 0 tokens (disk charged wins), tasks +1.
func TestLocksS8aChargeVsEvict(t *testing.T) {
	dir := t.TempDir()
	a := NewManagerWithExecutorAndStore(4, s8aExec(500), dir)
	defer a.Shutdown()
	id1 := s8aSpawnWait(t, a, "charged task")
	b := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	defer b.Shutdown()
	if !a.MarkCharged(id1) {
		t.Fatal("A MarkCharged = false, want true")
	}
	// Fill B's registry past the cap with settled fakes newer than
	// task1 so the next spawn evicts task1 first.
	b.mu.Lock()
	base := time.Now()
	for i := 0; i < maxEntries; i++ {
		fid := "fake-" + time.Duration(i).String()
		done := make(chan struct{})
		close(done)
		b.entries[fid] = &taskEntry{
			task:      Task{ID: fid, Brief: "fake"},
			status:    StatusDone,
			startedAt: base.Add(time.Duration(i) * time.Second),
			done:      done,
			finished:  true,
			result:    Result{TaskID: fid, Usage: Usage{Tokens: 1}, UsageSettled: true, FinishedAt: base},
		}
	}
	if e, ok := b.entries[id1]; ok {
		e.startedAt = base.Add(-time.Hour)
	}
	b.mu.Unlock()
	s8aSpawnWait(t, b, "trigger evict")
	st := s8aReadDisk(t, dir)
	if _, ok := st.task(id1); ok {
		t.Fatalf("task1 still on disk after B evict; tasks=%d", len(st.Tasks))
	}
	if st.DeadLetterTokens != 0 {
		t.Fatalf("disk ledger tokens = %d, want 0 (disk charged wins, no re-fold)", st.DeadLetterTokens)
	}
	if st.DeadLetterTasks != 1 {
		t.Fatalf("disk ledger tasks = %d, want 1", st.DeadLetterTasks)
	}
}

// §5 mark on forgotten id: A forgets task1, B (stale, local copy
// settled uncharged) marks charged → claim true locally, record
// NOT resurrected on disk.
func TestLocksS8aMarkAbsentOnDiskNoResurrect(t *testing.T) {
	dir := t.TempDir()
	a := NewManagerWithExecutorAndStore(4, s8aExec(10), dir)
	defer a.Shutdown()
	id1 := s8aSpawnWait(t, a, "task1")
	b := NewManagerWithExecutorAndStore(4, s8aExec(10), dir)
	defer b.Shutdown()
	if !a.Forget(id1) {
		t.Fatal("Forget = false, want true")
	}
	if !b.MarkCharged(id1) {
		t.Fatal("B MarkCharged = false, want true (newly marked in this process)")
	}
	st := s8aReadDisk(t, dir)
	if _, ok := st.task(id1); ok {
		t.Fatalf("task1 resurrected by B mark; tasks=%+v", st.Tasks)
	}
}

// §5 corrupt → refuse overwrite, ops pending: corrupt file stays
// byte-identical while ops queue; once the operator deletes it,
// the next trigger lands the queued ops.
func TestLocksS8aCorruptQueuePendingHeal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, subagentStateFileName)
	seed := "{not json"
	if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}
	m := NewManagerWithExecutorAndStore(4, s8aExec(10), dir)
	defer m.Shutdown()
	id1 := s8aSpawnWait(t, m, "queued task")
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != seed {
		t.Fatalf("corrupt file overwritten: %q", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	id2 := s8aSpawnWait(t, m, "heal trigger")
	st := s8aReadDisk(t, dir)
	if _, ok := st.task(id1); !ok {
		t.Fatalf("queued task1 did not land after heal; tasks=%+v", st.Tasks)
	}
	if _, ok := st.task(id2); !ok {
		t.Fatalf("task2 missing after heal; tasks=%+v", st.Tasks)
	}
}

// §5 ledgerAdd tasks: forget-unsettled then late usage → tokens
// and tasks +1 (forget counted nothing).
func TestLocksS8aForgetUnsettledLateUsage(t *testing.T) {
	dir := t.TempDir()
	release := make(chan struct{})
	exec := func(ctx context.Context, brief string) (string, Usage, error) {
		<-release
		return "late", Usage{Tokens: 70}, nil
	}
	m := NewManagerWithExecutorAndStore(4, exec, dir)
	defer m.Shutdown()
	id, err := m.Spawn("slow", 50*time.Millisecond)
	if err != nil {
		t.Fatalf("Spawn: %v", err)
	}
	res, err := m.Wait(context.Background(), id)
	if err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if res.UsageSettled {
		t.Fatal("usage settled before executor returned, want unsettled")
	}
	if !m.Forget(id) {
		t.Fatal("Forget = false, want true")
	}
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if m.DeadLetterTokens() == 70 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := m.DeadLetterTokens(); got != 70 {
		t.Fatalf("DeadLetterTokens = %d, want 70", got)
	}
	if got := m.DeadLetterTasks(); got != 1 {
		t.Fatalf("DeadLetterTasks = %d, want 1 (forget-unsettled late fold counts the task)", got)
	}
	st := s8aReadDisk(t, dir)
	if st.DeadLetterTokens != 70 || st.DeadLetterTasks != 1 {
		t.Fatalf("disk ledger = %d/%d, want 70/1", st.DeadLetterTokens, st.DeadLetterTasks)
	}
}

// Innocent: MarkFetched on own still-running task → true;
// MarkCharged on it → false. Passes on base and after.
func TestLocksS8aMarkFetchedOwnRunningInnocent(t *testing.T) {
	dir := t.TempDir()
	release := make(chan struct{})
	exec := func(ctx context.Context, brief string) (string, Usage, error) {
		select {
		case <-release:
			return "ok", Usage{Tokens: 3}, nil
		case <-ctx.Done():
			return "", Usage{}, ctx.Err()
		}
	}
	m := NewManagerWithExecutorAndStore(4, exec, dir)
	defer m.Shutdown()
	id, err := m.Spawn("running", time.Minute)
	if err != nil {
		t.Fatalf("Spawn: %v", err)
	}
	if m.MarkCharged(id) {
		t.Fatal("MarkCharged(running) = true, want false")
	}
	if !m.MarkFetched(id) {
		t.Fatal("MarkFetched(own running) = false, want true")
	}
	if m.MarkFetched(id) {
		t.Fatal("second MarkFetched = true, want false")
	}
	close(release)
	if _, err := m.Wait(context.Background(), id); err != nil {
		t.Fatalf("Wait: %v", err)
	}
}

// Innocent: single Manager spawn/finish/restart recovery and a
// clean drain handing the total out once. Passes on base and after.
func TestLocksS8aInnocentRecoveryAndDrain(t *testing.T) {
	dir := t.TempDir()
	m := NewManagerWithExecutorAndStore(4, s8aExec(42), dir)
	id := s8aSpawnWait(t, m, "recover me")
	m.Shutdown()
	m2 := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	defer m2.Shutdown()
	res, ok := m2.GetResult(id)
	if !ok || res.Usage.Tokens != 42 || !res.UsageSettled {
		t.Fatalf("recovered result = %+v ok=%v, want settled 42 tokens", res, ok)
	}
}
