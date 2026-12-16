package messaging

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/permissions"
)

// syncBuffer is a goroutine-safe output sink: the terminal approver
// writes from its spawned read goroutine while the test polls.
type syncBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *syncBuffer) waitFor(t *testing.T, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(b.String(), want) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("output %q never contained %q", b.String(), want)
}

// cliGateFixture wires a real permissions.Gate to a terminal
// approver over a pipe, exactly as cmd/orion will: approver first,
// gate built with its prompter, then Bind so the approver can
// Resolve and the expiry hook can withdraw a stale claim.
func cliGateFixture(t *testing.T) (*permissions.Gate, *io.PipeWriter, *syncBuffer) {
	t.Helper()
	pr, pw := io.Pipe()
	out := &syncBuffer{}
	approver := NewTerminalApprover(NewCLILines(pr), out)
	gate := permissions.NewGate(nil, approver.Prompter())
	approver.Bind(gate)
	t.Cleanup(func() { _ = pw.Close() })
	return gate, pw, out
}

type checkResult struct {
	approved bool
	reason   string
}

func checkAsync(gate *permissions.Gate, tool, args string) chan checkResult {
	done := make(chan checkResult, 1)
	go func() {
		ok, reason, _ := gate.Check(context.Background(), tool, args)
		done <- checkResult{ok, reason}
	}()
	return done
}

func awaitCheck(t *testing.T, done chan checkResult) checkResult {
	t.Helper()
	select {
	case res := <-done:
		return res
	case <-time.After(5 * time.Second):
		t.Fatal("gate Check never returned")
		return checkResult{}
	}
}

// TestTerminalApproverApprovesOnYes: a destructive call prompts on
// the terminal (redacted summary + [y/N]) and a "y" answer resolves
// the gate as approved. The prompter itself is async by contract:
// Check blocks in the gate, not inside the prompter.
func TestTerminalApproverApprovesOnYes(t *testing.T) {
	gate, pw, out := cliGateFixture(t)
	done := checkAsync(gate, "shell_exec", `{"command":"echo proof-hi"}`)
	out.waitFor(t, "shell_exec (destructive): echo proof-hi")
	out.waitFor(t, "[y/N]")
	if _, err := io.WriteString(pw, "y\n"); err != nil {
		t.Fatal(err)
	}
	res := awaitCheck(t, done)
	if !res.approved || res.reason != "" {
		t.Errorf("Check = (%v, %q), want (true, \"\")", res.approved, res.reason)
	}
}

// TestTerminalApproverDeniesOnNoAndGarbage: only y/yes approve.
// "n", an empty line and any other text deny (fail-closed default).
func TestTerminalApproverDeniesOnNoAndGarbage(t *testing.T) {
	for _, answer := range []string{"n\n", "\n", "maybe\n", "yes please\n"} {
		gate, pw, out := cliGateFixture(t)
		done := checkAsync(gate, "file_write", `{"path":"/tmp/x","content":"hi"}`)
		out.waitFor(t, "[y/N]")
		if _, err := io.WriteString(pw, answer); err != nil {
			t.Fatal(err)
		}
		res := awaitCheck(t, done)
		if res.approved {
			t.Errorf("answer %q: Check approved, want denied", answer)
		}
		if !strings.Contains(res.reason, "denied: the user declined") {
			t.Errorf("answer %q: reason = %q, want a user-declined denial", answer, res.reason)
		}
		_ = pw.Close()
	}
}

// TestTerminalApproverNetworkClassPrompts: network tools prompt too,
// with the network class in the summary.
func TestTerminalApproverNetworkClassPrompts(t *testing.T) {
	gate, pw, out := cliGateFixture(t)
	done := checkAsync(gate, "web_fetch", `{"url":"https://example.com/page"}`)
	out.waitFor(t, "web_fetch (network): https://example.com/page")
	if _, err := io.WriteString(pw, "yes\n"); err != nil {
		t.Fatal(err)
	}
	if res := awaitCheck(t, done); !res.approved {
		t.Errorf("Check denied (%q), want approved on yes", res.reason)
	}
}

