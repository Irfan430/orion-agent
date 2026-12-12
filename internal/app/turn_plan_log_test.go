package app

import (
	"bytes"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/core"
)

// M-H7: the turn usage line carries the pre-turn estimate and the
// soft budget appended after the M-H1 tags, so estimate error and
// the expensive-turn tail are measurable on aggregate.
func TestTurnUsageLogCarriesPlanTags(t *testing.T) {
	var logBuf bytes.Buffer
	a := &App{Logger: log.New(&logBuf, "", 0)}
	stats := &core.TurnStats{
		Provider: "p", Model: "m", Tokens: 1000, PromptTokens: 900,
		Steps: 11, Duration: time.Second, UsageSource: "provider",
		EstPromptTokens: 10530, SoftStepBudget: 8,
	}
	a.logTurnUsage(7, stats, nil)
	line := logBuf.String()
	for _, want := range []string{"est_prompt=10530", "soft_steps=8"} {
		if !strings.Contains(line, want) {
			t.Errorf("log missing %q; log:\n%s", want, line)
		}
	}
	if strings.Index(line, "cache_reported=") > strings.Index(line, "est_prompt=") {
		t.Errorf("plan tags must append after cache_reported; log:\n%s", line)
	}

	// Fix round 1 (F7): a turn that failed before its plan was
	// computed (or ran with the soft budget disabled) omits the
	// tags entirely — present-but-zero would poison aggregates
	// that read absence as unknown.
	logBuf.Reset()
	stats.EstPromptTokens = 0
	stats.SoftStepBudget = 0
	a.logTurnUsage(7, stats, nil)
	line = logBuf.String()
	for _, unwanted := range []string{"est_prompt=", "soft_steps="} {
		if strings.Contains(line, unwanted) {
			t.Errorf("zero plan must omit %q; log:\n%s", unwanted, line)
		}
	}
}
