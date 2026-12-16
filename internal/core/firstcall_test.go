package core

// Token-remainder slice A: first-call journal fields. Turn totals
// discard the first provider response's prompt/cache/model/route,
// which D4 measurement and leg-4 P_head need; TurnFinished must
// carry them from the FIRST successful main-loop response only.

import (
	"context"
	"errors"
	"testing"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/tools"
)

func firstCallTurn(t *testing.T, prov *fakeProvider, input string) ProgressEvent {
	t.Helper()
	reg := tools.NewRegistry()
	if err := reg.Register(&echoTool{}); err != nil {
		t.Fatal(err)
	}
	a := newTestAgent(t, testConfig(5), prov, reg, newFakeStore())
	var finished ProgressEvent
	got := false
	_, err := a.RunWithEventHandler(context.Background(), input, func(ev ProgressEvent) {
		if ev.Kind == EventTurnFinished {
			finished, got = ev, true
		}
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !got {
		t.Fatal("no TurnFinished event")
	}
	return finished
}

// Multi-step turn journals the first call, not the totals, and the
// first call's reported model/provider, not the last step's.
func TestFirstCallCapturedFromFirstResponseOnly(t *testing.T) {
	prov := &fakeProvider{chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
		if call == 1 {
			r := toolCallResponse("c1", "calculator", `{"expression":"1+1"}`)
			r.ServingModel = "model-a"
			r.Usage = model.Usage{PromptTokens: 1000, CompletionTokens: 10, TotalTokens: 1010,
				PromptCacheHitTokens: 400, CacheReported: true}
			return r, nil
		}
		r := textResponse("done")
		r.ServingModel = "model-b"
		r.Usage = model.Usage{PromptTokens: 2000, CompletionTokens: 20, TotalTokens: 2020}
		return r, nil
	}}
	ev := firstCallTurn(t, prov, "hello first call")
	fc := ev.FirstCall
	if !fc.Present {
		t.Fatal("FirstCall.Present = false, want true")
	}
	if fc.PromptTokens != 1000 || fc.CacheHitTokens != 400 || !fc.CacheReported {
		t.Errorf("fc prompt/cached/reported = %d/%d/%v, want 1000/400/true",
			fc.PromptTokens, fc.CacheHitTokens, fc.CacheReported)
	}
	if fc.Model != "model-a" || fc.Provider != "fake" {
		t.Errorf("fc model/provider = %q/%q, want model-a/fake", fc.Model, fc.Provider)
	}
	// fc_hist_tok counts the current user unit hist_tok excludes:
	// empty stored history, so exactly the user message estimate.
	wantHist := model.CountTokens("hello first call") + 4
	if fc.HistoryTokens != wantHist {
		t.Errorf("fc HistoryTokens = %d, want %d (user unit only)", fc.HistoryTokens, wantHist)
	}
	if fc.HistoryTokens <= ev.HistoryTokens {
		t.Errorf("fc_hist_tok %d must exceed hist_tok %d on non-empty input",
			fc.HistoryTokens, ev.HistoryTokens)
	}
	// Turn totals still aggregate both steps.
	if ev.Usage.PromptTokens != 3000 {
		t.Errorf("turn prompt total = %d, want 3000", ev.Usage.PromptTokens)
	}
}

// A provider reporting no serving model leaves Model empty — never
// the configured fallback — so the journal renders the explicit
// unreported marker and the turn stays ineligible for same-model.
func TestFirstCallUnreportedModelStaysEmpty(t *testing.T) {
	prov := &fakeProvider{chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
		r := textResponse("done")
		r.Usage = model.Usage{PromptTokens: 500, CompletionTokens: 5, TotalTokens: 505}
		return r, nil
	}}
	ev := firstCallTurn(t, prov, "hi")
	if !ev.FirstCall.Present || ev.FirstCall.Model != "" {
		t.Errorf("FirstCall = %+v, want Present with empty (unreported) Model", ev.FirstCall)
	}
	if ev.FirstCall.CacheReported {
		t.Error("fc CacheReported = true, want false (provider reported no split)")
	}
}

// No successful provider call: no first-call record at all, so the
// journal omits the tags instead of logging present-but-zero.
func TestFirstCallAbsentWhenProviderFails(t *testing.T) {
	prov := &fakeProvider{chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
		return nil, errors.New("provider down")
	}}
	reg := tools.NewRegistry()
	a := newTestAgent(t, testConfig(5), prov, reg, newFakeStore())
	var finished ProgressEvent
	got := false
	_, err := a.RunWithEventHandler(context.Background(), "hi", func(ev ProgressEvent) {
		if ev.Kind == EventTurnFinished {
			finished, got = ev, true
		}
	})
	if err == nil {
		t.Fatal("Run: want provider error")
	}
	if !got {
		t.Fatal("no TurnFinished event")
	}
	if finished.FirstCall.Present {
		t.Errorf("FirstCall = %+v, want absent on provider failure", finished.FirstCall)
	}
}
