package core

// Turn-log instrumentation on TurnFinished: history fill at turn
// start, recall items injected, revealed-set size, and the
// model-visible tool-result byte sum/max/cap-hit count. Pure
// observability — the values ride the event for the turn log and
// `orion stats cost`; nothing here changes the prompt.

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/tools"
)

func runAndCaptureFinished(t *testing.T, a *Agent, input string) ProgressEvent {
	t.Helper()
	var finished *ProgressEvent
	a.SetEventHandler(func(ev ProgressEvent) {
		if ev.Kind == EventTurnFinished {
			evCopy := ev
			finished = &evCopy
		}
	})
	if _, err := a.Run(context.Background(), input); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if finished == nil {
		t.Fatal("no TurnFinished event")
	}
	return *finished
}

func TestTurnFinishedInstrumentation(t *testing.T) {
	store := newFakeStore()
	// History window at turn start: "alpha beta" (2 word tokens)
	// + "gamma" (1), each +4 framing = 11 estimated tokens.
	store.messages = []model.Message{
		{Role: "user", Content: "alpha beta"},
		{Role: "assistant", Content: "gamma"},
	}
	reg := tools.NewRegistry()
	if err := reg.Register(&echoTool{}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	prov := &fakeProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		if call == 1 {
			return &model.ChatResponse{
				Message: model.Message{Role: "assistant", ToolCalls: []model.ToolCall{
					{ID: "c1", Name: "calculator", Arguments: `{"text":"hello"}`},
					{ID: "c2", Name: "calculator", Arguments: `{"text":"hi"}`},
				}},
				FinishReason: "tool_calls",
			}, nil
		}
		return textResponse("done"), nil
	}}
	a := newTestAgent(t, testConfig(5), prov, reg, store)
	a.RestoreRevealedTools([]string{"cron_list", "browser"})
	ev := runAndCaptureFinished(t, a, "zebra")
	if ev.HistoryTokens != 11 {
		t.Errorf("HistoryTokens = %d, want 11", ev.HistoryTokens)
	}
	if ev.RecallItems != 0 {
		t.Errorf("RecallItems = %d, want 0 (no facts, history in window)", ev.RecallItems)
	}
	if ev.RevealedTools != 2 {
		t.Errorf("RevealedTools = %d, want 2", ev.RevealedTools)
	}
	// echoTool returns "calculator:"+text: 16 + 13 = 29, max 16.
	if ev.ToolResultBytes != 29 || ev.ToolResultMaxBytes != 16 {
		t.Errorf("ToolResultBytes/Max = %d/%d, want 29/16", ev.ToolResultBytes, ev.ToolResultMaxBytes)
	}
	if ev.ToolCapHits != 0 {
		t.Errorf("ToolCapHits = %d, want 0", ev.ToolCapHits)
	}
}

func TestTurnFinishedInstrumentationCapHitAndRecall(t *testing.T) {
	store := newFakeStore()
	// A stored fact the input matches: v1 recall injects it.
	if err := store.AddFact("favourite colour", "teal"); err != nil {
		t.Fatalf("AddFact: %v", err)
	}
	reg := tools.NewRegistry()
	if err := reg.Register(&echoTool{}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	cfg := testConfig(5)
	cfg.MaxToolResultBytes = 1024 // config minimum
	prov := &fakeProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		if call == 1 {
			return toolCallResponse("c1", "calculator", `{"text":"`+strings.Repeat("x", 5000)+`"}`), nil
		}
		return textResponse("done"), nil
	}}
	a := newTestAgent(t, cfg, prov, reg, store)
	ev := runAndCaptureFinished(t, a, "what is my favourite colour?")
	if ev.RecallItems < 1 {
		t.Errorf("RecallItems = %d, want >=1 (stored fact injected)", ev.RecallItems)
	}
	if ev.ToolCapHits != 1 {
		t.Errorf("ToolCapHits = %d, want 1 (5000-byte echo over 1024 cap)", ev.ToolCapHits)
	}
	if ev.ToolResultMaxBytes > 1024 || ev.ToolResultBytes != ev.ToolResultMaxBytes {
		t.Errorf("ToolResultBytes/Max = %d/%d, want equal and <=1024", ev.ToolResultBytes, ev.ToolResultMaxBytes)
	}
	if ev.HistoryTokens != 0 {
		t.Errorf("HistoryTokens = %d, want 0 (empty store)", ev.HistoryTokens)
	}
}
