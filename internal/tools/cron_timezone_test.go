package tools

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// M-F7: per-job IANA timezone. Policy under test: the cron
// expression is interpreted as wall-clock time in the job's zone;
// DST gap (spring forward, wall time does not exist) fires at the
// first valid instant after the gap; DST overlap (fall back, wall
// time occurs twice) fires once, at the first occurrence. No
// timezone = UTC, byte-compatible with legacy jobs. An invalid
// zone is rejected at schedule time and quarantined at load.

func TestCronNextAfterLocDSTGap(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	sched, err := parseCronExpression("30 2 * * *")
	if err != nil {
		t.Fatal(err)
	}
	// 2026-03-08 springs forward 02:00 EST -> 03:00 EDT, so
	// 02:30 does not exist: fire at the gap end, 03:00 EDT.
	after := time.Date(2026, 3, 7, 12, 0, 0, 0, time.UTC)
	got, err := sched.nextAfterLoc(after, ny)
	if err != nil {
		t.Fatal(err)
	}
	if want := "2026-03-08T07:00:00Z"; got.Format(time.RFC3339) != want {
		t.Fatalf("gap next = %s, want %s (03:00 EDT, first valid instant)", got.Format(time.RFC3339), want)
	}
	// The following day is a normal 02:30 EDT.
	got, err = sched.nextAfterLoc(got, ny)
	if err != nil {
		t.Fatal(err)
	}
	if want := "2026-03-09T06:30:00Z"; got.Format(time.RFC3339) != want {
		t.Fatalf("post-gap next = %s, want %s (02:30 EDT)", got.Format(time.RFC3339), want)
	}
}

func TestCronNextAfterLocDSTOverlap(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	sched, err := parseCronExpression("30 1 * * *")
	if err != nil {
		t.Fatal(err)
	}
	// 2026-11-01 falls back 02:00 EDT -> 01:00 EST, so 01:30
	// occurs twice: fire once, at the first (EDT) occurrence.
	after := time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
	got, err := sched.nextAfterLoc(after, ny)
	if err != nil {
		t.Fatal(err)
	}
	if want := "2026-11-01T05:30:00Z"; got.Format(time.RFC3339) != want {
		t.Fatalf("overlap next = %s, want %s (first 01:30, EDT)", got.Format(time.RFC3339), want)
	}
	got, err = sched.nextAfterLoc(got, ny)
	if err != nil {
		t.Fatal(err)
	}
	if want := "2026-11-02T06:30:00Z"; got.Format(time.RFC3339) != want {
		t.Fatalf("post-overlap next = %s, want %s (next day 01:30 EST, no second fire)", got.Format(time.RFC3339), want)
	}
	// Scheduling during the second pass for a later wall time in
	// the overlap: that wall time's first occurrence has passed,
	// so the next run is tomorrow (first-occurrence-only policy).
	sched50, _ := parseCronExpression("50 1 * * *")
	secondPass := time.Date(2026, 11, 1, 6, 45, 0, 0, time.UTC) // 01:45 EST
	got, err = sched50.nextAfterLoc(secondPass, ny)
	if err != nil {
		t.Fatal(err)
	}
	if want := "2026-11-02T06:50:00Z"; got.Format(time.RFC3339) != want {
		t.Fatalf("second-pass next = %s, want %s", got.Format(time.RFC3339), want)
	}
}

