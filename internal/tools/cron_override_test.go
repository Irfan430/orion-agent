package tools

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// M-E5: per-job provider/model override. The validator is the app's
// config-backed check injected through ToolDeps; these tests drive it
// with a fake that knows two providers, so schedule-time validation is
// proven without config in this package.
func cronOverrideValidator(provider, model string) (string, string, error) {
	switch strings.ToLower(provider) {
	case "deepseek":
		if model == "" {
			model = "deepseek-flash"
		}
		return "deepseek", model, nil
	case "openai":
		if model == "" {
			model = "gpt-4o-mini"
		}
		return "openai", model, nil
	default:
		return "", "", fmt.Errorf("config: provider %q is not configured", provider)
	}
}

func cronOverrideTools(store *PlanningStore) (*cronScheduleTool, *cronListTool, *cronEnableTool) {
	if store == nil {
		store = NewPlanningStore("")
	}
	return &cronScheduleTool{store: store, validateOverride: cronOverrideValidator},
		&cronListTool{store: store},
		&cronEnableTool{store: store, validateOverride: cronOverrideValidator}
}

func TestCronScheduleOverrideStoredAndListed(t *testing.T) {
	store := NewPlanningStore("")
	sched, list, _ := cronOverrideTools(store)
	ctx := cronChatCtx(42, 42)
	out, err := sched.Execute(ctx, json.RawMessage(`{"expression":"0 9 * * *","prompt":"brief me","provider":"OpenAI","model":"cron-model-x"}`))
	if err != nil {
		t.Fatalf("cron_schedule with override: %v", err)
	}
	if !strings.Contains(out, `"provider":"openai"`) || !strings.Contains(out, `"model":"cron-model-x"`) {
		t.Errorf("schedule reply %s does not show the canonical override", out)
	}
	if !strings.Contains(out, "pinned") {
		t.Errorf("schedule reply %s does not state the pinned/no-failover behaviour", out)
	}
	listOut, err := list.Execute(ctx, json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("cron_list: %v", err)
	}
	if !strings.Contains(listOut, `"provider":"openai"`) || !strings.Contains(listOut, `"model":"cron-model-x"`) {
		t.Errorf("cron_list %s does not show the override", listOut)
	}
	// The stored record carries provider+model names only — no secret
	// material of any kind.
	dir, key := store.resolveBucket(ctx)
	store.mu.Lock()
	doc, err := loadCronJobs(store, dir, key)
	store.mu.Unlock()
	if err != nil {
		t.Fatalf("loadCronJobs: %v", err)
	}
	jobs := doc.validJobs()
	if len(jobs) != 1 || jobs[0].Provider != "openai" || jobs[0].Model != "cron-model-x" {
		t.Fatalf("stored jobs = %+v, want one openai/cron-model-x job", jobs)
	}
	raw, _ := json.Marshal(jobs[0])
	for _, secret := range []string{"api_key", "api_keys", "base_url", "test-fake-key"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("stored job %s contains %q; secrets must never enter the job record", raw, secret)
		}
	}
}

func TestCronScheduleProviderOnlyResolvesModel(t *testing.T) {
	sched, list, _ := cronOverrideTools(nil)
	ctx := cronChatCtx(42, 42)
	out, err := sched.Execute(ctx, json.RawMessage(`{"expression":"0 9 * * *","prompt":"brief me","provider":"openai"}`))
	if err != nil {
		t.Fatalf("cron_schedule provider-only: %v", err)
	}
	// The resolved model is stored, so list/accounting name the exact
	// model even if the config entry later changes.
	if !strings.Contains(out, `"model":"gpt-4o-mini"`) {
		t.Errorf("schedule reply %s does not show the resolved model", out)
	}
	listOut, _ := list.Execute(ctx, json.RawMessage(`{}`))
	if !strings.Contains(listOut, `"provider":"openai"`) || !strings.Contains(listOut, `"model":"gpt-4o-mini"`) {
		t.Errorf("cron_list %s does not show the resolved override", listOut)
	}
}

func TestCronScheduleInvalidOverrideRejectedAtScheduleTime(t *testing.T) {
	cases := []struct {
		name string
		args string
		want string
	}{
		{"unknown provider", `{"expression":"0 9 * * *","prompt":"x","provider":"nope","model":"m"}`, "not configured"},
		{"model without provider", `{"expression":"0 9 * * *","prompt":"x","model":"m"}`, "provider"},
		{"model with whitespace", `{"expression":"0 9 * * *","prompt":"x","provider":"openai","model":"a b"}`, "model"},
		{"provider with whitespace", `{"expression":"0 9 * * *","prompt":"x","provider":"open ai","model":"m"}`, "provider"},
		{"overlong model", `{"expression":"0 9 * * *","prompt":"x","provider":"openai","model":"` + strings.Repeat("m", 201) + `"}`, "model"},
		{"overlong provider", `{"expression":"0 9 * * *","prompt":"x","provider":"` + strings.Repeat("p", 65) + `","model":"m"}`, "provider"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sched, list, _ := cronOverrideTools(nil)
			ctx := cronChatCtx(42, 42)
			if _, err := sched.Execute(ctx, json.RawMessage(c.args)); err == nil {
				t.Fatalf("cron_schedule %s: got nil error, want rejection at schedule time", c.name)
			} else if !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %q does not mention %q", err, c.want)
			}
			listOut, err := list.Execute(ctx, json.RawMessage(`{}`))
			if err != nil {
				t.Fatalf("cron_list: %v", err)
			}
			if !strings.Contains(listOut, `"count":0`) {
				t.Errorf("rejected override still stored a job: %s", listOut)
			}
		})
	}
}

