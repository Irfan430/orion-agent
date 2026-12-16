// M-H4 app wiring: free_pool conversion, explicit-pin rule,
// ModelDetail line, expensive-switch exemption.
package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/config"
	"github.com/irfan/orion/internal/model"
)

func freePoolApp(t *testing.T) *App {
	t.Helper()
	a := testApp(t)
	entry := a.Config.Providers["openrouter"]
	entry.APIKey = "test-fake-key"
	entry.Model = "meta/muse-ember-1.1:free"
	entry.FreePool = &config.FreePoolConfig{Enabled: true, MaxAttempts: 3}
	a.Config.Providers["openrouter"] = entry
	return a
}

// Bare openrouter route keeps the pool; an explicit different
// model pins (pool off in the returned entry, so a global switch
// persists the pin).
func TestFreePoolBuildEntryPinRule(t *testing.T) {
	a := freePoolApp(t)
	defer a.Close()

	p, entry, _, err := a.resolveProvider("openrouter")
	if err != nil {
		t.Fatalf("resolveProvider(openrouter): %v", err)
	}
	if mn, _ := model.ModelName(p); mn != model.FreePoolModelName {
		t.Errorf("bare route ModelName = %q, want %q (pool)", mn, model.FreePoolModelName)
	}
	if entry.FreePool == nil || !entry.FreePool.Enabled {
		t.Errorf("bare route entry free_pool = %+v, want still enabled", entry.FreePool)
	}

	p, entry, _, err = a.resolveProviderPair("openrouter", "vendor/paid-model")
	if err != nil {
		t.Fatalf("resolveProviderPair(pin): %v", err)
	}
	if mn, _ := model.ModelName(p); mn != "vendor/paid-model" {
		t.Errorf("pin route ModelName = %q, want vendor/paid-model", mn)
	}
	if entry.FreePool == nil || entry.FreePool.Enabled {
		t.Errorf("pin entry free_pool = %+v, want present but disabled (persistable pin)", entry.FreePool)
	}
	// The stored config entry is untouched by a build.
	if stored := a.Config.Providers["openrouter"]; stored.FreePool == nil || !stored.FreePool.Enabled {
		t.Errorf("stored free_pool mutated by build: %+v", stored.FreePool)
	}
}

func TestFreePoolModelDetailAndCostWarning(t *testing.T) {
	a := freePoolApp(t)
	defer a.Close()

	detail := a.ModelDetail()
	if !strings.Contains(detail, "Free pool: native router ON") || !strings.Contains(detail, "never paid") {
		t.Errorf("ModelDetail missing free-pool line:\n%s", detail)
	}
	// Switching to the pool route never warns expensive, even
	// though the pinned model may price above the current one.
	if warn, msg := a.ExpensiveSwitchWarning("ollama", "llama3.1", "openrouter"); warn {
		t.Errorf("pool switch warned: %s", msg)
	}
}

// Conversion carries every free_pool field across the mirror.
func TestModelProviderConfigCarriesFreePool(t *testing.T) {
	no := false
	out := ModelProviderConfig(config.ProviderConfig{
		Name: "openrouter", APIKey: "k", Model: "m",
		FreePool: &config.FreePoolConfig{
			Enabled: true, MaxAttempts: 2, RefreshSeconds: 120,
			CooldownSeconds: 60, RequireTools: &no,
		},
	})
	fp := out.FreePool
	if !fp.Enabled || fp.MaxAttempts != 2 || fp.RefreshSeconds != 120 ||
		fp.CooldownSeconds != 60 || fp.RequireTools == nil || *fp.RequireTools {
		t.Errorf("converted free_pool = %+v, want all fields carried", fp)
	}
	if out := ModelProviderConfig(config.ProviderConfig{Name: "ollama"}); out.FreePool.Enabled {
		t.Errorf("nil free_pool converted to enabled: %+v", out.FreePool)
	}
}

