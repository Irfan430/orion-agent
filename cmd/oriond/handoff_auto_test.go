package main

// S3c: idle handoff auto-turn runner tests (fakes, no network).

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/irfan/orion/internal/subagent"
)

type autoFake struct {
	busy       atomic.Bool
	inbox      atomic.Int32
	pending    atomic.Bool
	turns      atomic.Int32
	collected  atomic.Int32
	sent       atomic.Int32
	lastPrompt atomic.Value
	lastReply  atomic.Value
	onRun      func()
}

func (f *autoFake) deps() autoHandoffDeps {
	return autoHandoffDeps{
		busy:         func(int64) bool { return f.busy.Load() },
		inboxPending: func(int64) int { return int(f.inbox.Load()) },
		collect:      func(int64) { f.collected.Add(1) },
		hasPending:   func(int64) bool { return f.pending.Load() },
		runTurn: func(ctx context.Context, chatID int64, prompt string) (string, error) {
			f.turns.Add(1)
			f.lastPrompt.Store(prompt)
			if f.onRun != nil {
				f.onRun()
			}
			return "handoff reported", nil
		},
		sendSilent: func(ctx context.Context, chatID int64, text string) error {
			f.sent.Add(1)
			f.lastReply.Store(text)
			return nil
		},
		timeout:          5 * time.Second,
		busyRecheckMax:   60 * time.Millisecond,
		busyRecheckEvery: 5 * time.Millisecond,
	}
}

// busyWaitDeps returns deps for the busy-then-clear tests. The shared
// deps bound the busy wait at 60ms, but those tests clear busy from the
// test goroutine: under CPU load that goroutine can be descheduled past
// the 60ms deadline, the runner (correctly) gives up, and the test
// flakes. A generous bound cannot expire while the test is descheduled
// and costs nothing on the happy path (the wait ends when busy clears);
// the give-up bound itself stays covered by
// TestIdleHandoffBusyStaysBusyGivesUp on the shared 60ms deps. The
// returned channel closes once the runner is inside its busy-wait loop
// (second busy check: the initial check, then the loop condition), so
// tests wait on a condition instead of sleeping.
func busyWaitDeps(f *autoFake) (autoHandoffDeps, <-chan struct{}) {
	d := f.deps()
	d.busyRecheckMax = 30 * time.Second
	entered := make(chan struct{})
	var checks atomic.Int32
	inner := d.busy
	d.busy = func(chatID int64) bool {
		if checks.Add(1) == 2 {
			close(entered)
		}
		return inner(chatID)
	}
	return d, entered
}

func waitForCond(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// An idle chat with a finished, unfetched child (pending handoff) gets
// ONE auto turn and a silent reply.
func TestIdleHandoffAutoTurnRunsOneTurn(t *testing.T) {
	f := &autoFake{}
	f.pending.Store(true)
	r := newAutoHandoffRunner(f.deps())
	r.maybeRun(77)
	if f.collected.Load() != 1 {
		t.Errorf("collect calls = %d, want 1", f.collected.Load())
	}
	if f.turns.Load() != 1 {
		t.Errorf("auto turns = %d, want exactly 1", f.turns.Load())
	}
	if f.sent.Load() != 1 || f.lastReply.Load().(string) != "handoff reported" {
		t.Errorf("silent reply sends = %d (%v), want 1 with the turn reply", f.sent.Load(), f.lastReply.Load())
	}
	if p, _ := f.lastPrompt.Load().(string); p != autoHandoffPrompt {
		t.Errorf("prompt = %q, want autoHandoffPrompt", p)
	}
	// No loop: nothing pending any more → another maybeRun is a no-op.
	f.pending.Store(false)
	r.maybeRun(77)
	if f.turns.Load() != 1 {
		t.Errorf("auto turns after second maybeRun = %d, want still 1 (one turn per trigger, no loop)", f.turns.Load())
	}
}

// A busy chat is waited out (bounded), then collected + reported once
// it goes idle — S3c fix round 1: a child that finished mid-owner-turn
// (after the digest-injection point) is not dropped.
func TestIdleHandoffBusyThenIdleRunsOneTurn(t *testing.T) {
	f := &autoFake{}
	f.pending.Store(true)
	f.busy.Store(true)
	deps, enteredWait := busyWaitDeps(f)
	r := newAutoHandoffRunner(deps)
	done := make(chan struct{})
	go func() { defer close(done); r.maybeRun(78) }()
	select {
	case <-enteredWait:
	case <-time.After(5 * time.Second):
		t.Fatal("runner did not enter the busy wait")
	}
	// While busy: no collect, no turn.
	if f.turns.Load() != 0 || f.collected.Load() != 0 {
		t.Fatalf("while busy: turns=%d collect=%d, want 0/0", f.turns.Load(), f.collected.Load())
	}
	f.busy.Store(false)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("runner did not finish after chat went idle")
	}
	if f.turns.Load() != 1 || f.sent.Load() != 1 {
		t.Errorf("after idle: turns=%d sent=%d, want 1/1", f.turns.Load(), f.sent.Load())
	}
}

// Busy then the owner's turn drained the digest → no auto turn.
func TestIdleHandoffBusyThenDrainedNoTurn(t *testing.T) {
	f := &autoFake{}
	f.pending.Store(true)
	f.busy.Store(true)
	deps, enteredWait := busyWaitDeps(f)
	r := newAutoHandoffRunner(deps)
	done := make(chan struct{})
	go func() { defer close(done); r.maybeRun(83) }()
	select {
	case <-enteredWait:
	case <-time.After(5 * time.Second):
		t.Fatal("runner did not enter the busy wait")
	}
	// The owner's turn ended and it drained the digest.
	f.pending.Store(false)
	f.busy.Store(false)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("runner did not finish")
	}
	if f.turns.Load() != 0 || f.sent.Load() != 0 {
		t.Errorf("drained by owner turn: turns=%d sent=%d, want 0/0", f.turns.Load(), f.sent.Load())
	}
	if f.collected.Load() < 1 {
		t.Errorf("collect calls = %d, want >=1 before the pending check", f.collected.Load())
	}
}

