package budget

// Locks slice 6 (contract r58 S2): operation-rebase under flock.
// Two Budget instances on one file stand in for daemon + CLI; the
// external-flock test uses a raw flock (other-process shape).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/irfan/orion/internal/model"
)

var (
	rebaseNow      = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	rebaseToday    = "2026-12-17"
	rebaseTomorrow = "2026-12-18"
	rebaseYday     = "2026-12-16"
)

func rebaseBudget(t *testing.T, path string, limit int) *Budget {
	t.Helper()
	b := NewWithClock(limit, func() time.Time { return rebaseNow })
	if _, err := b.SetFile(path); err != nil {
		t.Fatalf("SetFile: %v", err)
	}
	return b
}

func writeBudgetDay(t *testing.T, path, day string, chats map[string]budgetFileChat) {
	t.Helper()
	data, err := json.Marshal(budgetFile{Version: 1, Day: day, Chats: chats})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func readBudgetDay(t *testing.T, path string) budgetFile {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read budget file: %v", err)
	}
	var f budgetFile
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatalf("parse budget file: %v", err)
	}
	return f
}

// breakDisk replaces budget.json with a directory: rename onto it
// fails pre-rename (not landed). healDisk removes it.
func breakDisk(t *testing.T, path string) {
	t.Helper()
	_ = os.Remove(path)
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
}
func healDisk(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

func TestRebaseDeltaSumStaleInstance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	a := rebaseBudget(t, path, 0)
	b := rebaseBudget(t, path, 0) // stale snapshot
	if err := a.Record(1, 100); err != nil {
		t.Fatal(err)
	}
	if err := b.Record(1, 50); err != nil {
		t.Fatal(err)
	}
	f := readBudgetDay(t, path)
	if f.Day != rebaseToday || f.Chats["1"].Used != 150 {
		t.Errorf("file = day %s used %d, want %s/150 (delta sum, not snapshot/max)", f.Day, f.Chats["1"].Used, rebaseToday)
	}
	if got := b.Usage(1); got != 150 {
		t.Errorf("b.Usage = %d, want 150 (refreshed from merged state)", got)
	}
}

func TestRebaseAlertedORBothOrders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	a := rebaseBudget(t, path, 0)
	b := rebaseBudget(t, path, 0)
	if err := a.Record(1, 100); err != nil {
		t.Fatal(err)
	}
	if err := a.MarkAlerted(1); err != nil {
		t.Fatal(err)
	}
	// Stale b records: must not clear alerted, must add delta.
	if err := b.Record(1, 10); err != nil {
		t.Fatal(err)
	}
	f := readBudgetDay(t, path)
	if !f.Chats["1"].AlertedToday || f.Chats["1"].Used != 110 {
		t.Errorf("file alerted=%v used=%d, want true/110", f.Chats["1"].AlertedToday, f.Chats["1"].Used)
	}
}

func TestRebaseMarkAlertedStalePreservesCounters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	a := rebaseBudget(t, path, 0)
	b := rebaseBudget(t, path, 0)
	if err := a.Record(1, 100); err != nil {
		t.Fatal(err)
	}
	if err := b.MarkAlerted(1); err != nil {
		t.Fatal(err)
	}
	f := readBudgetDay(t, path)
	if !f.Chats["1"].AlertedToday || f.Chats["1"].Used != 100 {
		t.Errorf("file alerted=%v used=%d, want true/100 (stale MarkAlerted must not erase Record)", f.Chats["1"].AlertedToday, f.Chats["1"].Used)
	}
	if err := a.Record(1, 5); err != nil {
		t.Fatal(err)
	}
	f = readBudgetDay(t, path)
	if !f.Chats["1"].AlertedToday || f.Chats["1"].Used != 105 {
		t.Errorf("after a.Record alerted=%v used=%d, want true/105", f.Chats["1"].AlertedToday, f.Chats["1"].Used)
	}
}

func TestRebaseYesterdayDiskDiscarded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	writeBudgetDay(t, path, rebaseYday, map[string]budgetFileChat{"1": {Used: 900, AlertedToday: true}})
	b := rebaseBudget(t, path, 0)
	if err := b.Record(1, 10); err != nil {
		t.Fatal(err)
	}
	f := readBudgetDay(t, path)
	if f.Day != rebaseToday || f.Chats["1"].Used != 10 || f.Chats["1"].AlertedToday {
		t.Errorf("file = %+v, want today/10/not alerted", f)
	}
}

func TestRebaseFutureDiskKeptAndMerged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	writeBudgetDay(t, path, rebaseTomorrow, map[string]budgetFileChat{"1": {Used: 100, Prompt: 80, AlertedToday: true}})
	b := rebaseBudget(t, path, 0)
	if err := b.Record(1, 50); err != nil {
		t.Fatal(err)
	}
	f := readBudgetDay(t, path)
	if f.Day != rebaseTomorrow || f.Chats["1"].Used != 150 || !f.Chats["1"].AlertedToday {
		t.Errorf("file day=%s used=%d alerted=%v, want %s/150/true (future day never discarded)", f.Day, f.Chats["1"].Used, f.Chats["1"].AlertedToday, rebaseTomorrow)
	}
	if got := b.Usage(1); got != 150 {
		t.Errorf("Usage = %d, want 150", got)
	}
}

