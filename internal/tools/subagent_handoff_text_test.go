package tools

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/subagent"
)

// S3b: the spawn description tells the parent not to poll —
// the handoff digest arrives on the next turn.
func TestSubagentSpawnDescriptionSaysDoNotPoll(t *testing.T) {
	mgr := subagent.NewManagerWithExecutor(2, func(ctx context.Context, brief string) (string, subagent.Usage, error) {
		return "", subagent.Usage{}, nil
	})
	ts, err := NewSubagentTools(mgr, UsageSinkFunc(func(int) {}))
	if err != nil {
		t.Fatalf("NewSubagentTools: %v", err)
	}
	var desc string
	for _, tl := range ts {
		if tl.Name() == "subagent_spawn" {
			desc = tl.Description()
		}
	}
	if desc == "" {
		t.Fatal("subagent_spawn not found")
	}
	if !strings.Contains(desc, "Do NOT poll") || !strings.Contains(desc, "handoff digest") {
		t.Errorf("subagent_spawn description does not tell the model not to poll / about the handoff: %q", desc)
	}
}
