package core

// M-G4 failover drill matrix: every typed failure class the
// classifier recognises (plus the fail-closed None shapes) driven
// through the real agent loop against scripted fake providers.
//
// For each eligible class the drill asserts, in one turn:
//   - provider call sequence is exactly [primary, fallback]
//     (one attempt each, in chain order);
//   - the final answer is the fallback's;
//   - exactly one hop is recorded with the right class;
//   - the primary is benched for the class cooldown
//     (CooledUntil ≈ now + class.Cooldown());
//   - the NEXT turn starts on the fallback (cooled primary is
//     not retried).
//
// For each None shape: no failover, fallback never called, the
// primary is NOT benched, the turn fails with the original error.
//
// Mid-turn drills repeat the eligible classes with a tool already
// executed on the primary: the fallback must continue from the
// same messages (tool result present exactly once, user input
// exactly once) and the tool must not re-execute.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/tools"
)

// drillTimeoutError is a net.Error reporting Timeout() == true —
// the shape a slow provider / stalled resolver surfaces as.
type drillTimeoutError struct{}

func (drillTimeoutError) Error() string   { return "dial tcp: i/o timeout" }
func (drillTimeoutError) Timeout() bool   { return true }
func (drillTimeoutError) Temporary() bool { return true }

var _ net.Error = drillTimeoutError{}

type drillCase struct {
	name  string
	err   error
	class model.FailoverClass // FailoverNone = must not fail over
}

func drillCases() []drillCase {
	api := func(status int, body string) error {
		return &model.APIError{Provider: "primary", Status: status, Body: body}
	}
	return []drillCase{
		{"auth-401", api(401, "Incorrect API key provided"), model.FailoverAuth},
		{"auth-403", api(403, "forbidden"), model.FailoverAuth},
		{"billing-402", api(402, "Insufficient Balance"), model.FailoverBilling},
		{"rate-limit-429", api(429, "Rate limit reached"), model.FailoverRateLimit},
		{"model-not-found-404", api(404, "model not found"), model.FailoverModelNotFound},
		{"server-500", api(500, "internal error"), model.FailoverTransient},
		{"server-503", api(503, "overloaded"), model.FailoverTransient},
		{"timeout", fmt.Errorf("primary: request failed: %w", drillTimeoutError{}), model.FailoverTransient},
		{"eof", fmt.Errorf("primary: reading stream: %w", io.ErrUnexpectedEOF), model.FailoverTransient},
		{"conn-reset", fmt.Errorf("primary: request failed: %w", syscall.ECONNRESET), model.FailoverTransient},
		// Fail-closed shapes: another provider would reject the
		// same request, or the fault is configuration, or the
		// error is unrecognised — never switch on a guess.
		{"context-overflow-400", api(400, "maximum context length exceeded"), model.FailoverNone},
		{"bad-request-422", api(422, "invalid tool schema"), model.FailoverNone},
		{"dns", fmt.Errorf("primary: dial: %w", &net.DNSError{Err: "no such host", Name: "api.example.invalid", IsNotFound: true}), model.FailoverNone},
		{"malformed-response", errors.New("primary: malformed response: invalid character '<'"), model.FailoverNone},
		{"unknown", errors.New("primary: something entirely new broke"), model.FailoverNone},
	}
}

// drillRecorder records the provider call sequence across fakes.
type drillRecorder struct {
	mu    sync.Mutex
	calls []string
}

func (r *drillRecorder) record(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, name)
}

func (r *drillRecorder) sequence() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.calls...)
}

