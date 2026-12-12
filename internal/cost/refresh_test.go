// M-F2 (P3-2): live price fetch where the provider exposes
// pricing (OpenRouter's public /models catalog), dated-table
// fallback with a staleness warning, unknown never $0.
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

func fakeCatalog(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[
			{"id":"vendor/new-model-2026","pricing":{"prompt":"0.000001","completion":"0.000004","input_cache_read":"0.0000001"}},
			{"id":"vendor/brand-new-free:free","pricing":{"prompt":"0","completion":"0"}},
			{"id":"openrouter/auto","pricing":{"prompt":"-1","completion":"-1"}},
			{"id":"vendor/broken","pricing":{"prompt":"soon","completion":"0.1"}}
		]}`)
	}))
}

func TestFetchOpenRouterTablePricesNewModel(t *testing.T) {
	srv := fakeCatalog(t)
	defer srv.Close()
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	live, err := FetchOpenRouterTable(context.Background(), srv.Client(), srv.URL, now)
	if err != nil {
		t.Fatalf("FetchOpenRouterTable: %v", err)
	}
	// A model added after the dated snapshot prices correctly:
	// $1/M in, $4/M out, $0.10/M cache read.
	pr, ok := live.PriceFor("openrouter", "vendor/new-model-2026")
	if !ok {
		t.Fatal("new model not priced from live catalog")
	}
	if pr.InputPerMillion != 1 || pr.OutputPerMillion != 4 || pr.CacheHitPerMillion != 0.1 {
		t.Errorf("price = %+v, want 1/4/0.1 per million", pr)
	}
	usd, ok := live.Estimate("openrouter", "vendor/new-model-2026",
		model.Usage{PromptTokens: 1_000_000, CompletionTokens: 500_000, TotalTokens: 1_500_000}, 0)
	if !ok || usd != 3 {
		t.Errorf("Estimate = %v, %v; want $3, true", usd, ok)
	}
	// Dynamic/negative sentinel pricing (openrouter/auto) and
	// malformed entries are skipped: unknown, never $0 or negative.
	for _, m := range []string{"openrouter/auto", "vendor/broken", "vendor/never-existed"} {
		if _, ok := live.PriceFor("openrouter", m); ok {
			t.Errorf("PriceFor(%q) found, want unknown (never $0)", m)
		}
	}
	// A genuinely free model prices at $0 — that is a price, not unknown.
	if pr, ok := live.PriceFor("openrouter", "vendor/brand-new-free:free"); !ok || pr.InputPerMillion != 0 {
		t.Errorf("free model price = %+v, %v; want $0 known", pr, ok)
	}
	if live.Effective != "2026-12-12" {
		t.Errorf("Effective = %q, want fetch date 2026-12-12", live.Effective)
	}
}

func TestFetchOpenRouterTableErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	if _, err := FetchOpenRouterTable(context.Background(), srv.Client(), srv.URL, time.Now()); err == nil {
		t.Error("HTTP 502: expected error, got nil (caller keeps the dated table)")
	}
}

func TestMergedTableOverlaysLiveOnDated(t *testing.T) {
	srv := fakeCatalog(t)
	defer srv.Close()
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	live, err := FetchOpenRouterTable(context.Background(), srv.Client(), srv.URL, now)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	merged := DefaultTable().Merged(live)
	// Live-only model now prices; dated-only model still prices.
	if _, ok := merged.PriceFor("openrouter", "vendor/new-model-2026"); !ok {
		t.Error("merged table lost the live new model")
	}
	if _, ok := merged.PriceFor("deepseek", "deepseek-chat"); !ok {
		t.Error("merged table lost dated deepseek-chat")
	}
	// The or-free bucket (provider or-free, concrete free model id
	// from the aggregator) prices via the model-only fallback.
	if pr, ok := merged.PriceFor("or-free", "vendor/brand-new-free:free"); !ok || pr.InputPerMillion != 0 {
		t.Errorf("or-free free model = %+v, %v; want $0 known", pr, ok)
	}
	if merged.Effective != "2026-12-12" {
		t.Errorf("merged Effective = %q, want live date", merged.Effective)
	}
	// Merging must not mutate the dated table.
	if _, ok := DefaultTable().PriceFor("openrouter", "vendor/new-model-2026"); ok {
		t.Error("dated table mutated by merge")
	}
}

func TestStalenessWarning(t *testing.T) {
	tbl := DefaultTable() // effective 2026-11-19
	fresh := time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)
	if w := tbl.StalenessWarning(fresh); w != "" {
		t.Errorf("fresh table warning = %q, want none", w)
	}
	stale := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	w := tbl.StalenessWarning(stale)
	if w == "" || !strings.Contains(w, "2026-11-19") {
		t.Errorf("stale warning = %q, want it to name the effective date", w)
	}
}
