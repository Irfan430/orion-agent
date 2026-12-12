package app

// M-A1 (P1-4, P2-20) tests: every finished turn writes one
// structured "turn usage" log line, unconditionally — not only
// when the budget errors. The line carries the turn's usage
// record (tokens, prompt, cached, steps, latency, model,
// provider) so a reply footer's numbers are verifiable in the
// daemon log.
import (
	"bytes"
	"context"
	"fmt"
	"log"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/budget"
	"github.com/irfan/orion/internal/core"
	"github.com/irfan/orion/internal/model"
)

// scriptedGlobalApp rebuilds the test app's global agent on a
// scripted provider returning one final response with known usage,
// so Handle / HandleStream tests can assert the exact logged
// numbers. testApp's agent is built on stubProvider (zero usage),
// and the global path runs on a.Agent — not on a.Provider, which
// only feeds per-chat agents.
func scriptedGlobalApp(t *testing.T, u model.Usage) (*App, *bytes.Buffer) {
	t.Helper()
	a := testApp(t)
	var logBuf bytes.Buffer
	a.Logger = log.New(&logBuf, "", 0)
	prov := &usageScriptProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		return finalUsageResponse("done", u), nil
	}}
	agent, err := core.NewAgent(a.Config, prov, a.Tools, a.Memory)
	if err != nil {
		t.Fatalf("NewAgent: %v", err)
	}
	a.Agent = agent
	return a, &logBuf
}

func assertOneTurnUsageLine(t *testing.T, logBuf *bytes.Buffer, stats *core.TurnStats) {
	t.Helper()
	if got := strings.Count(logBuf.String(), "turn usage"); got != 1 {
		t.Fatalf("log has %d 'turn usage' lines, want exactly 1; log:\n%s", got, logBuf.String())
	}
	line := logBuf.String()
	for _, want := range []string{
		fmt.Sprintf("tokens=%d", stats.Tokens),
		fmt.Sprintf("prompt=%d", stats.PromptTokens),
		fmt.Sprintf("cached=%d", stats.CacheHitTokens),
		fmt.Sprintf("steps=%d", stats.Steps),
		fmt.Sprintf("model=%s", stats.Model),
		fmt.Sprintf("provider=%s", stats.Provider),
		"latency=",
	} {
		if !strings.Contains(line, want) {
			t.Errorf("log line missing %q; log:\n%s", want, line)
		}
	}
}

// TestTurnUsageLoggedOnNormalTurn proves the M-A1 exit condition:
// a normal turn that stays inside its budget still writes exactly
// one "turn usage" line, and the line's numbers are the turn's own
// stats (the same record the footer renders).
func TestTurnUsageLoggedOnNormalTurn(t *testing.T) {
	a := testApp(t)
	defer a.Close()
	a.Budget = budget.New(100000)
	var logBuf bytes.Buffer
	a.Logger = log.New(&logBuf, "", 0)
	a.Provider = &usageScriptProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		return finalUsageResponse("done", model.Usage{
			PromptTokens:         3000,
			CompletionTokens:     337,
			TotalTokens:          3337,
			PromptCacheHitTokens: 2000,
			CacheReported:        true,
		}), nil
	}}
	_, stats, err := a.HandleStreamForChat(context.Background(), 111, "hello", nil)
	if err != nil {
		t.Fatalf("HandleStreamForChat: %v", err)
	}
	if stats == nil {
		t.Fatal("HandleStreamForChat stats = nil, want stats")
	}
	if got := strings.Count(logBuf.String(), "turn usage"); got != 1 {
		t.Fatalf("log has %d 'turn usage' lines, want exactly 1; log:\n%s", got, logBuf.String())
	}
	line := logBuf.String()
	for _, want := range []string{
		fmt.Sprintf("tokens=%d", stats.Tokens),
		fmt.Sprintf("prompt=%d", stats.PromptTokens),
		fmt.Sprintf("cached=%d", stats.CacheHitTokens),
		fmt.Sprintf("steps=%d", stats.Steps),
		fmt.Sprintf("model=%s", stats.Model),
		fmt.Sprintf("provider=%s", stats.Provider),
		"latency=",
	} {
		if !strings.Contains(line, want) {
			t.Errorf("log line missing %q; log:\n%s", want, line)
		}
	}
	if stats.Tokens != 3337 || stats.PromptTokens != 3000 || stats.CacheHitTokens != 2000 {
		t.Errorf("stats = %+v, want {Tokens:3337 Prompt:3000 Cached:2000}", stats)
	}
}

