package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// M-F4: cron_once — a one-shot scheduled turn reusing the cron
// scheduler and unattended path. Policy under test: the fire time
// must be in the future (absolute `at` or relative `in`); a job
// missed while the daemon was down fires late within a 1-hour
// grace window and expires (disabled, listed, never run) after
// it; the claim is persisted BEFORE the turn runs, so a crash
// between fire and outcome record can never double-fire — a
// claimed job found on a later tick is disabled, not re-run; a
// fired one-shot disappears from the list whatever the outcome.

func cronOnceToolFor(store *PlanningStore) *cronScheduleTool {
	if store == nil {
		store = NewPlanningStore("")
	}
	return &cronScheduleTool{store: store, once: true, validateOverride: cronOverrideValidator}
}

type cronOnceOut struct {
	Job struct {
		ID       string `json:"id"`
		OneShot  bool   `json:"one_shot"`
		NextRun  string `json:"next_run_utc"`
		Provider string `json:"provider"`
		Model    string `json:"model"`
	} `json:"job"`
	Timezone string `json:"timezone"`
	Note     string `json:"note"`
}

func mustCronOnce(t *testing.T, tool *cronScheduleTool, ctx context.Context, args string) cronOnceOut {
	t.Helper()
	out, err := tool.Execute(ctx, json.RawMessage(args))
	if err != nil {
		t.Fatalf("cron_once(%s): %v", args, err)
	}
	var parsed cronOnceOut
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("cron_once result is not JSON (%q): %v", out, err)
	}
	return parsed
}

func TestCronOnceRelativeAndAbsolute(t *testing.T) {
	store := NewPlanningStore("")
	once := cronOnceToolFor(store)
	_, list, _ := cronTestTools(store)
	ctx := cronChatCtx(111, 111)

	before := time.Now().UTC()
	rel := mustCronOnce(t, once, ctx, `{"in":"2h30m","prompt":"remind me"}`)
	after := time.Now().UTC()
	if !rel.Job.OneShot {
		t.Fatalf("relative job = %+v, want one_shot true", rel.Job)
	}
	next, err := time.Parse(time.RFC3339, rel.Job.NextRun)
	if err != nil {
		t.Fatalf("next run %q does not parse: %v", rel.Job.NextRun, err)
	}
	if next.Before(before.Add(2*time.Hour+29*time.Minute)) || next.After(after.Add(2*time.Hour+31*time.Minute)) {
		t.Fatalf("relative next run %s, want ~2h30m after %s", next, before)
	}
	if !strings.Contains(rel.Note, "once") || !strings.Contains(rel.Note, "grace") {
		t.Fatalf("note %q does not state the one-shot + missed-grace policy", rel.Note)
	}

	at := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second)
	abs := mustCronOnce(t, once, ctx, fmt.Sprintf(`{"at":%q,"prompt":"absolute"}`, at.Format(time.RFC3339)))
	if abs.Job.NextRun != at.Format(time.RFC3339) {
		t.Fatalf("absolute next run %s, want %s", abs.Job.NextRun, at.Format(time.RFC3339))
	}
	// An absolute time with a UTC offset is stored as the same
	// instant in UTC.
	off := mustCronOnce(t, once, ctx, `{"at":"2030-01-01T17:00:00+08:00","prompt":"offset"}`)
	if off.Job.NextRun != "2030-01-01T09:00:00Z" {
		t.Fatalf("offset next run %s, want 2030-01-01T09:00:00Z", off.Job.NextRun)
	}

	listed := mustCronList(t, list, ctx)
	if listed.Count != 3 {
		t.Fatalf("list count = %d, want 3 one-shot jobs", listed.Count)
	}
	raw, err := list.Execute(ctx, json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("cron_list: %v", err)
	}
	if strings.Count(raw, `"one_shot":true`) != 3 {
		t.Fatalf("cron_list %s does not mark all 3 jobs one_shot", raw)
	}
}

func TestCronOnceValidation(t *testing.T) {
	past := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	cases := []struct{ name, args, want string }{
		{"neither at nor in", `{"prompt":"x"}`, "exactly one"},
		{"both at and in", fmt.Sprintf(`{"at":%q,"in":"1h","prompt":"x"}`, time.Now().UTC().Add(time.Hour).Format(time.RFC3339)), "exactly one"},
		{"past at", fmt.Sprintf(`{"at":%q,"prompt":"x"}`, past), "in the future"},
		{"unparsable at", `{"at":"tomorrow 9am","prompt":"x"}`, "at"},
		{"bad duration", `{"in":"soon","prompt":"x"}`, "in"},
		{"zero duration", `{"in":"0s","prompt":"x"}`, "in the future"},
		{"negative duration", `{"in":"-5m","prompt":"x"}`, "in the future"},
		{"expression not accepted", `{"expression":"0 9 * * *","in":"1h","prompt":"x"}`, "expression"},
		{"empty prompt", `{"in":"1h","prompt":"  "}`, "prompt must not be empty"},
		{"too far", `{"in":"100000h","prompt":"x"}`, "too far"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			store := NewPlanningStore("")
			once := cronOnceToolFor(store)
			_, list, _ := cronTestTools(store)
			ctx := cronChatCtx(111, 111)
			if _, err := once.Execute(ctx, json.RawMessage(c.args)); err == nil {
				t.Fatalf("cron_once %s: got nil error, want rejection", c.name)
			} else if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %q does not mention %q", err, c.want)
			}
			if got := mustCronList(t, list, ctx); got.Count != 0 {
				t.Fatalf("rejected cron_once stored %d jobs, want 0", got.Count)
			}
		})
	}
}

