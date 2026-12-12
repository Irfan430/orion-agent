// M-H5: background review is a mechanical side call — it may
// run on the configured cheap tier, escalating once to the main
// provider when the cheap reply is unparseable or low-confidence.
// Unconfigured (no SideProvider) = main provider only, as before.
package review

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/model"
)

func TestReviewSideCallRouting(t *testing.T) {
	u := func(n int) model.Usage { return model.Usage{PromptTokens: n - 1, CompletionTokens: 1, TotalTokens: n} }

	t.Run("cheap valid proposals accepted, main untouched", func(t *testing.T) {
		main := &fakeProvider{reply: oneProposalReply, usage: u(500)}
		cheap := &fakeProvider{reply: oneProposalReply, usage: u(100)}
		e, _ := newEngine(t, main, enabledSettings())
		e.SideProvider = cheap
		e.SideEscalate = true
		res, err := e.Run(context.Background(), signalSession())
		if err != nil || res.Outcome != OutcomeProposals || cheap.calls != 1 || main.calls != 0 {
			t.Fatalf("res=%+v err=%v calls cheap=%d main=%d", res, err, cheap.calls, main.calls)
		}
		if res.TokensUsed != 100 {
			t.Errorf("TokensUsed = %d, want cheap tier's 100", res.TokensUsed)
		}
	})

	t.Run("cheap garbage escalates once, both attempts counted", func(t *testing.T) {
		main := &fakeProvider{reply: oneProposalReply, usage: u(500)}
		cheap := &fakeProvider{reply: "বুঝতে পারিনি, আবার বলুন", usage: u(100)}
		e, _ := newEngine(t, main, enabledSettings())
		e.SideProvider = cheap
		e.SideEscalate = true
		res, err := e.Run(context.Background(), signalSession())
		if err != nil || res.Outcome != OutcomeProposals || cheap.calls != 1 || main.calls != 1 {
			t.Fatalf("res=%+v err=%v calls cheap=%d main=%d", res, err, cheap.calls, main.calls)
		}
		if res.TokensUsed != 600 {
			t.Errorf("TokensUsed = %d, want 600 (cheap+escalation)", res.TokensUsed)
		}
	})

	t.Run("cheap low-confidence proposals escalate", func(t *testing.T) {
		low := strings.Replace(oneProposalReply, `"confidence":0.9`, `"confidence":0.2`, 1)
		main := &fakeProvider{reply: oneProposalReply, usage: u(500)}
		cheap := &fakeProvider{reply: low, usage: u(100)}
		e, _ := newEngine(t, main, enabledSettings())
		e.SideProvider = cheap
		e.SideEscalate = true
		res, err := e.Run(context.Background(), signalSession())
		if err != nil || main.calls != 1 || len(res.Proposals) != 1 {
			t.Fatalf("res=%+v err=%v main.calls=%d", res, err, main.calls)
		}
	})

	// Same route as main is not routing: the cheap-tier
	// confidence bar must not become final (escalation would
	// be suppressed as the identical call), or configuring
	// side_calls to the main model would be STRICTER than
	// leaving it unconfigured, where low-confidence proposals
	// are stored for the owner to decide.
	t.Run("same route as main is a no-op, low confidence stored", func(t *testing.T) {
		low := strings.Replace(oneProposalReply, `"confidence":0.9`, `"confidence":0.2`, 1)
		for _, tc := range []struct {
			name  string
			side  func(main *fakeProvider) *fakeProvider
			calls func(main, side *fakeProvider) (int, int)
		}{
			{"same instance", func(main *fakeProvider) *fakeProvider { return main },
				func(main, side *fakeProvider) (int, int) { return main.calls, 0 }},
			{"same provider and model", func(main *fakeProvider) *fakeProvider {
				return &fakeProvider{reply: low, usage: u(100), model: "same-model"}
			}, func(main, side *fakeProvider) (int, int) { return main.calls, side.calls }},
		} {
			main := &fakeProvider{reply: low, usage: u(500), model: "same-model"}
			side := tc.side(main)
			e, _ := newEngine(t, main, enabledSettings())
			e.SideProvider = side
			e.SideEscalate = true
			res, err := e.Run(context.Background(), signalSession())
			mainCalls, sideCalls := tc.calls(main, side)
			if err != nil || res.Outcome != OutcomeProposals || len(res.Proposals) != 1 {
				t.Errorf("%s: res=%+v err=%v, want low-confidence proposal stored as unconfigured", tc.name, res, err)
			}
			if mainCalls != 1 || sideCalls != 0 {
				t.Errorf("%s: calls main=%d side=%d, want 1/0 (one main-model call, no validator)", tc.name, mainCalls, sideCalls)
			}
		}
	})

	t.Run("escalation off: cheap failure is the outcome", func(t *testing.T) {
		main := &fakeProvider{reply: oneProposalReply, usage: u(500)}
		cheap := &fakeProvider{reply: "garbage", usage: u(100)}
		e, _ := newEngine(t, main, enabledSettings())
		e.SideProvider = cheap
		e.SideEscalate = false
		res, err := e.Run(context.Background(), signalSession())
		if err == nil || res.Outcome != OutcomeError || main.calls != 0 {
			t.Fatalf("res=%+v err=%v main.calls=%d", res, err, main.calls)
		}
		if res.TokensUsed != 100 {
			t.Errorf("TokensUsed = %d, want cheap spend 100 even on failure", res.TokensUsed)
		}
	})
}
