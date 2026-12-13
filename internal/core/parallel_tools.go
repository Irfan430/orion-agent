package core

// M-H3 parallel tool calls. One model step may request several
// tool calls; independent calls now execute in that step instead
// of serialising through re-planning round-trips (the largest
// measured step-count loss: every extra step re-sends the whole
// prompt). The scheduler is deliberately conservative — beyond a
// plain Promise.all:
//
//   - Only an explicit allowlist of read/compute/network-read
//     tools (parallelSafeTools) may overlap. Every other call —
//     mutating, stateful (skill activation, tool_search reveal,
//     plan mode), interactive (ask_user_question), desktop
//     sequence (screenshot/ground/input), spending, MCP (unknown
//     side effects), unknown names — is a serial barrier: it runs
//     alone, in call order, and no sibling crosses it. A batch
//     like [file_write A, file_read A] therefore keeps its order.
//   - Consecutive parallel-safe calls form a wave. Within a wave
//     the decision phase (argument parse, permission gate, hooks,
//     journal lookup, skill/plan restrictions, fetch budget) runs
//     sequentially in call order, so approval cards arrive one at
//     a time, an "always allow" tapped on the first card covers
//     later siblings, journal occurrence indices are deterministic
//     in call order, and no gated call ever executes without its
//     own approval. Only execution overlaps, bounded by
//     maxParallelToolCalls.
//   - Results are appended to history (and recorded, and reported
//     as finished events) in call order regardless of completion
//     order, so tool-result linkage, MEDIA/image order and the
//     terminal card stay deterministic. One call's failure is its
//     own error result; siblings keep theirs.

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/permissions"
	"github.com/irfan/orion/internal/tools"
)

const (
	// maxParallelToolCalls bounds how many tool executions overlap
	// inside one wave. Four covers the measured shapes (search +
	// fetches, multi-file reads) without stampeding the network,
	// the disk, or a free provider's rate limits.
	maxParallelToolCalls = 4
	// maxToolCallsPerStep caps how many calls one model step may
	// execute. Excess calls are deferred (the reminder path in
	// run) instead of executed: a runaway batch cannot blow the
	// context with unbounded results in one step, and the model
	// re-plans the rest with results in context.
	maxToolCallsPerStep = 8
)

// parallelSafeTools are the tools whose executions may overlap:
// read-only or compute-only, with no shared mutable state beyond
// mutex-guarded stores (the fetch store, planning store and
// subagent manager all lock internally; the rest are stateless).
// The list is explicit and fail-closed like the gate's
// classification: a tool not listed here is a serial barrier,
// never assumed safe to overlap. web_search/web_fetch are gated
// (ClassNetwork) but read-only; their approvals are still decided
// per call in the sequential decision phase.
var parallelSafeTools = map[string]bool{
	"calculator":      true,
	"cron_list":       true,
	"datetime":        true,
	"file_list":       true,
	"file_read":       true,
	"glob":            true,
	"grep":            true,
	"process_list":    true,
	"subagent_list":   true,
	"subagent_result": true,
	"task_get":        true,
	"task_list":       true,
	"web_fetch":       true,
	"web_search":      true,
}

// parallelSafeTool reports whether name (folded) may overlap with
// sibling calls in the same wave.
func parallelSafeTool(name string) bool {
	return parallelSafeTools[permissions.NormalizeToolName(name)]
}

// toolBatchStats accumulates the per-turn counters a batch
// contributes (see TurnStats): calls attempted, gate denials, and
// tool errors (a gate denial is not a tool error).
type toolBatchStats struct {
	calls      int
	gateDenied int
	toolErrors int
	// Turn-log instrumentation: model-visible result text bytes
	// appended by this batch (sum + largest single), and how
	// many success results the registry cap truncated.
	resultBytes    int
	resultMaxBytes int
	capHits        int
}

// noteResult folds one appended tool result into the batch's
// instrumentation counters.
func (s *toolBatchStats) noteResult(text string, capHit bool) {
	s.resultBytes += len(text)
	if len(text) > s.resultMaxBytes {
		s.resultMaxBytes = len(text)
	}
	if capHit {
		s.capHits++
	}
}

