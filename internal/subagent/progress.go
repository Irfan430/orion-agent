package subagent

import "context"

// ProgressEvent is one child tool call's lifecycle, forwarded to the
// parent turn so its activity folds into the parent's terminal card
// (card-UX fix) instead of being invisible — or, worse, getting a
// card of its own. Tool events only: child text, steps and turn
// boundaries never forward (they would corrupt the parent's reply
// stream). The type lives in this leaf package because every layer
// of the chain — messaging (sink owner), tools (spawn), Manager,
// app executor (child loop) — can import it without a cycle.
type ProgressEvent struct {
	ToolName  string
	Arguments string // raw JSON arguments, as the child model sent them
	Finished  bool   // false = started, true = finished
	Failed    bool   // finished with an error
}

// ProgressFunc receives child tool ProgressEvents. It may be called
// concurrently from several children and must be fast/non-blocking.
// The sink owner (the parent turn) closes it when the turn's final
// reply is sent: events after that are dropped by the owner, so a
// long-running child can never post after the parent's answer.
type ProgressFunc func(ev ProgressEvent)

type progressKey struct{}

// WithProgress carries fn in ctx. The Manager installs it on the
// executor's task context; messaging installs the parent turn's
// sink on the handler context so the spawn tool can pick it up.
func WithProgress(ctx context.Context, fn ProgressFunc) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, progressKey{}, fn)
}

// ProgressFromContext returns the ProgressFunc ctx carries, or nil.
func ProgressFromContext(ctx context.Context) ProgressFunc {
	if ctx == nil {
		return nil
	}
	fn, _ := ctx.Value(progressKey{}).(ProgressFunc)
	return fn
}
