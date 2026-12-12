package messaging

import (
	"testing"
	"time"

	"github.com/irfan/orion/internal/core"
)

// M-H7: the footer surfaces the soft step budget (steps used vs
// soft budget) and the pre-turn prompt estimate, labelled as an
// estimate. Stats without a plan render exactly as before.
func TestFormatFooterTurnPlan(t *testing.T) {
	base := core.TurnStats{Provider: "deepseek", Model: "deepseek-chat", Tokens: 1240, Steps: 3, Duration: 4200 * time.Millisecond}

	stats := base
	if got, want := FormatFooter(&stats), "— deepseek-chat · 1,240 tokens · 3 steps · 4.2s"; got != want {
		t.Errorf("no plan: got %q, want %q", got, want)
	}

	stats = base
	stats.SoftStepBudget = 8
	stats.EstPromptTokens = 10530
	if got, want := FormatFooter(&stats), "— deepseek-chat · 1,240 tokens · pre-turn est. ~10,530 prompt · 3/8 steps · 4.2s"; got != want {
		t.Errorf("with plan: got %q, want %q", got, want)
	}

	// Fix round 1 (F4): disabled (0/negative effective budget)
	// renders no fraction — plain steps, exactly as no plan.
	for _, soft := range []int{0, -1} {
		stats = base
		stats.SoftStepBudget = soft
		if got, want := FormatFooter(&stats), "— deepseek-chat · 1,240 tokens · 3 steps · 4.2s"; got != want {
			t.Errorf("disabled soft=%d: got %q, want %q", soft, got, want)
		}
	}

	// Over the soft budget renders honestly, no alarm wording:
	// soft informs, it is not a limit that was broken.
	stats = base
	stats.SoftStepBudget = 8
	stats.EstPromptTokens = 10530
	stats.Steps = 11
	if got, want := FormatFooter(&stats), "— deepseek-chat · 1,240 tokens · pre-turn est. ~10,530 prompt · 11/8 steps · 4.2s"; got != want {
		t.Errorf("over soft budget: got %q, want %q", got, want)
	}
}
