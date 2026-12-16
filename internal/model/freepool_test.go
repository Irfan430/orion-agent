// M-H4: native free-pool router tests. All network behaviour runs
// against a fake OpenRouter (httptest): /models catalog + chat
// completions, scripted per model. No real keys, no live calls.
package model

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeFreePool is a scripted OpenRouter stand-in.
type fakeFreePool struct {
	mu          sync.Mutex
	catalog     string // /models body
	catalogCode int    // 0 = 200
	// chatStatus scripts a status per model id (default 200).
	chatStatus map[string]int
	// streamBody scripts an SSE body per model id for stream calls.
	streamBody map[string]string
	modelCalls int
	chatModels []string // model id of every chat/stream attempt, in order
	authSeen   string
}

func (f *fakeFreePool) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/models", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.modelCalls++
		f.authSeen = r.Header.Get("Authorization")
		code, body := f.catalogCode, f.catalog
		f.mu.Unlock()
		if code != 0 && code != http.StatusOK {
			w.WriteHeader(code)
			fmt.Fprint(w, `{"error":{"message":"catalog down"}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, body)
	})
	mux.HandleFunc("/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model  string `json:"model"`
			Stream bool   `json:"stream"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.mu.Lock()
		f.chatModels = append(f.chatModels, req.Model)
		status := f.chatStatus[req.Model]
		sse, hasSSE := f.streamBody[req.Model]
		f.mu.Unlock()
		if status != 0 && status != http.StatusOK {
			w.WriteHeader(status)
			fmt.Fprintf(w, `{"error":{"message":"scripted %d"}}`, status)
			return
		}
		if req.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			if hasSSE {
				fmt.Fprint(w, sse)
				return
			}
			fmt.Fprintf(w, "data: {\"model\":%q,\"choices\":[{\"delta\":{\"content\":\"hi from %s\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", req.Model, req.Model)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"model":%q,"choices":[{"message":{"role":"assistant","content":"hi from %s"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":3,"total_tokens":13}}`, req.Model, req.Model)
	})
	return mux
}

func (f *fakeFreePool) calls() (models int, chats []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.modelCalls, append([]string(nil), f.chatModels...)
}

func (f *fakeFreePool) setCatalog(code int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.catalogCode, f.catalog = code, body
}

// catalogJSON builds a /models body from raw model objects.
func catalogJSON(models ...string) string {
	return `{"data":[` + strings.Join(models, ",") + `]}`
}

// freeModel is one catalog entry: 0/0 pricing, tool-capable, 128k.
func freeModel(id string) string {
	return fmt.Sprintf(`{"id":%q,"context_length":131072,"pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools","tool_choice"],"architecture":{"input_modalities":["text"]}}`, id)
}

// newPoolProvider builds a pool provider isolated from every
// other test (test/CI S2, census entry 6): the API key carries
// the test name as a nonce, so the registry key (BaseURL +
// credential hash) can never collide with another test's state
// even when httptest reuses a closed server's port, while
// providers built inside one test still share state as
// production does. Cleanup clears the registry so global
// usage-line assertions and -count reruns start clean. Do not
// use from t.Parallel tests (this package has none): the clear
// is process-global.
func newPoolProvider(t *testing.T, srv *httptest.Server, fp FreePoolConfig) *freePoolProvider {
	t.Helper()
	t.Cleanup(ClearFreePoolRegistry)
	if !fp.Enabled {
		fp.Enabled = true
	}
	p, err := NewProvider(ProviderConfig{
		Name: "openrouter", APIKey: "test-fake-key-" + t.Name(), BaseURL: srv.URL,
		Model: "vendor/paid-model", FreePool: fp,
	})
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	rp, ok := p.(*freePoolProvider)
	if !ok {
		t.Fatalf("NewProvider returned %T, want *freePoolProvider", p)
	}
	rp.jitter = func() float64 { return 0 }
	return rp
}

func toolReq() ChatRequest {
	return ChatRequest{
		Messages: []Message{{Role: "user", Content: "hello"}},
		Tools:    []ToolDefinition{{Name: "noop", Parameters: map[string]any{"type": "object"}}},
	}
}

// The never-paid guarantee: only 0/0-priced, tool-capable,
// big-enough models are ever attempted — paid, dynamic (-1),
// missing-pricing, add-on-priced, tool-less and tiny-context
// entries are all excluded, and the pinned paid model in config
// is never attempted while the pool is on.
func TestFreePoolNeverAttemptsPaidOrIneligible(t *testing.T) {
	fake := &fakeFreePool{catalog: catalogJSON(
		`{"id":"vendor/paid-model","context_length":131072,"pricing":{"prompt":"0.000001","completion":"0.000002"},"supported_parameters":["tools"]}`,
		`{"id":"vendor/dynamic","context_length":131072,"pricing":{"prompt":"-1","completion":"-1"},"supported_parameters":["tools"]}`,
		`{"id":"vendor/no-pricing","context_length":131072,"supported_parameters":["tools"]}`,
		`{"id":"vendor/addon-priced:free","context_length":131072,"pricing":{"prompt":"0","completion":"0","web_search":"0.01"},"supported_parameters":["tools"]}`,
		`{"id":"vendor/no-tools:free","context_length":131072,"pricing":{"prompt":"0","completion":"0"},"supported_parameters":["temperature"]}`,
		`{"id":"vendor/tiny:free","context_length":8192,"pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools"]}`,
		freeModel("vendor/good:free"),
	)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{})

	resp, err := rp.Chat(context.Background(), toolReq())
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.ServingModel != "vendor/good:free" {
		t.Errorf("ServingModel = %q, want vendor/good:free", resp.ServingModel)
	}
	_, chats := fake.calls()
	if len(chats) != 1 || chats[0] != "vendor/good:free" {
		t.Errorf("chat attempts = %v, want only [vendor/good:free]", chats)
	}
	fake.mu.Lock()
	auth := fake.authSeen
	fake.mu.Unlock()
	if !strings.HasPrefix(auth, "Bearer test-fake-key-") {
		t.Errorf("catalog Authorization = %q, want the configured key (keyless catalog may omit pricing)", auth)
	}
	if rp.Name() != "openrouter" || rp.ModelName() != FreePoolModelName {
		t.Errorf("Name/ModelName = %q/%q, want openrouter/%q", rp.Name(), rp.ModelName(), FreePoolModelName)
	}
}

// Empty pool (catalog has no eligible free model): honest error,
// zero chat attempts — never a silent fall back to the pinned
// (paid) model.
func TestFreePoolEmptyPoolErrorsWithoutPaidFallback(t *testing.T) {
	fake := &fakeFreePool{catalog: catalogJSON(
		`{"id":"vendor/paid-model","context_length":131072,"pricing":{"prompt":"0.000001","completion":"0.000002"},"supported_parameters":["tools"]}`,
	)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{})

	if _, err := rp.Chat(context.Background(), toolReq()); err == nil {
		t.Fatal("Chat succeeded with an empty free pool, want error")
	} else if !strings.Contains(err.Error(), "free pool") {
		t.Errorf("error = %v, want it to name the free pool", err)
	}
	if _, chats := fake.calls(); len(chats) != 0 {
		t.Errorf("chat attempts = %v, want none (no paid fallback)", chats)
	}
}

// Discovery failure with no prior snapshot: error, no chat call.
func TestFreePoolDiscoveryFailureErrors(t *testing.T) {
	fake := &fakeFreePool{catalogCode: http.StatusInternalServerError}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{})

	if _, err := rp.Chat(context.Background(), toolReq()); err == nil {
		t.Fatal("Chat succeeded despite catalog failure, want error")
	}
	if _, chats := fake.calls(); len(chats) != 0 {
		t.Errorf("chat attempts = %v, want none", chats)
	}
}

// Rate-limit storm bound: at most max_attempts models per call,
// each once; failed models cool down so the next call uses the
// remaining model; with every model cooled the call fails fast
// with no new attempts and classifies FailoverNone (pool
// failures never fail over to a paid provider).
func TestFreePoolBoundedAttemptsAndCooldown(t *testing.T) {
	fake := &fakeFreePool{
		catalog: catalogJSON(freeModel("a/m1:free"), freeModel("a/m2:free"), freeModel("a/m3:free")),
		chatStatus: map[string]int{
			"a/m1:free": 429, "a/m2:free": 429, "a/m3:free": 429,
		},
	}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{MaxAttempts: 2, CooldownSeconds: 300})

	if _, err := rp.Chat(context.Background(), toolReq()); err == nil {
		t.Fatal("first Chat succeeded, want error")
	}
	_, chats := fake.calls()
	if len(chats) != 2 {
		t.Fatalf("attempts = %v, want exactly max_attempts=2", chats)
	}
	if chats[0] == chats[1] {
		t.Errorf("attempts = %v, want distinct models", chats)
	}

	// Second call: only the un-cooled third model is attempted.
	if _, err := rp.Chat(context.Background(), toolReq()); err == nil {
		t.Fatal("second Chat succeeded, want error")
	}
	_, chats = fake.calls()
	if len(chats) != 3 {
		t.Fatalf("attempts after second call = %v, want 3 total (cooled models skipped)", chats)
	}

	// Third call: all cooled — fail fast, no calls, no failover.
	_, err := rp.Chat(context.Background(), toolReq())
	if err == nil {
		t.Fatal("third Chat succeeded, want all-cooled error")
	}
	if got := ClassifyProviderError(err); got != FailoverNone {
		t.Errorf("ClassifyProviderError(all-cooled) = %v, want none (never fail over to a paid provider)", got)
	}
	if _, chats = fake.calls(); len(chats) != 3 {
		t.Errorf("attempts after all-cooled call = %v, want still 3 (fail fast)", chats)
	}
}

