package memory

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/irfan/orion/internal/model"
)

// Locks slice 5 (contract r58 S1 + §5 S1 pairs): FileStore mutators
// rebase their delta onto fresh disk state under the shared flock,
// so daemon + CLI processes cannot lose each other's facts/messages
// or resurrect deletes. Two instances on one dir simulate two
// processes; the external holder is a raw flock on a separate
// open-file-description (filelock_test.go precedent).

func diskFacts(t *testing.T, dir string) map[string]Fact {
	t.Helper()
	s := mustStore(t, dir)
	facts, err := s.ListFacts()
	if err != nil {
		t.Fatalf("ListFacts: %v", err)
	}
	out := make(map[string]Fact, len(facts))
	for _, f := range facts {
		out[f.Key] = f
	}
	return out
}

func diskMessages(t *testing.T, dir string) []model.Message {
	t.Helper()
	s := mustStore(t, dir)
	msgs, err := s.RecentMessages(0)
	if err != nil {
		t.Fatalf("RecentMessages: %v", err)
	}
	return msgs
}

// Negative: A deletes k, stale B sets j -> k stays gone, j present.
func TestFileStoreRebaseDeleteVsSet(t *testing.T) {
	dir := t.TempDir()
	seed := mustStore(t, dir)
	if err := seed.AddFact("k", "v"); err != nil {
		t.Fatal(err)
	}
	a := mustStore(t, dir)
	b := mustStore(t, dir) // stale snapshot still holds k
	if err := a.DeleteFact("k"); err != nil {
		t.Fatal(err)
	}
	if err := b.AddFact("j", "w"); err != nil {
		t.Fatal(err)
	}
	got := diskFacts(t, dir)
	if _, ok := got["k"]; ok {
		t.Fatalf("deleted fact k resurrected by stale instance: %v", got)
	}
	if got["j"].Value != "w" {
		t.Fatalf("fact j missing on disk: %v", got)
	}
}

// Innocent: same key set by both, last op wins, no error.
func TestFileStoreRebaseSameKeyLastWins(t *testing.T) {
	dir := t.TempDir()
	a := mustStore(t, dir)
	b := mustStore(t, dir)
	if err := a.AddFact("k", "a"); err != nil {
		t.Fatal(err)
	}
	if err := b.AddFact("k", "b"); err != nil {
		t.Fatal(err)
	}
	if got := diskFacts(t, dir); got["k"].Value != "b" {
		t.Fatalf("same-key last op should win: %v", got)
	}
}

// Negative: AddFact preserves the disk CreatedAt of a fact added
// after this instance loaded.
func TestFileStoreRebaseAddFactPreservesDiskCreatedAt(t *testing.T) {
	dir := t.TempDir()
	b := mustStore(t, dir)
	a := mustStore(t, dir)
	if err := a.AddFact("k", "a"); err != nil {
		t.Fatal(err)
	}
	created := diskFacts(t, dir)["k"].CreatedAt
	time.Sleep(2 * time.Millisecond)
	if err := b.AddFact("k", "b"); err != nil {
		t.Fatal(err)
	}
	got := diskFacts(t, dir)["k"]
	if got.Value != "b" || !got.CreatedAt.Equal(created) {
		t.Fatalf("want value b with disk CreatedAt %v, got %+v", created, got)
	}
}

// Negative: concurrent AddMessage appends both survive, in op order.
func TestFileStoreRebaseConcurrentAddMessage(t *testing.T) {
	dir := t.TempDir()
	a := mustStore(t, dir)
	b := mustStore(t, dir)
	if err := a.AddMessage(model.Message{Role: "user", Content: "m1"}); err != nil {
		t.Fatal(err)
	}
	if err := b.AddMessage(model.Message{Role: "user", Content: "m2"}); err != nil {
		t.Fatal(err)
	}
	msgs := diskMessages(t, dir)
	if len(msgs) != 2 || msgs[0].Content != "m1" || msgs[1].Content != "m2" {
		t.Fatalf("concurrent appends lost: %v", msgs)
	}
}

