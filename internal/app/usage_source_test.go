// M-F10 (P3-11): budget accounting charges provider-reported
// usage where available (the budget line equals the provider
// numbers, not the CountTokens heuristic), falls back to the
// estimate only when the provider reports none, and the turn log
// shows the source plus the provider-vs-estimated delta.
package app

import (
	"bytes"
	"context"
	"log"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/budget"
	"github.com/irfan/orion/internal/model"
)

func TestBudgetChargesProviderUsageNotHeuristic(t *testing.T) {
	a := testApp(t)
	defer a.Close()
	a.Budget = budget.New(0)
	var logBuf bytes.Buffer
	a.Logger = log.New(&logBuf, "", 0)
	a.Provider = &usageScriptProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		return finalUsageResponse("done", model.Usage{
			PromptTokens: 1000, CompletionTokens: 50, TotalTokens: 1050,
			Source: model.UsageSourceProvider, EstimatedTokens: 900,
		}), nil
	}}
	_, stats, err := a.runChatTurn(context.Background(), 111, "hi", nil)
	if err != nil {
		t.Fatalf("runChatTurn: %v", err)
	}
	if got := a.Budget.Usage(111); got != 1050 {
		t.Errorf("budget charged %d, want provider-reported 1050 (not heuristic 900)", got)
	}
	if stats == nil || stats.UsageSource != model.UsageSourceProvider {
		t.Fatalf("stats source = %+v, want provider", stats)
	}
	if stats.EstimatedTokens != 900 || stats.UsageDelta != 150 {
		t.Errorf("reconciliation estimated/delta = %d/%d, want 900/+150", stats.EstimatedTokens, stats.UsageDelta)
	}
	for _, want := range []string{"source=provider", "estimated=900", "delta=+150"} {
		if !strings.Contains(logBuf.String(), want) {
			t.Errorf("turn log missing %q:\n%s", want, logBuf.String())
		}
	}
}

func TestBudgetFallsBackToEstimateWhenUnreported(t *testing.T) {
	a := testApp(t)
	defer a.Close()
	a.Budget = budget.New(0)
	a.Provider = &usageScriptProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		return finalUsageResponse("done", model.Usage{
			PromptTokens: 80, CompletionTokens: 20, TotalTokens: 100,
			Source: model.UsageSourceEstimated, EstimatedTokens: 100,
		}), nil
	}}
	_, stats, err := a.runChatTurn(context.Background(), 111, "hi", nil)
	if err != nil {
		t.Fatalf("runChatTurn: %v", err)
	}
	if got := a.Budget.Usage(111); got != 100 {
		t.Errorf("budget charged %d, want estimated fallback 100", got)
	}
	if stats == nil || stats.UsageSource != model.UsageSourceEstimated || stats.UsageDelta != 0 {
		t.Errorf("stats = %+v, want source estimated, delta 0", stats)
	}
}

// Review fix round 1 (P2-3): a multi-step turn served by two
// concrete models records each step's usage in its own
// (provider, serving-model) budget bucket — priced at that model's
// rate — and the turn log lists the models used.
func TestBudgetRecordsPerServingModelBuckets(t *testing.T) {
	a := testApp(t)
	defer a.Close()
	a.Budget = budget.New(0)
	var logBuf bytes.Buffer
	a.Logger = log.New(&logBuf, "", 0)
	a.Provider = &usageScriptProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		if call == 1 {
			return &model.ChatResponse{
				Message:      model.Message{Role: "assistant", ToolCalls: []model.ToolCall{{ID: "call-1", Name: "calculator", Arguments: `{"expression":"1+1"}`}}},
				FinishReason: "tool_calls",
				ServingModel: "vendor/model-a",
				Usage:        model.Usage{PromptTokens: 100, CompletionTokens: 10, TotalTokens: 110, Source: model.UsageSourceProvider},
			}, nil
		}
		resp := finalUsageResponse("done", model.Usage{
			PromptTokens: 200, CompletionTokens: 20, TotalTokens: 220, Source: model.UsageSourceProvider,
		})
		resp.ServingModel = "vendor/model-b"
		return resp, nil
	}}
	_, stats, err := a.runChatTurn(context.Background(), 111, "hi", nil)
	if err != nil {
		t.Fatalf("runChatTurn: %v", err)
	}
	if stats == nil || len(stats.ServingModels) != 2 {
		t.Fatalf("stats ServingModels = %+v, want 2 models", stats)
	}
	byModel := a.Budget.DayUsageByModel(111)
	totals := map[string]int{}
	for key, du := range byModel {
		totals[key.Model] = du.Total
	}
	if totals["vendor/model-a"] != 110 || totals["vendor/model-b"] != 220 {
		t.Errorf("budget buckets = %v, want model-a 110 / model-b 220 (per-step serving model)", totals)
	}
	if got := a.Budget.Usage(111); got != 330 {
		t.Errorf("budget day total = %d, want 330", got)
	}
	if !strings.Contains(logBuf.String(), "models=vendor/model-a,vendor/model-b") {
		t.Errorf("turn log should list models used:\n%s", logBuf.String())
	}
}
