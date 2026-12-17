// Locks slice 8a seam pairs (contract §5 S7): failure injection
// through the package seams (pre-rename write hook, dir-fsync,
// owner-lock create→flock window). Held aside during the red run
// (seams do not exist on the pre-slice base); the public-seam
// negatives in locks_s8a_test.go carry the red evidence.
package subagent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type s8aRawState struct {
	DeadLetterTokens int `json:"dead_letter_tokens"`
	DeadLetterTasks  int `json:"dead_letter_tasks"`
	LastDrain        map[string]struct {
		Seq    uint64 `json:"seq"`
		Tokens int    `json:"tokens"`
		Tasks  int    `json:"tasks"`
	} `json:"last_drain"`
	AppliedSeq map[string]uint64 `json:"applied_seq"`
	Tasks      []s8aDiskTask     `json:"tasks"`
}

func s8aReadRaw(t *testing.T, dir string) s8aRawState {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, subagentStateFileName))
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	var st s8aRawState
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatalf("parse state: %v", err)
	}
	return st
}

func s8aSeedLedger(t *testing.T, dir string, tokens, tasks int) {
	t.Helper()
	seed := []byte(`{"version":1,"dead_letter_tokens":` + strconv.Itoa(tokens) + `,"dead_letter_tasks":` + strconv.Itoa(tasks) + `,"tasks":[]}`)
	if err := os.WriteFile(filepath.Join(dir, subagentStateFileName), seed, 0o600); err != nil {
		t.Fatal(err)
	}
}

// §5 drain-retry (P1): drain fails pre-rename → 0; unrelated op
// heals disk → ledger still 100 (auto-retry would zero it and
// hand it to nobody); caller drains → exactly 100 once.
func TestLocksS8aDrainRetryNeverQueued(t *testing.T) {
	dir := t.TempDir()
	s8aSeedLedger(t, dir, 100, 1)
	a := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	defer a.Shutdown()
	b := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	defer b.Shutdown()

	subagentWriteHook = func() error { return errors.New("injected pre-rename failure") }
	got := a.DrainDeadLetter()
	subagentWriteHook = nil
	if got != 0 {
		t.Fatalf("failed drain = %d, want 0", got)
	}
	// Unrelated op persists successfully (disk healed).
	s8aSpawnWait(t, b, "unrelated")
	if st := s8aReadRaw(t, dir); st.DeadLetterTokens != 100 {
		t.Fatalf("ledger after unrelated persist = %d, want 100 intact (drain must never auto-retry)", st.DeadLetterTokens)
	}
	if got := a.DrainDeadLetter(); got != 100 {
		t.Fatalf("caller retry drain = %d, want exactly 100", got)
	}
	if got := a.DrainDeadLetter(); got != 0 {
		t.Fatalf("next drain = %d, want 0", got)
	}
}

// §5 last_drain every write + ambiguous variant: clean drain
// records {seq,100,tasks}; zero drain records {seq,0,0}; B's
// drain preserves A's entry; ambiguous drain returns 0, caller
// retry recovers the recorded total exactly once, increments
// since landing only via a further drain.
func TestLocksS8aLastDrainAndAmbiguousRecovery(t *testing.T) {
	dir := t.TempDir()
	s8aSeedLedger(t, dir, 100, 2)
	a := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	defer a.Shutdown()
	b := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	defer b.Shutdown()

	if got := a.DrainDeadLetter(); got != 100 {
		t.Fatalf("clean drain = %d, want 100", got)
	}
	st := s8aReadRaw(t, dir)
	recA, ok := st.LastDrain[a.ownerID]
	if !ok || recA.Tokens != 100 || recA.Tasks != 2 || recA.Seq == 0 {
		t.Fatalf("last_drain[A] = %+v ok=%v, want {seq>0,100,2}", recA, ok)
	}
	// Zero drain still writes and records {seq,0,0} for B,
	// preserving A's entry verbatim.
	if got := b.DrainDeadLetter(); got != 0 {
		t.Fatalf("zero drain = %d, want 0", got)
	}
	st = s8aReadRaw(t, dir)
	if rec, ok := st.LastDrain[b.ownerID]; !ok || rec.Tokens != 0 || rec.Tasks != 0 {
		t.Fatalf("last_drain[B] = %+v ok=%v, want {seq,0,0}", rec, ok)
	}
	if st.LastDrain[a.ownerID] != recA {
		t.Fatalf("last_drain[A] changed by B drain: %+v -> %+v", recA, st.LastDrain[a.ownerID])
	}

	// Ambiguous: seed increments via ledgerAdd op from B, then
	// A's drain lands with dir-fsync error.
	b.mu.Lock()
	b.deadLetterTokens += 40
	b.deadLetterTasks++
	b.queueOpLocked(persistOp{kind: opLedgerAdd, tokens: 40, taskDelta: 1})
	_ = b.attemptPersistLocked()
	b.mu.Unlock()

	realSync := subagentSyncDir
	subagentSyncDir = func(string) error { return errors.New("injected dir fsync failure") }
	got := a.DrainDeadLetter()
	subagentSyncDir = realSync
	if got != 0 {
		t.Fatalf("ambiguous drain = %d, want 0 (sole exception to landed=success)", got)
	}
	st = s8aReadRaw(t, dir)
	if st.DeadLetterTokens != 0 {
		t.Fatalf("disk ledger after ambiguous drain = %d, want 0 (write landed)", st.DeadLetterTokens)
	}
	if rec := st.LastDrain[a.ownerID]; rec.Tokens != 40 {
		t.Fatalf("last_drain[A] after ambiguous = %+v, want tokens 40 recorded", rec)
	}
	// Unrelated op must not claim it; increment since landing
	// stays for a further drain.
	s8aSpawnWait(t, b, "unrelated after ambiguous")
	b.mu.Lock()
	b.queueOpLocked(persistOp{kind: opLedgerAdd, tokens: 5, taskDelta: 0})
	_ = b.attemptPersistLocked()
	b.mu.Unlock()
	if got := a.DrainDeadLetter(); got != 40 {
		t.Fatalf("recovery drain = %d, want recorded 40 exactly once", got)
	}
	if got := a.DrainDeadLetter(); got != 5 {
		t.Fatalf("further drain = %d, want increment 5 only", got)
	}
	if got := a.DrainDeadLetter(); got != 0 {
		t.Fatalf("final drain = %d, want 0", got)
	}
}

