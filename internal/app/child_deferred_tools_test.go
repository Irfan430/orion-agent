package app

// Accepted P2 (token-cut follow-up): glob and process_list moved to
// the deferred set, but a subagent child's registry never got the
// tool_search tool (app.Build registers it on the parent registry
// only), so the child's deferred tools were registered yet
// unreachable — never offered, never revealable. The child must get
// the same reveal path as the parent, backed by its OWN registry so
// the catalogue lists only tools the child actually has.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/model"
)

// TestChildRegistryToolSearchRevealsDeferredTools: the child
// registry offers tool_search as a core tool, its catalogue names
// the child's deferred tools (glob, process_list) and none of the
// excluded parent-only tools, and searching reveals them.
func TestChildRegistryToolSearchRevealsDeferredTools(t *testing.T) {
	reg, err := newChildRegistry(testSubagentConfig(5), nil)
	if err != nil {
		t.Fatalf("newChildRegistry: %v", err)
	}
	core := map[string]bool{}
	for _, d := range reg.CoreDefinitions() {
		core[d.Name] = true
	}
	if !core["tool_search"] {
		t.Fatal("child CoreDefinitions must offer tool_search (the reveal path for deferred tools)")
	}
	for _, name := range []string{"glob", "process_list"} {
		if core[name] {
			t.Fatalf("child CoreDefinitions must not offer deferred %q before reveal", name)
		}
		if _, ok := reg.Get(name); !ok {
			t.Fatalf("child registry lost deferred tool %q", name)
		}
	}
	search, ok := reg.Get("tool_search")
	if !ok {
		t.Fatal("child registry has no tool_search tool")
	}
	catalogue := search.Description()
	for _, name := range []string{"glob", "process_list"} {
		if !strings.Contains(catalogue, name+":") {
			t.Errorf("child tool_search catalogue must list %q, got: %s", name, catalogue)
		}
	}
	// The catalogue is generated from the child registry, so tools
	// excluded from children must not be advertised to them.
	for _, name := range []string{"browser", "code_exec", "cron_list", "screenshot", "subagent_spawn", "enter_plan_mode", "image_generate", "text_to_speech"} {
		if strings.Contains(catalogue, name+":") {
			t.Errorf("child tool_search catalogue advertises excluded tool %q: %s", name, catalogue)
		}
	}
	for _, name := range []string{"glob", "process_list"} {
		out, err := search.Execute(context.Background(), json.RawMessage(`{"query":"`+name+`"}`))
		if err != nil {
			t.Fatalf("child tool_search Execute(%q): %v", name, err)
		}
		firstLine := strings.SplitN(out, "\n", 2)[0]
		if !strings.HasPrefix(firstLine, "REVEALED: "+name) {
			t.Fatalf("child tool_search(%q) first line = %q, want REVEALED: %s...", name, firstLine, name)
		}
	}
}

// TestSubagentChildRevealsAndCallsGlob: end to end through the real
// child loop — step 1 offers tool_search but not glob, the child
// searches, step 2 offers glob, and the glob call really runs.
func TestSubagentChildRevealsAndCallsGlob(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "child-glob-target.txt"), []byte("x"), 0o600); err != nil {
		t.Fatalf("seed glob target: %v", err)
	}
	prov := &scriptedProvider{
		name: "child",
		chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
			names := toolNamesInRequest(req)
			switch call {
			case 1:
				if !names["tool_search"] {
					t.Errorf("child step 1 must offer tool_search, offered: %v", names)
				}
				if names["glob"] || names["process_list"] {
					t.Errorf("child step 1 must not offer deferred glob/process_list before reveal, offered: %v", names)
				}
				return &model.ChatResponse{
					Message:      model.Message{Role: "assistant", ToolCalls: []model.ToolCall{{ID: "c1", Name: "tool_search", Arguments: `{"query":"glob"}`}}},
					FinishReason: "tool_calls",
				}, nil
			case 2:
				if !names["glob"] {
					t.Errorf("child step 2 must offer glob after tool_search revealed it, offered: %v", names)
				}
				args, _ := json.Marshal(map[string]string{"pattern": "*.txt", "path": dir})
				return &model.ChatResponse{
					Message:      model.Message{Role: "assistant", ToolCalls: []model.ToolCall{{ID: "c2", Name: "glob", Arguments: string(args)}}},
					FinishReason: "tool_calls",
				}, nil
			default:
				found := false
				for _, m := range req.Messages {
					if strings.Contains(m.Content, "child-glob-target.txt") {
						found = true
					}
				}
				if !found {
					t.Errorf("glob result naming child-glob-target.txt never reached the child model")
				}
				return &model.ChatResponse{
					Message:      model.Message{Role: "assistant", Content: "found it"},
					FinishReason: "stop",
				}, nil
			}
		},
	}
	exec := newSubagentExecutor(prov, testSubagentConfig(5), nil, nil, nil, nil, nil, nil, nil)
	out, _, err := exec(context.Background(), "find the txt file")
	if err != nil {
		t.Fatalf("executor: %v", err)
	}
	if out != "found it" {
		t.Fatalf("output = %q, want %q", out, "found it")
	}
	if prov.calls != 3 {
		t.Fatalf("child provider calls = %d, want 3 (search, glob, answer)", prov.calls)
	}
}
