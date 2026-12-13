package core

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/irfan/orion/internal/model"
)

// Cost-aware turn planning (M-H7). Steps are the main cost driver
// (plan §4): every step re-sends the whole prompt — system prompt,
// history, recall, and the tool catalogue — so the expensive-turn
// tail is a step-count tail. Two aggregate mechanisms, neither
// tuned to any single question:
//
//   - A pre-turn estimate of the first provider call's prompt
//     size (context + tool catalogue), computed before the loop
//     starts, labelled an estimate wherever it is shown, and
//     logged beside the actuals (est_prompt=) so estimate error
//     and the p90 tail are measurable on aggregate evidence
//     (M-H1) instead of guessed.
//   - A soft step budget: past it, the model gets one in-flight
//     wrap-up notice; a tool-heavy turn escalates the budget in
//     tiers first (D, effectiveSoftBudget). Soft means inform,
//     never kill: the hard cap stays
//     max_steps, and a turn that genuinely needs more steps
//     continues — only the owner can change either number
//     (config soft_step_budget / max_steps).
//
// The third M-H7 lever — preferring a search answer over fetch
// chains when snippets suffice — lives at the point of decision:
// the web_search render carries a snippet signal (see
// internal/tools), and the fetch budget (fetchbudget.go) remains
// the mechanical backstop.

// defaultSoftStepBudget is the soft budget when config omits
// soft_step_budget. Most turns that answer a question or do one
// task finish well inside it; computer-use grounding loops and
// real multi-step work pass it and get the notice, not a kill.
const defaultSoftStepBudget = 8

// toolDefinitionOverheadTokens is the per-tool framing allowance
// (role/structure tokens the provider adds around each tool
// definition), mirroring messageTokens' per-message allowance.
const toolDefinitionOverheadTokens = 8

// turnPlan is the pre-turn cost plan for one run.
type turnPlan struct {
	// EstimatedContextTokens is the estimated prompt cost of
	// the messages (system + history + recall + input) on the
	// first step, after history trimming.
	EstimatedContextTokens int
	// EstimatedToolTokens is the estimated prompt cost of the
	// tool catalogue offered on the first step. The catalogue
	// is re-sent every step, so it is part of every step's
	// price, not a one-off.
	EstimatedToolTokens int
	// EstPromptTokens is the estimated first-step prompt
	// total (context + tools). Later steps grow with tool
	// results; this is the floor each step starts from, which
	// is exactly what makes extra steps expensive.
	EstPromptTokens int
	// SoftStepBudget is the EFFECTIVE step count past which the
	// model is nudged to wrap up. Informational only. 0 means
	// disabled: config set it negative (off), or the configured
	// (or default) budget is at/past max_steps, where its notice
	// could never fire — rendering a footer fraction for it
	// would imply a budget that does not exist (fix round 1, F4).
	SoftStepBudget int
}

// estimateTurnPlan computes the plan from the exact messages and
// tool definitions the first provider call will carry, using
// model.CountTokens — the calibrated estimator the history budget
// already trusts (prose ~1.03x, dense markup ~1.06x of real; see
// internal/model). It is an estimate and is labelled one at every
// surface; provider-reported usage remains the charged truth.
func estimateTurnPlan(messages []model.Message, defs []model.ToolDefinition, configuredSoft, maxSteps int) turnPlan {
	// Effective soft budget (fix round 1, F4): negative config
	// is the documented off switch; 0 is the default; a budget
	// at or past max_steps can never fire its notice (the loop
	// ends first), so it disables rather than clamping — the
	// footer and log then honestly show no soft budget.
	plan := turnPlan{SoftStepBudget: configuredSoft}
	switch {
	case configuredSoft < 0:
		plan.SoftStepBudget = 0
	case configuredSoft == 0:
		plan.SoftStepBudget = defaultSoftStepBudget
	}
	if maxSteps > 0 && plan.SoftStepBudget >= maxSteps {
		plan.SoftStepBudget = 0
	}
	for _, m := range messages {
		plan.EstimatedContextTokens += messageTokens(m)
	}
	for _, d := range defs {
		n := model.CountTokens(d.Name) + model.CountTokens(d.Description) + toolDefinitionOverheadTokens
		if schema, err := json.Marshal(d.Parameters); err == nil {
			n += model.CountTokens(string(schema))
		}
		plan.EstimatedToolTokens += n
	}
	plan.EstPromptTokens = plan.EstimatedContextTokens + plan.EstimatedToolTokens
	return plan
}

// effectiveSoftBudget escalates the soft budget for a tool-heavy
// turn (D): a turn batching at least 2 tool calls per soft step
// is demonstrably doing parallel work, not wandering, so each
// further 2*base calls raises the budget by another base tier
// (base 8: 16 calls -> 16 steps, 32 calls -> 24). A turn at one
// call per step never escalates and keeps the base budget
// exactly. The result is capped below maxSteps (a budget at the
// hard cap could never fire its notice) and never below base;
// a disabled budget (base <= 0) stays disabled however many
// calls the turn makes.
func effectiveSoftBudget(base, toolCalls, maxSteps int) int {
	if base <= 0 {
		return 0
	}
	budget := base
	if toolCalls >= 2*base {
		budget = base * (1 + toolCalls/(2*base))
	}
	if maxSteps > 0 && budget >= maxSteps {
		budget = maxSteps - 1
		if budget < base {
			budget = base
		}
	}
	return budget
}

// softBudgetNoticeMarker identifies the in-flight notice (tests,
// log greps). The notice is never persisted to memory, and every
// surface that copies the in-flight transcript onward — session
// extraction, the MaxStepsError transcript — filters it out via
// stripSoftBudgetNotices (fix round 1, F2).
const softBudgetNoticeMarker = "[Orion cost note"

// isSoftBudgetNotice reports whether m is the in-flight cost
// note. Role plus the full marker prefix: a user quoting the
// marker mid-message, or an assistant repeating it, is real
// conversation and stays.
func isSoftBudgetNotice(m model.Message) bool {
	return m.Role == "user" && strings.HasPrefix(m.Content, softBudgetNoticeMarker+" — not from the user]")
}

// stripSoftBudgetNotices returns a copy of msgs without the
// in-flight cost note.
func stripSoftBudgetNotices(msgs []model.Message) []model.Message {
	out := make([]model.Message, 0, len(msgs))
	for _, m := range msgs {
		if !isSoftBudgetNotice(m) {
			out = append(out, m)
		}
	}
	return out
}

// softBudgetNotice is the one wrap-up nudge injected when a turn
// passes its soft step budget. completedSteps is the number of
// steps already finished when it rides the next request (fix
// round 1, F3: the wording was off by one, counting the step
// about to start as used). Generic by design: it names the
// numbers, states plainly that it is not a limit, and asks for
// finishing behaviour (answer from what is in hand, batch what
// remains) without forbidding further work the task needs.
func softBudgetNotice(plan turnPlan, completedSteps int) string {
	stepWord := "steps"
	if completedSteps == 1 {
		stepWord = "step"
	}
	return fmt.Sprintf("%s — not from the user] This turn has completed %d %s, past its soft budget of %d. "+
		"That budget is a cost guide, not a limit: keep going if the task genuinely needs more steps. "+
		"Otherwise prefer finishing now — answer from what you already have instead of gathering more, "+
		"and batch any remaining independent tool calls into one step. "+
		"Each extra step re-sends the whole prompt (estimated ~%d tokens before tool results).",
		softBudgetNoticeMarker, completedSteps, stepWord, plan.SoftStepBudget, plan.EstPromptTokens)
}
