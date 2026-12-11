// Tool deferral: the agent sends only the core tools on every
// provider call; deferred tools are hidden until the model finds
// them with tool_search, which reveals them for the rest of the
// turn. A deferred tool the model cannot reach would be a
// regression — these tests pin the reachability.
package core

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/skills"
	"github.com/irfan/orion/internal/tools"
)

func deferralTestAgent(t *testing.T) *Agent {
	t.Helper()
	reg, err := tools.DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	skillTool, err := tools.NewSkillTool(skills.NewRegistry())
	if err != nil {
		t.Fatalf("NewSkillTool: %v", err)
	}
	if err := reg.Register(skillTool); err != nil {
		t.Fatalf("Register skill: %v", err)
	}
	searchTool, err := tools.NewToolSearchTool(reg)
	if err != nil {
		t.Fatalf("NewToolSearchTool: %v", err)
	}
	if err := reg.Register(searchTool); err != nil {
		t.Fatalf("Register tool_search: %v", err)
	}
	return newTestAgent(t, testConfig(5), &fakeProvider{}, reg, newFakeStore())
}

func defNameSet(defs []model.ToolDefinition) map[string]bool {
	out := map[string]bool{}
	for _, d := range defs {
		out[d.Name] = true
	}
	return out
}

func TestToolDefinitionsDefersByDefault(t *testing.T) {
	a := deferralTestAgent(t)
	got := defNameSet(a.toolDefinitions())
	// Core tools are offered on every call.
	for _, name := range []string{"web_search", "web_fetch", "file_read", "shell_exec", "skill", "tool_search", "calculator", "grep"} {
		if !got[name] {
			t.Fatalf("toolDefinitions() missing core tool %q", name)
		}
	}
	// Deferred tools are hidden until revealed.
	for _, name := range []string{"input", "ground", "screenshot", "cron_schedule", "cron_list", "task_create", "todo_write", "enter_plan_mode"} {
		if got[name] {
			t.Fatalf("toolDefinitions() must not offer deferred tool %q before it is revealed", name)
		}
	}
	if len(got) != 15 {
		t.Fatalf("toolDefinitions() = %d tools, want 15 (core set)", len(got))
	}
}

func TestToolSearchRevealsDeferredTool(t *testing.T) {
	a := deferralTestAgent(t)
	ctx := context.Background()
	// The model searches for a deferred tool by keyword.
	res, denied := a.executeToolResult(ctx, model.ToolCall{Name: "tool_search", Arguments: `{"query":"cron_list"}`})
	if denied {
		t.Fatal("tool_search must not be gate-denied")
	}
	if !strings.HasPrefix(res.Text, "REVEALED: cron_list") {
		t.Fatalf("tool_search result must start with 'REVEALED: cron_list', got:\n%s", res.Text)
	}
	// The very next provider call offers the revealed tool.
	if got := defNameSet(a.toolDefinitions()); !got["cron_list"] {
		t.Fatal("toolDefinitions() must offer cron_list after tool_search revealed it")
	}
	// The reveal is per-turn: a new turn starts hidden again.
	a.clearRevealed()
	if got := defNameSet(a.toolDefinitions()); got["cron_list"] {
		t.Fatal("toolDefinitions() must hide cron_list again after the turn ends")
	}
}

func TestRevealedToolExecutes(t *testing.T) {
	a := deferralTestAgent(t)
	ctx := context.Background()
	a.executeToolResult(ctx, model.ToolCall{Name: "tool_search", Arguments: `{"query":"cron_list"}`})
	// A revealed deferred tool runs through the registry like any
	// other tool (cron_list is read-only: safe to execute here).
	res, denied := a.executeToolResult(ctx, model.ToolCall{Name: "cron_list", Arguments: `{}`})
	if denied {
		t.Fatal("cron_list must not be gate-denied")
	}
	if strings.Contains(res.Text, "unknown tool") {
		t.Fatalf("revealed cron_list must execute, got:\n%s", res.Text)
	}
}

func TestToolSearchRespectsSkillRestriction(t *testing.T) {
	a := deferralTestAgent(t)
	ctx := context.Background()
	// A skill that allows only web_search is active: tool_search
	// may not reveal a tool the skill forbids.
	a.setActiveSkill(skills.Skill{Name: "web-only", Tools: []string{"web_search"}})
	res, _ := a.executeToolResult(ctx, model.ToolCall{Name: "tool_search", Arguments: `{"query":"cron_list"}`})
	if got := defNameSet(a.toolDefinitions()); got["cron_list"] {
		t.Fatalf("toolDefinitions() must not offer cron_list under a skill that forbids it (result:\n%s)", res.Text)
	}
}
