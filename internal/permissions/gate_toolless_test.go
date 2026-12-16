package permissions

import (
	"context"
	"strings"
	"testing"
)

// M-J3 fix1 P1: a tool-less (watcher) turn denies EVERY tool at
// the gate — safe class included — because its prompt carries
// untrusted search content. Poisoned snippets must not reach
// cron_cancel/cron_enable/file_read/planning writes/ask/subagent.
func TestToolLessContextDeniesEveryTool(t *testing.T) {
	g := NewGate(nil, nil)
	ctx := WithToolLessContext(WithUnattendedContext(context.Background()))
	if !ToolLessFrom(ctx) {
		t.Fatal("ToolLessFrom false on tool-less ctx")
	}
	for _, tool := range []string{
		"cron_cancel", "cron_enable", "cron_list", "cron_schedule",
		"file_read", "grep", "glob", "file_list", "todo_write",
		"task_create", "task_update", "ask_user_question",
		"subagent_spawn", "subagent_stop", "shell_exec", "web_search",
		"calculator", "skill", "tool_search", "mcp__x__y",
	} {
		ok, reason, _ := g.Check(ctx, tool, `{}`)
		if ok {
			t.Errorf("%s allowed in tool-less turn", tool)
		}
		if !strings.Contains(reason, "tool-less") {
			t.Errorf("%s reason = %q, want tool-less denial", tool, reason)
		}
	}
	// Interactive ctx unaffected: safe tool still runs.
	if ok, _, _ := g.Check(context.Background(), "file_read", `{}`); !ok {
		t.Error("file_read denied outside tool-less turn")
	}
}
