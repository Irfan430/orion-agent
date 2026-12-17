// Locks slice 8b (contract r58 S7, §5 pairs): owner-lock reclaim
// lifecycle. A dead owner's running records are persisted
// failed-lost at the next Manager construction only with flock
// death proof; orphan lock files and applied_seq/last_drain
// entries are pruned; clean shutdown removes its own lock file.
// The lock file is the retry token: it is unlinked only after the
// reclaim/prune write lands. Seeded disk state + lock files stand
// in for a crashed owner; two Managers on one temp dir simulate
// daemon + CLI. Negatives fail on the 8a base for the stated
// reason (running stays running, lock files accumulate);
// innocents (live owner, missing lock, corrupt, symlink) pass
// before and after.
package subagent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const s8bDeadOwner = "deaddeaddeaddeaddeaddeaddeaddead"

type s8bDiskTask struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	Err          string `json:"err"`
	Tokens       int    `json:"tokens"`
	UsageSettled bool   `json:"usage_settled"`
	Charged      bool   `json:"charged"`
	Fetched      bool   `json:"fetched"`
	OwnerID      string `json:"owner_id"`
}

type s8bDiskState struct {
	Version          int                    `json:"version"`
	DeadLetterTokens int                    `json:"dead_letter_tokens"`
	DeadLetterTasks  int                    `json:"dead_letter_tasks"`
	Tasks            []s8bDiskTask          `json:"tasks"`
	AppliedSeq       map[string]uint64      `json:"applied_seq"`
	LastDrain        map[string]drainRecord `json:"last_drain"`
}

func s8bReadDisk(t *testing.T, dir string) s8bDiskState {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, subagentStateFileName))
	if err != nil {
		t.Fatalf("read state file: %v", err)
	}
	var st s8bDiskState
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatalf("parse state file: %v", err)
	}
	return st
}

func (st s8bDiskState) task(id string) (s8bDiskTask, bool) {
	for _, task := range st.Tasks {
		if task.ID == id {
			return task, true
		}
	}
	return s8bDiskTask{}, false
}

func s8bOwnerLockPath(dir, owner string) string {
	return filepath.Join(dir, "subagent-owner-"+owner+".lock")
}