// executeToolBatch executes one step's tool calls (already capped
// to maxToolCallsPerStep by the caller) in waves and appends each
// result via appendResult in call order. fetchCount/searchedUsable
// carry the per-turn web_fetch budget across steps. A cancelled
// context stops execution between waves (and before a wave's
// executions start); calls that never ran still get a cancellation
// result appended, so the assistant message's calls always have
// matching results in history, and the cancellation error is
// returned for the caller to finish the turn with.
func (a *Agent) executeToolBatch(ctx context.Context, step int, toolCalls []model.ToolCall, usage model.Usage, fetchCount *int, searchedUsable *bool, stats *toolBatchStats, appendResult func(model.Message)) error {
	appended := 0
	cancelRemaining := func(err error) error {
		for _, tc := range toolCalls[appended:] {
			content := fmt.Sprintf("Error: tool call %q was not executed: the turn was cancelled", tools.BoundEchoedName(permissions.NormalizeToolName(tc.Name)))
			stats.noteResult(content, false)
			appendResult(model.Message{
				Role:       "tool",
				Content:    content,
				ToolCallID: tc.ID,
			})
			stats.calls++
			// Cancelled calls count as tool errors, consistent
			// with the in-wave cancellation slots (failed=true):
			// the same cancellation must not count differently
			// depending on which wave boundary it hit.
			stats.toolErrors++
			a.noteToolCallExecuted(permissions.NormalizeToolName(tc.Name))
		}
		return fmt.Errorf("core: run cancelled during tool calls at step %d: %w", step, err)
	}

	for start := 0; start < len(toolCalls); {
		if err := ctx.Err(); err != nil {
			return cancelRemaining(err)
		}
		// Wave: a run of consecutive parallel-safe calls, or one
		// serial-barrier call alone.
		end := start + 1
		if parallelSafeTool(toolCalls[start].Name) {
			for end < len(toolCalls) && parallelSafeTool(toolCalls[end].Name) {
				end++
			}
		}
		wave := toolCalls[start:end]
		if err := a.executeToolWave(ctx, step, wave, usage, fetchCount, searchedUsable, stats, appendResult); err != nil {
			appended = end
			return cancelRemaining(err)
		}
		appended = end
		start = end
	}
	return nil
}

