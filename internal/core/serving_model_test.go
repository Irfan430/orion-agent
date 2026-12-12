// M-F1 (P3-1): TurnFinished names the model that actually served
// the turn (reported by the provider), so the footer shows e.g. the
// concrete free model behind `auto`, not the virtual route name.
package core

import (
	"context"
	"testing"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/tools"
)

func TestTurnFinishedServingModelFromProvider(t *testing.T) {
	p := &fakeProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		resp := textResponse("ok")
		resp.ServingModel = "google/gemma-4-31b-it:free"
		resp.Usage = model.Usage{PromptTokens: 10, CompletionTokens: 2, TotalTokens: 12}
		return resp, nil
	}}
	a := newTestAgent(t, testConfig(3), p, tools.NewRegistry(), newFakeStore())
	var finished *ProgressEvent
	_, err := a.RunWithEventHandler(context.Background(), "hi", func(ev ProgressEvent) {
		if ev.Kind == EventTurnFinished {
			e := ev
			finished = &e
		}
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if finished == nil {
		t.Fatal("no TurnFinished event")
	}
	if finished.ServingModel != "google/gemma-4-31b-it:free" {
		t.Errorf("ServingModel = %q, want the provider-reported model", finished.ServingModel)
	}
}

// Review fix round 1 (P2-3): a multi-step turn where each step is
// served by a different concrete model (auto/or-free cascade)
// attributes usage per serving model, and lists every model used —
// earlier steps are never priced under the last step's model.
func TestTurnFinishedPerStepServingUsage(t *testing.T) {
	p := &fakeProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		if call == 1 {
			resp := toolCallResponse("call-1", "calculator", `{"text":"hi"}`)
			resp.ServingModel = "vendor/model-a:free"
			resp.Usage = model.Usage{PromptTokens: 100, CompletionTokens: 10, TotalTokens: 110}
			return resp, nil
		}
		resp := textResponse("done")
		resp.ServingModel = "vendor/model-b:free"
		resp.Usage = model.Usage{PromptTokens: 200, CompletionTokens: 20, TotalTokens: 220}
		return resp, nil
	}}
	reg := tools.NewRegistry()
	if err := reg.Register(&echoTool{}); err != nil {
		t.Fatalf("Register echo: %v", err)
	}
	a := newTestAgent(t, testConfig(5), p, reg, newFakeStore())
	_, finished, err := runWithTurnFinished(t, a, "hi")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(finished.ServingUsage) != 2 {
		t.Fatalf("ServingUsage = %+v, want 2 per-model buckets", finished.ServingUsage)
	}
	byModel := map[string]int{}
	for _, b := range finished.ServingUsage {
		byModel[b.Model] = b.Usage.TotalTokens
		if b.Provider != "fake" {
			t.Errorf("bucket provider = %q, want fake", b.Provider)
		}
	}
	if byModel["vendor/model-a:free"] != 110 || byModel["vendor/model-b:free"] != 220 {
		t.Errorf("per-model totals = %v, want model-a 110 / model-b 220", byModel)
	}
	if len(finished.ServingModels) != 2 || finished.ServingModels[0] != "vendor/model-a:free" || finished.ServingModels[1] != "vendor/model-b:free" {
		t.Errorf("ServingModels = %v, want [model-a model-b] in step order", finished.ServingModels)
	}
	if finished.ServingModel != "vendor/model-b:free" {
		t.Errorf("ServingModel = %q, want last step's model-b", finished.ServingModel)
	}
}

// P2-3 related: a fallback leg that reports no serving model must
// not inherit the previous leg's model in the footer/buckets — it
// names its own configured model.
func TestFallbackLegWithoutModelDoesNotInherit(t *testing.T) {
	deepseek := &namedScriptProvider{name: "deepseek", chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
		if call == 1 {
			resp := toolCallResponse("call-1", "calculator", `{"text":"hi"}`)
			resp.ServingModel = "deepseek-actual"
			resp.Usage = model.Usage{PromptTokens: 100, CompletionTokens: 10, TotalTokens: 110}
			return resp, nil
		}
		return nil, billingError()
	}}
	openai := &namedScriptProvider{name: "openai", chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
		// No ServingModel reported by this leg.
		return &model.ChatResponse{
			Message:      model.Message{Role: "assistant", Content: "answered by openai"},
			FinishReason: "stop",
			Usage:        model.Usage{PromptTokens: 200, CompletionTokens: 20, TotalTokens: 220},
		}, nil
	}}
	reg := tools.NewRegistry()
	if err := reg.Register(&echoTool{}); err != nil {
		t.Fatalf("Register echo: %v", err)
	}
	a := newTestAgent(t, testConfig(5), deepseek, reg, newFakeStore())
	a.SetFallbackChain(testChain(t, map[string]*namedScriptProvider{"deepseek": deepseek, "openai": openai}, "deepseek", "openai"))
	_, finished, err := runWithTurnFinished(t, a, "hi")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if finished.ServingProvider != "openai" {
		t.Fatalf("ServingProvider = %q, want openai", finished.ServingProvider)
	}
	if finished.ServingModel == "deepseek-actual" {
		t.Errorf("ServingModel inherited previous leg's model %q under provider openai", finished.ServingModel)
	}
	// The openai bucket names openai's configured model (default
	// config entry), and carries only the fallback leg's usage.
	var openaiBucket *ServingUsageBucket
	for i := range finished.ServingUsage {
		if finished.ServingUsage[i].Provider == "openai" {
			openaiBucket = &finished.ServingUsage[i]
		}
	}
	if openaiBucket == nil {
		t.Fatalf("ServingUsage = %+v, want an openai bucket", finished.ServingUsage)
	}
	if openaiBucket.Model != "gpt-4o-mini" || openaiBucket.Usage.TotalTokens != 220 {
		t.Errorf("openai bucket = %+v, want model gpt-4o-mini / 220 tokens", *openaiBucket)
	}
}
