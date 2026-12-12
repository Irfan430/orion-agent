package tools

import (
	"bytes"
	"context"
	"log"
	"strings"
	"testing"
	"time"
)

// M-G6: fire-time allowlist re-check. A job is authorised when it is
// scheduled, but the chat/requester may be removed from the Telegram
// allowlist afterwards (or the stored Requester hand-edited to a
// well-formed forgery — the F-C14 residual). The scheduler must
// re-check the live allowlist at fire time and skip + log instead of
// running an unattended turn for a chat that is no longer allowed.
func TestCronFireTimeAllowlistRecheck(t *testing.T) {
	t.Run("recurring job skipped and advanced when chat removed", func(t *testing.T) {
		store := NewPlanningStore("")
		sched, list, _ := cronTestTools(store)
		ctx := cronChatCtx(111, 111)
		now := time.Now().UTC().Truncate(time.Second)
		cronDueJob(t, store, ctx, sched, "*/5 * * * *", "do the thing", now.Add(-time.Minute))

		runner := &cronFakeRunner{}
		s := NewCronScheduler(store)
		s.SetRunner(runner.run)
		var logBuf bytes.Buffer
		s.SetLogger(log.New(&logBuf, "", 0))
		var checked [][2]int64
		s.SetAllowlistCheck(func(chatID, requesterID int64) bool {
			checked = append(checked, [2]int64{chatID, requesterID})
			return false // chat 111 was removed from the allowlist
		})
		if err := s.ProcessDue(ctx, now); err != nil {
			t.Fatalf("ProcessDue: %v", err)
		}
		if runner.count() != 0 {
			t.Fatalf("runner calls = %d, want 0 (disallowed chat must not fire)", runner.count())
		}
		if len(checked) != 1 || checked[0] != [2]int64{111, 111} {
			t.Fatalf("allowlist checks = %v, want one check for chat/requester 111/111", checked)
		}
		if !strings.Contains(logBuf.String(), "no longer allowlisted") {
			t.Fatalf("log = %q, want a no-longer-allowlisted skip line", logBuf.String())
		}
		got := mustCronList(t, list, ctx)
		if got.Count != 1 {
			t.Fatalf("list = %d jobs, want 1 (job kept for a future re-allowlist)", got.Count)
		}
		j := got.Jobs[0]
		if j.Disabled || j.ConsecutiveFailures != 0 {
			t.Fatalf("job after allowlist skip = %+v, want not disabled / 0 failures (not a failure)", j)
		}
		if !strings.Contains(j.LastResult, "no longer allowlisted") {
			t.Fatalf("last result = %q, want the allowlist skip recorded", j.LastResult)
		}
		next, err := time.Parse(time.RFC3339, j.NextRun)
		if err != nil || !next.After(now) {
			t.Fatalf("next run = %q (err %v), want the slot consumed and advanced past %s", j.NextRun, err, now.Format(time.RFC3339))
		}
	})

	t.Run("job fires while chat still allowlisted", func(t *testing.T) {
		store := NewPlanningStore("")
		sched, _, _ := cronTestTools(store)
		ctx := cronChatCtx(111, 111)
		now := time.Now().UTC().Truncate(time.Second)
		cronDueJob(t, store, ctx, sched, "*/5 * * * *", "do the thing", now.Add(-time.Minute))

		runner := &cronFakeRunner{}
		s := NewCronScheduler(store)
		s.SetRunner(runner.run)
		s.SetAllowlistCheck(func(chatID, requesterID int64) bool { return chatID == 111 && requesterID == 111 })
		if err := s.ProcessDue(ctx, now); err != nil {
			t.Fatalf("ProcessDue: %v", err)
		}
		if runner.count() != 1 {
			t.Fatalf("runner calls = %d, want 1", runner.count())
		}
	})

	t.Run("one-shot job skipped and disabled when chat removed", func(t *testing.T) {
		store := NewPlanningStore("")
		once := cronOnceToolFor(store)
		_, list, _ := cronTestTools(store)
		ctx := cronChatCtx(111, 111)
		now := time.Now().UTC().Truncate(time.Second)
		created := mustCronOnce(t, once, ctx, `{"in":"2h","prompt":"remind me"}`)
		rewriteCronJob(t, store, ctx, created.Job.ID, func(j *CronJob) {
			j.NextRun = now.Add(-time.Minute).Format(time.RFC3339)
		})

		runner := &cronFakeRunner{}
		s := NewCronScheduler(store)
		s.SetRunner(runner.run)
		var logBuf bytes.Buffer
		s.SetLogger(log.New(&logBuf, "", 0))
		s.SetAllowlistCheck(func(chatID, requesterID int64) bool { return false })
		if err := s.ProcessDue(context.Background(), now); err != nil {
			t.Fatalf("ProcessDue: %v", err)
		}
		if runner.count() != 0 {
			t.Fatalf("runner calls = %d, want 0", runner.count())
		}
		if !strings.Contains(logBuf.String(), "no longer allowlisted") {
			t.Fatalf("log = %q, want a no-longer-allowlisted skip line", logBuf.String())
		}
		got := mustCronList(t, list, ctx)
		if got.Count != 1 {
			t.Fatalf("list = %d jobs, want 1 (skipped one-shot stays listed, like an expired one)", got.Count)
		}
		j := got.Jobs[0]
		if !j.Disabled || j.ConsecutiveFailures != 0 {
			t.Fatalf("one-shot after allowlist skip = %+v, want disabled / 0 failures", j)
		}
		if !strings.Contains(j.LastResult, "no longer allowlisted") {
			t.Fatalf("last result = %q, want the allowlist skip recorded", j.LastResult)
		}
	})
}