func TestCronOnceOverrideCompatible(t *testing.T) {
	store := NewPlanningStore("")
	once := cronOnceToolFor(store)
	ctx := cronChatCtx(111, 111)
	created := mustCronOnce(t, once, ctx, `{"in":"1h","prompt":"pinned","provider":"openai"}`)
	if created.Job.Provider != "openai" || created.Job.Model != "gpt-4o-mini" {
		t.Fatalf("one-shot override = %q/%q, want openai/gpt-4o-mini (M-E5 pin)", created.Job.Provider, created.Job.Model)
	}
	if _, err := once.Execute(ctx, json.RawMessage(`{"in":"1h","prompt":"x","provider":"nope"}`)); err == nil {
		t.Fatalf("cron_once with unknown provider: got nil error, want schedule-time rejection")
	}
}

func cronOnceDueJob(t *testing.T, store *PlanningStore, ctx context.Context, fireAt time.Time) string {
	t.Helper()
	created := mustCronOnce(t, cronOnceToolFor(store), ctx, `{"in":"1h","prompt":"one shot prompt"}`)
	rewriteCronJob(t, store, ctx, created.Job.ID, func(j *CronJob) {
		j.NextRun = fireAt.UTC().Format(time.RFC3339)
	})
	return created.Job.ID
}

func TestCronOnceFiresOnceThenDisappears(t *testing.T) {
	for _, runErr := range []error{nil, fmt.Errorf("provider exploded")} {
		store := NewPlanningStore("")
		_, list, _ := cronTestTools(store)
		ctx := cronChatCtx(111, 111)
		now := time.Now().UTC().Truncate(time.Second)
		id := cronOnceDueJob(t, store, ctx, now.Add(-time.Minute))
		runner := &cronFakeRunner{err: runErr}
		s := NewCronScheduler(store)
		s.SetRunner(runner.run)
		if err := s.ProcessDue(ctx, now); err != nil {
			t.Fatalf("ProcessDue (err=%v): %v", runErr, err)
		}
		if runner.count() != 1 || runner.calls[0].ID != id || !runner.calls[0].OneShot {
			t.Fatalf("runner calls = %+v, want exactly the one-shot job", runner.calls)
		}
		if got := mustCronList(t, list, ctx); got.Count != 0 {
			t.Fatalf("list after fire = %d jobs, want 0 (fired one-shot disappears, err=%v)", got.Count, runErr)
		}
		// A later tick never re-fires it.
		if err := s.ProcessDue(ctx, now.Add(time.Hour)); err != nil {
			t.Fatalf("second ProcessDue: %v", err)
		}
		if runner.count() != 1 {
			t.Fatalf("runner calls after second tick = %d, want 1", runner.count())
		}
	}
}

func TestCronOnceClaimPersistedBeforeRun(t *testing.T) {
	// Idempotent fire: the claim must be on disk (in the store)
	// before the runner is invoked, so a crash mid-turn cannot
	// re-fire. The runner inspects the store from inside the turn.
	store := NewPlanningStore("")
	ctx := cronChatCtx(111, 111)
	now := time.Now().UTC().Truncate(time.Second)
	id := cronOnceDueJob(t, store, ctx, now.Add(-time.Minute))
	claimedDuringRun := ""
	s := NewCronScheduler(store)
	s.SetRunner(func(ctx context.Context, job CronJob) (string, error) {
		dir, key := store.resolveBucket(cronChatCtx(111, 111))
		store.mu.Lock()
		doc, err := loadCronJobs(store, dir, key)
		store.mu.Unlock()
		if err != nil {
			return "", err
		}
		for _, j := range doc.validJobs() {
			if j.ID == id {
				claimedDuringRun = j.ClaimedAt
			}
		}
		return "ok", nil
	})
	if err := s.ProcessDue(ctx, now); err != nil {
		t.Fatalf("ProcessDue: %v", err)
	}
	if claimedDuringRun == "" {
		t.Fatalf("job was not claimed in the store before its turn ran (crash would double-fire)")
	}
}

