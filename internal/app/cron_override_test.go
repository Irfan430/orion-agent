package app

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/budget"
)

// M-E5 fake-provider proof: a cron override turn runs on the job's
// provider/model (not the chat default), usage is attributed to the
// actual provider/model, and the override never leaks into the
// interactive chat default. fallbackTestApp: default deepseek
// (deepseek-flash), fallback openai (gpt-4o-mini), both fake servers.
func TestCronOverrideTurnRunsOnJobModelAndDoesNotLeak(t *testing.T) {
	a, deepseekSrv, openaiSrv := fallbackTestApp(t)
	defer a.Close()
	const chatID = 7

	reply, stats, err := a.HandleStreamForChatWithProviderOverride(
		context.Background(), chatID, "scheduled brief", nil, "openai", "cron-model-x")
	if err != nil {
		t.Fatalf("override turn: %v", err)
	}
	if !strings.Contains(reply, "from-openai") {
		t.Errorf("reply = %q, want the openai answer", reply)
	}
	if got := openaiSrv.requestModels(); len(got) != 1 || got[0] != "cron-model-x" {
		t.Errorf("openai request models = %v, want [cron-model-x]", got)
	}
	if got := len(deepseekSrv.requests()); got != 0 {
		t.Errorf("deepseek requests = %d, want 0 (override must not touch the default)", got)
	}
	if stats == nil || stats.Provider != "openai" || stats.Model != "cron-model-x" {
		t.Fatalf("stats = %+v, want openai/cron-model-x", stats)
	}
	byModel := a.Budget.DayUsageByModel(chatID)
	if got := byModel[budget.ModelKey{Provider: "openai", Model: "cron-model-x"}].Total; got != 12 {
		t.Errorf("budget openai/cron-model-x = %d, want 12 (actual provider/model attribution)", got)
	}
	// No leak: the chat's interactive route is still the default,
	// in display and in the next turn's actual provider/model.
	if p, m, _ := a.ModelInfoForChat(chatID); p != "deepseek" || m != "deepseek-flash" {
		t.Errorf("ModelInfoForChat after override = %s/%s, want deepseek/deepseek-flash", p, m)
	}
	reply2, stats2, err := a.HandleStreamForChat(context.Background(), chatID, "hello again", nil)
	if err != nil {
		t.Fatalf("interactive turn after override: %v", err)
	}
	if !strings.Contains(reply2, "from-deepseek") || stats2.Provider != "deepseek" || stats2.Model != "deepseek-flash" {
		t.Errorf("interactive turn = %q stats=%+v, want deepseek/deepseek-flash", reply2, stats2)
	}
	if got := deepseekSrv.requestModels(); len(got) != 1 || got[0] != "deepseek-flash" {
		t.Errorf("deepseek request models = %v, want [deepseek-flash]", got)
	}
}

// M-E5 pin semantics: an override job does NOT fail over through the
// daemon fallback chain. A failing override provider fails the turn
// (the scheduler backs off/disables the job) instead of silently
// spending on a different provider the job never named.
func TestCronOverrideTurnDoesNotFailOver(t *testing.T) {
	a, deepseekSrv, openaiSrv := fallbackTestApp(t)
	defer a.Close()
	openaiSrv.setFail(402, `{"error":{"message":"Insufficient Balance","type":"insufficient_quota"}}`)
	const chatID = 7

	_, stats, err := a.HandleStreamForChatWithProviderOverride(
		context.Background(), chatID, "scheduled brief", nil, "openai", "cron-model-x")
	if err == nil {
		t.Fatal("override turn on failing provider: got nil error, want the provider failure (no failover)")
	}
	if got := len(deepseekSrv.requests()); got != 0 {
		t.Errorf("deepseek requests = %d, want 0 (pinned override must not fail over to the chain)", got)
	}
	if stats != nil && len(stats.FallbackHops) != 0 {
		t.Errorf("stats.FallbackHops = %+v, want none", stats.FallbackHops)
	}
	// The chat default is untouched and still serves interactively.
	if p, m, _ := a.ModelInfoForChat(chatID); p != "deepseek" || m != "deepseek-flash" {
		t.Errorf("ModelInfoForChat after failed override = %s/%s, want deepseek/deepseek-flash", p, m)
	}
	reply, _, err := a.HandleStreamForChat(context.Background(), chatID, "hello", nil)
	if err != nil || !strings.Contains(reply, "from-deepseek") {
		t.Errorf("interactive turn after failed override = %q err=%v, want deepseek answer", reply, err)
	}
}