// Auth failure is a key problem, not a model problem: abort at
// once instead of burning the pool against a bad key.
func TestFreePoolAuthAbortsImmediately(t *testing.T) {
	fake := &fakeFreePool{
		catalog:    catalogJSON(freeModel("a/m1:free"), freeModel("a/m2:free")),
		chatStatus: map[string]int{"a/m1:free": 401, "a/m2:free": 401},
	}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{MaxAttempts: 4})

	_, err := rp.Chat(context.Background(), toolReq())
	if err == nil {
		t.Fatal("Chat succeeded, want auth error")
	}
	if got := ClassifyProviderError(err); got != FailoverNone {
		t.Errorf("class = %v, want none (pool auth failure never fails over to a paid provider)", got)
	}
	if _, chats := fake.calls(); len(chats) != 1 {
		t.Errorf("attempts = %v, want exactly 1 (auth aborts rotation)", chats)
	}
}

// Health scoring: proven-good ranks above unseen, unseen above
// proven-bad; tool success breaks ties on tool turns; latency
// matters. Deterministic tie-break: larger context, then id.
func TestFreePoolHealthScoringOrder(t *testing.T) {
	now := time.Now()
	mk := func(id string, ctxLen int) freePoolModel {
		return freePoolModel{ID: id, ContextTokens: ctxLen, ToolCapable: true}
	}
	stats := map[string]*freePoolModelStat{
		"good:free":   {Attempts: 10, Successes: 10, ToolAttempts: 10, ToolSuccesses: 10, LatencyEWMAms: 800},
		"bad:free":    {Attempts: 10, Successes: 1, ToolAttempts: 10, ToolSuccesses: 1, LatencyEWMAms: 800},
		"slow:free":   {Attempts: 10, Successes: 10, ToolAttempts: 10, ToolSuccesses: 10, LatencyEWMAms: 60000},
		"notool:free": {Attempts: 10, Successes: 10, ToolAttempts: 10, ToolSuccesses: 0, LatencyEWMAms: 800},
	}
	models := []freePoolModel{
		mk("bad:free", 131072), mk("unseen:free", 131072), mk("good:free", 131072),
		mk("slow:free", 131072), mk("notool:free", 131072),
	}
	ranked := rankFreePoolModels(models, stats, true, now)
	got := make([]string, len(ranked))
	for i, m := range ranked {
		got[i] = m.ID
	}
	if got[0] != "good:free" {
		t.Errorf("ranked = %v, want proven-good first", got)
	}
	if got[len(got)-1] != "bad:free" {
		t.Errorf("ranked = %v, want proven-bad last", got)
	}
	pos := map[string]int{}
	for i, id := range got {
		pos[id] = i
	}
	if pos["unseen:free"] > pos["bad:free"] || pos["good:free"] > pos["unseen:free"] {
		t.Errorf("ranked = %v, want good < unseen < bad", got)
	}
	if pos["good:free"] > pos["slow:free"] {
		t.Errorf("ranked = %v, want fast proven above slow proven", got)
	}
	if pos["good:free"] > pos["notool:free"] {
		t.Errorf("ranked = %v, want tool-proven above tool-failing on a tool turn", got)
	}
	// Cooled models are excluded from ranking entirely.
	stats["good:free"].CooldownUntil = now.Add(time.Minute)
	ranked = rankFreePoolModels(models, stats, true, now)
	for _, m := range ranked {
		if m.ID == "good:free" {
			t.Errorf("cooled model still ranked: %v", ranked)
		}
	}
	// Deterministic tie-break among unseen: larger context first.
	ranked = rankFreePoolModels([]freePoolModel{mk("b:free", 131072), mk("a:free", 262144), mk("c:free", 131072)}, nil, true, now)
	if ranked[0].ID != "a:free" || ranked[1].ID != "b:free" || ranked[2].ID != "c:free" {
		t.Errorf("unseen order = %v, want larger-context first then id", ranked)
	}
}

