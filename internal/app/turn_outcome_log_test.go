package app

// M-G1 tests: the per-turn log record must be judgeable pass/fail.
// The "turn usage" line gains outcome/first_error/tools/
// tool_errors/gate_denied (appended, prefix unchanged), and a turn
// refused before it ran (budget pre-flight) writes a
// "turn refused category=..." line instead of leaving no record.
// `orion stats failures` aggregates exactly these lines.

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/budget"
	"github.com/irfan/orion/internal/model"
)

func TestTurnUsageLogCarriesOutcomeOK(t *testing.T) {
	a := testApp(t)
	defer a.Close()
	a.Budget = budget.New(100000)
	var logBuf bytes.Buffer
	a.Logger = log.New(&logBuf, "", 0)
	a.Provider = &usageScriptProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		return finalUsageResponse("done", model.Usage{PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15}), nil
	}}
	if _, _, err := a.HandleStreamForChat(context.Background(), 201, "hello", nil); err != nil {
		t.Fatalf("HandleStreamForChat: %v", err)
	}
	line := logBuf.String()
	for _, want := range []string{"turn usage", "outcome=ok", "first_error=none", "tools=0", "tool_errors=0", "gate_denied=0"} {
		if !strings.Contains(line, want) {
			t.Errorf("log missing %q; log:\n%s", want, line)
		}
	}
}

func TestTurnUsageLogCarriesOutcomeError(t *testing.T) {
	a := testApp(t)
	defer a.Close()
	a.Budget = budget.New(100000)
	var logBuf bytes.Buffer
	a.Logger = log.New(&logBuf, "", 0)
	a.Provider = &usageScriptProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		return nil, errors.New("provider stub returned status 402: insufficient balance")
	}}
	if _, _, err := a.HandleStreamForChat(context.Background(), 202, "hello", nil); err == nil {
		t.Fatal("HandleStreamForChat err = nil, want provider error")
	}
	line := logBuf.String()
	for _, want := range []string{"outcome=error", "first_error=provider"} {
		if !strings.Contains(line, want) {
			t.Errorf("log missing %q; log:\n%s", want, line)
		}
	}
	// Category only: the raw error text must not ride the record.
	if strings.Contains(line, "insufficient balance") && strings.Contains(line, "turn usage") &&
		strings.Contains(line[strings.Index(line, "turn usage"):], "insufficient") {
		t.Errorf("turn usage line leaks raw error text; log:\n%s", line)
	}
}

func TestBudgetRefusedTurnLogsRefusedLine(t *testing.T) {
	a := testApp(t)
	defer a.Close()
	a.Budget = budget.New(1) // projection alone exceeds this
	var logBuf bytes.Buffer
	a.Logger = log.New(&logBuf, "", 0)
	a.Provider = &usageScriptProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		return finalUsageResponse("done", model.Usage{TotalTokens: 15}), nil
	}}
	_, stats, err := a.HandleStreamForChat(context.Background(), 203, "hello", nil)
	if err == nil {
		t.Fatal("HandleStreamForChat err = nil, want budget refusal")
	}
	if stats != nil {
		t.Errorf("refused turn stats = %+v, want nil", stats)
	}
	line := logBuf.String()
	if !strings.Contains(line, "turn refused category=budget") {
		t.Errorf("log missing refused record; log:\n%s", line)
	}
	if strings.Contains(line, "turn usage") {
		t.Errorf("refused turn must not write a usage line; log:\n%s", line)
	}
}
