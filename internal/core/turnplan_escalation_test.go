package core

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/tools"
)

// D: a tool-heavy turn (batched calls, >=2 tool calls per soft
// step on average) escalates its soft budget in tiers instead of
// getting the wrap-up nag at the base budget; a turn doing one
// call per step keeps the base budget exactly.
func TestEffectiveSoftBudgetEscalatesToolHeavy(t *testing.T) {
	for _, tc := range []struct {
		base, calls, max, want int
	}{
		{8, 0, 40, 8},
		{8, 15, 40, 8},    // under 2 calls/step: no raise
		{8, 16, 40, 16},   // first tier: doubled
		{8, 31, 40, 16},   //
		{8, 32, 40, 24},   // second tier
		{8, 1000, 40, 39}, // capped below the hard cap
		{0, 100, 40, 0},   // disabled stays disabled
		{2, 4, 20, 4},
		{8, 16, 10, 9}, // cap never below base, never at max
	} {
		if got := effectiveSoftBudget(tc.base, tc.calls, tc.max); got != tc.want {
			t.Errorf("effectiveSoftBudget(base=%d calls=%d max=%d) = %d, want %d",
				tc.base, tc.calls, tc.max, got, tc.want)
		}
	}
}

// Integration: base soft budget 2, but each step batches 4 tool
// calls — by step 3 the turn has made 8 calls, so the budget has
// escalated past the current step and NO wrap-up notice fires.
// The same shape at 1 call/step still notices (pinned by
// TestSoftBudgetNoticeOnceAndTurnContinues).
func TestToolHeavyTurnEscalatesPastSoftBudgetWithoutNotice(t *testing.T) {
	cfg := testConfig(20)
	cfg.SoftStepBudget = 2
	notices := 0
	prov := &fakeProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		for _, m := range req.Messages {
			if strings.Contains(m.Content, softBudgetNoticeMarker) {
				notices++
			}
		}
		if call <= 3 {
			resp := &model.ChatResponse{Message: model.Message{Role: "assistant"}}
			for i := 0; i < 4; i++ {
				resp.Message.ToolCalls = append(resp.Message.ToolCalls,
					model.ToolCall{ID: "c", Name: "web_search", Arguments: `{"query":"x"}`})
			}
			return resp, nil
		}
		return textResponse("final answer"), nil
	}}
	reg := tools.NewRegistry()
	if err := reg.Register(&countingWebTool{name: "web_search", result: fakeSearchResults}); err != nil {
		t.Fatal(err)
	}
	a := newTestAgent(t, cfg, prov, reg, newFakeStore())
	out, err := a.Run(context.Background(), "batch a lot of searches")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out != "final answer" {
		t.Errorf("answer = %q, want final answer", out)
	}
	if notices != 0 {
		t.Errorf("wrap-up notice fired %d times on a tool-heavy turn, want 0 (budget should escalate)", notices)
	}
}