// Learning integration: a model that failed is deprioritised on
// the next call even after its (short) cooldown expires.
func TestFreePoolLearnsFromFailure(t *testing.T) {
	fake := &fakeFreePool{
		catalog:    catalogJSON(freeModel("a/aaa:free"), freeModel("a/bbb:free")),
		chatStatus: map[string]int{"a/aaa:free": 500},
	}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{MaxAttempts: 4, CooldownSeconds: 10})
	now := time.Now()
	rp.now = func() time.Time { return now }

	resp, err := rp.Chat(context.Background(), toolReq())
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.ServingModel != "a/bbb:free" {
		t.Fatalf("ServingModel = %q, want rotation to a/bbb:free after a/aaa 500", resp.ServingModel)
	}
	// Cooldown (transient: min(cooldown,60s)=10s, jitter 0) expires;
	// health still prefers the proven model.
	now = now.Add(11 * time.Second)
	fake.mu.Lock()
	fake.chatStatus["a/aaa:free"] = 0
	fake.mu.Unlock()
	if _, err := rp.Chat(context.Background(), toolReq()); err != nil {
		t.Fatalf("second Chat: %v", err)
	}
	_, chats := fake.calls()
	if last := chats[len(chats)-1]; last != "a/bbb:free" {
		t.Errorf("attempts = %v, want proven a/bbb:free first after cooldown expiry", chats)
	}
}