// Negative: DeleteFact for a key absent locally but present on disk
// (added after load) still deletes it.
func TestFileStoreRebaseDeleteFactAbsentLocally(t *testing.T) {
	dir := t.TempDir()
	b := mustStore(t, dir)
	a := mustStore(t, dir)
	if err := a.AddFact("k", "v"); err != nil {
		t.Fatal(err)
	}
	if err := b.DeleteFact("k"); err != nil {
		t.Fatal(err)
	}
	if _, ok := diskFacts(t, dir)["k"]; ok {
		t.Fatal("absent-locally DeleteFact left concurrently added k alive")
	}
}

// Innocent: delete absent everywhere is success, file byte-identical.
func TestFileStoreRebaseDeleteAbsentEverywhereByteIdentical(t *testing.T) {
	dir := t.TempDir()
	seed := []byte("{ \"version\": 0, \"facts\": [{\"key\":\"k\",\"value\":\"v\",\"created_at\":\"2026-01-01T00:00:00Z\",\"updated_at\":\"2026-01-01T00:00:00Z\"}], \"messages\": [] }\n")
	path := filepath.Join(dir, memoryFileName)
	if err := os.WriteFile(path, seed, 0o600); err != nil {
		t.Fatal(err)
	}
	s := mustStore(t, dir)
	if err := s.DeleteFact("nope"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(seed) {
		t.Fatalf("absent-everywhere delete rewrote file:\n got %q\nwant %q", got, seed)
	}
}

// Negative: facts/messages halves rebase independently — a stale
// fact op must not drop a concurrent message.
func TestFileStoreRebaseHalvesIndependent(t *testing.T) {
	dir := t.TempDir()
	b := mustStore(t, dir)
	a := mustStore(t, dir)
	if err := a.AddMessage(model.Message{Role: "user", Content: "hi"}); err != nil {
		t.Fatal(err)
	}
	if err := b.AddFact("k", "v"); err != nil {
		t.Fatal(err)
	}
	if msgs := diskMessages(t, dir); len(msgs) != 1 || msgs[0].Content != "hi" {
		t.Fatalf("fact op dropped concurrent message: %v", msgs)
	}
	if diskFacts(t, dir)["k"].Value != "v" {
		t.Fatal("fact missing on disk")
	}
}

// Negative (D3(i)): ReplaceMessages applies to fresh disk state
// as-is — messages replaced, concurrent fact preserved.
func TestFileStoreRebaseReplacePreservesConcurrentFact(t *testing.T) {
	dir := t.TempDir()
	b := mustStore(t, dir)
	a := mustStore(t, dir)
	if err := a.AddFact("k", "v"); err != nil {
		t.Fatal(err)
	}
	if err := a.AddMessage(model.Message{Role: "user", Content: "old"}); err != nil {
		t.Fatal(err)
	}
	if err := b.ReplaceMessages([]model.Message{{Role: "system", Content: "summary"}}); err != nil {
		t.Fatal(err)
	}
	if diskFacts(t, dir)["k"].Value != "v" {
		t.Fatal("ReplaceMessages dropped concurrent fact")
	}
	msgs := diskMessages(t, dir)
	if len(msgs) != 1 || msgs[0].Content != "summary" {
		t.Fatalf("ReplaceMessages not applied as-is: %v", msgs)
	}
	// ClearMessages likewise preserves facts.
	if err := b.ClearMessages(); err != nil {
		t.Fatal(err)
	}
	if diskFacts(t, dir)["k"].Value != "v" || len(diskMessages(t, dir)) != 0 {
		t.Fatal("ClearMessages dropped fact or left messages")
	}
}

// Negative: AddFact waits for an external flock holder, then reads
// fresh — the holder's fact survives alongside the waiter's.
func TestFileStoreRebaseWaitsForFlockAndReadsFresh(t *testing.T) {
	dir := t.TempDir()
	s := mustStore(t, dir)
	if err := s.AddFact("seed", "1"); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(dir, memoryFileName+".lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		t.Fatal(err)
	}
	release := func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}
	done := make(chan error, 1)
	go func() { done <- s.AddFact("waiter", "2") }()
	select {
	case err := <-done:
		release()
		t.Fatalf("AddFact completed (err %v) while another process held the flock; want it to wait", err)
	case <-time.After(250 * time.Millisecond):
	}
	// Holder lands its own fact before releasing.
	holder := []byte("{\"version\":1,\"facts\":[{\"key\":\"holder\",\"value\":\"3\",\"created_at\":\"2026-01-01T00:00:00Z\",\"updated_at\":\"2026-01-01T00:00:00Z\"},{\"key\":\"seed\",\"value\":\"1\",\"created_at\":\"2026-01-01T00:00:00Z\",\"updated_at\":\"2026-01-01T00:00:00Z\"}],\"messages\":[]}\n")
	if err := os.WriteFile(filepath.Join(dir, memoryFileName), holder, 0o600); err != nil {
		release()
		t.Fatal(err)
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("AddFact after flock release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("AddFact did not complete after flock release")
	}
	got := diskFacts(t, dir)
	for _, k := range []string{"seed", "holder", "waiter"} {
		if _, ok := got[k]; !ok {
			t.Fatalf("fact %q lost after flock wait: %v", k, got)
		}
	}
}

// Negative: corrupt file after open — next op refuses, file
// byte-identical, in-memory rolled back (new fact absent, seed
// kept). Healing the file lets Save land the pending delta.
func TestFileStoreRebaseCorruptReloadRefuses(t *testing.T) {
	dir := t.TempDir()
	s := mustStore(t, dir)
	if err := s.AddFact("seed", "1"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, memoryFileName)
	corrupt := []byte("{not json")
	if err := os.WriteFile(path, corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.AddFact("new", "2"); err == nil {
		t.Fatal("AddFact on corrupt reload: want error, got nil")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(corrupt) {
		t.Fatalf("corrupt file overwritten:\n got %q\nwant %q", got, corrupt)
	}
	if _, ok, err := s.GetFact("new"); err != nil || ok {
		t.Fatalf("failed op not rolled back in memory: ok=%v err=%v", ok, err)
	}
	if _, ok, err := s.GetFact("seed"); err != nil || !ok {
		t.Fatalf("seed lost from memory on corrupt refuse: ok=%v err=%v", ok, err)
	}
	// Operator heals the file; Save retries only the pending delta.
	healed := []byte("{\"version\":1,\"facts\":[{\"key\":\"seed\",\"value\":\"1\",\"created_at\":\"2026-01-01T00:00:00Z\",\"updated_at\":\"2026-01-01T00:00:00Z\"}],\"messages\":[]}\n")
	if err := os.WriteFile(path, healed, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); err != nil {
		t.Fatalf("Save after heal: %v", err)
	}
	facts := diskFacts(t, dir)
	if facts["seed"].Value != "1" || facts["new"].Value != "2" {
		t.Fatalf("pending delta not landed exactly: %v", facts)
	}
}

// Negative: pre-rename failure (memory.json replaced by a
// directory) — error, memory rolled back, op pending; heal + Save
// lands the delta exactly once.
func TestFileStoreRebasePreRenameFailureRollsBackPending(t *testing.T) {
	dir := t.TempDir()
	s := mustStore(t, dir)
	if err := s.AddFact("seed", "1"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, memoryFileName)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := s.AddFact("new", "2"); err == nil {
		t.Fatal("AddFact with unwritable target: want error, got nil")
	}
	if _, ok, err := s.GetFact("new"); err != nil || ok {
		t.Fatalf("failed op not rolled back in memory: ok=%v err=%v", ok, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); err != nil {
		t.Fatalf("Save after heal: %v", err)
	}
	if diskFacts(t, dir)["new"].Value != "2" {
		t.Fatal("pending delta not landed after heal")
	}
	if _, ok, err := s.GetFact("new"); err != nil || !ok {
		t.Fatalf("landed pending op not in memory: ok=%v err=%v", ok, err)
	}
}

// Negative: lock file is created 0600 beside memory.json and never
// deleted by ops or Close.
func TestFileStoreRebaseLockFileHygiene(t *testing.T) {
	dir := t.TempDir()
	s := mustStore(t, dir)
	if err := s.AddFact("k", "v"); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(dir, memoryFileName+".lock")
	info, err := os.Stat(lockPath)
	if err != nil {
		t.Fatalf("lock file missing after op: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("lock file mode %o, want 600", info.Mode().Perm())
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lockPath); err != nil {
		t.Fatalf("lock file deleted by Close: %v", err)
	}
}