func TestFailoverDrillMatrix(t *testing.T) {
	for _, tc := range drillCases() {
		t.Run(tc.name, func(t *testing.T) {
			rec := &drillRecorder{}
			primary := &namedScriptProvider{name: "primary", chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
				rec.record("primary")
				return nil, tc.err
			}}
			fallback := &namedScriptProvider{name: "fallback", chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
				rec.record("fallback")
				return textResponse("answer from fallback"), nil
			}}
			a := newTestAgent(t, testConfig(5), primary, tools.NewRegistry(), newFakeStore())
			chain := testChain(t, map[string]*namedScriptProvider{"primary": primary, "fallback": fallback}, "primary", "fallback")
			a.SetFallbackChain(chain)

			before := time.Now()
			reply, finished, err := runWithTurnFinished(t, a, "drill hello")

			if tc.class == model.FailoverNone {
				if err == nil {
					t.Fatalf("Run: nil error, want the original failure (class none must not fail over)")
				}
				if got := rec.sequence(); len(got) != 1 || got[0] != "primary" {
					t.Errorf("call sequence = %v, want [primary] only", got)
				}
				if fallback.chatCallCount() != 0 {
					t.Errorf("fallback calls = %d, want 0", fallback.chatCallCount())
				}
				if chain.IsCooled("primary") {
					t.Errorf("primary benched after a none-class failure, want not benched")
				}
				if len(finished.FallbackHops) != 0 {
					t.Errorf("hops = %+v, want none", finished.FallbackHops)
				}
				return
			}

			if err != nil {
				t.Fatalf("Run: %v, want continuation on fallback", err)
			}
			if reply != "answer from fallback" {
				t.Errorf("reply = %q, want fallback answer", reply)
			}
			if got := rec.sequence(); len(got) != 2 || got[0] != "primary" || got[1] != "fallback" {
				t.Errorf("call sequence = %v, want [primary fallback]", got)
			}
			if len(finished.FallbackHops) != 1 {
				t.Fatalf("hops = %+v, want exactly one", finished.FallbackHops)
			}
			hop := finished.FallbackHops[0]
			if hop.From != "primary" || hop.To != "fallback" || hop.Class != tc.class {
				t.Errorf("hop = %+v, want primary->fallback (%v)", hop, tc.class)
			}
			if finished.ServingProvider != "fallback" {
				t.Errorf("ServingProvider = %q, want fallback", finished.ServingProvider)
			}
			// Cooldown: benched until ≈ failure time + class cooldown.
			until, ok := chain.CooledUntil("primary")
			if !ok {
				t.Fatalf("primary not benched after %v failure", tc.class)
			}
			want := before.Add(tc.class.Cooldown())
			if until.Before(want.Add(-5*time.Second)) || until.After(time.Now().Add(tc.class.Cooldown()).Add(5*time.Second)) {
				t.Errorf("CooledUntil = %v, want ≈ %v (class cooldown %v)", until, want, tc.class.Cooldown())
			}
			if chain.IsCooled("fallback") {
				t.Errorf("fallback benched, want only the failed provider benched")
			}
			// Next turn while cooled: starts on fallback, primary
			// is not retried.
			reply2, _, err := runWithTurnFinished(t, a, "drill again")
			if err != nil {
				t.Fatalf("turn 2: %v", err)
			}
			if reply2 != "answer from fallback" {
				t.Errorf("turn 2 reply = %q, want fallback answer", reply2)
			}
			if primary.chatCallCount() != 1 {
				t.Errorf("primary calls after turn 2 = %d, want 1 (cooled primary not retried)", primary.chatCallCount())
			}
			if fallback.chatCallCount() != 2 {
				t.Errorf("fallback calls after turn 2 = %d, want 2", fallback.chatCallCount())
			}
		})
	}
}

// TestFailoverDrillMidTurnToolNotReexecuted: for every eligible
// class, step 1 executes a tool on the primary and step 2 fails
// with the class error. The fallback continues the SAME step:
// tool runs exactly once, its result and the user input each
// appear exactly once in the fallback's request (history
// integrity — no restart, no duplication).
func TestFailoverDrillMidTurnToolNotReexecuted(t *testing.T) {
	for _, tc := range drillCases() {
		if tc.class == model.FailoverNone {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			echo := &echoTool{}
			reg := tools.NewRegistry()
			if err := reg.Register(echo); err != nil {
				t.Fatal(err)
			}
			rec := &drillRecorder{}
			primary := &namedScriptProvider{name: "primary", chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
				rec.record("primary")
				if call == 1 {
					return toolCallResponse("call-1", "calculator", `{"text":"hi"}`), nil
				}
				return nil, tc.err
			}}
			fallback := &namedScriptProvider{name: "fallback", chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
				rec.record("fallback")
				return textResponse("continued after tool"), nil
			}}
			a := newTestAgent(t, testConfig(5), primary, reg, newFakeStore())
			a.SetFallbackChain(testChain(t, map[string]*namedScriptProvider{"primary": primary, "fallback": fallback}, "primary", "fallback"))

			reply, finished, err := runWithTurnFinished(t, a, "say hi via echo")
			if err != nil {
				t.Fatalf("Run: %v, want mid-turn continuation on fallback", err)
			}
			if reply != "continued after tool" {
				t.Errorf("reply = %q, want fallback continuation", reply)
			}
			if got := echo.callCount(); got != 1 {
				t.Errorf("tool executions = %d, want exactly 1 (failover must not re-execute)", got)
			}
			if got := rec.sequence(); len(got) != 3 || got[0] != "primary" || got[1] != "primary" || got[2] != "fallback" {
				t.Errorf("call sequence = %v, want [primary primary fallback]", got)
			}
			if len(finished.FallbackHops) != 1 || finished.FallbackHops[0].Class != tc.class {
				t.Errorf("hops = %+v, want one %v hop", finished.FallbackHops, tc.class)
			}
			req := fallback.lastRequest()
			toolResults, userInputs := 0, 0
			for _, m := range req.Messages {
				if m.Role == "tool" && m.ToolCallID == "call-1" {
					toolResults++
					if m.Content != "calculator:hi" {
						t.Errorf("tool result content = %q, want calculator:hi", m.Content)
					}
				}
				if m.Role == "user" && strings.Contains(m.Content, "say hi via echo") {
					userInputs++
				}
			}
			if toolResults != 1 {
				t.Errorf("tool results in fallback request = %d, want exactly 1; messages=%+v", toolResults, req.Messages)
			}
			if userInputs != 1 {
				t.Errorf("user inputs in fallback request = %d, want exactly 1", userInputs)
			}
		})
	}
}

