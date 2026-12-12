package core

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/permissions"
	"github.com/irfan/orion/internal/skills"
	"github.com/irfan/orion/internal/tools"
)

// failingStatsTool always errors, for the ToolErrors counter.
type failingStatsTool struct{ name string }

func (t *failingStatsTool) Name() string                 { return t.name }
func (t *failingStatsTool) Description() string          { return "Always fails." }
func (t *failingStatsTool) RiskClass() permissions.Class { return permissions.Classify(t.name) }
func (t *failingStatsTool) Definition() model.ToolDefinition {
	return model.ToolDefinition{Name: t.name, Description: t.Description(),
		Parameters: map[string]any{"type": "object"}}
}
func (t *failingStatsTool) Execute(context.Context, json.RawMessage) (string, error) {
	return "", errors.New("boom")
}

// M-I4: listed/invoked/invoke-failed/ended/tool-call/tool-error/
// blocked counters record the real observable signals, and only
// those — no success counter exists to assert.
func TestSkillStatsRecording(t *testing.T) {
	agent, _, _, prov, _ := skillTestAgent(t)
	stats, err := skills.OpenStatsStore(filepath.Join(t.TempDir(), "skill-stats.json"))
	if err != nil {
		t.Fatal(err)
	}
	agent.SetSkillStats(stats)
	prov.chatFn = func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		return textResponse("hi"), nil
	}
	if _, err := agent.Run(context.Background(), "hello"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	call := func(name, args string) string {
		res, _ := agent.executeTool(context.Background(),
			model.ToolCall{ID: "c", Name: name, Arguments: args})
		return res
	}
	call("skill", `{"name":"adder"}`)                // invoked
	call("calculator", `{"text":"1+1"}`)             // tool call ok
	call("datetime", `{"text":"now"}`)               // blocked by adder
	call("skill", `{"name":"ghost"}`)                // invoke failed (unknown)
	call("skill", `{"name":"adder","action":"end"}`) // ended
	if err := stats.Flush(); err != nil {
		t.Fatal(err)
	}
	snap := stats.Snapshot()
	adder := snap["adder"]
	if adder.Listed != 1 || adder.Invoked != 1 || adder.Ended != 1 ||
		adder.ToolCalls != 1 || adder.ToolErrors != 0 || adder.Blocked != 1 {
		t.Fatalf("adder stats = %+v", adder)
	}
	if snap["wide"].Listed != 1 || snap["wide"].Invoked != 0 {
		t.Fatalf("wide stats = %+v", snap["wide"])
	}
	if snap["ghost"].InvokeFailed != 1 {
		t.Fatalf("ghost stats = %+v", snap["ghost"])
	}
}

func TestSkillStatsToolErrorWhileActive(t *testing.T) {
	skillReg := skills.NewRegistry()
	if err := skillReg.Register(skills.Skill{
		Name: "wide", Description: "No restriction.",
		Content: "# Wide\nDo anything.",
	}); err != nil {
		t.Fatal(err)
	}
	skillTool, err := tools.NewSkillTool(skillReg)
	if err != nil {
		t.Fatal(err)
	}
	reg := tools.NewRegistry()
	for _, tool := range []tools.Tool{skillTool, &failingStatsTool{name: "calculator"}} {
		if err := reg.Register(tool); err != nil {
			t.Fatalf("Register %s: %v", tool.Name(), err)
		}
	}
	agent := newTestAgent(t, testConfig(10), &fakeProvider{}, reg, newFakeStore())
	agent.SetSkills(skillReg)
	stats, err := skills.OpenStatsStore(filepath.Join(t.TempDir(), "skill-stats.json"))
	if err != nil {
		t.Fatal(err)
	}
	agent.SetSkillStats(stats)
	call := func(name, args string) {
		_, _ = agent.executeTool(context.Background(),
			model.ToolCall{ID: "c", Name: name, Arguments: args})
	}
	call("calculator", `{}`) // no skill active: not attributed
	call("skill", `{"name":"wide"}`)
	call("calculator", `{}`) // errors while wide active
	if err := stats.Flush(); err != nil {
		t.Fatal(err)
	}
	wide := stats.Snapshot()["wide"]
	if wide.Invoked != 1 || wide.ToolCalls != 1 || wide.ToolErrors != 1 {
		t.Fatalf("wide stats = %+v, want invoked/toolcalls/toolerrors 1/1/1", wide)
	}
}