func TestRebaseFutureReadersAdopt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	writeBudgetDay(t, path, rebaseTomorrow, map[string]budgetFileChat{"1": {Used: 100, Prompt: 80, CacheHit: 30, AlertedToday: true}})
	b := rebaseBudget(t, path, 120)
	b.SetAlertThreshold(50)
	if got := b.Usage(1); got != 100 {
		t.Errorf("Usage = %d, want 100 (future entry unreset)", got)
	}
	if du := b.DayUsage(1); du.Total != 100 || du.Prompt != 80 || du.CacheHit != 30 {
		t.Errorf("DayUsage = %+v, want total100 prompt80 cache30", du)
	}
	if err := b.Check(1, 30); err == nil {
		t.Error("Check(1,30) at future 100/120 = nil, want exceeded (future spend counts)")
	}
	if got := b.Remaining(1); got != 20 {
		t.Errorf("Remaining = %d, want 20", got)
	}
	if _, _, crossed := b.CheckAlert(1); crossed {
		t.Error("CheckAlert crossed, want false (future day already alerted)")
	}
}

func TestRebaseAbsentChatUnderFutureDay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	writeBudgetDay(t, path, rebaseTomorrow, map[string]budgetFileChat{"1": {Used: 100}})
	b := rebaseBudget(t, path, 0)
	if err := b.Record(2, 10); err != nil {
		t.Fatal(err)
	}
	f := readBudgetDay(t, path)
	if f.Day != rebaseTomorrow || f.Chats["1"].Used != 100 || f.Chats["2"].Used != 10 {
		t.Errorf("file = %+v, want future day with chat1=100 chat2=10", f)
	}
}

func TestRebaseMarkAlertedFuturePremarks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	writeBudgetDay(t, path, rebaseTomorrow, map[string]budgetFileChat{"1": {Used: 100}})
	b := rebaseBudget(t, path, 0)
	if err := b.MarkAlerted(1); err != nil {
		t.Fatal(err)
	}
	f := readBudgetDay(t, path)
	if f.Day != rebaseTomorrow || !f.Chats["1"].AlertedToday || f.Chats["1"].Used != 100 {
		t.Errorf("file = %+v, want future day alerted used100", f)
	}
}

func TestRebaseResetAtAdoptedFutureDay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	writeBudgetDay(t, path, rebaseTomorrow, map[string]budgetFileChat{"1": {Used: 100}})
	b := rebaseBudget(t, path, 0)
	want := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	if got := b.ResetAt(); !got.Equal(want) {
		t.Errorf("ResetAt = %v, want %v (adopted F+1)", got, want)
	}
}

func TestRebaseCacheHitResetsOnRollover(t *testing.T) {
	now := rebaseNow
	b := NewWithClock(0, func() time.Time { return now })
	u := model.Usage{PromptTokens: 100, CompletionTokens: 10, TotalTokens: 110, PromptCacheHitTokens: 40, CacheReported: true}
	if err := b.RecordUsage(1, u, 0); err != nil {
		t.Fatal(err)
	}
	if got := b.DayUsage(1).CacheHit; got != 40 {
		t.Fatalf("CacheHit same day = %d, want 40", got)
	}
	now = now.Add(24 * time.Hour)
	if du := b.DayUsage(1); du.Total != 0 || du.CacheHit != 0 {
		t.Errorf("DayUsage next day = %+v, want zero incl CacheHit", du)
	}
}

func TestRebasePendingRetrySaveHealsExactlyOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	b := rebaseBudget(t, path, 0)
	breakDisk(t, path)
	if err := b.Record(1, 100); err != nil {
		t.Fatalf("Record with failing disk = %v, want nil (keeps counting)", err)
	}
	if got := b.Usage(1); got != 100 {
		t.Errorf("Usage = %d, want 100 (in-memory keeps counting)", got)
	}
	healDisk(t, path)
	if err := b.Save(); err != nil {
		t.Fatalf("Save after heal = %v, want nil", err)
	}
	if f := readBudgetDay(t, path); f.Chats["1"].Used != 100 {
		t.Errorf("file used = %d, want 100 exactly once", f.Chats["1"].Used)
	}
	before, _ := os.ReadFile(path)
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Error("clean Save rewrote file, want no-op byte-identical")
	}
}

func TestRebasePendingSaveStillFailing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	b := rebaseBudget(t, path, 0)
	breakDisk(t, path)
	_ = b.Record(1, 100)
	if err := b.Save(); err == nil {
		t.Error("Save with disk still failing = nil, want error")
	}
	if fi, err := os.Stat(path); err != nil || !fi.IsDir() {
		t.Errorf("on-disk state touched: stat err=%v", err)
	}
}