// TestTerminalApproverSafeClassNeverPrompts: a safe tool passes the
// gate with no prompt and no input consumed.
func TestTerminalApproverSafeClassNeverPrompts(t *testing.T) {
	gate, _, out := cliGateFixture(t)
	res := awaitCheck(t, checkAsync(gate, "calculator", `{"expression":"1+1"}`))
	if !res.approved {
		t.Errorf("safe tool denied: %q", res.reason)
	}
	if got := out.String(); got != "" {
		t.Errorf("safe tool produced prompt output %q, want none", got)
	}
}

// TestTerminalApproverEOFDenies: stdin EOF while a prompt waits is a
// denial, not a hang until the approval timeout.
func TestTerminalApproverEOFDenies(t *testing.T) {
	gate, pw, out := cliGateFixture(t)
	done := checkAsync(gate, "shell_exec", `{"command":"echo proof-hi"}`)
	out.waitFor(t, "[y/N]")
	_ = pw.Close()
	res := awaitCheck(t, done)
	if res.approved {
		t.Error("EOF approved the call, want denied")
	}
}

// TestRunCLIWithLinesApprovalAnswerNotChat is the REPL-contention
// proof: while a turn waits on approval, the answer line routes
// to the gate claim, and the following line still reaches the
// REPL handler as chat — neither side steals the other's input.
func TestRunCLIWithLinesApprovalAnswerNotChat(t *testing.T) {
	pr, pw := io.Pipe()
	defer func() { _ = pw.Close() }()
	lines := NewCLILines(pr)
	promptOut := &syncBuffer{}
	approver := NewTerminalApprover(lines, promptOut)
	gate := permissions.NewGate(nil, approver.Prompter())
	approver.Bind(gate)

	var mu sync.Mutex
	var seen []string
	replOut := &syncBuffer{}
	done := make(chan error, 1)
	go func() {
		done <- RunCLIWithLines(context.Background(), lines, replOut, func(ctx context.Context, input string) (string, error) {
			mu.Lock()
			seen = append(seen, input)
			mu.Unlock()
			if input == "deploy" {
				ok, reason, _ := gate.Check(ctx, "shell_exec", `{"command":"echo proof-hi"}`)
				if ok {
					return "ran it", nil
				}
				return "blocked: " + reason, nil
			}
			return "echo: " + input, nil
		})
	}()
	if _, err := io.WriteString(pw, "deploy\n"); err != nil {
		t.Fatal(err)
	}
	promptOut.waitFor(t, "[y/N]")
	if _, err := io.WriteString(pw, "y\n"); err != nil {
		t.Fatal(err)
	}
	replOut.waitFor(t, "ran it")
	if _, err := io.WriteString(pw, "hello\n"); err != nil {
		t.Fatal(err)
	}
	replOut.waitFor(t, "echo: hello")
	if _, err := io.WriteString(pw, "/quit\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("RunCLIWithLines: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("REPL never returned after /quit")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 2 || seen[0] != "deploy" || seen[1] != "hello" {
		t.Errorf("handler saw %q, want [deploy hello] (the y answer is not chat)", seen)
	}
}

// TestRunCLIWithLinesExpiredPromptDoesNotEatNextLine: when the
// approval window elapses unanswered, the claim is withdrawn and
// the operator's next line is chat input, not a stale answer.
func TestRunCLIWithLinesExpiredPromptDoesNotEatNextLine(t *testing.T) {
	pr, pw := io.Pipe()
	defer func() { _ = pw.Close() }()
	lines := NewCLILines(pr)
	promptOut := &syncBuffer{}
	approver := NewTerminalApprover(lines, promptOut)
	gate := permissions.NewGate(nil, approver.Prompter())
	gate.SetTimeout(200 * time.Millisecond)
	approver.Bind(gate)

	replOut := &syncBuffer{}
	done := make(chan error, 1)
	go func() {
		done <- RunCLIWithLines(context.Background(), lines, replOut, func(ctx context.Context, input string) (string, error) {
			if input == "deploy" {
				ok, reason, _ := gate.Check(ctx, "shell_exec", `{"command":"echo proof-hi"}`)
				if ok {
					return "ran it", nil
				}
				return "blocked: " + reason, nil
			}
			return "echo: " + input, nil
		})
	}()
	if _, err := io.WriteString(pw, "deploy\n"); err != nil {
		t.Fatal(err)
	}
	promptOut.waitFor(t, "[y/N]")
	// No answer: the gate times out and denies.
	replOut.waitFor(t, "blocked: denied: approval timed out")
	promptOut.waitFor(t, "Approval expired")
	if _, err := io.WriteString(pw, "hello\n"); err != nil {
		t.Fatal(err)
	}
	replOut.waitFor(t, "echo: hello")
	if _, err := io.WriteString(pw, "/quit\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("RunCLIWithLines: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("REPL never returned after /quit")
	}
}

// TestAutoApproverApprovesAndLogs is the --yes seam: gated calls
// approve without input, each auto-approval is logged, and the
// denylist still denies before the prompter is ever consulted.
func TestAutoApproverApprovesAndLogs(t *testing.T) {
	out := &syncBuffer{}
	approver := NewAutoApprover(out)
	gate := permissions.NewGate(nil, approver.Prompter())
	approver.Bind(gate)
	res := awaitCheck(t, checkAsync(gate, "shell_exec", `{"command":"echo proof-hi"}`))
	if !res.approved {
		t.Fatalf("--yes gate denied: %q", res.reason)
	}
	out.waitFor(t, "--yes: auto-approved shell_exec (destructive): echo proof-hi")
	// A denylisted command can never be auto-approved: the gate
	// checks the denylist before prompting. (Literal taken from
	// the denylist's own blocked set via a command the gate tests
	// already pin as blocked.)
	res = awaitCheck(t, checkAsync(gate, "shell_exec", `{"command":"rm -rf /"}`))
	if res.approved {
		t.Error("--yes approved a denylisted command")
	}
	if !strings.Contains(res.reason, "denylist") {
		t.Errorf("denylist reason = %q, want it to name the denylist", res.reason)
	}
}

// TestFailClosedApproverDeniesGatedAllowsSafe is the non-TTY seam:
// gated calls deny promptly with the reason, safe calls pass.
func TestFailClosedApproverDeniesGatedAllowsSafe(t *testing.T) {
	approver := NewFailClosedApprover("stdin is not a terminal; re-run with --yes to auto-approve gated tools")
	gate := permissions.NewGate(nil, approver.Prompter())
	approver.Bind(gate)
	res := awaitCheck(t, checkAsync(gate, "web_search", `{"query":"orion"}`))
	if res.approved {
		t.Fatal("non-TTY approver approved a network call")
	}
	if !strings.Contains(res.reason, "not a terminal") || !strings.Contains(res.reason, "--yes") {
		t.Errorf("reason = %q, want it to name the non-terminal stdin and --yes", res.reason)
	}
	res = awaitCheck(t, checkAsync(gate, "calculator", `{"expression":"1+1"}`))
	if !res.approved {
		t.Errorf("safe tool denied under fail-closed approver: %q", res.reason)
	}
}

// TestTerminalApproverEOFDeniesLaterPromptsToo (review P2-2): EOF
// denies the prompt that was waiting when stdin closed AND every
// later gated call promptly — a claim registered after the
// terminal state must receive it immediately, not hang out the
// approval window.
func TestTerminalApproverEOFDeniesLaterPromptsToo(t *testing.T) {
	gate, pw, out := cliGateFixture(t)
	done := checkAsync(gate, "shell_exec", `{"command":"echo proof-hi"}`)
	out.waitFor(t, "[y/N]")
	_ = pw.Close()
	if res := awaitCheck(t, done); res.approved {
		t.Fatal("EOF approved the first call, want denied")
	}
	// Stdin is closed for good: the next gated call denies at once.
	res := awaitCheck(t, checkAsync(gate, "file_write", `{"path":"/tmp/x","content":"hi"}`))
	if res.approved {
		t.Error("post-EOF gated call approved, want denied")
	}
}

// TestPreTypedLineBlockedOnFullQueueStaysREPLInput (review P2-4):
// a "y" typed BEFORE the prompt appeared, blocked in delivery
// because the REPL queue is full, is chat input — waking its
// delivery when a claim registers must not reroute it into the
// approval. Only a line scanned after the claim answers.
func TestPreTypedLineBlockedOnFullQueueStaysREPLInput(t *testing.T) {
	pr, pw := io.Pipe()
	defer func() { _ = pw.Close() }()
	lines := NewCLILines(pr)
	out := &syncBuffer{}
	approver := NewTerminalApprover(lines, out)
	gate := permissions.NewGate(nil, approver.Prompter())
	approver.Bind(gate)

	// Fill the REPL queue, then a pre-typed "y" whose delivery
	// blocks on the full queue.
	var fill strings.Builder
	for i := 0; i < maxQueuedLines; i++ {
		fill.WriteString("chat\n")
	}
	go func() { _, _ = io.WriteString(pw, fill.String()) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		lines.mu.Lock()
		n := len(lines.queue)
		lines.mu.Unlock()
		if n == maxQueuedLines {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("queue never filled: %d lines", n)
		}
		time.Sleep(5 * time.Millisecond)
	}
	go func() { _, _ = io.WriteString(pw, "y\n") }()
	// Wait until the y is scan-stamped (its delivery then blocks
	// on the full queue): from here it is provably pre-prompt
	// input, whatever the claim does next.
	deadline = time.Now().Add(5 * time.Second)
	for {
		lines.mu.Lock()
		seq := lines.seq
		lines.mu.Unlock()
		if seq == maxQueuedLines+1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("pre-typed y never scanned: seq %d", seq)
		}
		time.Sleep(5 * time.Millisecond)
	}

	done := checkAsync(gate, "shell_exec", `{"command":"echo proof-hi"}`)
	out.waitFor(t, "[y/N]")
	// Drain one REPL line: the blocked "y" delivery wakes. It must
	// land in the REPL queue, not the claim. A fresh "n" then
	// answers the prompt, so the verdict distinguishes the routes:
	// misrouted pre-typed y approves, correct routing denies on n.
	if _, ok, err := lines.next(context.Background()); !ok || err != nil {
		t.Fatalf("REPL drain = ok %v err %v", ok, err)
	}
	go func() { _, _ = io.WriteString(pw, "n\n") }()
	if res := awaitCheck(t, done); res.approved {
		t.Fatal("pre-typed y auto-approved the gated call; it was REPL input")
	}
	// The y is still REPL input, last in the queue; the n answer
	// was consumed by the prompt and is not queued.
	var queued []string
	for {
		lines.mu.Lock()
		n := len(lines.queue)
		lines.mu.Unlock()
		if n == 0 {
			break
		}
		res, ok, err := lines.next(context.Background())
		if !ok || err != nil {
			t.Fatalf("draining queue: ok %v err %v", ok, err)
		}
		queued = append(queued, res.text)
	}
	if len(queued) == 0 || queued[len(queued)-1] != "y" {
		t.Errorf("REPL queue tail = %q, want the pre-typed y last", queued)
	}
	for _, q := range queued {
		if q == "n" {
			t.Error("fresh n answer leaked into the REPL queue")
		}
	}
}