// Stream rotation happens only before the first chunk: a setup
// failure rotates, an error after emitted content does not
// (rotating would duplicate output).
func TestFreePoolStreamRotationBoundary(t *testing.T) {
	fake := &fakeFreePool{
		catalog:    catalogJSON(freeModel("a/aaa:free"), freeModel("a/bbb:free")),
		chatStatus: map[string]int{"a/aaa:free": 500},
	}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{})
	var chunks []string
	resp, err := rp.Stream(context.Background(), toolReq(), func(c string) error {
		chunks = append(chunks, c)
		return nil
	})
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if resp.ServingModel != "a/bbb:free" || len(chunks) != 1 {
		t.Errorf("ServingModel/chunks = %q/%v, want a/bbb:free with one chunk", resp.ServingModel, chunks)
	}

	// Error after a chunk: no rotation.
	fake2 := &fakeFreePool{
		catalog: catalogJSON(freeModel("a/aaa:free"), freeModel("a/bbb:free")),
		streamBody: map[string]string{
			"a/aaa:free": "data: {\"model\":\"a/aaa:free\",\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\ndata: {\"error\":{\"message\":\"boom\"}}\n\n",
		},
	}
	srv2 := httptest.NewServer(fake2.handler())
	defer srv2.Close()
	rp2 := newPoolProvider(t, srv2, FreePoolConfig{})
	chunks = nil
	_, err = rp2.Stream(context.Background(), toolReq(), func(c string) error {
		chunks = append(chunks, c)
		return nil
	})
	if err == nil {
		t.Fatal("Stream succeeded despite mid-stream error")
	}
	if _, chats := fake2.calls(); len(chats) != 1 {
		t.Errorf("attempts = %v, want 1 (no rotation after first chunk)", chats)
	}
	if len(chunks) != 1 || chunks[0] != "partial" {
		t.Errorf("chunks = %v, want [partial]", chunks)
	}
}