// A job whose provider was removed from config after scheduling fails
// its turn explicitly — it never silently runs on the chat default.
func TestCronOverrideTurnUnknownProviderFailsExplicitly(t *testing.T) {
	a, deepseekSrv, openaiSrv := fallbackTestApp(t)
	defer a.Close()
	const chatID = 7
	_, _, err := a.HandleStreamForChatWithProviderOverride(
		context.Background(), chatID, "scheduled brief", nil, "anthropic", "claude-x")
	if err == nil {
		t.Fatal("override turn with unconfigured/keyless provider: got nil error")
	}
	if len(deepseekSrv.requests()) != 0 || len(openaiSrv.requests()) != 0 {
		t.Errorf("requests deepseek=%d openai=%d, want 0/0 (no silent default run)",
			len(deepseekSrv.requests()), len(openaiSrv.requests()))
	}
}

// A pending --once route belongs to the next INTERACTIVE turn: a cron
// override turn in between must not consume it.
func TestCronOverrideDoesNotConsumePendingOnce(t *testing.T) {
	a, deepseekSrv, openaiSrv := fallbackTestApp(t)
	defer a.Close()
	const chatID = 7
	if err := a.SwitchOnceForChat(chatID, "openai"); err != nil {
		t.Fatalf("SwitchOnceForChat: %v", err)
	}
	if _, _, err := a.HandleStreamForChatWithProviderOverride(
		context.Background(), chatID, "scheduled brief", nil, "deepseek", "cron-model-y"); err != nil {
		t.Fatalf("override turn: %v", err)
	}
	if got := deepseekSrv.requestModels(); len(got) != 1 || got[0] != "cron-model-y" {
		t.Fatalf("deepseek models after cron turn = %v, want [cron-model-y]", got)
	}
	reply, stats, err := a.HandleStreamForChat(context.Background(), chatID, "once please", nil)
	if err != nil {
		t.Fatalf("interactive turn: %v", err)
	}
	if !strings.Contains(reply, "from-openai") || stats.Provider != "openai" {
		t.Errorf("interactive turn after cron = %q stats=%+v, want the pending --once openai turn", reply, stats)
	}
	if got := openaiSrv.requestModels(); len(got) != 1 || got[0] != "gpt-4o-mini" {
		t.Errorf("openai models = %v, want [gpt-4o-mini]", got)
	}
	// And the turn after that is back on the default.
	if _, stats, err := a.HandleStreamForChat(context.Background(), chatID, "back to normal", nil); err != nil || stats.Provider != "deepseek" {
		t.Errorf("second interactive turn stats=%+v err=%v, want deepseek", stats, err)
	}
}

// The schedule-time validator the app injects into cron_schedule
// resolves through live config and builds the provider (key check),
// returning the canonical pair to store.
func TestCronOverrideValidator(t *testing.T) {
	a, _, _ := fallbackTestApp(t)
	defer a.Close()
	validate := cronOverrideValidator(a.Config)
	if p, m, err := validate("OpenAI", ""); err != nil || p != "openai" || m != "gpt-4o-mini" {
		t.Errorf("validate(openai,\"\") = %q/%q err=%v", p, m, err)
	}
	if p, m, err := validate("openai", "vendor/model-x"); err != nil || p != "openai" || m != "vendor/model-x" {
		t.Errorf("validate slash model = %q/%q err=%v", p, m, err)
	}
	if _, _, err := validate("nope", "m"); err == nil {
		t.Error("validate unknown provider: want error")
	}
	if _, _, err := validate("anthropic", "claude-x"); err == nil {
		t.Error("validate keyless provider: want error")
	}
}