// TestQueuedPromptExpiredBeforeClaimNeverPrints (review P3): a
// prompt queued behind another whose turn is cancelled while it
// waits must not claim stdin or print a stale [y/N] question when
// its turn comes.
func TestQueuedPromptExpiredBeforeClaimNeverPrints(t *testing.T) {
	pr, pw := io.Pipe()
	defer func() { _ = pw.Close() }()
	out := &syncBuffer{}
	approver := NewTerminalApprover(NewCLILines(pr), out)
	gate := permissions.NewGate(nil, approver.Prompter())
	approver.Bind(gate)

	first := checkAsync(gate, "shell_exec", `{"command":"echo one"}`)
	out.waitFor(t, "[y/N]")
	ctx, cancel := context.WithCancel(context.Background())
	second := make(chan checkResult, 1)
	go func() {
		ok, reason, _ := gate.Check(ctx, "shell_exec", `{"command":"echo two"}`)
		second <- checkResult{ok, reason}
	}()
	// Wait until the second prompter has registered (it queues
	// behind the first prompt on promptMu), then cancel its turn.
	deadline := time.Now().Add(5 * time.Second)
	for {
		approver.mu.Lock()
		n := len(approver.pending)
		approver.mu.Unlock()
		if n == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("second prompt never registered: %d pending", n)
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	if res := awaitCheck(t, second); res.approved {
		t.Fatal("cancelled queued call approved")
	}
	if _, err := io.WriteString(pw, "y\n"); err != nil {
		t.Fatal(err)
	}
	if res := awaitCheck(t, first); !res.approved {
		t.Fatalf("first call denied (%q), want approved on y", res.reason)
	}
	// Both prompt goroutines finished (pending drained by their
	// defers) before counting printed questions.
	deadline = time.Now().Add(5 * time.Second)
	for {
		approver.mu.Lock()
		n := len(approver.pending)
		approver.mu.Unlock()
		if n == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("prompt goroutines never finished: %d pending", n)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := strings.Count(out.String(), "[y/N]"); got != 1 {
		t.Errorf("printed %d [y/N] prompts, want 1 (the cancelled queued prompt must not print): %q", got, out.String())
	}
}

// TestWithdrawClaimPushesBackLineRacedWithEOF (review P3): a real
// line that raced into the claim just before stdin hit EOF is
// still operator input — withdrawing the claim pushes it back to
// the REPL queue even though the terminal state is already set.
// Only the EOF marker itself is not pushed back.
func TestWithdrawClaimPushesBackLineRacedWithEOF(t *testing.T) {
	pr, pw := io.Pipe()
	defer func() { _ = pw.Close() }()
	lines := NewCLILines(pr)
	claim := lines.claimPrompt()
	// A fresh line (scan-stamped after the claim) races into it.
	lines.mu.Lock()
	lines.seq++
	seq := lines.seq
	lines.mu.Unlock()
	lines.deliver(lineResult{text: "hello", seq: seq})
	// EOF lands after the line raced into the claim.
	lines.mu.Lock()
	lines.terminal = &lineResult{}
	lines.mu.Unlock()
	lines.withdrawClaim(claim)
	res, ok, err := lines.next(context.Background())
	if !ok || err != nil || res.text != "hello" {
		t.Errorf("next after withdraw = (%q, %v, %v), want the pushed-back hello line", res.text, ok, err)
	}
	// Queue drained: the terminal EOF still reaches the REPL.
	if _, ok, err := lines.next(context.Background()); ok || err != nil {
		t.Errorf("next after drain = ok %v err %v, want EOF", ok, err)
	}
}

// TestTerminalPromptStripsTerminalEscapes (review P2-3, print
// site): a model-controlled command carrying ESC sequences must
// not reach the operator's terminal raw — it could clear or
// rewrite the very prompt being answered.
func TestTerminalPromptStripsTerminalEscapes(t *testing.T) {
	gate, pw, out := cliGateFixture(t)
	done := checkAsync(gate, "shell_exec", "{\"command\":\"echo \\u001b[2J\\u001b[31mred\"}")
	out.waitFor(t, "[y/N]")
	if strings.Contains(out.String(), "\x1b") {
		t.Errorf("prompt output contains a raw ESC: %q", out.String())
	}
	if _, err := io.WriteString(pw, "n\n"); err != nil {
		t.Fatal(err)
	}
	if res := awaitCheck(t, done); res.approved {
		t.Error("n answer approved, want denied")
	}
}
