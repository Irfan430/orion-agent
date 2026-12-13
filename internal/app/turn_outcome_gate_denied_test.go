package app

import (
	"bytes"
	"log"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/core"
)

// Gate-denial parity with D: the turn log never writes
// outcome=ok for a turn whose tool calls were denied by the
// permission gate, even when the turn itself recovered and
// answered (turnErr == nil) with zero counted tool errors —
// denials are deliberately excluded from ToolErrors, so the
// writer must consult GateDeniedCalls itself. Binary outcome
// precedent: a recovered failure is error.
func TestTurnUsageLogGateDeniedNeverOutcomeOK(t *testing.T) {
	var buf bytes.Buffer
	a := &App{Logger: log.New(&buf, "", 0)}
	a.logTurnUsage(7, &core.TurnStats{
		Model: "m1", Provider: "p1", Tokens: 100, PromptTokens: 90,
		CompletionTokens: 10, CacheHitTokens: 80, CacheReported: true,
		Steps: 3, ToolCalls: 2, ToolErrors: 0, GateDeniedCalls: 2,
	}, nil)
	line := buf.String()
	for _, want := range []string{
		"outcome=error", "first_error=gate_denied",
		"tool_errors=0", "gate_denied=2",
	} {
		if !strings.Contains(line, want) {
			t.Errorf("turn log missing %q:\n%s", want, line)
		}
	}
	if strings.Contains(line, "outcome=ok") {
		t.Errorf("turn log claims outcome=ok with gate_denied=2:\n%s", line)
	}
}