// P2 pin persistence: a global explicit-model switch persists
// pool-off WITH the pin — after a restart (config reload) and
// after a bare provider switch the pin must not silently become
// the pool again.
func TestFreePoolSwitchProviderPersistsPin(t *testing.T) {
	a := freePoolApp(t)
	defer a.Close()

	if err := a.SwitchProvider("openrouter/paid-model-x"); err != nil {
		t.Fatalf("SwitchProvider(pin): %v", err)
	}
	if mn, _ := model.ModelName(a.Provider); mn != "paid-model-x" {
		t.Fatalf("provider model after pin switch = %q, want paid-model-x", mn)
	}
	stored := a.Config.Providers["openrouter"]
	if stored.Model != "paid-model-x" {
		t.Errorf("stored model = %q, want paid-model-x", stored.Model)
	}
	if stored.FreePool == nil || stored.FreePool.Enabled {
		t.Errorf("stored free_pool = %+v, want present but disabled (pool-off persisted with pin)", stored.FreePool)
	}
	// Restart: reload the saved config from disk.
	reloaded, err := config.Load(filepath.Join(a.Config.DataDir, "config.json"))
	if err != nil {
		t.Fatalf("config.Load(saved): %v", err)
	}
	entry := reloaded.Providers["openrouter"]
	if entry.Model != "paid-model-x" || entry.FreePool == nil || entry.FreePool.Enabled {
		t.Errorf("reloaded entry model=%q free_pool=%+v, want pin with pool disabled", entry.Model, entry.FreePool)
	}
	// Bare switch afterwards keeps the pin, never resurrects pool.
	if err := a.SwitchProvider("openrouter"); err != nil {
		t.Fatalf("SwitchProvider(bare): %v", err)
	}
	if mn, _ := model.ModelName(a.Provider); mn != "paid-model-x" {
		t.Errorf("provider model after bare switch = %q, want paid-model-x (pin must not drop)", mn)
	}
}

// P2 chat-override class: a per-chat pin persists pool-off, so
// it stays a pin even after the configured model later becomes
// the pinned model (which would otherwise make the override
// indistinguishable from a bare pool route) and after restart.
func TestFreePoolChatOverridePinSurvives(t *testing.T) {
	a := freePoolApp(t)
	defer a.Close()
	if err := a.SwitchProviderForChat(7, "openrouter/paid-model-x"); err != nil {
		t.Fatalf("SwitchProviderForChat(pin): %v", err)
	}
	// Configured model becomes the pinned model (global pin or
	// config edit): the chat override must remain a pin.
	entry := a.Config.Providers["openrouter"]
	entry.Model = "paid-model-x"
	a.Config.Providers["openrouter"] = entry

	cs, err := a.chatSessionFor(7)
	if err != nil {
		t.Fatalf("chatSessionFor: %v", err)
	}
	a.chatsMu.Lock()
	p, _, _, err := a.buildChatProviderLocked(cs)
	a.chatsMu.Unlock()
	if err != nil {
		t.Fatalf("buildChatProviderLocked: %v", err)
	}
	if mn, _ := model.ModelName(p); mn != "paid-model-x" {
		t.Errorf("chat provider model = %q, want paid-model-x pin (not %q pool)", mn, model.FreePoolModelName)
	}

	// Restart on the same data dir: override file carries pool-off.
	a2 := testAppOnDir(t, a.Config.DataDir)
	defer a2.Close()
	e2 := a2.Config.Providers["openrouter"]
	e2.APIKey = "test-fake-key"
	e2.Model = "paid-model-x"
	e2.FreePool = &config.FreePoolConfig{Enabled: true, MaxAttempts: 3}
	a2.Config.Providers["openrouter"] = e2
	cs2, err := a2.chatSessionFor(7)
	if err != nil {
		t.Fatalf("chatSessionFor after restart: %v", err)
	}
	a2.chatsMu.Lock()
	p2, _, _, err := a2.buildChatProviderLocked(cs2)
	a2.chatsMu.Unlock()
	if err != nil {
		t.Fatalf("buildChatProviderLocked after restart: %v", err)
	}
	if mn, _ := model.ModelName(p2); mn != "paid-model-x" {
		t.Errorf("chat provider model after restart = %q, want paid-model-x pin", mn)
	}
}

