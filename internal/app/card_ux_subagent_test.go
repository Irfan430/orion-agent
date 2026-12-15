package app

import (
	"context"
	"sync"
	"testing"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/subagent"
)

// Card-UX fix: the child executor forwards child tool activity to
// the parent turn's progress func (folded into the parent card) —
// tool events only, never child text.
func TestSubagentExecutorForwardsChildToolProgress(t *testing.T) {
	childProv := &scriptedProvider{
		name: "child",
		chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
			if call == 1 {
				return &model.ChatResponse{
					Message: model.Message{
						Role:      "assistant",
						Content:   "child preamble that must not forward",
						ToolCalls: []model.ToolCall{{ID: "c1", Name: "calculator", Arguments: `{"expression":"1+1"}`}},
					},
					FinishReason: "tool_calls",
				}, nil
			}
			return &model.ChatResponse{
				Message:      model.Message{Role: "assistant", Content: "child-answer"},
				FinishReason: "stop",
				Usage:        model.Usage{TotalTokens: 10},
			}, nil
		},
	}
	var mu sync.Mutex
	var got []subagent.ProgressEvent
	ctx := subagent.WithProgress(context.Background(), func(ev subagent.ProgressEvent) {
		mu.Lock()
		got = append(got, ev)
		mu.Unlock()
	})
	exec := newSubagentExecutor(childProv, testSubagentConfig(5), nil, nil, nil, nil, nil, nil, nil)
	out, _, err := exec(ctx, "compute")
	if err != nil || out != "child-answer" {
		t.Fatalf("executor = %q, %v", out, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 {
		t.Fatalf("progress events = %+v, want calculator started+finished only", got)
	}
	if got[0].ToolName != "calculator" || got[0].Finished || !got[1].Finished || got[1].Failed {
		t.Fatalf("progress events = %+v, want calculator started then finished ok", got)
	}
}