// A busy chat that never goes idle within the bound is given up on.
func TestIdleHandoffBusyStaysBusyGivesUp(t *testing.T) {
	f := &autoFake{}
	f.pending.Store(true)
	f.busy.Store(true)
	r := newAutoHandoffRunner(f.deps())
	r.maybeRun(84)
	if f.turns.Load() != 0 || f.collected.Load() != 0 {
		t.Errorf("busy throughout: turns=%d collect=%d, want 0/0", f.turns.Load(), f.collected.Load())
	}
}

// A chat with queued owner messages is skipped too.
func TestIdleHandoffSkipsChatWithQueuedMessages(t *testing.T) {
	f := &autoFake{}
	f.pending.Store(true)
	f.inbox.Store(2)
	r := newAutoHandoffRunner(f.deps())
	r.maybeRun(79)
	if f.turns.Load() != 0 || f.collected.Load() != 0 {
		t.Errorf("chat with queued messages: turns=%d collect=%d, want 0/0", f.turns.Load(), f.collected.Load())
	}
}

// Nothing to hand off → no turn at all.
func TestIdleHandoffNoPendingNoTurn(t *testing.T) {
	f := &autoFake{}
	f.pending.Store(false)
	r := newAutoHandoffRunner(f.deps())
	r.maybeRun(80)
	if f.turns.Load() != 0 || f.sent.Load() != 0 {
		t.Errorf("no pending handoff: turns=%d sent=%d, want 0/0", f.turns.Load(), f.sent.Load())
	}
	if f.collected.Load() != 1 {
		t.Errorf("collect calls = %d, want 1 (collect runs before the pending check)", f.collected.Load())
	}
}

// A second child finishing during the running auto turn is NOT dropped:
// the trigger re-arms the chain and a second turn + report happens.
func TestIdleHandoffSecondFinishDuringAutoTurnDelivered(t *testing.T) {
	f := &autoFake{}
	f.pending.Store(true)
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	calls := 0
	var mu sync.Mutex
	f.onRun = func() {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		if n == 1 {
			started <- struct{}{}
			<-release
		}
	}
	r := newAutoHandoffRunner(f.deps())
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); r.maybeRun(81) }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("first auto turn did not start")
	}
	// Child B finishes while turn A runs: the trigger must re-arm.
	r.maybeRun(81)
	if f.turns.Load() != 1 {
		t.Errorf("turns while first is running = %d, want 1", f.turns.Load())
	}
	close(release)
	wg.Wait()
	if f.turns.Load() != 2 {
		t.Errorf("auto turns after re-arm = %d, want 2 (second child delivered)", f.turns.Load())
	}
	if f.sent.Load() != 2 {
		t.Errorf("silent replies = %d, want 2", f.sent.Load())
	}
}

// Consecutive auto turns are bounded: a chain of re-arms stops at
// autoMaxConsecutive and leaves the rest for the owner's turn.
func TestIdleHandoffConsecutiveBound(t *testing.T) {
	f := &autoFake{}
	f.pending.Store(true)
	var r *autoHandoffRunner
	// Every turn re-arms while the chain is active (a spawn chain): the
	// re-arm is immediate (buzy[chat] is true → flag set, return).
	f.onRun = func() { r.maybeRun(85) }
	r = newAutoHandoffRunner(f.deps())
	r.maybeRun(85)
	if got := f.turns.Load(); got != autoMaxConsecutive {
		t.Errorf("consecutive auto turns = %d, want exactly %d (bounded chain)", got, autoMaxConsecutive)
	}
}

// subagent.Manager.onFinish fires once when a task finishes, with the
// task id and its owning chat id.
func TestOnFinishFiresOnceWithChatID(t *testing.T) {
	mgr := subagent.NewManagerWithExecutor(2, func(ctx context.Context, brief string) (string, subagent.Usage, error) {
		return "out", subagent.Usage{Tokens: 5}, nil
	})
	type ev struct {
		id     string
		chatID int64
	}
	got := make(chan ev, 4)
	mgr.SetOnFinish(func(taskID string, chatID int64) { got <- ev{taskID, chatID} })
	id, err := mgr.SpawnForChat(99, "work", time.Minute)
	if err != nil {
		t.Fatalf("SpawnForChat: %v", err)
	}
	select {
	case e := <-got:
		if e.id != id || e.chatID != 99 {
			t.Errorf("onFinish(%q, %d), want (%q, 99)", e.id, e.chatID, id)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("onFinish did not fire")
	}
	select {
	case e := <-got:
		t.Errorf("onFinish fired a second time: %+v", e)
	case <-time.After(50 * time.Millisecond):
	}
}

// S3c P3: after a chain exits, a new trigger starts a fresh chain (the
// exit released buzy in the same lock as the rearm check).
func TestIdleHandoffTriggerAfterChainEndStartsNewChain(t *testing.T) {
	f := &autoFake{}
	f.pending.Store(true)
	r := newAutoHandoffRunner(f.deps())
	r.maybeRun(86)
	if f.turns.Load() != 1 {
		t.Fatalf("first chain turns = %d, want 1", f.turns.Load())
	}
	r.maybeRun(86)
	if f.turns.Load() != 2 {
		t.Errorf("after chain exit: turns = %d, want 2 (fresh chain started)", f.turns.Load())
	}
}
