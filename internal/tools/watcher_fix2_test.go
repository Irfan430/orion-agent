package tools

import (
	"context"
	"sync"
	"testing"
	"time"
)

// Fix2 P2 race, queued stale scenario: the tick snapshot holds
// the watcher due with the OLD subject; the watcher is queued
// behind an earlier turn in the same chat while the owner
// updates it (topic change, or same-subject re-enable). StopJob
// is a no-op pre-register, so the claim is the only guard: the
// stale snapshot must not run, send, or advance the update's
// NextRun / clobber its failure reset.
func TestWatcherQueuedStaleClaimSkipped(t *testing.T) {
	for _, tc := range []struct {
		name string
		spec WatcherSpec
	}{
		{"topic change", WatcherSpec{Preset: "news", Topic: "football", EveryHours: 1, QuietOff: true}},
		{"same subject update", WatcherSpec{Preset: "news", Topic: "cricket", EveryHours: 1, QuietOff: true, MaxTokensPerDay: 30000}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := NewPlanningStore(t.TempDir())
			ctx := cronChatCtx(111, 111)
			sched, _, _ := cronTestTools(store)
			plain := mustCronSchedule(t, sched, ctx, "0 * * * *", "plain job")
			rewriteCronJob(t, store, ctx, plain.Job.ID, func(j *CronJob) {
				j.NextRun = "2026-12-13T12:00:00Z"
			})
			job, err := store.EnableWatcher(ctx, 111, 111, WatcherSpec{
				Preset: "news", Topic: "cricket", EveryHours: 1, QuietOff: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			rewriteCronJob(t, store, ctx, job.ID, func(j *CronJob) {
				j.NextRun = "2026-12-13T12:00:00Z"
				j.ConsecutiveFailures = 3
			})

			started := make(chan struct{})
			release := make(chan struct{})
			var mu sync.Mutex
			var ran []CronJob
			s := NewCronScheduler(store)
			s.SetRunner(func(ctx context.Context, j CronJob) (string, error) {
				mu.Lock()
				ran = append(ran, j)
				mu.Unlock()
				if j.ID == plain.Job.ID {
					close(started)
					<-release
				}
				return "ran", nil
			})
			done := make(chan error, 1)
			go func() {
				done <- s.ProcessDue(ctx, time.Date(2026, 12, 13, 12, 1, 0, 0, time.UTC))
			}()
			<-started // tick snapshot taken; watcher queued behind plain
			updated, err := store.EnableWatcher(ctx, 111, 111, tc.spec)
			if err != nil {
				t.Fatal(err)
			}
			if updated.Watcher.Generation == job.Watcher.Generation {
				t.Errorf("generation not bumped on enable update: %d", updated.Watcher.Generation)
			}
			close(release)
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			mu.Lock()
			defer mu.Unlock()
			if len(ran) != 1 || ran[0].ID != plain.Job.ID {
				t.Fatalf("ran = %+v, want only the plain job (stale watcher must not run)", ran)
			}
			jobs, _ := store.ListWatchers(ctx, 111)
			if len(jobs) != 1 {
				t.Fatalf("watchers = %+v", jobs)
			}
			got := jobs[0]
			if got.NextRun != updated.NextRun {
				t.Errorf("NextRun = %s, want update's %s (stale claim/outcome advanced it)", got.NextRun, updated.NextRun)
			}
			if got.ConsecutiveFailures != 0 || got.Disabled {
				t.Errorf("failures=%d disabled=%v, want update's reset preserved", got.ConsecutiveFailures, got.Disabled)
			}
			if got.Watcher.Topic != tc.spec.Topic {
				t.Errorf("topic = %q, want %q", got.Watcher.Topic, tc.spec.Topic)
			}
		})
	}
}

// Fix2 P2: missed / quiet / allowlist skip outcomes carry the
// watcher generation, so a skip decided from a stale snapshot
// cannot clobber (or disable) a watcher updated meanwhile.
func TestWatcherSkipOutcomesCarryGeneration(t *testing.T) {
	mk := func(nextRun, quietStart, quietEnd string) *CronJob {
		return &CronJob{ID: "cron_w", ChatID: 111, Requester: 111,
			Expression: "0 */6 * * *", Prompt: "w", NextRun: nextRun,
			ConsecutiveFailures: 2,
			Watcher: &WatcherState{Preset: "news", Topic: "x",
				QuietStart: quietStart, QuietEnd: quietEnd,
				MaxTokensPerDay: 20000, MaxTokensPerRun: 5000, Generation: 7}}
	}
	s := NewCronScheduler(NewPlanningStore(t.TempDir()))
	cases := []struct {
		name string
		job  *CronJob
		at   time.Time
	}{
		{"missed", mk("2026-12-13T06:00:00Z", "", ""), time.Date(2026, 12, 13, 12, 1, 0, 0, time.UTC)},
		{"quiet", mk("2026-12-13T02:00:00Z", "23:00", "07:00"), time.Date(2026, 12, 13, 2, 1, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		kind, _, oc := s.classifyCronJob(tc.job, tc.at, 111)
		if kind != cronJobMissed || oc == nil {
			t.Fatalf("%s: kind=%v oc=%v, want missed outcome", tc.name, kind, oc)
		}
		if oc.watcherGen == nil || *oc.watcherGen != 7 {
			t.Errorf("%s: watcherGen = %v, want 7", tc.name, oc.watcherGen)
		}
	}
	s.SetAllowlistCheck(func(chatID, requester int64) bool { return false })
	kind, _, oc := s.classifyCronJob(mk("2026-12-13T12:00:00Z", "", ""),
		time.Date(2026, 12, 13, 12, 1, 0, 0, time.UTC), 111)
	if kind != cronJobMissed || oc == nil {
		t.Fatalf("allowlist: kind=%v oc=%v, want missed outcome", kind, oc)
	}
	if oc.watcherGen == nil || *oc.watcherGen != 7 {
		t.Errorf("allowlist: watcherGen = %v, want 7", oc.watcherGen)
	}
}
