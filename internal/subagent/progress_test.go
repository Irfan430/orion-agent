package subagent

import (
	"context"
	"sync"
	"testing"
	"time"
)

// Card-UX fix: child tool activity folds into the parent turn's
// card. The Manager carries the parent's progress func to the
// executor through the task context — detached from the parent
// turn's cancellation, like the task itself.
func TestSpawnForChatWithProgressReachesExecutor(t *testing.T) {
	var mu sync.Mutex
	var got []ProgressEvent
	progress := func(ev ProgressEvent) {
		mu.Lock()
		got = append(got, ev)
		mu.Unlock()
	}
	exec := func(ctx context.Context, brief string) (string, Usage, error) {
		fn := ProgressFromContext(ctx)
		if fn == nil {
			t.Error("executor ctx carries no progress func")
			return "done", Usage{}, nil
		}
		fn(ProgressEvent{ToolName: "grep", Arguments: `{"pattern":"TODO"}`})
		fn(ProgressEvent{ToolName: "grep", Arguments: `{"pattern":"TODO"}`, Finished: true})
		return "done", Usage{Tokens: 7}, nil
	}
	m := NewManagerWithExecutor(2, exec)
	defer m.Shutdown()
	id, err := m.SpawnForChatWithProgress(42, "audit", time.Minute, progress)
	if err != nil {
		t.Fatalf("SpawnForChatWithProgress: %v", err)
	}
	res, err := m.Wait(context.Background(), id)
	if err != nil || res.Output != "done" {
		t.Fatalf("Wait = %+v, %v", res, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || got[0].ToolName != "grep" || got[0].Finished || !got[1].Finished {
		t.Fatalf("progress events = %+v, want grep started+finished", got)
	}
}
