package core

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/tools"
)

// Per-chat isolation S1 (F-04, ISO-D1): a panic in the agent loop
// must be recovered at Agent.run, surfaced as a typed generic
// error, and leave the agent usable for the next turn. Tests use
// the public Run seam; panics are injected at the provider
// boundary (after the user message is recorded) and at the memory
// boundary (before it is recorded).

type recoverEventSink struct {
	mu     sync.Mutex
	events []ProgressEvent
}

func (s *recoverEventSink) handler() EventHandler {
	return func(ev ProgressEvent) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.events = append(s.events, ev)
	}
}

func (s *recoverEventSink) count(kind EventKind) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, ev := range s.events {
		if ev.Kind == kind {
			n++
		}
	}
	return n
}

func (s *recoverEventSink) turnFinished() []ProgressEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []ProgressEvent
	for _, ev := range s.events {
		if ev.Kind == EventTurnFinished {
			out = append(out, ev)
		}
	}
	return out
}

// runGuarded runs fn and fails cleanly instead of hanging the
// suite if runMu was not released by the panic path.
func runGuarded(t *testing.T, fn func() (string, error)) (string, error) {
	t.Helper()
	type res struct {
		out string
		err error
	}
	ch := make(chan res, 1)
	go func() {
		out, err := fn()
		ch <- res{out, err}
	}()
	select {
	case r := <-ch:
		return r.out, r.err
	case <-time.After(10 * time.Second):
		t.Fatal("run did not return within 10s (runMu not released?)")
		return "", nil
	}
}

func TestRunPanicRecoveredTypedErrorAndSecondTurn(t *testing.T) {
	const secret = "sk-FAKEFAKEFAKE1234"
	prov := &fakeProvider{chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
		if call == 1 {
			panic("loop exploded with " + secret)
		}
		return textResponse("second answer"), nil
	}}
	mem := newFakeStore()
	a := newTestAgent(t, testConfig(5), prov, tools.NewRegistry(), mem)
	var logBuf bytes.Buffer
	a.SetLogger(log.New(&logBuf, "", 0))
	a.RestoreRevealedTools([]string{"screenshot"})

	sink1 := &recoverEventSink{}
	out, err := runGuarded(t, func() (string, error) {
		return a.RunWithEventHandler(context.Background(), "first input", sink1.handler())
	})
	if out != "" {
		t.Errorf("panic turn result = %q, want empty", out)
	}
	if !errors.Is(err, ErrTurnPanic) {
		t.Fatalf("panic turn err = %v, want errors.Is ErrTurnPanic", err)
	}
	if err.Error() != "core: turn failed (internal panic recovered); see daemon log" {
		t.Errorf("panic turn err text = %q, want pinned generic text", err.Error())
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "loop exploded") {
		t.Errorf("panic value echoed to chat in err: %q", err.Error())
	}
	// Stack goes to the daemon log, redacted.
	logged := logBuf.String()
	if !strings.Contains(logged, "loop exploded") {
		t.Errorf("log missing panic value; log = %q", logged)
	}
	if strings.Contains(logged, secret) {
		t.Errorf("log contains unredacted secret")
	}
	if !strings.Contains(logged, "goroutine") {
		t.Errorf("log missing stack trace; log = %q", logged)
	}
	// Accepted residual: no TurnFinished on the panic path.
	if n := sink1.count(EventTurnFinished); n != 0 {
		t.Errorf("panic turn emitted %d TurnFinished, want 0 (pinned residual)", n)
	}
	// History: orphan user message stays, no assistant appended.
	msgs := mem.allMessages()
	if len(msgs) != 1 || msgs[0].Role != "user" || msgs[0].Content != "first input" {
		t.Fatalf("history after panic = %+v, want single orphan user message", msgs)
	}
	// Revealed tools persist across the panic, as across a turn.
	if got := a.RevealedTools(); len(got) != 1 || got[0] != "screenshot" {
		t.Errorf("revealed tools after panic = %v, want [screenshot]", got)
	}
	// shutDown unchanged.
	a.shutMu.Lock()
	down := a.shutDown
	a.shutMu.Unlock()
	if down {
		t.Error("shutDown = true after panic, want unchanged false")
	}

	// Second turn on the same agent completes (runMu released,
	// handler cleared: sink1 sees nothing of turn 2).
	sink2 := &recoverEventSink{}
	out, err = runGuarded(t, func() (string, error) {
		return a.RunWithEventHandler(context.Background(), "second input", sink2.handler())
	})
	if err != nil || out != "second answer" {
		t.Fatalf("second turn = (%q, %v), want (second answer, nil)", out, err)
	}
	if n := sink1.count(EventTurnFinished); n != 0 {
		t.Errorf("first handler received %d TurnFinished after its turn, want 0 (handler not cleared)", n)
	}
	if n := sink2.count(EventTurnFinished); n != 1 {
		t.Errorf("second handler TurnFinished = %d, want 1", n)
	}
	msgs = mem.allMessages()
	if len(msgs) != 3 || msgs[2].Role != "assistant" || msgs[2].Content != "second answer" {
		t.Errorf("history after second turn = %+v, want user,user,assistant", msgs)
	}
}

