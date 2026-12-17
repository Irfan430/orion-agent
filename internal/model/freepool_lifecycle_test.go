// Per-chat S6 (F-05b): freePoolRegistry per-entry lifecycle.
// Entries are evicted lazily inside freePoolStateFor: idle more
// than 24h, or oldest-idle beyond the 64-entry hard cap, never
// the entry being returned. Touch happens at build and on
// Chat/Stream use (provider clock), so a long-lived actively
// serving provider is never evicted under itself. All times are
// pinned; nothing sleeps.
package model

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// registryHas reports whether st is currently registered.
func registryHas(st *freePoolState) bool {
	freePoolRegistryMu.Lock()
	defer freePoolRegistryMu.Unlock()
	for _, v := range freePoolRegistry {
		if v == st {
			return true
		}
	}
	return false
}

func registryLen() int {
	freePoolRegistryMu.Lock()
	defer freePoolRegistryMu.Unlock()
	return len(freePoolRegistry)
}

// poolCfg builds a distinct registry key per name (the key hashes
// the credential), isolated from other tests by the test name.
func poolCfg(t *testing.T, name string) ProviderConfig {
	t.Helper()
	return ProviderConfig{
		Name:    "openrouter",
		APIKey:  "test-fake-key-" + t.Name() + "-" + name,
		BaseURL: "https://example.invalid/v1",
		Model:   "vendor/paid-model",
	}
}

var lifecycleT0 = time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)

// Idle eviction: an entry untouched for more than 24h is evicted
// by the next build's prune; an entry idle exactly 24h and a
// fresh entry are kept (innocent entries survive).
func TestFreePoolRegistryEvictsIdleOver24h(t *testing.T) {
	t.Cleanup(ClearFreePoolRegistry)
	ClearFreePoolRegistry()
	old := freePoolStateFor(poolCfg(t, "old"), lifecycleT0)
	boundary := freePoolStateFor(poolCfg(t, "boundary"), lifecycleT0.Add(time.Second))
	fresh := freePoolStateFor(poolCfg(t, "fresh"), lifecycleT0.Add(24*time.Hour))
	if !registryHas(old) {
		t.Fatal("old entry evicted at exactly 24h idle, want kept (evict only >24h)")
	}
	trigger := freePoolStateFor(poolCfg(t, "trigger"), lifecycleT0.Add(24*time.Hour+time.Second))
	if registryHas(old) {
		t.Error("entry idle 24h+1s still registered, want evicted")
	}
	if !registryHas(boundary) {
		t.Error("entry idle exactly 24h evicted, want kept")
	}
	if !registryHas(fresh) || !registryHas(trigger) {
		t.Error("fresh/trigger entry evicted, want kept")
	}
}

// Hard cap: the 65th entry evicts the oldest-idle one; the
// registry holds exactly 64 and newer entries stay.
func TestFreePoolRegistryCap64EvictsOldestIdle(t *testing.T) {
	t.Cleanup(ClearFreePoolRegistry)
	ClearFreePoolRegistry()
	states := make([]*freePoolState, 0, 65)
	for i := 0; i < 64; i++ {
		states = append(states, freePoolStateFor(
			poolCfg(t, fmt.Sprintf("cap-%02d", i)),
			lifecycleT0.Add(time.Duration(i)*time.Minute)))
	}
	if got := registryLen(); got != 64 {
		t.Fatalf("registry len at cap = %d, want 64", got)
	}
	sixtyFifth := freePoolStateFor(poolCfg(t, "cap-64"), lifecycleT0.Add(64*time.Minute))
	if got := registryLen(); got != 64 {
		t.Errorf("registry len after 65th build = %d, want 64", got)
	}
	if registryHas(states[0]) {
		t.Error("oldest-idle entry kept past cap, want evicted")
	}
	if !registryHas(states[1]) || !registryHas(states[63]) || !registryHas(sixtyFifth) {
		t.Error("newer entry evicted past cap, want only oldest-idle evicted")
	}
}

// The entry being returned is never evicted, even when it is the
// oldest-idle entry in an over-cap registry.
func TestFreePoolRegistryNeverEvictsReturnedEntry(t *testing.T) {
	t.Cleanup(ClearFreePoolRegistry)
	ClearFreePoolRegistry()
	targetCfg := poolCfg(t, "target")
	target := freePoolStateFor(targetCfg, lifecycleT0)
	// Fill past the cap directly (building 64 more would prune
	// the target before the rebuild under test).
	freePoolRegistryMu.Lock()
	for i := 0; i < 64; i++ {
		st := &freePoolState{stats: map[string]*freePoolModelStat{}}
		st.lastUsed.Store(lifecycleT0.Add(time.Duration(i+1) * time.Minute).UnixNano())
		freePoolRegistry[fmt.Sprintf("fake-%02d", i)] = st
	}
	freePoolRegistryMu.Unlock()
	if got := registryLen(); got != 65 {
		t.Fatalf("registry len before rebuild = %d, want 65", got)
	}
	// Rebuild the target at its original touch time: it stays
	// the oldest-idle entry, so only the never-returned rule
	// can save it.
	got := freePoolStateFor(targetCfg, lifecycleT0)
	if got != target {
		t.Fatal("rebuild returned a different state, want the registered target")
	}
	if !registryHas(target) {
		t.Error("returned entry evicted, want never evicted")
	}
	if n := registryLen(); n != 64 {
		t.Errorf("registry len after rebuild prune = %d, want 64", n)
	}
}