// s8bSeedDeadOwner writes a state file holding one task of the
// given status under the dead owner, with applied_seq/last_drain
// entries, plus its (unheld = dead) owner lock file.
func s8bSeedDeadOwner(t *testing.T, dir, status string) {
	t.Helper()
	seed := `{"version":1,"dead_letter_tokens":7,"dead_letter_tasks":1,` +
		`"tasks":[{"id":"task1","brief":"b","status":"` + status + `",` +
		`"tokens":0,"usage_settled":false,"charged":false,"fetched":true,` +
		`"chat_id":0,"started_at":"2026-12-17T00:00:00Z","duration_ns":0,` +
		`"timeout_ns":60000000000,"owner_id":"` + s8bDeadOwner + `"}],` +
		`"applied_seq":{"` + s8bDeadOwner + `":5},` +
		`"last_drain":{"` + s8bDeadOwner + `":{"seq":4,"tokens":7,"tasks":1}}}`
	if err := os.WriteFile(filepath.Join(dir, subagentStateFileName), []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s8bOwnerLockPath(dir, s8bDeadOwner), nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func s8bAssertDeadPruned(t *testing.T, dir string) {
	t.Helper()
	st := s8bReadDisk(t, dir)
	if _, ok := st.AppliedSeq[s8bDeadOwner]; ok {
		t.Fatalf("applied_seq still holds dead owner: %v", st.AppliedSeq)
	}
	if _, ok := st.LastDrain[s8bDeadOwner]; ok {
		t.Fatalf("last_drain still holds dead owner: %v", st.LastDrain)
	}
	if _, err := os.Stat(s8bOwnerLockPath(dir, s8bDeadOwner)); !os.IsNotExist(err) {
		t.Fatalf("dead owner lock file still present (stat err=%v)", err)
	}
}

// §5 owner-death reclaim: A dies holding running task1, C
// construction acquires the owner lock NB -> task1 persisted
// failed-lost exactly once, entries pruned, lock file unlinked,
// and the local entry becomes a shared finished record.
func TestLocksS8bDeadOwnerReclaim(t *testing.T) {
	dir := t.TempDir()
	s8bSeedDeadOwner(t, dir, "running")
	c := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	st := s8bReadDisk(t, dir)
	task, ok := st.task("task1")
	if !ok {
		t.Fatalf("task1 missing on disk after reclaim; tasks=%+v", st.Tasks)
	}
	if task.Status != "failed" || !strings.Contains(task.Err, "lost on restart") {
		t.Fatalf("task1 = status %q err %q, want failed-lost persisted (8a leaves it running)", task.Status, task.Err)
	}
	if task.UsageSettled || task.Tokens != 0 || !task.Fetched || task.OwnerID != s8bDeadOwner {
		t.Fatalf("task1 = %+v, want unsettled/0 tokens, fetched+owner preserved", task)
	}
	if st.DeadLetterTokens != 7 || st.DeadLetterTasks != 1 {
		t.Fatalf("ledger = %d/%d, want 7/1 untouched by reclaim", st.DeadLetterTokens, st.DeadLetterTasks)
	}
	s8bAssertDeadPruned(t, dir)
	if !c.Forget("task1") {
		t.Fatal("Forget(reclaimed task1) = false, want true (shared finished record, not non-owned view)")
	}
	c.Shutdown()
	// Exactly once: a later construction changes nothing and
	// recreates no dead-owner lock file.
	d := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	defer d.Shutdown()
	if _, err := os.Stat(s8bOwnerLockPath(dir, s8bDeadOwner)); !os.IsNotExist(err) {
		t.Fatalf("dead owner lock file recreated (stat err=%v)", err)
	}
}

// §5 live-owner variant (innocent): C construction while A alive
// -> NB fails, no reclaim, no block, task1 still running, A's
// lock file untouched.
func TestLocksS8bLiveOwnerNotReclaimed(t *testing.T) {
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
	b := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	defer b.Shutdown()
	st := s8bReadDisk(t, dir)
	task, ok := st.task(id1)
	if !ok || task.Status != "running" {
		t.Fatalf("live owner's task = %+v ok=%v, want still running", task, ok)
	}
	if _, err := os.Stat(s8bOwnerLockPath(dir, task.OwnerID)); err != nil {
		t.Fatalf("live owner lock file missing: %v", err)
	}
	close(release)
	if _, err := a.Wait(context.Background(), id1); err != nil {
		t.Fatalf("Wait: %v", err)
	}
}

// §5 missing-lock variant (innocent): running record with no
// owner lock file (restored backup shape) -> no reclaim, no fresh
// lock file created at that path.
func TestLocksS8bMissingLockNoReclaim(t *testing.T) {
	dir := t.TempDir()
	s8bSeedDeadOwner(t, dir, "running")
	if err := os.Remove(s8bOwnerLockPath(dir, s8bDeadOwner)); err != nil {
		t.Fatal(err)
	}
	c := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	defer c.Shutdown()
	st := s8bReadDisk(t, dir)
	task, _ := st.task("task1")
	if task.Status != "running" {
		t.Fatalf("missing-lock task status = %q, want running (no reclaim without proof)", task.Status)
	}
	if _, err := os.Stat(s8bOwnerLockPath(dir, s8bDeadOwner)); !os.IsNotExist(err) {
		t.Fatalf("lock file created at missing path (stat err=%v); creating it would falsely prove death", err)
	}
}

// §5 reclaim persist-failure (P2-2): reclaim write fails
// pre-rename -> lock file still present, task1 still running,
// construction succeeds; disk heals, next construction reclaims.
func TestLocksS8bReclaimPersistFailureRetries(t *testing.T) {
	dir := t.TempDir()
	s8bSeedDeadOwner(t, dir, "running")
	subagentWriteHook = func() error { return errors.New("injected pre-rename failure") }
	c := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	subagentWriteHook = nil
	st := s8bReadDisk(t, dir)
	task, _ := st.task("task1")
	if task.Status != "running" {
		t.Fatalf("after failed reclaim task status = %q, want running", task.Status)
	}
	if _, err := os.Stat(s8bOwnerLockPath(dir, s8bDeadOwner)); err != nil {
		t.Fatalf("lock file unlinked after failed reclaim (retry token spent): %v", err)
	}
	c.Shutdown()
	d := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	defer d.Shutdown()
	st = s8bReadDisk(t, dir)
	task, _ = st.task("task1")
	if task.Status != "failed" {
		t.Fatalf("healed construction task status = %q, want failed (reclaim lands)", task.Status)
	}
	s8bAssertDeadPruned(t, dir)
}

// §5 ambiguous-landed reclaim -> success, lock file unlinked.
func TestLocksS8bAmbiguousReclaimUnlinks(t *testing.T) {
	dir := t.TempDir()
	s8bSeedDeadOwner(t, dir, "running")
	orig := subagentSyncDir
	subagentSyncDir = func(string) error { return errors.New("injected dir fsync failure") }
	c := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	subagentSyncDir = orig
	defer c.Shutdown()
	st := s8bReadDisk(t, dir)
	task, _ := st.task("task1")
	if task.Status != "failed" {
		t.Fatalf("ambiguous reclaim task status = %q, want failed (landed)", task.Status)
	}
	s8bAssertDeadPruned(t, dir)
}

// §5 orphan-prune: dead owner, no running records -> entries
// pruned, lock unlinked, finished task kept.
func TestLocksS8bOrphanPrune(t *testing.T) {
	dir := t.TempDir()
	s8bSeedDeadOwner(t, dir, "done")
	c := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	defer c.Shutdown()
	st := s8bReadDisk(t, dir)
	if _, ok := st.task("task1"); !ok {
		t.Fatalf("finished task1 pruned with orphan entries; tasks=%+v", st.Tasks)
	}
	s8bAssertDeadPruned(t, dir)
}

// §5 orphan-prune persist failure: lock file + entries remain;
// next construction prunes and unlinks.
func TestLocksS8bOrphanPruneFailureRetries(t *testing.T) {
	dir := t.TempDir()
	s8bSeedDeadOwner(t, dir, "done")
	subagentWriteHook = func() error { return errors.New("injected pre-rename failure") }
	c := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	subagentWriteHook = nil
	st := s8bReadDisk(t, dir)
	if _, ok := st.AppliedSeq[s8bDeadOwner]; !ok {
		t.Fatal("applied_seq pruned despite failed prune persist")
	}
	if _, err := os.Stat(s8bOwnerLockPath(dir, s8bDeadOwner)); err != nil {
		t.Fatalf("lock file unlinked after failed prune: %v", err)
	}
	c.Shutdown()
	d := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	defer d.Shutdown()
	s8bAssertDeadPruned(t, dir)
}

// §5 clean shutdown: A finishes all tasks, Shutdown -> owner lock
// file gone, applied_seq pruned.
func TestLocksS8bCleanShutdownRemovesLock(t *testing.T) {
	dir := t.TempDir()
	a := NewManagerWithExecutorAndStore(4, s8aExec(10), dir)
	id1 := s8aSpawnWait(t, a, "task1")
	st := s8bReadDisk(t, dir)
	task, _ := st.task(id1)
	owner := task.OwnerID
	if owner == "" {
		t.Fatal("spawned task has no owner stamp")
	}
	if _, err := os.Stat(s8bOwnerLockPath(dir, owner)); err != nil {
		t.Fatalf("owner lock missing before shutdown: %v", err)
	}
	a.Shutdown()
	if _, err := os.Stat(s8bOwnerLockPath(dir, owner)); !os.IsNotExist(err) {
		t.Fatalf("owner lock file remains after clean shutdown (stat err=%v); 8a accumulates it", err)
	}
	st = s8bReadDisk(t, dir)
	if _, ok := st.AppliedSeq[owner]; ok {
		t.Fatalf("applied_seq still holds shut-down owner: %v", st.AppliedSeq)
	}
	if _, ok := st.task(id1); !ok {
		t.Fatal("finished task lost at clean shutdown")
	}
}

// §5 clean-shutdown prune persist fails pre-rename -> lock file
// remains, next construction prunes it.
func TestLocksS8bCleanShutdownPruneFailureKeepsLock(t *testing.T) {
	dir := t.TempDir()
	a := NewManagerWithExecutorAndStore(4, s8aExec(10), dir)
	id1 := s8aSpawnWait(t, a, "task1")
	st := s8bReadDisk(t, dir)
	task, _ := st.task(id1)
	owner := task.OwnerID
	subagentWriteHook = func() error { return errors.New("injected pre-rename failure") }
	a.Shutdown()
	subagentWriteHook = nil
	if _, err := os.Stat(s8bOwnerLockPath(dir, owner)); err != nil {
		t.Fatalf("lock file unlinked after failed shutdown prune: %v", err)
	}
	b := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	defer b.Shutdown()
	if _, err := os.Stat(s8bOwnerLockPath(dir, owner)); !os.IsNotExist(err) {
		t.Fatalf("next construction did not prune kept lock file (stat err=%v)", err)
	}
	st = s8bReadDisk(t, dir)
	if _, ok := st.AppliedSeq[owner]; ok {
		t.Fatalf("applied_seq still holds pruned owner: %v", st.AppliedSeq)
	}
}

// §5 shutdown with a running record of this owner still on disk
// -> lock file remains; next construction reclaims. Seeded
// white-box: the record is stamped with A's owner id but A holds
// no local entry for it (abandoned-executor shape without the
// 10s ShutdownTimeout wait).
func TestLocksS8bShutdownWithRunningKeepsLock(t *testing.T) {
	dir := t.TempDir()
	a := NewManagerWithExecutorAndStore(4, s8aExec(10), dir)
	seed := `{"version":1,"dead_letter_tokens":0,"dead_letter_tasks":0,` +
		`"tasks":[{"id":"task1","brief":"b","status":"running","tokens":0,` +
		`"usage_settled":false,"charged":false,"chat_id":0,` +
		`"started_at":"2026-12-17T00:00:00Z","duration_ns":0,` +
		`"timeout_ns":60000000000,"owner_id":"` + a.ownerID + `"}],` +
		`"applied_seq":{"` + a.ownerID + `":1}}`
	if err := os.WriteFile(filepath.Join(dir, subagentStateFileName), []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}
	a.Shutdown()
	if _, err := os.Stat(a.ownerLockPath); err != nil {
		t.Fatalf("lock file removed while own running record remains: %v", err)
	}
	b := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	defer b.Shutdown()
	st := s8bReadDisk(t, dir)
	task, _ := st.task("task1")
	if task.Status != "failed" {
		t.Fatalf("next construction task status = %q, want failed (reclaimed)", task.Status)
	}
	if _, err := os.Stat(a.ownerLockPath); !os.IsNotExist(err) {
		t.Fatalf("reclaimed owner lock file remains (stat err=%v)", err)
	}
}

// Guard (innocent): corrupt state + dead lock file -> construction
// succeeds, lock file kept, state byte-identical.
func TestLocksS8bCorruptStateKeepsLock(t *testing.T) {
	dir := t.TempDir()
	corrupt := []byte("{not json")
	if err := os.WriteFile(filepath.Join(dir, subagentStateFileName), corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s8bOwnerLockPath(dir, s8bDeadOwner), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	defer c.Shutdown()
	if _, err := os.Stat(s8bOwnerLockPath(dir, s8bDeadOwner)); err != nil {
		t.Fatalf("lock file unlinked against corrupt state: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, subagentStateFileName))
	if err != nil || string(data) != string(corrupt) {
		t.Fatalf("corrupt state changed: %q err=%v", data, err)
	}
}

// Guard (innocent): a symlinked candidate lock path is never
// followed or unlinked.
func TestLocksS8bSymlinkCandidateUntouched(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := s8bOwnerLockPath(dir, s8bDeadOwner)
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	c := NewManagerWithExecutorAndStore(4, s8aExec(1), dir)
	defer c.Shutdown()
	if _, err := os.Lstat(link); err != nil {
		t.Fatalf("symlink candidate removed: %v", err)
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != "keep" {
		t.Fatalf("symlink target changed: %q err=%v", data, err)
	}
}