// P3: /usage pool lines disappear when the pool is off in
// config, and a global switch away from the pool clears the
// registry.
func TestFreePoolUsageLinesClearedWhenOffOrSwitched(t *testing.T) {
	t.Cleanup(model.ClearFreePoolRegistry) // S2: registry is process-global
	mux := http.NewServeMux()
	mux.HandleFunc("/models", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[{"id":"a/good:free","context_length":131072,"pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools"]}]}`)
	})
	mux.HandleFunc("/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"model":"a/good:free","choices":[{"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	p, err := model.NewProvider(model.ProviderConfig{
		Name: "openrouter", APIKey: "test-fake-key-" + t.Name(), BaseURL: srv.URL,
		Model: "vendor/paid", FreePool: model.FreePoolConfig{Enabled: true},
	})
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	if _, err := p.Chat(context.Background(), model.ChatRequest{
		Messages: []model.Message{{Role: "user", Content: "hi"}},
	}); err != nil {
		t.Fatalf("pool Chat: %v", err)
	}

	a := freePoolApp(t)
	defer a.Close()
	if usage := a.UsageLineForChat(1); !strings.Contains(usage, "Free pool") {
		t.Fatalf("usage missing free-pool lines while pool on:\n%s", usage)
	}
	// Pool off in config: lines gone even though registry has data.
	entry := a.Config.Providers["openrouter"]
	fp := *entry.FreePool
	fp.Enabled = false
	entry.FreePool = &fp
	a.Config.Providers["openrouter"] = entry
	if usage := a.UsageLineForChat(1); strings.Contains(usage, "Free pool") {
		t.Errorf("usage still shows free-pool lines with pool off:\n%s", usage)
	}
	// Global switch away clears the registry itself.
	if err := a.SwitchProvider("ollama"); err != nil {
		t.Fatalf("SwitchProvider(ollama): %v", err)
	}
	if lines := model.FreePoolUsageLines(); len(lines) != 0 {
		t.Errorf("FreePoolUsageLines after switch away = %v, want cleared", lines)
	}
}

// Fix round 2 P2: a bare per-chat pool route ("openrouter"
// with the pool on) must stay a pool route after the
// configured model changes and after a restart — persisting
// the configured model as the override would turn it into a
// pin (pin rule disables the pool) on the next build.
func TestFreePoolChatOverrideBarePoolSurvives(t *testing.T) {
	a := freePoolApp(t)
	defer a.Close()
	entry := a.Config.Providers["openrouter"]
	entry.Model = "vendor/paid-configured"
	a.Config.Providers["openrouter"] = entry

	if err := a.SwitchProviderForChat(7, "openrouter"); err != nil {
		t.Fatalf("SwitchProviderForChat(bare pool): %v", err)
	}
	cs, err := a.chatSessionFor(7)
	if err != nil {
		t.Fatalf("chatSessionFor: %v", err)
	}
	if _, modelName, poolOff, err := readChatProviderOverride(cs.dir); err != nil || modelName != "" || poolOff {
		t.Errorf("persisted override model=%q poolOff=%v err=%v, want empty model (bare pool route, not a pin)", modelName, poolOff, err)
	}

	// Configured model changes: the chat must remain on the pool.
	entry = a.Config.Providers["openrouter"]
	entry.Model = "vendor/other-paid"
	a.Config.Providers["openrouter"] = entry
	a.chatsMu.Lock()
	p, _, _, err := a.buildChatProviderLocked(cs)
	a.chatsMu.Unlock()
	if err != nil {
		t.Fatalf("buildChatProviderLocked: %v", err)
	}
	if mn, _ := model.ModelName(p); mn != model.FreePoolModelName {
		t.Errorf("chat provider model after configured-model change = %q, want %q pool (bare route must not become a paid pin)", mn, model.FreePoolModelName)
	}

	// Restart on the same data dir, configured model changed.
	a2 := testAppOnDir(t, a.Config.DataDir)
	defer a2.Close()
	e2 := a2.Config.Providers["openrouter"]
	e2.APIKey = "test-fake-key"
	e2.Model = "vendor/other-paid"
	e2.FreePool = &config.FreePoolConfig{Enabled: true, MaxAttempts: 3}
	a2.Config.Providers["openrouter"] = e2
	cs2, err := a2.chatSessionFor(7)
	if err != nil {
		t.Fatalf("chatSessionFor after restart: %v", err)
	}
	a2.chatsMu.Lock()
	p2, _, _, err := a2.buildChatProviderLocked(cs2)
	a2.chatsMu.Unlock()
	if err != nil {
		t.Fatalf("buildChatProviderLocked after restart: %v", err)
	}
	if mn, _ := model.ModelName(p2); mn != model.FreePoolModelName {
		t.Errorf("chat provider model after restart = %q, want %q pool", mn, model.FreePoolModelName)
	}
}
