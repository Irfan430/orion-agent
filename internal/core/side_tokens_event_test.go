package core

// M-H1: side-channel spend folded into a turn must also be
// reported separately on TurnFinished (SideTokens), so the turn
// log can tag side= and `orion stats cost` can measure the
// side-call share instead of guessing it from the total.

import (
	"context"
	"math"
	"testing"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/tools"
)

func TestTurnFinishedCarriesSideTokens(t *testing.T) {
	prov := &fakeProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		return finalUsageResponseForTest("done", model.Usage{PromptTokens: 20, CompletionTokens: 5, TotalTokens: 25}), nil
	}}
	agent := newTestAgent(t, testConfig(5), prov, tools.NewRegistry(), newFakeStore())
	agent.AddSideChannelUsage(model.Usage{PromptTokens: 100, CompletionTokens: 10, TotalTokens: 110})
	// A side call reporting only the prompt/completion split
	// still counts: total falls back to prompt+completion.
	agent.AddSideChannelUsage(model.Usage{PromptTokens: 7, CompletionTokens: 3})

	var ev ProgressEvent
	seen := false
	_, err := agent.RunWithEventHandler(context.Background(), "hello", func(e ProgressEvent) {
		if e.Kind == EventTurnFinished {
			ev, seen = e, true
		}
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !seen {
		t.Fatal("no TurnFinished event")
	}
	if ev.SideTokens != 120 {
		t.Errorf("SideTokens = %d, want 120 (110 + 7+3)", ev.SideTokens)
	}
	if ev.Usage.TotalTokens != 25+120 {
		// The split-only side usage is normalised to
		// prompt+completion before folding, so the turn total
		// (and the budget) sees the same 120 the breakout
		// reports — never a share numerator larger than the
		// spend actually folded in.
		t.Errorf("Usage.TotalTokens = %d, want %d", ev.Usage.TotalTokens, 145)
	}
}

// TestAddSideChannelUsageRejectsNegativeComponents (M-H1 fix
// round 1, P3-6): split-only normalisation must not trust negative
// components (prompt=-50 completion=100 is not a 50-token call),
// negatives never enter the accumulator, and prompt+completion
// saturates instead of wrapping.
func TestAddSideChannelUsageRejectsNegativeComponents(t *testing.T) {
	agent := newTestAgent(t, testConfig(5), &fakeProvider{}, tools.NewRegistry(), newFakeStore())
	agent.AddSideChannelUsage(model.Usage{PromptTokens: -50, CompletionTokens: 100})
	agent.AddSideChannelUsage(model.Usage{PromptTokens: 100, CompletionTokens: -30, TotalTokens: 70, PromptCacheHitTokens: -5})
	got := agent.takeSideChannelUsage()
	if got.TotalTokens != 170 || got.PromptTokens != 100 || got.CompletionTokens != 100 {
		t.Errorf("side usage = %+v, want total170 prompt100 completion100 (negatives clamped to 0)", got)
	}
	if got.PromptCacheHitTokens != 0 {
		t.Errorf("cache hit = %d, want 0 (negative clamped)", got.PromptCacheHitTokens)
	}
	// Overflow: prompt+completion near MaxInt saturates, never wraps negative.
	agent.AddSideChannelUsage(model.Usage{PromptTokens: 1 << 62, CompletionTokens: 1 << 62})
	got = agent.takeSideChannelUsage()
	if got.TotalTokens <= 0 {
		t.Errorf("overflow side total = %d, want saturated positive", got.TotalTokens)
	}
}

// TestTurnFinishedSideUsageFoldSaturates (M-H1 fix round 2,
// P3-6 residual): the side accumulator saturates, but finishTurn
// folded it into the main usage with plain Usage.Add, so a
// saturated side total plus any main-loop usage wrapped
// Usage.TotalTokens negative. Every folded field must saturate
// at MaxInt instead, consistent with the subagent fold.
func TestTurnFinishedSideUsageFoldSaturates(t *testing.T) {
	prov := &fakeProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		return finalUsageResponseForTest("done", model.Usage{
			PromptTokens: 20, CompletionTokens: 5, TotalTokens: 25,
			PromptCacheHitTokens: 4, PromptCacheMissTokens: 16,
			CacheReported: true, EstimatedTokens: 24,
		}), nil
	}}
	agent := newTestAgent(t, testConfig(5), prov, tools.NewRegistry(), newFakeStore())
	// Two huge split-only side reports saturate every field of
	// the side accumulator at MaxInt before the turn folds it in.
	huge := model.Usage{
		PromptTokens: 1 << 62, CompletionTokens: 1 << 62,
		PromptCacheHitTokens: 1 << 62, PromptCacheMissTokens: 1 << 62,
		CacheReported: true, EstimatedTokens: 1 << 62,
	}
	agent.AddSideChannelUsage(huge)
	agent.AddSideChannelUsage(huge)

	var ev ProgressEvent
	seen := false
	_, err := agent.RunWithEventHandler(context.Background(), "hello", func(e ProgressEvent) {
		if e.Kind == EventTurnFinished {
			ev, seen = e, true
		}
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !seen {
		t.Fatal("no TurnFinished event")
	}
	u := ev.Usage
	fields := map[string]int{
		"PromptTokens":          u.PromptTokens,
		"CompletionTokens":      u.CompletionTokens,
		"TotalTokens":           u.TotalTokens,
		"PromptCacheHitTokens":  u.PromptCacheHitTokens,
		"PromptCacheMissTokens": u.PromptCacheMissTokens,
		"EstimatedTokens":       u.EstimatedTokens,
		"SideTokens":            ev.SideTokens,
	}
	for name, got := range fields {
		if got != math.MaxInt {
			t.Errorf("%s = %d, want saturated math.MaxInt (%d), never wrapped", name, got, math.MaxInt)
		}
	}
	if !u.CacheReported {
		t.Error("CacheReported = false, want true (fold must keep the cache split flag)")
	}
}