// TestTurnUsageLoggedOnOverBudgetTurn proves the line is written
// even when recording the turn fails the budget: the over-budget
// warning and the usage line are separate lines, and the usage
// line still appears exactly once.
func TestTurnUsageLoggedOnOverBudgetTurn(t *testing.T) {
	a := testApp(t)
	defer a.Close()
	a.Budget = budget.New(100)
	var logBuf bytes.Buffer
	a.Logger = log.New(&logBuf, "", 0)
	a.Provider = &usageScriptProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		return finalUsageResponse("done", model.Usage{
			PromptTokens:     100,
			CompletionTokens: 50,
			TotalTokens:      150,
		}), nil
	}}
	_, stats, err := a.HandleStreamForChat(context.Background(), 112, "first", nil)
	if err == nil {
		t.Fatal("HandleStreamForChat err = nil, want ErrBudgetExceeded")
	}
	if stats == nil {
		t.Fatal("HandleStreamForChat stats = nil, want stats for the over-budget turn")
	}
	if got := strings.Count(logBuf.String(), "turn usage"); got != 1 {
		t.Fatalf("log has %d 'turn usage' lines, want exactly 1; log:\n%s", got, logBuf.String())
	}
	if !strings.Contains(logBuf.String(), "over daily budget") {
		t.Errorf("log missing the over-budget warning; log:\n%s", logBuf.String())
	}
	if !strings.Contains(logBuf.String(), "tokens=150") {
		t.Errorf("log line missing tokens=150; log:\n%s", logBuf.String())
	}
}

// TestHandleLogsTurnUsage proves the M-A1 line is written for a
// global-path turn (`orion run` / `orion chat`): App.Handle runs
// the turn on the global agent, not the per-chat path, so it must
// capture the TurnFinished stats and log them the same way.
func TestHandleLogsTurnUsage(t *testing.T) {
	a, logBuf := scriptedGlobalApp(t, model.Usage{
		PromptTokens:         3000,
		CompletionTokens:     337,
		TotalTokens:          3337,
		PromptCacheHitTokens: 2000,
		CacheReported:        true,
	})
	defer a.Close()
	if _, err := a.Handle(context.Background(), "hello"); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	// Handle returns no stats, so assert the known scripted
	// numbers directly (the footer-less global path logs the same
	// usage record the chat path's stats carry).
	if got := strings.Count(logBuf.String(), "turn usage"); got != 1 {
		t.Fatalf("log has %d 'turn usage' lines, want exactly 1; log:\n%s", got, logBuf.String())
	}
	line := logBuf.String()
	for _, want := range []string{
		"tokens=3337", "prompt=3000", "cached=2000",
		"steps=", "model=", "provider=", "latency=",
	} {
		if !strings.Contains(line, want) {
			t.Errorf("log line missing %q; log:\n%s", want, line)
		}
	}
}

// TestHandleStreamLogsTurnUsage proves the same for the streaming
// global path: HandleStream already captures TurnStats, so the
// line's numbers must be that turn's stats.
func TestHandleStreamLogsTurnUsage(t *testing.T) {
	a, logBuf := scriptedGlobalApp(t, model.Usage{
		PromptTokens:         3000,
		CompletionTokens:     337,
		TotalTokens:          3337,
		PromptCacheHitTokens: 2000,
		CacheReported:        true,
	})
	defer a.Close()
	_, stats, err := a.HandleStream(context.Background(), "hello", nil)
	if err != nil {
		t.Fatalf("HandleStream: %v", err)
	}
	if stats == nil {
		t.Fatal("HandleStream stats = nil, want stats")
	}
	assertOneTurnUsageLine(t, logBuf, stats)
}