// panicStore panics in RecentMessages (before the user message is
// recorded) on its first call only.
type panicStore struct {
	*fakeStore
	mu    sync.Mutex
	calls int
}

func (s *panicStore) RecentMessages(n int) ([]model.Message, error) {
	s.mu.Lock()
	s.calls++
	first := s.calls == 1
	s.mu.Unlock()
	if first {
		panic("memory exploded")
	}
	return s.fakeStore.RecentMessages(n)
}

func TestRunPanicBeforeRecordRecordsNothing(t *testing.T) {
	prov := &fakeProvider{}
	mem := &panicStore{fakeStore: newFakeStore()}
	a := newTestAgent(t, testConfig(5), prov, tools.NewRegistry(), mem)
	var logBuf bytes.Buffer
	a.SetLogger(log.New(&logBuf, "", 0))

	out, err := runGuarded(t, func() (string, error) {
		return a.Run(context.Background(), "doomed input")
	})
	if out != "" || !errors.Is(err, ErrTurnPanic) {
		t.Fatalf("panic-before-record = (%q, %v), want (\"\", ErrTurnPanic)", out, err)
	}
	if msgs := mem.allMessages(); len(msgs) != 0 {
		t.Errorf("history = %+v, want nothing recorded", msgs)
	}
	// Agent still usable.
	out, err = runGuarded(t, func() (string, error) {
		return a.Run(context.Background(), "healthy input")
	})
	if err != nil || out != "canned answer" {
		t.Fatalf("turn after panic-before-record = (%q, %v), want (canned answer, nil)", out, err)
	}
}

func TestRunPanicSideUsageFoldsNextTurnSubagentReset(t *testing.T) {
	var a *Agent
	prov := &fakeProvider{chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
		if call == 1 {
			// Spend accrued during the panic turn, before the panic.
			a.AddSideChannelUsage(model.Usage{PromptTokens: 5, CompletionTokens: 2, TotalTokens: 7})
			a.AddSubagentUsage(11)
			panic("mid-turn explosion")
		}
		resp := textResponse("ok")
		resp.Usage = model.Usage{PromptTokens: 8, CompletionTokens: 2, TotalTokens: 10}
		return resp, nil
	}}
	a = newTestAgent(t, testConfig(5), prov, tools.NewRegistry(), newFakeStore())

	if _, err := runGuarded(t, func() (string, error) {
		return a.Run(context.Background(), "panic turn")
	}); !errors.Is(err, ErrTurnPanic) {
		t.Fatalf("panic turn err = %v, want ErrTurnPanic", err)
	}

	// Next turn: side spend folds in exactly once (not drained by
	// recover); subagent total was reset at this turn's start.
	sink := &recoverEventSink{}
	if _, err := runGuarded(t, func() (string, error) {
		return a.RunWithEventHandler(context.Background(), "next turn", sink.handler())
	}); err != nil {
		t.Fatalf("next turn err = %v", err)
	}
	fin := sink.turnFinished()
	if len(fin) != 1 {
		t.Fatalf("next turn TurnFinished count = %d, want 1", len(fin))
	}
	if fin[0].SideTokens != 7 {
		t.Errorf("next turn SideTokens = %d, want 7 (panic turn side spend, folded once)", fin[0].SideTokens)
	}
	if fin[0].Usage.TotalTokens != 17 {
		t.Errorf("next turn Usage.TotalTokens = %d, want 17 (10 main + 7 side)", fin[0].Usage.TotalTokens)
	}
	if fin[0].SubagentTokens != 0 {
		t.Errorf("next turn SubagentTokens = %d, want 0 (reset at turn start)", fin[0].SubagentTokens)
	}

	// Turn after: side accumulator is zero — no double count.
	sink2 := &recoverEventSink{}
	if _, err := runGuarded(t, func() (string, error) {
		return a.RunWithEventHandler(context.Background(), "third turn", sink2.handler())
	}); err != nil {
		t.Fatalf("third turn err = %v", err)
	}
	fin = sink2.turnFinished()
	if len(fin) != 1 || fin[0].SideTokens != 0 || fin[0].Usage.TotalTokens != 10 {
		t.Errorf("third turn finished = %+v, want SideTokens 0 TotalTokens 10", fin)
	}
}

func TestRunPanicLogCappedAt8KiB(t *testing.T) {
	prov := &fakeProvider{chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
		panic(strings.Repeat("x", 32*1024))
	}}
	a := newTestAgent(t, testConfig(5), prov, tools.NewRegistry(), newFakeStore())
	var logBuf bytes.Buffer
	a.SetLogger(log.New(&logBuf, "", 0))

	if _, err := runGuarded(t, func() (string, error) {
		return a.Run(context.Background(), "huge panic")
	}); !errors.Is(err, ErrTurnPanic) {
		t.Fatalf("err = %v, want ErrTurnPanic", err)
	}
	// 8 KiB cap on the line; the logger adds one newline.
	if n := logBuf.Len(); n > 8*1024+1 {
		t.Errorf("panic log line = %d bytes, want <= %d", n, 8*1024+1)
	}
	if logBuf.Len() == 0 {
		t.Error("panic log empty, want capped stack line")
	}
}
