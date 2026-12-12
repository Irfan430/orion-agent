// Review fix round 1 for M-F2: P2-2 per-bucket staleness (a live
// refresh must not mask dated-only providers), P3 NaN/Inf prices
// rejected, P3 a genuinely free cache read ("0") kept as a known
// $0 rate instead of dropped to the full input rate.
package cost

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/model"
)

func TestFetchRejectsNaNAndInfPricing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[
			{"id":"vendor/nan-model","pricing":{"prompt":"NaN","completion":"0.000004"}},
			{"id":"vendor/inf-model","pricing":{"prompt":"0.000001","completion":"+Inf"}},
			{"id":"vendor/ok-model","pricing":{"prompt":"0.000001","completion":"0.000004"}}
		]}`)
	}))
	defer srv.Close()
	live, err := FetchOpenRouterTable(context.Background(), srv.Client(), srv.URL, time.Now())
	if err != nil {
		t.Fatalf("FetchOpenRouterTable: %v", err)
	}
	for _, m := range []string{"vendor/nan-model", "vendor/inf-model"} {
		if pr, ok := live.PriceFor("openrouter", m); ok {
			t.Errorf("PriceFor(%q) = %+v, want unknown (NaN/Inf pricing is malformed, never a price)", m, pr)
		}
		if usd, ok := live.Estimate("openrouter", m, model.Usage{PromptTokens: 1000, CompletionTokens: 10, TotalTokens: 1010}, 0); ok {
			t.Errorf("Estimate(%q) = %v, true; want unknown", m, usd)
		}
	}
	if _, ok := live.PriceFor("openrouter", "vendor/ok-model"); !ok {
		t.Error("well-formed entry lost alongside NaN/Inf entries")
	}
}

func TestFetchKeepsFreeCacheReadRate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[
			{"id":"vendor/free-cache","pricing":{"prompt":"0.000001","completion":"0.000004","input_cache_read":"0"}}
		]}`)
	}))
	defer srv.Close()
	live, err := FetchOpenRouterTable(context.Background(), srv.Client(), srv.URL, time.Now())
	if err != nil {
		t.Fatalf("FetchOpenRouterTable: %v", err)
	}
	pr, ok := live.PriceFor("openrouter", "vendor/free-cache")
	if !ok {
		t.Fatal("free-cache model not priced")
	}
	if !pr.CacheHitKnown || pr.CacheHitPerMillion != 0 {
		t.Errorf("price = %+v, want a KNOWN $0 cache-hit rate", pr)
	}
	// 1M prompt tokens, all cache hits: $0, not $1 at input rate.
	usd, ok := live.Estimate("openrouter", "vendor/free-cache", model.Usage{
		PromptTokens:         1_000_000,
		CompletionTokens:     0,
		TotalTokens:          1_000_000,
		PromptCacheHitTokens: 1_000_000,
		CacheReported:        true,
	}, 0)
	if !ok || usd != 0 {
		t.Errorf("Estimate(all cache hits) = %v, %v; want $0, true", usd, ok)
	}
}

// P2-2: after a successful live refresh, a bucket priced from the
// dated table (DeepSeek has no pricing endpoint) must still warn
// stale; a bucket priced live must not.
func TestStalenessWarningPerBucketAfterLiveRefresh(t *testing.T) {
	srv := fakeCatalog(t)
	defer srv.Close()
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	live, err := FetchOpenRouterTable(context.Background(), srv.Client(), srv.URL, now)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	merged := DefaultTable().Merged(live)

	// Live-priced bucket: fresh, no warning.
	if w := merged.StalenessWarning(now, PriceBucket{Provider: "openrouter", Model: "vendor/new-model-2026"}); w != "" {
		t.Errorf("live bucket warning = %q, want none", w)
	}
	// Dated-only bucket: still stale, naming provider/model + date.
	w := merged.StalenessWarning(now, PriceBucket{Provider: "deepseek", Model: "deepseek-chat"})
	if w == "" || !strings.Contains(w, "deepseek") || !strings.Contains(w, "2026-11-19") {
		t.Errorf("dated bucket warning = %q, want it to name deepseek and the dated effective date", w)
	}
	// Mixed buckets: warns, and only about the dated one.
	w = merged.StalenessWarning(now,
		PriceBucket{Provider: "openrouter", Model: "vendor/new-model-2026"},
		PriceBucket{Provider: "anthropic", Model: "claude-sonnet-4-5"})
	if w == "" || !strings.Contains(w, "anthropic") || strings.Contains(w, "new-model") {
		t.Errorf("mixed bucket warning = %q, want anthropic named, live model not", w)
	}
	// Local inference never goes stale.
	if w := merged.StalenessWarning(now, PriceBucket{Provider: "ollama", Model: "llama3.1"}); w != "" {
		t.Errorf("ollama bucket warning = %q, want none (local is $0 by definition)", w)
	}
	// An unknown model under a dated-only provider still warns
	// (judged by the provider's oldest entry date).
	if w := merged.StalenessWarning(now, PriceBucket{Provider: "deepseek", Model: "never-existed"}); w == "" {
		t.Error("unknown deepseek bucket warning = \"\", want dated staleness")
	}
}