// TestFailoverDrillCancelledTurnDoesNotFailOver: a cancelled turn
// (/stop, shutdown) ends; it must not burn a fallback call even
// when the provider error is failover-eligible.
func TestFailoverDrillCancelledTurnDoesNotFailOver(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	primary := &namedScriptProvider{name: "primary", chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
		cancel() // /stop lands while the step is in flight
		return nil, &model.APIError{Provider: "primary", Status: 402, Body: "Insufficient Balance"}
	}}
	fallback := &namedScriptProvider{name: "fallback"}
	a := newTestAgent(t, testConfig(5), primary, tools.NewRegistry(), newFakeStore())
	chain := testChain(t, map[string]*namedScriptProvider{"primary": primary, "fallback": fallback}, "primary", "fallback")
	a.SetFallbackChain(chain)
	if _, err := a.Run(ctx, "hello"); err == nil {
		t.Fatal("Run on cancelled ctx: nil error, want failure")
	}
	if fallback.chatCallCount() != 0 {
		t.Errorf("fallback calls = %d, want 0 (cancelled turn must not fail over)", fallback.chatCallCount())
	}
	if chain.IsCooled("primary") {
		t.Errorf("primary benched by a cancelled turn, want not benched")
	}
}

// TestFailoverDrillExhaustedChainBenchesBoth: primary and fallback
// both fail with eligible classes — one attempt each, both
// benched, honest error naming the fallback exhaustion. The next
// turn must not retry either while both are cooled... it keeps
// the current provider (restore rule: every entry benched keeps
// current), so assert only the bench state + first-turn facts.
func TestFailoverDrillExhaustedChainBenchesBoth(t *testing.T) {
	primary := &namedScriptProvider{name: "primary", chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
		return nil, &model.APIError{Provider: "primary", Status: 503, Body: "overloaded"}
	}}
	fallback := &namedScriptProvider{name: "fallback", chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
		return nil, &model.APIError{Provider: "fallback", Status: 429, Body: "slow down"}
	}}
	a := newTestAgent(t, testConfig(5), primary, tools.NewRegistry(), newFakeStore())
	chain := testChain(t, map[string]*namedScriptProvider{"primary": primary, "fallback": fallback}, "primary", "fallback")
	a.SetFallbackChain(chain)
	_, finished, err := runWithTurnFinished(t, a, "hello")
	if err == nil {
		t.Fatal("Run with both providers failing: nil error, want honest failure")
	}
	if primary.chatCallCount() != 1 || fallback.chatCallCount() != 1 {
		t.Errorf("calls primary=%d fallback=%d, want 1 each", primary.chatCallCount(), fallback.chatCallCount())
	}
	if !chain.IsCooled("primary") || !chain.IsCooled("fallback") {
		t.Errorf("cooled primary=%v fallback=%v, want both benched", chain.IsCooled("primary"), chain.IsCooled("fallback"))
	}
	if len(finished.FallbackHops) != 1 || finished.FallbackHops[0].Class != model.FailoverTransient {
		t.Errorf("hops = %+v, want one transient hop", finished.FallbackHops)
	}
}
