package permissions

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

// Locks slice 7 (contract r58 S4, §5 S4 pairs): SetForChat /
// DeleteForChat rebase per (chat,tool) key onto fresh disk state
// under flock, so a stale instance cannot resurrect a deleted
// allow or erase a concurrent rule, and an allow whose persist
// fails not-landed never takes effect in-process.

func diskRules(t *testing.T, path string) map[string]Action {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read rules file: %v", err)
	}
	var p persistedRules
	if err := json.Unmarshal(data, &p); err != nil {
		t.Fatalf("parse rules file %q: %v", data, err)
	}
	return p.Rules
}

// Negative (§5 S4 delete-vs-set): A deletes an allow rule, stale B
// sets a deny for another tool — the allow stays deleted.
func TestRuleStoreRebaseDeleteVsSet(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "permissions.json")
	a := NewRuleStore(path)
	if err := a.SetForChat(1, "web_fetch", ActionAllow); err != nil {
		t.Fatal(err)
	}
	b := NewRuleStore(path) // stale snapshot holds the allow
	if err := a.DeleteForChat(1, "web_fetch"); err != nil {
		t.Fatal(err)
	}
	if err := b.SetForChat(1, "shell_exec", ActionDeny); err != nil {
		t.Fatal(err)
	}
	got := diskRules(t, path)
	if _, ok := got["1:web_fetch"]; ok {
		t.Fatalf("deleted allow resurrected by stale set: %v", got)
	}
	if got["1:shell_exec"] != ActionDeny {
		t.Fatalf("concurrent deny lost: %v", got)
	}
	// B's in-memory snapshot refreshed from merged state.
	if _, ok := b.LookupForChat(1, "web_fetch"); ok {
		t.Fatal("stale instance still sees deleted allow in memory")
	}
}

// Negative: concurrent sets of different keys both survive.
func TestRuleStoreRebaseSetVsSetDifferentKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "permissions.json")
	a := NewRuleStore(path)
	b := NewRuleStore(path)
	if err := a.SetForChat(1, "web_fetch", ActionAllow); err != nil {
		t.Fatal(err)
	}
	if err := b.SetForChat(2, "web_fetch", ActionDeny); err != nil {
		t.Fatal(err)
	}
	got := diskRules(t, path)
	if got["1:web_fetch"] != ActionAllow || got["2:web_fetch"] != ActionDeny {
		t.Fatalf("concurrent set lost: %v", got)
	}
}

// Innocent: same key, last op wins, no error.
func TestRuleStoreRebaseSameKeyLastWins(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "permissions.json")
	a := NewRuleStore(path)
	b := NewRuleStore(path)
	if err := a.SetForChat(1, "web_fetch", ActionAllow); err != nil {
		t.Fatal(err)
	}
	if err := b.SetForChat(1, "web_fetch", ActionDeny); err != nil {
		t.Fatal(err)
	}
	if got := diskRules(t, path); got["1:web_fetch"] != ActionDeny {
		t.Fatalf("same-key last op did not win: %v", got)
	}
}

// Negative: DeleteForChat absent locally deletes the rule another
// instance added after load, without erasing its other rules.
func TestRuleStoreRebaseDeleteAbsentLocally(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "permissions.json")
	b := NewRuleStore(path) // loads empty
	a := NewRuleStore(path)
	if err := a.SetForChat(1, "web_fetch", ActionAllow); err != nil {
		t.Fatal(err)
	}
	if err := a.SetForChat(1, "shell_exec", ActionDeny); err != nil {
		t.Fatal(err)
	}
	if err := b.DeleteForChat(1, "web_fetch"); err != nil {
		t.Fatal(err)
	}
	got := diskRules(t, path)
	if _, ok := got["1:web_fetch"]; ok {
		t.Fatalf("absent-locally delete did not delete from fresh state: %v", got)
	}
	if got["1:shell_exec"] != ActionDeny {
		t.Fatalf("absent-locally delete erased concurrent rule: %v", got)
	}
}