// Touch-on-use (Chat): an entry built at T and used at T+25h
// survives a prune at T+26h with its stats still in /usage,
// while an untouched sibling built at T is evicted by the same
// prune.
func TestFreePoolTouchOnChatUsePreventsEviction(t *testing.T) {
	fake := &fakeFreePool{catalog: catalogJSON(freeModel("vendor/good:free"))}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{})
	ClearFreePoolRegistry()
	// Re-register the provider's state at T as if built then.
	freePoolRegistryMu.Lock()
	freePoolRegistry["used"] = rp.state
	freePoolRegistryMu.Unlock()
	rp.state.lastUsed.Store(lifecycleT0.UnixNano())
	sibling := freePoolStateFor(poolCfg(t, "sibling"), lifecycleT0)
	rp.now = func() time.Time { return lifecycleT0.Add(25 * time.Hour) }
	if _, err := rp.Chat(context.Background(), toolReq()); err != nil {
		t.Fatalf("Chat at T+25h: %v", err)
	}
	freePoolStateFor(poolCfg(t, "trigger"), lifecycleT0.Add(26*time.Hour))
	if !registryHas(rp.state) {
		t.Error("entry used via Chat at T+25h evicted by prune at T+26h, want kept")
	}
	if registryHas(sibling) {
		t.Error("untouched sibling built at T kept past T+26h prune, want evicted")
	}
	lines := FreePoolUsageLines()
	if !strings.Contains(strings.Join(lines, "\n"), "vendor/good:free") {
		t.Errorf("usage lines %v missing used entry's stats, want vendor/good:free", lines)
	}
}

// Touch-on-use (Stream): same leg through the streaming entry.
func TestFreePoolTouchOnStreamUsePreventsEviction(t *testing.T) {
	fake := &fakeFreePool{catalog: catalogJSON(freeModel("vendor/good:free"))}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{})
	ClearFreePoolRegistry()
	freePoolRegistryMu.Lock()
	freePoolRegistry["used"] = rp.state
	freePoolRegistryMu.Unlock()
	rp.state.lastUsed.Store(lifecycleT0.UnixNano())
	sibling := freePoolStateFor(poolCfg(t, "sibling"), lifecycleT0)
	rp.now = func() time.Time { return lifecycleT0.Add(25 * time.Hour) }
	if _, err := rp.Stream(context.Background(), toolReq(), func(string) error { return nil }); err != nil {
		t.Fatalf("Stream at T+25h: %v", err)
	}
	freePoolStateFor(poolCfg(t, "trigger"), lifecycleT0.Add(26*time.Hour))
	if !registryHas(rp.state) {
		t.Error("entry used via Stream at T+25h evicted by prune at T+26h, want kept")
	}
	if registryHas(sibling) {
		t.Error("untouched sibling built at T kept past T+26h prune, want evicted")
	}
}

// In-flight survival: evicting an entry whose provider is still
// alive does not break the provider (it holds the pointer); the
// touch on use does not resurrect the entry, and the next build
// for the same pool relearns from a fresh state.
func TestFreePoolInFlightProviderSurvivesEviction(t *testing.T) {
	fake := &fakeFreePool{catalog: catalogJSON(freeModel("vendor/good:free"))}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{})
	rp.state.lastUsed.Store(lifecycleT0.UnixNano())
	freePoolStateFor(poolCfg(t, "trigger"), lifecycleT0.Add(25*time.Hour))
	if registryHas(rp.state) {
		t.Fatal("idle entry kept past T+25h prune, want evicted before in-flight leg")
	}
	rp.now = func() time.Time { return lifecycleT0.Add(25*time.Hour + 30*time.Minute) }
	resp, err := rp.Chat(context.Background(), toolReq())
	if err != nil {
		t.Fatalf("Chat on evicted in-flight provider: %v", err)
	}
	if resp.ServingModel != "vendor/good:free" {
		t.Errorf("ServingModel = %q, want vendor/good:free", resp.ServingModel)
	}
	if registryHas(rp.state) {
		t.Error("touch-on-use resurrected evicted entry, want registry unchanged")
	}
	rebuilt := freePoolStateFor(rp.cfg, lifecycleT0.Add(26*time.Hour))
	if rebuilt == rp.state {
		t.Error("rebuild after eviction returned orphaned state, want fresh state")
	}
	if !registryHas(rebuilt) {
		t.Error("rebuilt state not registered, want registered")
	}
}