// require_tools=false widens the pool to tool-less free models.
func TestFreePoolRequireToolsFalseWidensPool(t *testing.T) {
	fake := &fakeFreePool{catalog: catalogJSON(
		`{"id":"vendor/no-tools:free","context_length":131072,"pricing":{"prompt":"0","completion":"0"},"supported_parameters":["temperature"]}`,
	)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	no := false
	rp := newPoolProvider(t, srv, FreePoolConfig{RequireTools: &no})
	resp, err := rp.Chat(context.Background(), ChatRequest{Messages: []Message{{Role: "user", Content: "hi"}}})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.ServingModel != "vendor/no-tools:free" {
		t.Errorf("ServingModel = %q, want vendor/no-tools:free", resp.ServingModel)
	}
}

// Vision turns only attempt image-capable free models; with none
// in the pool the call errors without attempting a text model.
func TestFreePoolVisionFilter(t *testing.T) {
	vision := `{"id":"v/eyes:free","context_length":131072,"pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools"],"architecture":{"input_modalities":["text","image"]}}`
	fake := &fakeFreePool{catalog: catalogJSON(freeModel("a/aaa:free"), vision)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{})
	req := toolReq()
	req.Messages[0].Images = []ImageContent{{Data: []byte{0xFF, 0xD8, 0xFF, 0x00}}}
	resp, err := rp.Chat(context.Background(), req)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.ServingModel != "v/eyes:free" {
		t.Errorf("ServingModel = %q, want vision model v/eyes:free", resp.ServingModel)
	}

	fake2 := &fakeFreePool{catalog: catalogJSON(freeModel("a/aaa:free"))}
	srv2 := httptest.NewServer(fake2.handler())
	defer srv2.Close()
	rp2 := newPoolProvider(t, srv2, FreePoolConfig{})
	if _, err := rp2.Chat(context.Background(), req); err == nil {
		t.Fatal("vision Chat succeeded with no vision model in pool")
	}
	if _, chats := fake2.calls(); len(chats) != 0 {
		t.Errorf("attempts = %v, want none", chats)
	}
}

// A request that fits no pool model's window errors before any
// attempt instead of burning attempts on context 400s.
func TestFreePoolRequestTooLarge(t *testing.T) {
	fake := &fakeFreePool{catalog: catalogJSON(freeModel("a/aaa:free"))}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{})
	req := ChatRequest{Messages: []Message{{Role: "user", Content: strings.Repeat("word ", 200000)}}}
	if _, err := rp.Chat(context.Background(), req); err == nil {
		t.Fatal("oversized Chat succeeded, want error")
	}
	if _, chats := fake.calls(); len(chats) != 0 {
		t.Errorf("attempts = %v, want none", chats)
	}
}