func TestCronOnceClaimedJobNotRefired(t *testing.T) {
	// Crash between claim/fire and outcome record: the next tick
	// finds a claimed one-shot. It must NOT run again; it is
	// disabled with the reason and stays listed for the owner.
	store := NewPlanningStore("")
	_, list, _ := cronTestTools(store)
	ctx := cronChatCtx(111, 111)
	now := time.Now().UTC().Truncate(time.Second)
	id := cronOnceDueJob(t, store, ctx, now.Add(-5*time.Minute))
	rewriteCronJob(t, store, ctx, id, func(j *CronJob) {
		j.ClaimedAt = now.Add(-4 * time.Minute).Format(time.RFC3339)
	})
	runner := &cronFakeRunner{}
	s := NewCronScheduler(store)
	s.SetRunner(runner.run)
	if err := s.ProcessDue(ctx, now); err != nil {
		t.Fatalf("ProcessDue: %v", err)
	}
	if runner.count() != 0 {
		t.Fatalf("claimed one-shot re-fired (%d calls), want 0", runner.count())
	}
	got := mustCronList(t, list, ctx)
	if got.Count != 1 || !got.Jobs[0].Disabled || !strings.Contains(got.Jobs[0].LastResult, "not re-fired") {
		t.Fatalf("list = %+v, want the claimed job disabled with a not-re-fired result", got.Jobs)
	}
}

func TestCronOnceMissedGraceAndExpiry(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	// Within the 1h grace: fires late.
	store := NewPlanningStore("")
	ctx := cronChatCtx(111, 111)
	cronOnceDueJob(t, store, ctx, now.Add(-30*time.Minute))
	runner := &cronFakeRunner{}
	s := NewCronScheduler(store)
	s.SetRunner(runner.run)
	if err := s.ProcessDue(ctx, now); err != nil {
		t.Fatalf("ProcessDue within grace: %v", err)
	}
	if runner.count() != 1 {
		t.Fatalf("one-shot missed by 30m fired %d times, want 1 (fire late within grace)", runner.count())
	}

	// Beyond the grace: expires without running, stays listed
	// disabled, and cannot be re-enabled (its moment has passed).
	store2 := NewPlanningStore("")
	_, list, _ := cronTestTools(store2)
	enable := &cronEnableTool{store: store2}
	id := cronOnceDueJob(t, store2, ctx, now.Add(-2*time.Hour))
	runner2 := &cronFakeRunner{}
	s2 := NewCronScheduler(store2)
	s2.SetRunner(runner2.run)
	if err := s2.ProcessDue(ctx, now); err != nil {
		t.Fatalf("ProcessDue beyond grace: %v", err)
	}
	if runner2.count() != 0 {
		t.Fatalf("expired one-shot fired %d times, want 0", runner2.count())
	}
	got := mustCronList(t, list, ctx)
	if got.Count != 1 || !got.Jobs[0].Disabled || !strings.Contains(got.Jobs[0].LastResult, "expired") {
		t.Fatalf("list = %+v, want expired one-shot disabled and listed", got.Jobs)
	}
	if _, err := enable.Execute(ctx, json.RawMessage(fmt.Sprintf(`{"job_id":%q}`, id))); err == nil {
		t.Fatalf("cron_enable on expired one-shot: got nil error, want refusal")
	} else if !strings.Contains(err.Error(), "one-shot") {
		t.Fatalf("cron_enable error %q does not mention one-shot", err)
	}
}

func TestCronOnceGroupOwnerOnly(t *testing.T) {
	store := NewPlanningStore("")
	once := cronOnceToolFor(store)
	once.ownerID = 999
	if _, err := once.Execute(cronChatCtx(-100, 111), json.RawMessage(`{"in":"1h","prompt":"x"}`)); err == nil {
		t.Fatalf("cron_once by non-owner in group: got nil error, want owner-only refusal")
	}
	if _, err := once.Execute(cronChatCtx(-100, 999), json.RawMessage(`{"in":"1h","prompt":"x"}`)); err != nil {
		t.Fatalf("cron_once by owner in group: %v", err)
	}
}

func TestCronOnceLoadValidation(t *testing.T) {
	base := CronJob{
		ID: "cron_x", ChatID: 111, Requester: 111, Prompt: "x",
		CreatedAt: "2026-11-15T00:00:00Z", NextRun: "2099-01-01T00:00:00Z",
	}
	cases := []struct {
		name   string
		mutate func(*CronJob)
		valid  bool
	}{
		{"one-shot no expression", func(j *CronJob) { j.OneShot = true }, true},
		{"one-shot with expression", func(j *CronJob) { j.OneShot = true; j.Expression = "0 9 * * *" }, false},
		{"one-shot claimed parses", func(j *CronJob) { j.OneShot = true; j.ClaimedAt = "2026-11-15T01:00:00Z" }, true},
		{"one-shot claimed unparsable", func(j *CronJob) { j.OneShot = true; j.ClaimedAt = "soon" }, false},
		{"recurring with claimed_at", func(j *CronJob) { j.Expression = "0 9 * * *"; j.ClaimedAt = "2026-11-15T01:00:00Z" }, false},
		{"recurring plain", func(j *CronJob) { j.Expression = "0 9 * * *" }, true},
	}
	for _, c := range cases {
		j := base
		c.mutate(&j)
		doc := validateCronJobs([]*CronJob{&j}, 111)
		if got := len(doc.validJobs()) == 1; got != c.valid {
			t.Errorf("%s: valid=%v, want %v (quarantined=%+v)", c.name, got, c.valid, doc.quarantined())
		}
	}
}
