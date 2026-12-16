package core

// Fix round 2 regression tests (binding review FAIL on 42b3bb8):
// the web_fetch budget refusal is deliberately not a tool error
// (failed=false, graceful cost cap), but finalisation recorded it
// as a success — deleting the identical-failure count, so an
// identical fetch repeated after the budget was exhausted never
// tripped the fail-loop guard and looped to max_steps, and a
// budget refusal also reset an already-armed count. The refusal
// must count toward the guard (separate loopCounted flag) without
// changing tool-error/outcome semantics.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/irfan/orion/internal/model"
)

// P2 (fix2): six distinct fetches exhaust the direct allowance;
// the model then repeats one identical over-budget fetch forever.
// Two budget refusals arm the guard, the third identical attempt
// is refused by the guard and the turn stops with FailLoopError —
// it must not loop to max_steps. The budget refusals themselves
// stay non-errors: the only tool error counted is the guard's own
// refusal result.
func TestFetchBudgetRefusalTripsFailLoopGuard(t *testing.T) {
	prov := &fakeProvider{chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
		if call <= 6 {
			return toolCallResponse(fmt.Sprintf("call-%d", call), "web_fetch", fetchArgs(call)), nil
		}
		return toolCallResponse(fmt.Sprintf("call-%d", call), "web_fetch", fetchArgs(7)), nil
	}}
	a, _, fetch, mem := fetchBudgetAgent(t, prov, fakeSearchResults)
	var finished *ProgressEvent
	_, err := a.RunWithEventHandler(context.Background(), "read these pages", func(ev ProgressEvent) {
		if ev.Kind == EventTurnFinished {
			e := ev
			finished = &e
		}
	})
	var loopErr *FailLoopError
	if !errors.As(err, &loopErr) {
		t.Fatalf("err = %v, want *FailLoopError (identical over-budget fetch must trip the guard, not loop to max_steps)", err)
	}
	if loopErr.Tool != "web_fetch" {
		t.Errorf("FailLoopError.Tool = %q, want web_fetch", loopErr.Tool)
	}
	if loopErr.Attempts != 2 {
		t.Errorf("FailLoopError.Attempts = %d, want 2 (two budget refusals arm the guard)", loopErr.Attempts)
	}
	if !strings.Contains(loopErr.LastError, "fetch budget reached") {
		t.Errorf("FailLoopError.LastError = %q, want the budget refusal text", loopErr.LastError)
	}
	if got := fetch.callCount(); got != 6 {
		t.Errorf("web_fetch executed %d times, want exactly 6 (direct allowance)", got)
	}
	// 6 executed + 2 budget refusals + 1 guard refusal, then stop:
	// no further provider steps.
	if prov.chatCalls != 9 {
		t.Errorf("provider steps = %d, want 9", prov.chatCalls)
	}
	results := toolResults(mem)
	if len(results) != 9 {
		t.Fatalf("tool results = %d, want 9 (linkage preserved)", len(results))
	}
	for i, want := range []string{"fetch budget reached", "fetch budget reached"} {
		if !strings.Contains(results[6+i].Content, want) {
			t.Errorf("result %d = %q, want a budget refusal", 6+i, results[6+i].Content)
		}
		if strings.HasPrefix(results[6+i].Content, "Error") {
			t.Errorf("budget refusal %d must not be an error result: %q", i, results[6+i].Content)
		}
	}
	if !strings.Contains(results[8].Content, "was not executed") {
		t.Errorf("ninth result = %q, want the guard refusal", results[8].Content)
	}
	// Outcome semantics unchanged: budget refusals are not tool
	// errors; only the guard refusal counts.
	if finished == nil {
		t.Fatal("no TurnFinished event")
	}
	if finished.ToolErrors != 1 {
		t.Errorf("ToolErrors = %d, want 1 (guard refusal only; budget refusals are not tool errors)", finished.ToolErrors)
	}
	if finished.ToolCalls != 9 {
		t.Errorf("ToolCalls = %d, want 9", finished.ToolCalls)
	}
}

// P3 (fix2): the stored last-failure text is bounded at record
// time (512 bytes), and the bound never splits a UTF-8 rune.
func TestLastFailStoredTextBoundedUTF8Safe(t *testing.T) {
	s := fix1State("")
	// 600 bytes of a 3-byte rune: a naive 512-byte cut lands
	// mid-rune.
	s.recordOutcome("calculator", `{"x":1}`, true, true, strings.Repeat("€", 200))
	stored := s.lastFail[failKey("calculator", `{"x":1}`)]
	if len(stored) > 512 {
		t.Errorf("stored lastFail = %d bytes, want <= 512", len(stored))
	}
	if !utf8.ValidString(stored) {
		t.Errorf("stored lastFail is not valid UTF-8: %q", stored)
	}
	if got := boundFailText(strings.Repeat("€", 200)); len(got) > 512 || !utf8.ValidString(got) {
		t.Errorf("boundFailText = %d bytes valid=%v, want <=512 and valid UTF-8", len(got), utf8.ValidString(got))
	}
	// Short text is stored byte-identical (modulo the existing
	// trim in boundFailText).
	s.recordOutcome("calculator", `{"x":2}`, true, true, "boom exploded")
	if got := s.lastFail[failKey("calculator", `{"x":2}`)]; got != "boom exploded" {
		t.Errorf("stored short lastFail = %q, want %q", got, "boom exploded")
	}
}