// Shared state: two provider instances for the same endpoint+keys
// (daemon default + per-chat rebuild) share one discovery and one
// health/stats table.
func TestFreePoolSharedStateAcrossInstances(t *testing.T) {
	fake := &fakeFreePool{catalog: catalogJSON(freeModel("a/aaa:free"))}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp1 := newPoolProvider(t, srv, FreePoolConfig{})
	rp2 := newPoolProvider(t, srv, FreePoolConfig{})
	if _, err := rp1.Chat(context.Background(), toolReq()); err != nil {
		t.Fatalf("rp1 Chat: %v", err)
	}
	if _, err := rp2.Chat(context.Background(), toolReq()); err != nil {
		t.Fatalf("rp2 Chat: %v", err)
	}
	if models, _ := fake.calls(); models != 1 {
		t.Errorf("catalog fetches = %d, want 1 (shared snapshot)", models)
	}
	stats, ok := FreePoolStats(rp2)
	if !ok || len(stats) != 1 || stats[0].Attempts != 2 || stats[0].Successes != 2 {
		t.Errorf("stats = %+v ok=%v, want one model with 2 attempts/2 successes", stats, ok)
	}
}

// Refresh: after the TTL the catalog is re-read (pool churn is
// picked up); a failed refresh serves the stale snapshot within
// the grace bound and errors beyond it — a model that stopped
// being free must not be attempted forever on stale pricing.
func TestFreePoolRefreshAndStaleBound(t *testing.T) {
	fake := &fakeFreePool{catalog: catalogJSON(freeModel("a/old:free"))}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{RefreshSeconds: 60})
	now := time.Now()
	rp.now = func() time.Time { return now }

	if _, err := rp.Chat(context.Background(), toolReq()); err != nil {
		t.Fatalf("Chat: %v", err)
	}
	// Churn: old model leaves, new model arrives; past TTL.
	now = now.Add(61 * time.Second)
	fake.setCatalog(0, catalogJSON(freeModel("a/new:free")))
	resp, err := rp.Chat(context.Background(), toolReq())
	if err != nil {
		t.Fatalf("Chat after churn: %v", err)
	}
	if resp.ServingModel != "a/new:free" {
		t.Errorf("ServingModel = %q, want a/new:free after refresh", resp.ServingModel)
	}
	// Catalog down, within stale grace: stale snapshot serves.
	now = now.Add(61 * time.Second)
	fake.setCatalog(http.StatusInternalServerError, "")
	if _, err := rp.Chat(context.Background(), toolReq()); err != nil {
		t.Fatalf("Chat on stale snapshot: %v", err)
	}
	// Beyond the stale bound: refuse rather than trust old pricing.
	now = now.Add(2 * time.Hour)
	if _, err := rp.Chat(context.Background(), toolReq()); err == nil {
		t.Fatal("Chat succeeded on an over-stale snapshot with catalog down, want error")
	}
}

// /usage surface: per-model stats lines name attempts, success
// rate and cooldown state; empty before any pool exists.
func TestFreePoolUsageLines(t *testing.T) {
	fake := &fakeFreePool{
		catalog:    catalogJSON(freeModel("a/aaa:free"), freeModel("a/bbb:free")),
		chatStatus: map[string]int{"a/aaa:free": 429},
	}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{})
	if _, err := rp.Chat(context.Background(), toolReq()); err != nil {
		t.Fatalf("Chat: %v", err)
	}
	lines := FreePoolUsageLines()
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"Free pool", "a/aaa:free", "a/bbb:free", "never paid"} {
		if !strings.Contains(joined, want) {
			t.Errorf("usage lines missing %q:\n%s", want, joined)
		}
	}
	if !strings.Contains(joined, "cooldown") {
		t.Errorf("usage lines should show a/aaa:free cooling down:\n%s", joined)
	}
}