// Negative: delete absent everywhere is a no-op success and
// writes nothing (file byte-identical).
func TestRuleStoreRebaseDeleteAbsentEverywhereByteIdentical(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "permissions.json")
	seed := []byte("{\"version\":2,\"rules\":{\"1:web_fetch\":\"allow\"}}\n")
	if err := os.WriteFile(path, seed, 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewRuleStore(path)
	if err := s.DeleteForChat(1, "shell_exec"); err != nil {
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

// Negative: Set waits for an external flock holder, then reads
// fresh — the holder's rule survives alongside the waiter's.
func TestRuleStoreRebaseWaitsForFlockAndReadsFresh(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "permissions.json")
	s := NewRuleStore(path)
	if err := s.SetForChat(1, "seed_tool", ActionDeny); err != nil {
		t.Fatal(err)
	}
	lockPath := path + ".lock"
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
	go func() { done <- s.SetForChat(1, "waiter_tool", ActionAllow) }()
	select {
	case err := <-done:
		release()
		t.Fatalf("SetForChat completed (err %v) while another process held the flock; want it to wait", err)
	case <-time.After(250 * time.Millisecond):
	}
	holder := []byte("{\"version\":2,\"rules\":{\"1:seed_tool\":\"deny\",\"1:holder_tool\":\"allow\"}}\n")
	if err := os.WriteFile(path, holder, 0o600); err != nil {
		release()
		t.Fatal(err)
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("SetForChat after flock release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SetForChat did not complete after flock release")
	}
	got := diskRules(t, path)
	for _, k := range []string{"1:seed_tool", "1:holder_tool", "1:waiter_tool"} {
		if _, ok := got[k]; !ok {
			t.Fatalf("rule %q lost after flock wait: %v", k, got)
		}
	}
}

// Negative: corrupt file after open — next op refuses, file
// byte-identical, in-memory kept; healing + explicit retry lands.
func TestRuleStoreRebaseCorruptReloadRefuses(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "permissions.json")
	s := NewRuleStore(path)
	if err := s.SetForChat(1, "web_fetch", ActionAllow); err != nil {
		t.Fatal(err)
	}
	seed, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	corrupt := []byte("{not json")
	if err := os.WriteFile(path, corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.SetForChat(1, "shell_exec", ActionDeny); err == nil {
		t.Fatal("SetForChat on corrupt reload: want error, got nil")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(corrupt) {
		t.Fatalf("corrupt file overwritten:\n got %q\nwant %q", got, corrupt)
	}
	if a, ok := s.LookupForChat(1, "web_fetch"); !ok || a != ActionAllow {
		t.Fatalf("seed rule lost from memory on corrupt refuse: %q/%v", a, ok)
	}
	if _, ok := s.LookupForChat(1, "shell_exec"); ok {
		t.Fatal("refused op took effect in memory")
	}
	if err := os.WriteFile(path, seed, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.SetForChat(1, "shell_exec", ActionDeny); err != nil {
		t.Fatalf("explicit retry after heal: %v", err)
	}
	rules := diskRules(t, path)
	if rules["1:web_fetch"] != ActionAllow || rules["1:shell_exec"] != ActionDeny {
		t.Fatalf("retry after heal did not land exactly: %v", rules)
	}
}

// Negative (§5 S4 save-failure): an allow whose persist fails
// not-landed must not take effect in-process; explicit retry
// after heal lands it.
func TestRuleStoreRebaseSaveFailureAllowRollsBack(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "permissions.json")
	s := NewRuleStore(path)
	if err := s.SetForChat(1, "shell_exec", ActionDeny); err != nil {
		t.Fatal(err)
	}
	seed, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := s.SetForChat(1, "web_fetch", ActionAllow); err == nil {
		t.Fatal("SetForChat with unwritable target: want error, got nil")
	}
	if a, ok := s.LookupForChat(1, "web_fetch"); ok {
		t.Fatalf("unpersisted allow took effect in-process: %q", a)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, seed, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.SetForChat(1, "web_fetch", ActionAllow); err != nil {
		t.Fatalf("explicit retry after heal: %v", err)
	}
	rules := diskRules(t, path)
	if rules["1:web_fetch"] != ActionAllow || rules["1:shell_exec"] != ActionDeny {
		t.Fatalf("retry after heal did not land exactly: %v", rules)
	}
}

// Negative: lock file is created 0600 beside permissions.json
// and never deleted by ops.
func TestRuleStoreRebaseLockFileHygiene(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "permissions.json")
	s := NewRuleStore(path)
	if err := s.SetForChat(1, "web_fetch", ActionAllow); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path + ".lock")
	if err != nil {
		t.Fatalf("lock file missing after op: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("lock file mode %o, want 600", info.Mode().Perm())
	}
	if err := s.DeleteForChat(1, "web_fetch"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".lock"); err != nil {
		t.Fatalf("lock file deleted by op: %v", err)
	}
}

// Innocent: missing file — first Set creates it 0600 and the
// rule survives reopen.
func TestRuleStoreRebaseMissingFileFirstSetCreates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "permissions.json")
	s := NewRuleStore(path)
	if err := s.SetForChat(1, "web_fetch", ActionAllow); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("rules file mode %o, want 600", info.Mode().Perm())
	}
	s2 := NewRuleStore(path)
	if a, ok := s2.LookupForChat(1, "web_fetch"); !ok || a != ActionAllow {
		t.Fatalf("reopened rule: %q/%v, want allow/true", a, ok)
	}
}

// Innocent: in-memory-only store (empty path) unchanged.
func TestRuleStoreRebaseInMemoryOnlyUnchanged(t *testing.T) {
	s := NewRuleStore("")
	if err := s.SetForChat(1, "web_fetch", ActionAllow); err != nil {
		t.Fatal(err)
	}
	if a, ok := s.LookupForChat(1, "web_fetch"); !ok || a != ActionAllow {
		t.Fatalf("in-memory rule: %q/%v, want allow/true", a, ok)
	}
	if err := s.DeleteForChat(1, "web_fetch"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.LookupForChat(1, "web_fetch"); ok {
		t.Fatal("in-memory delete did not apply")
	}
}

// Guard (race): two instances on one file in one process queue
// instead of erroring or losing rules.
func TestRuleStoreRebaseConcurrentInstances(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "permissions.json")
	a := NewRuleStore(path)
	b := NewRuleStore(path)
	const n = 20
	var wg sync.WaitGroup
	errs := make(chan error, 2*n)
	for i := 0; i < n; i++ {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			errs <- a.SetForChat(1, fmt.Sprintf("tool_a_%d", i), ActionAllow)
		}(i)
		go func(i int) {
			defer wg.Done()
			errs <- b.SetForChat(1, fmt.Sprintf("tool_b_%d", i), ActionDeny)
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent set: %v", err)
		}
	}
	if got := diskRules(t, path); len(got) != 2*n {
		t.Fatalf("concurrent instances lost rules: %d on disk, want %d", len(got), 2*n)
	}
}
