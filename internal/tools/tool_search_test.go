// Tool deferral (Hermes-style): a small core set is sent on every
// provider call; the rest are hidden but discoverable through the
// tool_search tool, which reveals them for the rest of the turn.
package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/permissions"
	"github.com/irfan/orion/internal/skills"
	"github.com/irfan/orion/internal/subagent"
)

// fullTestRegistry mirrors app.Build: DefaultRegistry + the
// late-registered skill tool + the four subagent tools + tool_search.
func fullTestRegistry(t *testing.T) *Registry {
	t.Helper()
	reg, err := DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	skillTool, err := NewSkillTool(skills.NewRegistry())
	if err != nil {
		t.Fatalf("NewSkillTool: %v", err)
	}
	if err := reg.Register(skillTool); err != nil {
		t.Fatalf("Register skill: %v", err)
	}
	mgr := subagent.NewManagerWithExecutor(4, func(ctx context.Context, brief string) (string, subagent.Usage, error) {
		return "child done", subagent.Usage{}, nil
	})
	subTools, err := NewSubagentTools(mgr, UsageSinkFunc(func(int) {}))
	if err != nil {
		t.Fatalf("NewSubagentTools: %v", err)
	}
	for _, st := range subTools {
		if err := reg.Register(st); err != nil {
			t.Fatalf("Register %s: %v", st.Name(), err)
		}
	}
	searchTool, err := NewToolSearchTool(reg)
	if err != nil {
		t.Fatalf("NewToolSearchTool: %v", err)
	}
	if err := reg.Register(searchTool); err != nil {
		t.Fatalf("Register tool_search: %v", err)
	}
	return reg
}

func TestToolSearchCoreDefinitions(t *testing.T) {
	reg := fullTestRegistry(t)
	core := reg.CoreDefinitions()
	got := map[string]bool{}
	for _, d := range core {
		got[d.Name] = true
	}
	// The core set is the everyday path: current info, files,
	// shell, math, time, skills, questions, code search, and
	// tool_search itself (the discovery path must be visible).
	wantCore := []string{
		"ask_user_question", "calculator", "datetime", "file_edit",
		"file_list", "file_read", "file_write", "glob", "grep",
		"process_list", "shell_exec", "skill", "tool_search",
		"web_fetch", "web_search",
	}
	if len(core) != len(wantCore) {
		t.Fatalf("CoreDefinitions() = %d tools, want %d: %v", len(core), len(wantCore), core)
	}
	for _, name := range wantCore {
		if !got[name] {
			t.Fatalf("CoreDefinitions() missing %q", name)
		}
	}
	// Nothing deferred may leak into the core set.
	for _, name := range []string{"input", "ground", "screenshot", "cron_schedule", "task_create", "todo_write", "enter_plan_mode", "subagent_spawn"} {
		if got[name] {
			t.Fatalf("CoreDefinitions() must not contain deferred tool %q", name)
		}
	}
	// The deferred set is everything else registered: 18 tools.
	def := reg.DeferredDefinitions()
	if len(def) != 18 {
		t.Fatalf("DeferredDefinitions() = %d tools, want 18", len(def))
	}
}

func TestToolSearchFindsDeferred(t *testing.T) {
	reg := fullTestRegistry(t)
	// "screenshot" matches screenshot (name hit) and ground (its
	// description is about screenshots): screenshot ranks first.
	found := reg.SearchDeferred("screenshot", 5)
	names := toolNames(found)
	if len(names) < 1 || names[0] != "screenshot" {
		t.Fatalf("SearchDeferred(screenshot) = %v, want screenshot first", names)
	}
	if !contains(names, "ground") {
		t.Fatalf("SearchDeferred(screenshot) = %v, want ground among the matches", names)
	}
	found = reg.SearchDeferred("schedule a reminder", 5)
	names = toolNames(found)
	if !contains(names, "cron_schedule") {
		t.Fatalf("SearchDeferred(schedule a reminder) = %v, want cron_schedule among them", names)
	}
	// A core tool is never a search hit: it is already visible.
	found = reg.SearchDeferred("web_search", 5)
	if len(found) != 0 {
		t.Fatalf("SearchDeferred(web_search) = %v, want none (core tools are already visible)", toolNames(found))
	}
	if found := reg.SearchDeferred("zzzznothing", 5); len(found) != 0 {
		t.Fatalf("SearchDeferred(zzzznothing) = %v, want none", toolNames(found))
	}
	if found := reg.SearchDeferred("", 5); len(found) != 0 {
		t.Fatalf("SearchDeferred(\"\") = %v, want none", toolNames(found))
	}
}

func TestToolSearchToolExecute(t *testing.T) {
	reg := fullTestRegistry(t)
	tool, ok := reg.Get("tool_search")
	if !ok {
		t.Fatal("tool_search not registered")
	}
	out, err := tool.Execute(context.Background(), json.RawMessage(`{"query":"screenshot"}`))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	firstLine := strings.SplitN(out, "\n", 2)[0]
	if !strings.HasPrefix(firstLine, "REVEALED:") || !strings.Contains(firstLine, "screenshot") {
		t.Fatalf("Execute result must start with 'REVEALED: ...screenshot...', got first line:\n%s", firstLine)
	}
	// The full schema rides in the result so the model can call
	// the tool correctly on its next step.
	if !strings.Contains(out, "screenshot") || !strings.Contains(out, "Parameters:") {
		t.Fatalf("Execute result must carry the revealed tool's schema, got:\n%s", out)
	}
	out, err = tool.Execute(context.Background(), json.RawMessage(`{"query":"zzzznothing"}`))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.HasPrefix(out, "REVEALED: none") {
		t.Fatalf("Execute with no match must start with 'REVEALED: none', got:\n%s", out)
	}
}

func TestToolSearchRequiresRegistry(t *testing.T) {
	if _, err := NewToolSearchTool(nil); err == nil {
		t.Fatal("NewToolSearchTool(nil) must fail at wiring time, not panic mid-turn")
	}
}

func TestToolSearchGateSafe(t *testing.T) {
	if got := permissions.Classify("tool_search"); got != permissions.ClassSafe {
		t.Fatalf("gate classifies tool_search as %v, want Safe (read-only lookup)", got)
	}
}

func toolNames(ts []Tool) []string {
	out := make([]string, 0, len(ts))
	for _, t := range ts {
		out = append(out, t.Name())
	}
	return out
}

func contains(s []string, want string) bool {
	for _, v := range s {
		if v == want {
			return true
		}
	}
	return false
}
