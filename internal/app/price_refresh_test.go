// M-F2 (P3-2): /usage carries a staleness warning when the price
// table is old, and a live catalog refresh prices a model the
// dated table never knew (unknown is never $0 before the refresh).
package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/budget"
	"github.com/irfan/orion/internal/model"
)

func TestUsageLineStalenessAndLiveRefresh(t *testing.T) {
	a := testApp(t)
	defer a.Close()
	a.Budget = budget.New(0)
	// Spend on a model added after the dated snapshot.
	if err := a.Budget.RecordUsageForModel(111, "openrouter", "vendor/new-model-2026",
		model.Usage{PromptTokens: 1_000_000, CompletionTokens: 0, TotalTokens: 1_000_000}, 0); err != nil {
		t.Fatalf("RecordUsageForModel: %v", err)
	}
	got := a.UsageLineForChat(111)
	if !strings.Contains(got, "unknown") {
		t.Errorf("before refresh, new model cost should be unknown, never $0:\n%s", got)
	}
	if !strings.Contains(got, "stale") {
		t.Errorf("/usage should warn the dated price table is stale:\n%s", got)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[{"id":"vendor/new-model-2026","pricing":{"prompt":"0.000001","completion":"0.000004"}}]}`)
	}))
	defer srv.Close()
	if err := a.RefreshPrices(context.Background(), srv.Client(), srv.URL); err != nil {
		t.Fatalf("RefreshPrices: %v", err)
	}
	got = a.UsageLineForChat(111)
	if !strings.Contains(got, "$1.00") {
		t.Errorf("after live refresh, 1M prompt tokens at $1/M should price $1.00:\n%s", got)
	}
	if strings.Contains(got, "stale") {
		t.Errorf("fresh live table should not warn stale:\n%s", got)
	}
}

// P2-2: a live refresh must not mask staleness for a dated-only
// provider bucket — /usage still warns for the DeepSeek spend even
// though the merged table's effective date is fresh.
func TestUsageLineDatedBucketStillWarnsAfterRefresh(t *testing.T) {
	a := testApp(t)
	defer a.Close()
	a.Budget = budget.New(0)
	if err := a.Budget.RecordUsageForModel(111, "deepseek", "deepseek-chat",
		model.Usage{PromptTokens: 1000, CompletionTokens: 100, TotalTokens: 1100}, 0); err != nil {
		t.Fatalf("RecordUsageForModel: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[{"id":"vendor/new-model-2026","pricing":{"prompt":"0.000001","completion":"0.000004"}}]}`)
	}))
	defer srv.Close()
	if err := a.RefreshPrices(context.Background(), srv.Client(), srv.URL); err != nil {
		t.Fatalf("RefreshPrices: %v", err)
	}
	got := a.UsageLineForChat(111)
	if !strings.Contains(got, "stale") || !strings.Contains(got, "deepseek") {
		t.Errorf("/usage should still warn the dated deepseek prices are stale after a live refresh:\n%s", got)
	}
}
