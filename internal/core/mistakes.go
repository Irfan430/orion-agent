package core

// Mistake-ledger finding sources (M-D4, P3-3).
//
// Core produces two deterministic findings whose kind/subject/rule
// are known exactly where they occur, and reports them to a wired
// recorder (app adapts review.Ledger; see internal/review
// mistakes.go for the counting/proposal rules):
//
//   - drift: recall's drift verification condemns a typed memory
//     (recall_v2.go). Flag/symbol-only drift recurs turn after
//     turn because the memory is dropped, not marked stale —
//     exactly the repeated pattern the ledger exists to catch.
//     File-evidence drift is recorded too, though the persisted
//     stale marker usually stops it recurring.
//   - extraction-gate: background session extraction produced a
//     summary the what-not-to-save gate dropped whole
//     (extraction.go) — the extractor keeps summarising derivable
//     content instead of durable decisions.
//
// Recording is best-effort and never breaks a turn: no recorder
// wired (the default, and whenever background_review is disabled)
// means findings are produced and discarded exactly as before,
// and a recorder error is logged, not returned.
//
// Source identity: the app marks each turn's context with
// WithMistakeSource ("session:<id>"), so occurrences count per
// distinct session/chat. Without a marked context (CLI paths that
// do not set one, tests), the agent falls back to a stable
// per-agent source: repeats within this agent's lifetime count
// once, and a restarted daemon is a new source. Known sharp edge
// (m-d4-review.md P3-4, documented): on unmarked paths each agent
// REBUILD (provider switch, chat-agent rebuild, ephemeral chats
// with no session id) is likewise a new "distinct source", so
// rebuilds alone can cross the threshold there. The app marks
// every turn path it owns with the real session id, so the
// fallback only governs unmarked paths; giving ephemeral chats a
// durable identity is future work.

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"
)

// mistakeRecorder is the ledger sink core reports findings to. It
// is satisfied structurally by app's adapter over review.Ledger,
// matching the typedMemorySource pattern: core names no review
// types.
type mistakeRecorder interface {
	RecordMistake(kind, subject, rule, how, source string) error
}

// mistakeSourceKey is the context key for the turn's
// session/chat source ref (see WithMistakeSource).
type mistakeSourceKey struct{}

// WithMistakeSource marks ctx with the session/chat identity
// mistake findings from this turn are attributed to. The ledger
// counts occurrences per distinct source, so the app sets this
// from the live session id on every turn path it owns.
func WithMistakeSource(ctx context.Context, source string) context.Context {
	if strings.TrimSpace(source) == "" {
		return ctx
	}
	return context.WithValue(ctx, mistakeSourceKey{}, source)
}

// mistakeSourceFromContext reads the source WithMistakeSource set.
func mistakeSourceFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	source, _ := ctx.Value(mistakeSourceKey{}).(string)
	return source
}

// SetMistakeRecorder wires the mistake-ledger sink. Nil disables
// recording (findings are discarded as before M-D4).
func (a *Agent) SetMistakeRecorder(rec mistakeRecorder) {
	a.typedMu.Lock()
	defer a.typedMu.Unlock()
	a.mistakeRec = rec
}

func (a *Agent) mistakeRecorder() mistakeRecorder {
	a.typedMu.RLock()
	defer a.typedMu.RUnlock()
	return a.mistakeRec
}

// agentSourceCounter distinguishes fallback sources between
// agents built in the same nanosecond.
var agentSourceCounter atomic.Uint64

// mistakeSource resolves the source ref for a finding: the
// context's session/chat identity when the app set one, else a
// stable per-agent fallback generated once.
func (a *Agent) mistakeSource(ctx context.Context) string {
	if source := mistakeSourceFromContext(ctx); source != "" {
		return source
	}
	a.typedMu.Lock()
	defer a.typedMu.Unlock()
	if a.mistakeSourceID == "" {
		a.mistakeSourceID = fmt.Sprintf("agent:%d-%d",
			time.Now().UnixNano(), agentSourceCounter.Add(1))
	}
	return a.mistakeSourceID
}

// recordMistake reports one finding from a turn context.
func (a *Agent) recordMistake(ctx context.Context, kind, subject, rule, how string) {
	a.recordMistakeFromSource(a.mistakeSource(ctx), kind, subject, rule, how)
}

// recordMistakeFromSource reports one finding with an explicit
// source (background extraction, whose goroutine outlives the
// turn context). Best-effort: errors are logged, never returned.
func (a *Agent) recordMistakeFromSource(source, kind, subject, rule, how string) {
	rec := a.mistakeRecorder()
	if rec == nil {
		return
	}
	if strings.TrimSpace(source) == "" {
		source = a.mistakeSource(context.Background())
	}
	if err := rec.RecordMistake(kind, subject, rule, how, source); err != nil {
		a.logf("mistake ledger: record %s finding for %q failed: %v", kind, subject, err)
	}
}

// driftMistakeRule renders the deterministic rule for a drift
// finding: the memory and its missing references, capped so a
// memory naming dozens of dead refs still yields a bounded rule.
// The missing set is part of the rule (and fingerprint): the same
// memory drifting on different refs is a different finding.
func driftMistakeRule(name string, missing []codeReference) string {
	const maxRefs = 8
	refs := missing
	suffix := ""
	if len(refs) > maxRefs {
		suffix = fmt.Sprintf(", +%d more", len(refs)-maxRefs)
		refs = refs[:maxRefs]
	}
	return fmt.Sprintf("Do not rely on memory %q without re-verifying its references (%s%s) against the current tree.",
		name, formatMissingRefs(refs), suffix)
}

const driftMistakeHow = "Re-verify the named references against the current tree before relying on this memory; update or forget the memory if they are gone."

const extractionGateRule = "Extract only durable decisions, facts and preferences into session memory; derivable code, file-structure and git-history content is dropped by the save gate."

const extractionGateHow = "When summarising a session, keep only what cannot be re-derived from the tree or git history."