func TestCronScheduleTimezoneStoredAndListed(t *testing.T) {
	store := NewPlanningStore("")
	sched, list, _ := cronTestTools(store)
	ctx := cronChatCtx(111, 111)
	out, err := sched.Execute(ctx, json.RawMessage(`{"expression":"0 9 * * *","prompt":"sg morning","timezone":"Asia/Singapore"}`))
	if err != nil {
		t.Fatalf("cron_schedule with timezone: %v", err)
	}
	if !strings.Contains(out, `"timezone":"Asia/Singapore"`) {
		t.Fatalf("schedule reply %s does not show the zone", out)
	}
	if !strings.Contains(out, `"next_run_local"`) || !strings.Contains(out, "+08:00") {
		t.Fatalf("schedule reply %s does not show next run in local time", out)
	}
	var parsed struct {
		Job struct {
			NextRun      string `json:"next_run_utc"`
			NextRunLocal string `json:"next_run_local"`
		} `json:"job"`
		Note string `json:"note"`
	}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatal(err)
	}
	// 09:00 SGT is 01:00 UTC.
	if !strings.HasSuffix(parsed.Job.NextRun, "T01:00:00Z") {
		t.Fatalf("next run UTC = %s, want 01:00 UTC (09:00 Asia/Singapore)", parsed.Job.NextRun)
	}
	if !strings.Contains(parsed.Job.NextRunLocal, "T09:00:00+08:00") {
		t.Fatalf("next run local = %s, want 09:00+08:00", parsed.Job.NextRunLocal)
	}
	if !strings.Contains(parsed.Note, "Asia/Singapore") {
		t.Fatalf("note %q does not name the zone", parsed.Note)
	}
	listOut, err := list.Execute(ctx, json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("cron_list: %v", err)
	}
	if !strings.Contains(listOut, `"timezone":"Asia/Singapore"`) || !strings.Contains(listOut, `"next_run_local"`) {
		t.Fatalf("cron_list %s does not show zone + next local time", listOut)
	}
}

func TestCronScheduleInvalidTimezoneRejected(t *testing.T) {
	for _, zone := range []string{"Not/AZone", "Local", "Asia Singapore", strings.Repeat("A", 65)} {
		store := NewPlanningStore("")
		sched, list, _ := cronTestTools(store)
		ctx := cronChatCtx(111, 111)
		args := fmt.Sprintf(`{"expression":"0 9 * * *","prompt":"x","timezone":%q}`, zone)
		if _, err := sched.Execute(ctx, json.RawMessage(args)); err == nil {
			t.Fatalf("timezone %q: got nil error, want rejection at schedule time", zone)
		} else if !strings.Contains(err.Error(), "timezone") {
			t.Fatalf("timezone %q error %q does not mention timezone", zone, err)
		}
		if got := mustCronList(t, list, ctx); got.Count != 0 {
			t.Fatalf("invalid timezone %q stored %d jobs, want 0", zone, got.Count)
		}
	}
}

func TestCronLegacyUTCUnchanged(t *testing.T) {
	store := NewPlanningStore("")
	sched, list, _ := cronTestTools(store)
	ctx := cronChatCtx(111, 111)
	created := mustCronSchedule(t, sched, ctx, "0 9 * * *", "legacy")
	if created.Timezone != "UTC" {
		t.Fatalf("timezone = %q, want UTC default", created.Timezone)
	}
	next, _ := time.Parse(time.RFC3339, created.Job.NextRun)
	if next.Hour() != 9 {
		t.Fatalf("legacy next run %s, want 09:00 UTC", created.Job.NextRun)
	}
	raw, err := list.Execute(ctx, json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "next_run_local") {
		t.Fatalf("legacy UTC job list %s gained a local time; UTC default must be unchanged", raw)
	}
	// Explicit UTC is the same legacy job (no zone stored).
	out, err := sched.Execute(ctx, json.RawMessage(`{"expression":"0 10 * * *","prompt":"utc","timezone":"UTC"}`))
	if err != nil {
		t.Fatalf("explicit UTC: %v", err)
	}
	if strings.Contains(out, "next_run_local") {
		t.Fatalf("explicit UTC reply %s gained a local time", out)
	}
}

func TestCronSchedulerTimezoneOutcomeNextRun(t *testing.T) {
	// A NY 02:30 job firing at the 2026 spring-forward gap end
	// must record its next run as the next day's 02:30 EDT.
	store := NewPlanningStore("")
	sched, list, _ := cronTestTools(store)
	ctx := cronChatCtx(111, 111)
	out, err := sched.Execute(ctx, json.RawMessage(`{"expression":"30 2 * * *","prompt":"ny","timezone":"America/New_York"}`))
	if err != nil {
		t.Fatal(err)
	}
	var parsed cronJobOut
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatal(err)
	}
	rewriteCronJob(t, store, ctx, parsed.Job.ID, func(j *CronJob) {
		j.NextRun = "2026-03-08T07:00:00Z" // gap end 03:00 EDT
	})
	runner := &cronFakeRunner{}
	s := NewCronScheduler(store)
	s.SetRunner(runner.run)
	fireAt := time.Date(2026, 3, 8, 7, 0, 0, 0, time.UTC)
	if err := s.ProcessDue(ctx, fireAt); err != nil {
		t.Fatalf("ProcessDue: %v", err)
	}
	if runner.count() != 1 {
		t.Fatalf("runner calls = %d, want 1", runner.count())
	}
	got := mustCronList(t, list, ctx)
	if got.Jobs[0].NextRun != "2026-03-09T06:30:00Z" {
		t.Fatalf("next run after gap fire = %s, want 2026-03-09T06:30:00Z (02:30 EDT)", got.Jobs[0].NextRun)
	}
}

