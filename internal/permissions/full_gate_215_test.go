package permissions

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/irfan/orion/internal/accessmode"
)

// P0-7 (r215): full access keeps critical-ask — destructive and
// network tools prompt exactly once in full (no auto-allow, no
// double prompt), safe tools never prompt, in every mode.
func TestFull215GateCriticalStillAsksOnce(t *testing.T) {
	for _, mode := range []accessmode.Mode{accessmode.Full, accessmode.Default, "", "bogus"} {
		var prompts atomic.Int64
		g := NewGate(nil, nil)
		g.SetAccessMode(mode)
		base := approvingPrompter(g, nil)
		g.prompter = func(ctx context.Context, req ApprovalRequest) error {
			prompts.Add(1)
			return base(ctx, req)
		}
		for _, tool := range []string{"shell_exec", "code_exec", "file_write"} {
			args := `{"command":"echo hi","language":"python","code":"print(1)","path":"x","content":"y"}`
			before := prompts.Load()
			ok, reason, _ := g.Check(context.Background(), tool, args)
			if !ok {
				t.Errorf("mode %q tool %s: ok=false reason=%q", mode, tool, reason)
			}
			if got := prompts.Load() - before; got != 1 {
				t.Errorf("mode %q tool %s: %d prompts, want exactly 1", mode, tool, got)
			}
		}
		before := prompts.Load()
		if ok, _, _ := g.Check(context.Background(), "file_read", `{"path":"x"}`); !ok {
			t.Errorf("mode %q: safe file_read must pass", mode)
		}
		if got := prompts.Load() - before; got != 0 {
			t.Errorf("mode %q: safe tool prompted %d times", mode, got)
		}
	}
}