func TestCronScheduleOverrideWithoutValidatorFailsClosed(t *testing.T) {
	store := NewPlanningStore("")
	sched := &cronScheduleTool{store: store} // no validator wired
	ctx := cronChatCtx(42, 42)
	if _, err := sched.Execute(ctx, json.RawMessage(`{"expression":"0 9 * * *","prompt":"x","provider":"openai","model":"m"}`)); err == nil {
		t.Fatal("override with no validator: got nil error, want fail-closed rejection (never store unvalidated)")
	}
	// No override still schedules fine without a validator (existing
	// jobs and hand-built registries are unaffected).
	if _, err := sched.Execute(ctx, json.RawMessage(`{"expression":"0 9 * * *","prompt":"x"}`)); err != nil {
		t.Fatalf("plain schedule without validator: %v", err)
	}
}

func TestCronNoOverrideBackwardCompatible(t *testing.T) {
	sched, list, _ := cronOverrideTools(nil)
	ctx := cronChatCtx(42, 42)
	out := mustCronSchedule(t, sched, ctx, "0 9 * * *", "brief me")
	_ = out
	listOut, err := list.Execute(ctx, json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("cron_list: %v", err)
	}
	if strings.Contains(listOut, `"provider"`) || strings.Contains(listOut, `"model"`) {
		t.Errorf("job without override lists provider/model fields: %s", listOut)
	}
	// An old cron.json entry (no provider/model keys) loads valid.
	doc := validateCronJobs([]*CronJob{{
		ID: "cron_old", ChatID: 42, Requester: 42, Expression: "0 9 * * *",
		Prompt: "old", CreatedAt: "2026-01-01T00:00:00Z", NextRun: "2026-01-02T09:00:00Z",
	}}, 42)
	if len(doc.validJobs()) != 1 {
		t.Errorf("legacy job without override fields quarantined: %+v", doc.quarantined())
	}
}

func TestCronHandEditedBadOverrideQuarantined(t *testing.T) {
	base := CronJob{
		ID: "cron_bad", ChatID: 42, Requester: 42, Expression: "0 9 * * *",
		Prompt: "x", CreatedAt: "2026-01-01T00:00:00Z", NextRun: "2026-01-02T09:00:00Z",
	}
	for _, mutate := range []func(*CronJob){
		func(j *CronJob) { j.Provider = "openai" },                 // provider without model
		func(j *CronJob) { j.Model = "m" },                         // model without provider
		func(j *CronJob) { j.Provider, j.Model = "openai", "a b" }, // whitespace model
		func(j *CronJob) { j.Provider, j.Model = "openai", strings.Repeat("m", 201) },
	} {
		j := base
		mutate(&j)
		doc := validateCronJobs([]*CronJob{&j}, 42)
		if len(doc.validJobs()) != 0 || len(doc.quarantined()) != 1 {
			t.Errorf("bad override %+v: valid=%d quarantined=%d, want quarantined", j, len(doc.validJobs()), len(doc.quarantined()))
		}
	}
}

func TestCronEnableRevalidatesOverride(t *testing.T) {
	store := NewPlanningStore("")
	sched, _, enable := cronOverrideTools(store)
	ctx := cronChatCtx(42, 42)
	out, err := sched.Execute(ctx, json.RawMessage(`{"expression":"0 9 * * *","prompt":"x","provider":"openai","model":"cron-model-x"}`))
	if err != nil {
		t.Fatalf("schedule: %v", err)
	}
	var parsed cronJobOut
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("parse schedule reply: %v", err)
	}
	rewriteCronJob(t, store, ctx, parsed.Job.ID, func(j *CronJob) { j.Disabled = true })
	// Provider removed from config meanwhile: re-enable must fail and
	// the job must stay disabled, not fire into a broken override.
	enable.validateOverride = func(provider, model string) (string, string, error) {
		return "", "", fmt.Errorf("config: provider %q is not configured", provider)
	}
	if _, err := enable.Execute(ctx, json.RawMessage(fmt.Sprintf(`{"job_id":%q}`, parsed.Job.ID))); err == nil {
		t.Fatal("cron_enable with removed provider: got nil error, want rejection")
	}
	dir, key := store.resolveBucket(ctx)
	store.mu.Lock()
	doc, err := loadCronJobs(store, dir, key)
	store.mu.Unlock()
	if err != nil {
		t.Fatalf("loadCronJobs: %v", err)
	}
	if jobs := doc.validJobs(); len(jobs) != 1 || !jobs[0].Disabled {
		t.Errorf("job after failed enable = %+v, want still disabled", jobs)
	}
}