func TestRebasePendingAcrossMidnightDropped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	now := time.Date(2026, 12, 17, 23, 59, 0, 0, time.UTC)
	b := NewWithClock(0, func() time.Time { return now })
	if _, err := b.SetFile(path); err != nil {
		t.Fatal(err)
	}
	breakDisk(t, path)
	_ = b.Record(1, 100)
	now = time.Date(2026, 12, 18, 0, 1, 0, 0, time.UTC)
	healDisk(t, path)
	if err := b.Save(); err != nil {
		t.Fatalf("Save after midnight with expired pending = %v, want nil no-op", err)
	}
	if got := b.Usage(1); got != 0 {
		t.Errorf("Usage new day = %d, want 0 (expired delta never counted)", got)
	}
	if data, err := os.ReadFile(path); err == nil {
		var f budgetFile
		if json.Unmarshal(data, &f) == nil && (f.Day == rebaseToday || f.Chats["1"].Used != 0) {
			t.Errorf("file = %+v, want no resurrection of %s spend", f, rebaseToday)
		}
	}
}

func TestRebasePendingAlertAcrossMidnightDropped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	now := time.Date(2026, 12, 17, 23, 59, 0, 0, time.UTC)
	b := NewWithClock(0, func() time.Time { return now })
	b.SetAlertThreshold(50)
	if _, err := b.SetFile(path); err != nil {
		t.Fatal(err)
	}
	breakDisk(t, path)
	if err := b.MarkAlerted(1); err == nil {
		t.Error("MarkAlerted with failing disk = nil, want error")
	}
	now = time.Date(2026, 12, 18, 0, 1, 0, 0, time.UTC)
	healDisk(t, path)
	if err := b.Save(); err != nil {
		t.Fatalf("Save = %v, want nil", err)
	}
	if err := b.Record(1, 60); err != nil {
		t.Fatal(err)
	}
	if _, _, crossed := b.CheckAlert(1); !crossed {
		t.Error("CheckAlert new day not crossed, want crossed (stale alert must not pre-mark new day)")
	}
}

func TestRebaseCorruptReloadRefuses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	b := rebaseBudget(t, path, 0)
	if err := b.Record(1, 10); err != nil {
		t.Fatal(err)
	}
	corrupt := []byte("{not json")
	if err := os.WriteFile(path, corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	_ = b.Record(1, 5)
	if data, _ := os.ReadFile(path); string(data) != string(corrupt) {
		t.Errorf("corrupt file overwritten: %q", data)
	}
	if err := b.MarkAlerted(1); err == nil {
		t.Error("MarkAlerted on corrupt reload = nil, want error")
	}
	if data, _ := os.ReadFile(path); string(data) != string(corrupt) {
		t.Errorf("corrupt file overwritten by MarkAlerted: %q", data)
	}
}

func TestRebaseExternalFlockWaitsAndReadsFresh(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	b := rebaseBudget(t, path, 0)
	lockF, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer lockF.Close()
	if err := syscall.Flock(int(lockF.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- b.Record(1, 30) }()
	select {
	case err := <-done:
		t.Fatalf("Record completed while external flock held (err=%v), want wait", err)
	case <-time.After(150 * time.Millisecond):
	}
	// Holder (other process shape) writes fresh state, then releases.
	writeBudgetDay(t, path, rebaseToday, map[string]budgetFileChat{"1": {Used: 70}})
	if err := syscall.Flock(int(lockF.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Record after release = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Record did not complete after flock release")
	}
	if f := readBudgetDay(t, path); f.Chats["1"].Used != 100 {
		t.Errorf("file used = %d, want 100 (holder 70 + delta 30)", f.Chats["1"].Used)
	}
}

func TestRebaseConcurrentInstancesSum(t *testing.T) {
	path := filepath.Join(t.TempDir(), "budget.json")
	a := rebaseBudget(t, path, 0)
	b := rebaseBudget(t, path, 0)
	var wg sync.WaitGroup
	for _, inst := range []*Budget{a, b} {
		wg.Add(1)
		go func(inst *Budget) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				_ = inst.Record(1, 1)
			}
		}(inst)
	}
	wg.Wait()
	if f := readBudgetDay(t, path); f.Chats["1"].Used != 40 {
		t.Errorf("file used = %d, want 40", f.Chats["1"].Used)
	}
}

func TestRebaseInnocents(t *testing.T) {
	// Unlimited records and persists; missing file created; lock
	// file 0600 and never deleted by clean Save.
	path := filepath.Join(t.TempDir(), "budget.json")
	b := rebaseBudget(t, path, 0)
	if err := b.Record(1, 1000000); err != nil {
		t.Fatalf("unlimited Record = %v", err)
	}
	if f := readBudgetDay(t, path); f.Chats["1"].Used != 1000000 {
		t.Errorf("file used = %d, want 1000000", f.Chats["1"].Used)
	}
	fi, err := os.Stat(path + ".lock")
	if err != nil {
		t.Fatalf("lock file missing: %v", err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("lock mode = %o, want 600", fi.Mode().Perm())
	}
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".lock"); err != nil {
		t.Errorf("lock file deleted by Save: %v", err)
	}
	// In-memory only unchanged.
	m := New(100)
	if err := m.Record(1, 50); err != nil || m.Usage(1) != 50 || m.Save() != nil {
		t.Errorf("in-memory budget broken: usage=%d", m.Usage(1))
	}
}