// §5 save-failure queue heal + second-persist no-op: persist
// fails pre-rename, next trigger heals → queued ops land once;
// a further flush with nothing pending writes nothing
// (byte-identical).
func TestLocksS8aSaveFailureQueueHealOnce(t *testing.T) {
	dir := t.TempDir()
	m := NewManagerWithExecutorAndStore(4, s8aExec(33), dir)
	defer m.Shutdown()
	subagentWriteHook = func() error { return errors.New("injected pre-rename failure") }
	id := s8aSpawnWait(t, m, "queued finish")
	subagentWriteHook = nil
	if _, err := os.Stat(filepath.Join(dir, subagentStateFileName)); !os.IsNotExist(err) {
		t.Fatalf("state file exists after failed persists (err=%v), want absent", err)
	}
	// Next trigger heals: mark fetched flushes the queue first
	// (ops land in order), then its own op.
	if !m.MarkFetched(id) {
		t.Fatal("MarkFetched = false, want true")
	}
	st := s8aReadDisk(t, dir)
	task, ok := st.task(id)
	if !ok || !task.UsageSettled || task.Tokens != 33 || !task.Fetched {
		t.Fatalf("healed disk task = %+v ok=%v, want settled 33 fetched", task, ok)
	}
	before, err := os.ReadFile(filepath.Join(dir, subagentStateFileName))
	if err != nil {
		t.Fatal(err)
	}
	m.persistSnapshot()
	after, err := os.ReadFile(filepath.Join(dir, subagentStateFileName))
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("flush with nothing pending rewrote the file, want byte-identical no-op")
	}
}

// §5 ambiguous queue op: dir-fsync error after rename = landed
// success, op leaves the queue, flag on disk, retry is a no-op.
func TestLocksS8aAmbiguousOpLandedSuccess(t *testing.T) {
	dir := t.TempDir()
	m := NewManagerWithExecutorAndStore(4, s8aExec(10), dir)
	defer m.Shutdown()
	id := s8aSpawnWait(t, m, "task")
	realSync := subagentSyncDir
	subagentSyncDir = func(string) error { return errors.New("injected dir fsync failure") }
	ok := m.MarkCharged(id)
	subagentSyncDir = realSync
	if !ok {
		t.Fatal("MarkCharged = false, want true")
	}
	m.mu.Lock()
	pending := len(m.pendingOps)
	m.mu.Unlock()
	if pending != 0 {
		t.Fatalf("pending ops after ambiguous landed = %d, want 0", pending)
	}
	st := s8aReadDisk(t, dir)
	if task, found := st.task(id); !found || !task.Charged {
		t.Fatalf("disk task = %+v found=%v, want charged", task, found)
	}
}