func TestCronEnableTimezoneRecompute(t *testing.T) {
	store := NewPlanningStore("")
	sched, list, _ := cronTestTools(store)
	enable := &cronEnableTool{store: store}
	ctx := cronChatCtx(111, 111)
	out, err := sched.Execute(ctx, json.RawMessage(`{"expression":"0 9 * * *","prompt":"ny9","timezone":"America/New_York"}`))
	if err != nil {
		t.Fatal(err)
	}
	var parsed cronJobOut
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatal(err)
	}
	rewriteCronJob(t, store, ctx, parsed.Job.ID, func(j *CronJob) {
		j.Disabled = true
		j.NextRun = "2026-01-01T14:00:00Z"
	})
	if _, err := enable.Execute(ctx, json.RawMessage(fmt.Sprintf(`{"job_id":%q}`, parsed.Job.ID))); err != nil {
		t.Fatalf("cron_enable: %v", err)
	}
	got := mustCronList(t, list, ctx)
	next, _ := time.Parse(time.RFC3339, got.Jobs[0].NextRun)
	ny, _ := time.LoadLocation("America/New_York")
	if local := next.In(ny); local.Hour() != 9 || local.Minute() != 0 {
		t.Fatalf("re-enabled next run %s is %s in New York, want 09:00 local", got.Jobs[0].NextRun, local)
	}
	if !next.After(time.Now().UTC()) {
		t.Fatalf("re-enabled next run %s not in future", got.Jobs[0].NextRun)
	}
}

func TestCronOnceTimezoneNaiveAt(t *testing.T) {
	store := NewPlanningStore("")
	once := cronOnceToolFor(store)
	ctx := cronChatCtx(111, 111)
	created := mustCronOnce(t, once, ctx, `{"at":"2030-01-01T09:00:00","timezone":"Asia/Singapore","prompt":"naive sg"}`)
	if created.Job.NextRun != "2030-01-01T01:00:00Z" {
		t.Fatalf("naive at next = %s, want 2030-01-01T01:00:00Z (09:00 SGT)", created.Job.NextRun)
	}
	// Naive at in a DST gap resolves to the gap end (2027-03-14
	// springs forward in New York).
	gap := mustCronOnce(t, once, ctx, `{"at":"2027-03-14T02:30:00","timezone":"America/New_York","prompt":"gap"}`)
	if gap.Job.NextRun != "2027-03-14T07:00:00Z" {
		t.Fatalf("gap naive at next = %s, want 2027-03-14T07:00:00Z (03:00 EDT)", gap.Job.NextRun)
	}
	// Naive at without a timezone is ambiguous: rejected.
	if _, err := once.Execute(ctx, json.RawMessage(`{"at":"2030-01-01T09:00:00","prompt":"x"}`)); err == nil {
		t.Fatalf("naive at without timezone: got nil error, want rejection")
	}
}

func TestCronTimezoneLoadValidation(t *testing.T) {
	base := CronJob{
		ID: "cron_x", ChatID: 111, Requester: 111, Prompt: "x", Expression: "0 9 * * *",
		CreatedAt: "2026-11-15T00:00:00Z", NextRun: "2099-01-01T00:00:00Z",
	}
	for _, c := range []struct {
		zone  string
		valid bool
	}{
		{"", true}, {"Asia/Singapore", true}, {"America/New_York", true},
		{"Not/AZone", false}, {"Local", false},
	} {
		j := base
		j.Timezone = c.zone
		doc := validateCronJobs([]*CronJob{&j}, 111)
		if got := len(doc.validJobs()) == 1; got != c.valid {
			t.Errorf("zone %q: valid=%v, want %v (quarantined=%+v)", c.zone, got, c.valid, doc.quarantined())
		}
	}
}