// ContextWindow: conservative before discovery, the smallest
// eligible pool window after it (any model we may pick must fit
// the history budget derived from it).
func TestFreePoolContextWindow(t *testing.T) {
	small := `{"id":"a/small:free","context_length":65536,"pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools"]}`
	fake := &fakeFreePool{catalog: catalogJSON(freeModel("a/big:free"), small)}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{})
	if got := rp.ContextWindow(); got != openRouterUnknownModelWindow {
		t.Errorf("ContextWindow before discovery = %d, want conservative %d", got, openRouterUnknownModelWindow)
	}
	if _, err := rp.Chat(context.Background(), toolReq()); err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if got := rp.ContextWindow(); got != 65536 {
		t.Errorf("ContextWindow after discovery = %d, want smallest eligible 65536", got)
	}
}

// Cancelled context: no attempt, no stat punishment.
func TestFreePoolContextCancelled(t *testing.T) {
	fake := &fakeFreePool{catalog: catalogJSON(freeModel("a/aaa:free"))}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := rp.Chat(ctx, toolReq()); err == nil {
		t.Fatal("Chat with cancelled ctx succeeded")
	}
	if _, chats := fake.calls(); len(chats) != 0 {
		t.Errorf("attempts = %v, want none", chats)
	}
}

// NewProvider gating: pool only on openrouter, key required,
// bounds enforced; disabled pool = plain pinned provider.
func TestFreePoolNewProviderGating(t *testing.T) {
	if _, err := NewProvider(ProviderConfig{Name: "deepseek", APIKey: "k", FreePool: FreePoolConfig{Enabled: true}}); err == nil {
		t.Error("free_pool on deepseek accepted, want error")
	}
	if _, err := NewProvider(ProviderConfig{Name: "openrouter", FreePool: FreePoolConfig{Enabled: true}}); err == nil {
		t.Error("free_pool without API key accepted, want error")
	}
	if _, err := NewProvider(ProviderConfig{Name: "openrouter", APIKey: "k", FreePool: FreePoolConfig{Enabled: true, MaxAttempts: 99}}); err == nil {
		t.Error("max_attempts=99 accepted, want error")
	}
	p, err := NewProvider(ProviderConfig{Name: "openrouter", APIKey: "k", Model: "vendor/paid-model"})
	if err != nil {
		t.Fatalf("pinned NewProvider: %v", err)
	}
	if _, isPool := p.(*freePoolProvider); isPool {
		t.Error("pool disabled but NewProvider returned the router; pinned behaviour must be unchanged")
	}
	if mn, _ := ModelName(p); mn != "vendor/paid-model" {
		t.Errorf("pinned ModelName = %q, want vendor/paid-model", mn)
	}
}

// Concurrent turns share one state table safely (run with -race):
// parallel chats, mixed success/failure, no lost attempts.
func TestFreePoolConcurrentChats(t *testing.T) {
	fake := &fakeFreePool{
		catalog:    catalogJSON(freeModel("a/aaa:free"), freeModel("a/bbb:free")),
		chatStatus: map[string]int{"a/aaa:free": 429},
	}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{})
	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := rp.Chat(context.Background(), toolReq())
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("concurrent Chat: %v", err)
		}
	}
	stats, ok := FreePoolStats(rp)
	if !ok {
		t.Fatal("FreePoolStats not ok")
	}
	total := 0
	for _, rec := range stats {
		total += rec.Attempts
		if rec.Successes+rec.Failures != rec.Attempts {
			t.Errorf("%s: successes+failures != attempts (%+v)", rec.Model, rec)
		}
	}
	_, chats := fake.calls()
	if total != len(chats) {
		t.Errorf("recorded attempts %d != server attempts %d", total, len(chats))
	}
}