// §5 create→flock window: injected unlink between O_EXCL create
// and flock → creator stamps nothing under that ID, remints, and
// succeeds under a fresh ID whose lock path names its inode.
func TestLocksS8aOwnerLockWindowRemint(t *testing.T) {
	dir := t.TempDir()
	var firstPath string
	subagentOwnerLockWindowHook = func(path string) {
		if firstPath == "" {
			firstPath = path
			_ = os.Remove(path) // orphan scan unlinks just-created file
		}
	}
	m := NewManagerWithExecutorAndStore(4, s8aExec(10), dir)
	subagentOwnerLockWindowHook = nil
	defer m.Shutdown()
	if m.persistDisabled {
		t.Fatal("persistence disabled after one window unlink, want remint success")
	}
	firstID := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(firstPath), "subagent-owner-"), ".lock")
	if m.ownerID == firstID {
		t.Fatalf("owner_id = %q, the unlinked first ID; want reminted", firstID)
	}
	id := s8aSpawnWait(t, m, "stamped task")
	st := s8aReadDisk(t, dir)
	task, ok := st.task(id)
	if !ok || task.OwnerID != m.ownerID {
		t.Fatalf("disk task owner = %q ok=%v, want %q", task.OwnerID, ok, m.ownerID)
	}
	if _, err := os.Stat(m.ownerLockPath); err != nil {
		t.Fatalf("owner lock path missing: %v", err)
	}
}

// §5 stamp-without-lock: mismatch on all 3 attempts →
// persistence disabled, spawns run unstamped, nothing persisted.
func TestLocksS8aOwnerLockForcedFailDisables(t *testing.T) {
	dir := t.TempDir()
	subagentOwnerLockWindowHook = func(path string) {
		_ = os.Remove(path)
		_ = os.WriteFile(path, []byte("replacement inode"), 0o600)
	}
	m := NewManagerWithExecutorAndStore(4, s8aExec(10), dir)
	subagentOwnerLockWindowHook = nil
	defer m.Shutdown()
	if !m.persistDisabled {
		t.Fatal("persistDisabled = false after 3 window mismatches, want true")
	}
	id := s8aSpawnWait(t, m, "unstamped task")
	if res, ok := m.GetResult(id); !ok || res.Usage.Tokens != 10 {
		t.Fatalf("in-memory result = %+v ok=%v, want settled 10", res, ok)
	}
	if _, err := os.Stat(filepath.Join(dir, subagentStateFileName)); !os.IsNotExist(err) {
		t.Fatalf("state file written despite disabled persistence (err=%v)", err)
	}
}

// §5 field merge (unit): disk settled never regressed by stale
// unsettled upsert; both-settled disk unit whole; identity/owner
// disk-wins; charged/fetched OR.
func TestLocksS8aFieldMerge(t *testing.T) {
	disk := persistedTask{
		ID: "t1", Brief: "disk brief", ChatID: 7, OwnerID: "owner-a",
		Status: StatusDone, Output: "disk out", Tokens: 500,
		UsageSettled: true, Charged: true, StartedAt: time.Unix(100, 0),
		FinishedAt: time.Unix(200, 0), Duration: time.Second,
	}
	stale := persistedTask{
		ID: "t1", Brief: "stale brief", ChatID: 9, OwnerID: "owner-b",
		Status: StatusTimeout, Tokens: 0, UsageSettled: false,
		Fetched: true, StartedAt: time.Unix(300, 0),
	}
	got := mergeUpsert(disk, stale)
	if got.Brief != "disk brief" || got.ChatID != 7 || got.OwnerID != "owner-a" {
		t.Fatalf("identity/owner = %q/%d/%q, want disk wins", got.Brief, got.ChatID, got.OwnerID)
	}
	if !got.UsageSettled || got.Tokens != 500 || got.Status != StatusDone || got.Output != "disk out" {
		t.Fatalf("settled unit regressed: %+v", got)
	}
	if !got.Charged || !got.Fetched {
		t.Fatalf("charged/fetched OR failed: %+v", got)
	}
	// Both settled, differing: disk unit whole, no mixing.
	other := stale
	other.Status = StatusFailed
	other.Err = "other err"
	other.Tokens = 900
	other.UsageSettled = true
	other.FinishedAt = time.Unix(400, 0)
	got = mergeUpsert(disk, other)
	if got.Tokens != 500 || got.Err != "" || !got.FinishedAt.Equal(time.Unix(200, 0)) {
		t.Fatalf("both-settled mixed units: %+v", got)
	}
	// Mine settled, disk unsettled: my unit wins.
	unsettledDisk := disk
	unsettledDisk.UsageSettled = false
	unsettledDisk.Tokens = 0
	unsettledDisk.Status = StatusTimeout
	got = mergeUpsert(unsettledDisk, other)
	if !got.UsageSettled || got.Tokens != 900 || got.Status != StatusFailed {
		t.Fatalf("mine-settled unit lost: %+v", got)
	}
	// Neither settled: later op wins, tokens stay 0.
	neither := stale
	neither.Tokens = 123
	got = mergeUpsert(unsettledDisk, neither)
	if got.UsageSettled || got.Tokens != 0 || got.Status != StatusTimeout {
		t.Fatalf("neither-settled = %+v, want unsettled tokens 0", got)
	}
}
