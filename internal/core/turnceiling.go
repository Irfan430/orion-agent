package core

import (
	"fmt"

	"github.com/irfan/orion/internal/config"
	"github.com/irfan/orion/internal/model"
)

// Per-turn token ceiling (Muse #1 assignment 2026-12-16; token
// contract D1 value). Root cause it closes: the only hard stops
// were max_steps (40) and the opt-in per-chat daily budget (the
// CLI path installs none), so one runaway turn could burn
// hundreds of thousands of tokens re-sending a growing prompt
// (the 515k-token Firefox turn) while reporting ok. The ceiling
// binds the turn's cumulative reported usage (main loop +
// side-channel, the same total the footer and daily budget see)
// on every channel. It is checked after each provider response,
// before any further spend: pending tool calls are not executed
// and no next provider call is made. A final answer that itself
// crosses the ceiling is still delivered — that spend is already
// done and refusing the answer would only waste it. Overshoot is
// therefore bounded by one step's response, never by the loop.
//
// This is contract item C1c (per-turn aggregate), which the token
// contract labelled OUT; the 2026-12-16 assignment explicitly
// orders it, so it lands here and the deviation is recorded in
// the slice report. The D1 derived-history cap (65,536) lands
// alongside it in maxHistoryTokens.

// TurnCeilingError stops a turn whose cumulative usage reached
// the per-turn ceiling with work still pending. It carries the
// transcript so callers can deliver partial findings exactly
// like a max-steps stop (PartialSummary), never a bare error
// that throws the turn's work away, and never a fake ok.
type TurnCeilingError struct {
	Ceiling  int
	Used     int
	Messages []model.Message
}

func (e *TurnCeilingError) Error() string {
	return fmt.Sprintf("core: per-turn token ceiling reached: used %d tokens, ceiling %d — turn stopped before further spend; say 'continue' to resume in a new turn, or raise per_turn_token_ceiling in config", e.Used, e.Ceiling)
}

// Transcript returns the turn's messages without the in-flight
// soft-budget notices, like MaxStepsError.Transcript.
func (e *TurnCeilingError) Transcript() []model.Message {
	return stripSoftBudgetNotices(e.Messages)
}

// PartialSummary renders the partial findings of a ceiling-stopped
// turn, same extraction and bounds as the max-steps summary.
func (e *TurnCeilingError) PartialSummary() string {
	if e == nil {
		return ""
	}
	return partialSummary(e.Transcript())
}

// perTurnCeiling resolves the effective ceiling: negative config
// disables it (0 returned), 0 means the D1 default, a positive
// value is the owner's explicit ceiling.
func (a *Agent) perTurnCeiling() int {
	if a == nil || a.cfg == nil {
		return config.DefaultPerTurnTokenCeiling
	}
	switch {
	case a.cfg.PerTurnTokenCeiling < 0:
		return 0
	case a.cfg.PerTurnTokenCeiling > 0:
		return a.cfg.PerTurnTokenCeiling
	default:
		return config.DefaultPerTurnTokenCeiling
	}
}

// checkTurnCeiling reports a TurnCeilingError when the turn's
// cumulative usage (main loop plus side-channel so far, folded
// saturating like finishTurn) has reached the ceiling. The
// caller decides delivery: it is only consulted when the model
// wants more work (tool calls pending), never to suppress a
// final answer already paid for.
func (a *Agent) checkTurnCeiling(usage model.Usage, messages []model.Message) error {
	ceiling := a.perTurnCeiling()
	if ceiling <= 0 {
		return nil
	}
	addUsageSaturating(&usage, a.sideChannelUsageSoFar())
	if usage.TotalTokens < ceiling {
		return nil
	}
	return &TurnCeilingError{
		Ceiling:  ceiling,
		Used:     usage.TotalTokens,
		Messages: append([]model.Message(nil), messages...),
	}
}
