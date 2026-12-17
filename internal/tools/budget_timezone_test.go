package tools

// Per-chat isolation S3 (F-08): cron advance + watcher day follow
// the budget location.

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestNextBudgetRunLocation(t *testing.T) {
	sgt, err := time.LoadLocation("Asia/Singapore")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 17, 23, 30, 0, 0, sgt)
	nextCron := now.Add(time.Minute)
	want := time.Date(2026, 12, 18, 0, 0, 0, 0, sgt)
	if got := nextBudgetRun(nextCron, now, sgt); !got.Equal(want) {
		t.Errorf("nextBudgetRun SGT = %s, want SGT midnight %s", got, want)
	}
	// Nil location is legacy UTC.
	nowUTC := time.Date(2026, 12, 17, 23, 30, 0, 0, time.UTC)
	wantUTC := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	if got := nextBudgetRun(nowUTC.Add(time.Minute), nowUTC, nil); !got.Equal(wantUTC) {
		t.Errorf("nextBudgetRun nil loc = %s, want UTC midnight %s", got, wantUTC)
	}
	// Daily job keeps its next-day slot past the reset.
	daily := time.Date(2026, 12, 18, 9, 0, 0, 0, sgt)
	if got := nextBudgetRun(daily, now, sgt); !got.Equal(daily) {
		t.Errorf("nextBudgetRun daily = %s, want slot %s", got, daily)
	}
}

func TestBudgetExceededResultLabel(t *testing.T) {
	sgt, err := time.LoadLocation("Asia/Singapore")
	if err != nil {
		t.Fatal(err)
	}
	next := time.Date(2026, 12, 18, 0, 0, 0, 0, sgt)
	got := budgetExceededResult(next, sgt)
	want := CronBudgetExceededResult + ": daily token budget reached; next run 2026-12-18T00:00:00+08:00 (Asia/Singapore)"
	if got != want {
		t.Errorf("SGT label = %q, want %q", got, want)
	}
	nextUTC := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	got = budgetExceededResult(nextUTC, nil)
	want = CronBudgetExceededResult + ": daily token budget reached; next run 2026-12-18T00:00:00Z (UTC)"
	if got != want {
		t.Errorf("UTC label = %q, want legacy %q", got, want)
	}
	if !strings.HasPrefix(got, CronBudgetExceededResult) {
		t.Error("label must keep CronBudgetExceededResult prefix (dedup HasPrefix)")
	}
}

func TestCronSchedulerBudgetLocation(t *testing.T) {
	sgt, err := time.LoadLocation("Asia/Singapore")
	if err != nil {
		t.Fatal(err)
	}
	s := NewCronScheduler(nil)
	if got := s.budgetLocation(); got != time.UTC {
		t.Errorf("unset budgetLocation = %v, want UTC", got)
	}
	s.SetBudgetLocation(sgt)
	if got := s.budgetLocation().String(); got != "Asia/Singapore" {
		t.Errorf("budgetLocation = %q, want Asia/Singapore", got)
	}
	s.SetBudgetLocation(nil)
	if got := s.budgetLocation(); got != time.UTC {
		t.Errorf("SetBudgetLocation(nil) = %v, want UTC", got)
	}
}

func TestWatcherBudgetDayLocation(t *testing.T) {
	sgt, err := time.LoadLocation("Asia/Singapore")
	if err != nil {
		t.Fatal(err)
	}
	w := &WatcherState{MaxTokensPerDay: 1000, TokensDay: "2026-12-17", TokensUsedToday: 1200}
	if !WatcherBudgetExhausted(w, time.Date(2026, 12, 17, 23, 59, 0, 0, sgt), sgt) {
		t.Error("23:59 SGT same day: want exhausted")
	}
	if WatcherBudgetExhausted(w, time.Date(2026, 12, 18, 0, 1, 0, 0, sgt), sgt) {
		t.Error("00:01 SGT next day: want not exhausted")
	}
	// 07:59 SGT Dec 18 is still Dec 17 UTC: UTC day would say
	// exhausted, SGT day has rolled.
	if WatcherBudgetExhausted(w, time.Date(2026, 12, 18, 7, 59, 0, 0, sgt), sgt) {
		t.Error("07:59 SGT: SGT day rolled, want not exhausted")
	}
	if !WatcherBudgetExhausted(w, time.Date(2026, 12, 17, 23, 59, 0, 0, time.UTC), nil) {
		t.Error("nil loc legacy UTC: want exhausted")
	}
}

func TestRecordWatcherRunDayLocationRoll(t *testing.T) {
	sgt, err := time.LoadLocation("Asia/Singapore")
	if err != nil {
		t.Fatal(err)
	}
	store := NewPlanningStore(t.TempDir())
	job, err := store.EnableWatcher(context.Background(), 111, 111, WatcherSpec{Preset: "news", Topic: "x", MaxTokensPerDay: 1000})
	if err != nil {
		t.Fatal(err)
	}
	// 2026-12-17 15:00 UTC = 23:00 SGT Dec 17.
	if err := store.RecordWatcherRun(context.Background(), 111, job.ID, WatcherRunUpdate{
		Tokens: 900, CheckedAt: time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC), DayLocation: sgt,
	}); err != nil {
		t.Fatal(err)
	}
	// 2026-12-17 16:30 UTC = 00:30 SGT Dec 18: day rolls in SGT
	// even though the UTC day is unchanged.
	if err := store.RecordWatcherRun(context.Background(), 111, job.ID, WatcherRunUpdate{
		Tokens: 50, CheckedAt: time.Date(2026, 12, 17, 16, 30, 0, 0, time.UTC), DayLocation: sgt,
	}); err != nil {
		t.Fatal(err)
	}
	jobs, err := store.ListWatchers(context.Background(), 111)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("ListWatchers = %v, %v", jobs, err)
	}
	w := jobs[0].Watcher
	if w.TokensDay != "2026-12-18" || w.TokensUsedToday != 50 {
		t.Errorf("after SGT roll: day=%q used=%d, want 2026-12-18/50", w.TokensDay, w.TokensUsedToday)
	}
}
