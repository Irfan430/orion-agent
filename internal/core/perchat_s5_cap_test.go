package core

// Per-chat S5 (F-05a): the tool-result cap is per-agent, not shared
// registry state. Two agents with different caps sharing one
// registry must each get their own cap on interleaved executes,
// and constructing an agent must not mutate the registry.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/tools"
)

func perChatS5Agent(t *testing.T, reg *tools.Registry, capBytes int) *Agent {
	t.Helper()
	cfg := testConfig(5)
	cfg.MaxToolResultBytes = capBytes
	prov := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
		return textResponse("done"), nil
	}}
	return newTestAgent(t, cfg, prov, reg, newFakeStore())
}

func TestPerChatS5InterleavedAgentsDifferentCapsSameRegistry(t *testing.T) {
	reg := tools.NewRegistry()
	stub := &gateStubTool{name: "calculator", result: strings.Repeat("q", 100000)}
	if err := reg.Register(stub); err != nil {
		t.Fatal(err)
	}
	// B constructed after A: under the old shared-registry push B's
	// cap won for both agents.
	a := perChatS5Agent(t, reg, 4096)
	b := perChatS5Agent(t, reg, 32768)
	if got := reg.MaxResultBytes(); got != tools.DefaultMaxToolResultBytes {
		t.Fatalf("registry cap = %d, want untouched default %d (NewAgent must not push)", got, tools.DefaultMaxToolResultBytes)
	}
	ctx := context.Background()
	for i, tc := range []struct {
		agent *Agent
		cap   int
	}{{a, 4096}, {b, 32768}, {a, 4096}, {b, 32768}} {
		res, failed := tc.agent.executeToolResult(ctx, model.ToolCall{Name: "calculator", Arguments: `{}`})
		if failed {
			t.Fatalf("call %d: failed, result %.80q", i, res.Text)
		}
		if len(res.Text) > tc.cap {
			t.Errorf("call %d: result %d bytes, want <= agent cap %d", i, len(res.Text), tc.cap)
		}
		if len(res.Text) < tc.cap/2 {
			t.Errorf("call %d: result %d bytes, want near agent cap %d (cap not honoured, just small)", i, len(res.Text), tc.cap)
		}
		if !res.Truncated {
			t.Errorf("call %d: Truncated = false, want true", i)
		}
	}
}

func TestPerChatS5SkillAndToolSearchSitesUseAgentCap(t *testing.T) {
	reg := tools.NewRegistry()
	for _, name := range []string{"skill", "tool_search"} {
		if err := reg.Register(&gateStubTool{name: name, result: strings.Repeat("s", 100000)}); err != nil {
			t.Fatal(err)
		}
	}
	a := perChatS5Agent(t, reg, 4096)
	ctx := context.Background()
	res, failed := a.executeSkillTool(ctx, model.ToolCall{Name: "skill"}, json.RawMessage(`{"name":"adder"}`))
	if failed || len(res.Text) > 4096 {
		t.Errorf("skill site: failed=%v len=%d, want success <= 4096", failed, len(res.Text))
	}
	res, failed = a.executeToolSearchTool(ctx, model.ToolCall{Name: "tool_search"}, json.RawMessage(`{"query":"x"}`))
	if failed || len(res.Text) > 4096 {
		t.Errorf("tool_search site: failed=%v len=%d, want success <= 4096", failed, len(res.Text))
	}
}

func TestPerChatS5AgentCapBoundsBypassingErrorsAndBudgets(t *testing.T) {
	reg := tools.NewRegistry()
	if err := reg.Register(&gateStubTool{name: "calculator"}); err != nil {
		t.Fatal(err)
	}
	a := perChatS5Agent(t, reg, 4096)
	// Registry-bypassing exit (invalid-arguments echo) is bounded by
	// the agent cap, not the registry default.
	res, _ := a.executeToolResult(context.Background(),
		model.ToolCall{Name: "calculator", Arguments: strings.Repeat("x", 100000)})
	if len(res.Text) > 4096 {
		t.Errorf("invalid-arguments echo %d bytes, want <= agent cap 4096", len(res.Text))
	}
	// Aggregate budgets scale from the agent cap: a 1 MiB agent gets
	// 4x the default aggregates, a 4 KiB agent gets the floors.
	big := perChatS5Agent(t, reg, 1024*1024)
	if st := big.newToolTurnState(); st.stepBudget != 256*1024 || st.turnBudget != 768*1024 {
		t.Errorf("big agent budgets step=%d turn=%d, want 262144/786432", st.stepBudget, st.turnBudget)
	}
	if st := a.newToolTurnState(); st.stepBudget != 8*1024 || st.turnBudget != 16*1024 {
		t.Errorf("small agent budgets step=%d turn=%d, want floors 8192/16384", st.stepBudget, st.turnBudget)
	}
}
