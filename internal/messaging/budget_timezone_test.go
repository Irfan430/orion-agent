package messaging

// Per-chat isolation S3 (F-08): /budget + /watch list read the
// budget location via CommandEnv.BudgetLocation.

import (
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/tools"
)

func TestBudgetShowLocation(t *testing.T) {
	sgt, err := time.LoadLocation("Asia/Singapore")
	if err != nil {
		t.Fatal(err)
	}
	s := newStubBudgetEnv()
	s.env.BudgetLocation = func() *time.Location { return sgt }
	reply := dispatchBudget(t, s, nil, "/budget")
	if !strings.Contains(reply, "(resets at midnight Asia/Singapore)") {
		t.Errorf("/budget SGT reply missing zone reset:\n%s", reply)
	}
	s.limit = 0
	reply = dispatchBudget(t, s, nil, "/budget")
	if !strings.Contains(reply, "unlimited") || !strings.Contains(reply, "(resets at midnight Asia/Singapore)") {
		t.Errorf("/budget unlimited SGT reply:\n%s", reply)
	}
	// Nil BudgetLocation is legacy UTC wording.
	s2 := newStubBudgetEnv()
	reply = dispatchBudget(t, s2, nil, "/budget")
	if !strings.Contains(reply, "(resets at UTC midnight)") {
		t.Errorf("/budget legacy reply missing UTC reset:\n%s", reply)
	}
}

func TestRenderWatchListTokensTodayLocation(t *testing.T) {
	sgt, err := time.LoadLocation("Asia/Singapore")
	if err != nil {
		t.Fatal(err)
	}
	todaySGT := time.Now().In(sgt).Format("2006-01-02")
	job := tools.CronJob{
		Expression: "0 9 * * *",
		Watcher: &tools.WatcherState{
			Preset: tools.WatcherNews, MaxTokensPerDay: 1000,
			TokensDay: todaySGT, TokensUsedToday: 700,
		},
	}
	out := renderWatchList([]tools.CronJob{job}, sgt)
	if !strings.Contains(out, "tokens today 700/1,000") {
		t.Errorf("/watch list SGT tokens today:\n%s", out)
	}
	// A stale day in the budget zone shows 0, not yesterday's spend.
	job.Watcher.TokensDay = "2000-01-01"
	out = renderWatchList([]tools.CronJob{job}, sgt)
	if !strings.Contains(out, "tokens today 0/1,000") {
		t.Errorf("/watch list stale day:\n%s", out)
	}
	// Nil loc keeps the legacy UTC-day reading.
	job.Watcher.TokensDay = time.Now().UTC().Format("2006-01-02")
	out = renderWatchList([]tools.CronJob{job}, nil)
	if !strings.Contains(out, "tokens today 700/1,000") {
		t.Errorf("/watch list legacy UTC tokens today:\n%s", out)
	}
}