// executeToolWave runs one wave: decision phase sequential in call
// order, execution concurrent (bounded), finalisation sequential
// in call order. It returns a non-nil error only for context
// cancellation detected before execution started (results for the
// wave are still appended first); tool failures are results, not
// errors.
func (a *Agent) executeToolWave(ctx context.Context, step int, wave []model.ToolCall, usage model.Usage, fetchCount *int, searchedUsable *bool, stats *toolBatchStats, appendResult func(model.Message)) error {
	prepared := make([]*preparedToolCall, len(wave))
	started := make([]time.Time, len(wave))

	// Decision phase, in call order. Started events fire first for
	// the whole wave (as they did per call before M-H3: the card
	// shows the call while its approval is awaited).
	for i, tc := range wave {
		started[i] = time.Now()
		a.emit(ProgressEvent{Kind: EventToolCallStarted, Step: step, ToolName: tc.Name, Arguments: tc.Arguments, Usage: usage})
	}
	// A web_search anywhere in this wave tightens sibling fetches
	// to the follow-up cap (see the fetch-budget block below).
	waveHasSearch := false
	for _, tc := range wave {
		if permissions.NormalizeToolName(tc.Name) == "web_search" {
			waveHasSearch = true
			break
		}
	}
	for i, tc := range wave {
		// Cancel during the decision phase: no further sibling is
		// decided, so no further approval card is sent after the
		// turn was cancelled. Undecided siblings get cancellation
		// results (linkage stays complete); siblings already
		// decided are converted by the post-decision cancel check
		// below, and nothing in the wave executes.
		if ctx.Err() != nil {
			for j := i; j < len(wave); j++ {
				prepared[j] = &preparedToolCall{
					tc: wave[j], eventName: wave[j].Name,
					result: tools.TextOnly(fmt.Sprintf("Error: tool call %q was not executed: the turn was cancelled", tools.BoundEchoedName(permissions.NormalizeToolName(wave[j].Name)))),
					failed: true,
					done:   true,
				}
			}
			break
		}
		foldedName := permissions.NormalizeToolName(tc.Name)
		// Fetch budget (P2-9): decided in call order, before the
		// gate — a fetch over budget never prompts and never
		// executes; the model gets the graceful budget result.
		// The attempt still counts as a tool call, exactly like
		// an executed one. searchedUsable only updates after the
		// wave, so a wave containing a web_search must decide its
		// sibling fetches under the follow-up cap directly —
		// otherwise batching [web_search, web_fetch×6] would
		// bypass the cap serial execution enforces (search step,
		// then at most 2 fetches). Reserving against the tighter
		// limit preserves serial semantics; if the search is
		// denied or returns nothing usable the wave may refuse a
		// fetch serial execution would have allowed, which is
		// the safe direction for a cost cap.
		if foldedName == "web_fetch" && !isPagingFetch(tc.Arguments) {
			afterSearch := *searchedUsable || waveHasSearch
			limit := maxDirectFetchesPerTurn
			if afterSearch {
				limit = maxFollowUpFetchesPerTurn
			}
			if *fetchCount >= limit {
				a.logf("step %d: web_fetch budget reached (%d fetches this turn, searchedUsable=%v, waveHasSearch=%v); returning budget result without fetching", step, *fetchCount, *searchedUsable, waveHasSearch)
				// Not failed: the fetch-budget refusal is a
				// graceful cost cap, deliberately not an error
				// result. Whether it should mark the turn
				// degraded is a pending semantics decision
				// (no degraded mechanism exists yet); until
				// then it counts neither as tool error nor
				// gate denial, exactly as before.
				prepared[i] = &preparedToolCall{
					tc: tc, eventName: tc.Name,
					result: tools.TextOnly(fetchBudgetResult(*fetchCount, afterSearch)),
					done:   true,
				}
				continue
			}
			*fetchCount++
		}
		// The decision phase gets its own timeout from the parent
		// ctx: approval waits (gate window 90s) must not starve
		// execution, which gets a fresh timeout below.
		decideCtx, decideCancel := context.WithTimeout(ctx, a.timeout())
		prepared[i] = a.prepareToolCall(decideCtx, tc)
		decideCancel()
	}

	// Cancellation between decision and execution: approved calls
	// do not run. Their slots get a cancellation result so history
	// linkage stays complete, and the wave reports the cancel.
	var cancelErr error
	if err := ctx.Err(); err != nil {
		cancelErr = err
		for _, p := range prepared {
			if !p.done {
				p.result = tools.TextOnly(fmt.Sprintf("Error: tool call %q was not executed: the turn was cancelled", tools.BoundEchoedName(p.tc.Name)))
				p.failed = true
				p.done = true
			}
		}
	} else {
		// Execution phase: bounded concurrency. Each goroutine
		// writes only its own prepared slot; shared state touched
		// here (registry, journal, logger, mutex-guarded tool
		// stores) is safe for concurrent use, and serial-barrier
		// tools never enter a multi-call wave.
		sem := make(chan struct{}, maxParallelToolCalls)
		var wg sync.WaitGroup
		for _, p := range prepared {
			if p.done {
				continue
			}
			wg.Add(1)
			go func(p *preparedToolCall) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				// A panicking execution must not crash the
				// daemon from a worker goroutine: the registry
				// already recovers tool panics, this covers the
				// dispatch/journal code around it.
				defer func() {
					if rec := recover(); rec != nil {
						a.logf("tool %q: execution panicked: %v", p.tc.Name, rec)
						p.result = tools.TextOnly(fmt.Sprintf("Error executing tool %q: tool panicked: %v", tools.BoundEchoedName(p.tc.Name), rec))
						p.failed = true
						p.executed = true
						p.done = true
					}
				}()
				execCtx, execCancel := context.WithTimeout(ctx, a.timeout())
				a.executePreparedToolCall(execCtx, p)
				execCancel()
			}(p)
		}
		wg.Wait()
	}

	// Finalisation, in call order: post-tool hooks, counters,
	// finished events, history append. Deterministic regardless of
	// completion order.
	for i, p := range prepared {
		foldedName := permissions.NormalizeToolName(p.tc.Name)
		if p.executed {
			a.postToolHooks(ctx, p.tc.Name, p.args, p.result.Text)
		}
		if foldedName == "web_search" && searchResultUsable(p.result.Text) {
			*searchedUsable = true
		}
		stats.calls++
		if p.gateDenied {
			stats.gateDenied++
		}
		a.noteToolCallExecuted(foldedName)
		// Typed failure counting (outcome-honesty slice 2):
		// p.failed is set by prepare refusals, execution errors
		// and in-band Failed results; p.gateDenied by the gate.
		// Result text is never sniffed — success content can
		// start with "Error" and a failed subagent child's
		// payload does not. A gate denial is counted in
		// gateDenied only, never as a tool error (M-G1).
		var toolErr error
		if p.failed || p.gateDenied {
			toolErr = errors.New(p.result.Text)
			if p.failed && !p.gateDenied {
				stats.toolErrors++
			}
		}
		a.emit(ProgressEvent{Kind: EventToolCallFinished, Step: step, ToolName: p.eventName, Arguments: p.tc.Arguments, Duration: time.Since(started[i]), Err: toolErr, Usage: usage})
		stats.noteResult(p.result.Text, p.result.Truncated)
		appendResult(model.Message{Role: "tool", Content: p.result.Text, ToolCallID: p.tc.ID, Images: p.result.Images})
	}
	return cancelErr
}
