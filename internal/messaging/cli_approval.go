package messaging

// CLI approval gate (audit F-03): the terminal approver for
// `orion run` / `orion chat`, plus the shared-stdin line dispatcher
// that keeps the approval prompt and the chat REPL from stealing
// each other's input.
//
// The gate's Prompter contract is ASYNC (permissions.Prompter): the
// prompter sends the prompt and returns promptly; the gate waits
// for Gate.Resolve. The terminal approver honours that shape: it
// spawns the read, and the spawned goroutine calls Resolve with
// the operator's answer. There is no synchronous read inside the
// prompter.
//
// Stdin contention: messaging.RunCLI's scanner and a naive
// approval reader would both read os.Stdin — whichever buffered
// first would swallow the other's line (a "y" eaten as a chat
// message, or the next chat line eaten as an approval answer).
// CLILines is the single scanner both sides share: a line scanned
// after an approval claim registers routes to the claim, every
// other line queues for the REPL in order — including a line
// typed before the prompt appeared whose delivery was blocked on
// a full REPL queue (sequence-stamped, review P2-4: pre-typed
// input is chat, never an approval answer). A claim withdrawn by
// the gate's expiry hook (timeout/cancel) unregisters before the
// next line is routed, and a line that raced the expiry into the
// claim is pushed back to the front of the REPL queue — a stale
// prompt never eats user input. EOF is terminal for every later
// claim too: it is delivered immediately, so gated calls after
// stdin closes deny at once instead of hanging (review P2-2).

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/irfan/orion/internal/permissions"
)

// lineResult is one scanned input line, or the terminal state:
// eof set for a clean EOF, err != nil for a scanner error. seq
// is the scan-order stamp (1-based, assigned by the scanner
// before delivery) that lets a claim tell a fresh line from one
// typed before the prompt appeared.
type lineResult struct {
	text string
	err  error
	eof  bool
	seq  uint64
}

// maxQueuedLines bounds lines buffered for the REPL while a turn
// runs. The scanner blocks beyond it (backpressure, as the old
// unbuffered channel did) instead of growing memory on a pasted
// or piped flood. A blocked delivery is pre-prompt input: it
// stays REPL-bound even when a claim registers or the queue
// drains under it (review P2-4).
const maxQueuedLines = 64

// promptClaim is a registered approval read: the dispatcher
// delivers exactly one line scanned after the claim registered
// (seq > afterSeq) to ch (buffered, so delivery never blocks the
// scanner) and clears the claim.
type promptClaim struct {
	ch       chan lineResult
	afterSeq uint64
}

// CLILines is the single stdin scanner shared by the chat REPL
// and the terminal approval prompt. One goroutine scans; delivery
// routes each line to the active approval claim when one is
// registered, else to the REPL queue. EOF and scanner errors are
// terminal state: an active claim receives them (the prompt
// denies), and the REPL still observes them after its queue
// drains — EOF consumed by a prompt must not leave the REPL
// waiting for a line that can never arrive.
type CLILines struct {
	mu       sync.Mutex
	cond     *sync.Cond
	queue    []lineResult
	claim    *promptClaim
	seq      uint64      // last scan-order stamp issued
	terminal *lineResult // EOF (eof set) or scanner error, once set final
}

// NewCLILines starts scanning in. A nil reader is an immediate
// EOF. The scanner goroutine lives until EOF/error; when the
// process exits with input still open it dies with the process,
// exactly like RunCLI's old reader goroutine.
func NewCLILines(in io.Reader) *CLILines {
	l := &CLILines{}
	l.cond = sync.NewCond(&l.mu)
	if in == nil {
		l.terminal = &lineResult{eof: true}
		return l
	}
	go l.scan(in)
	return l
}

func (l *CLILines) scan(in io.Reader) {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 4096), maxLineBytes)
	for scanner.Scan() {
		// Stamp before delivery: a claim registering while this
		// line is in flight (or blocked on a full queue) records
		// a watermark >= seq, so the line stays REPL input.
		l.mu.Lock()
		l.seq++
		seq := l.seq
		l.mu.Unlock()
		l.deliver(lineResult{text: scanner.Text(), seq: seq})
	}
	term := lineResult{err: scanner.Err(), eof: scanner.Err() == nil}
	l.mu.Lock()
	l.terminal = &term
	if l.claim != nil {
		l.claim.ch <- term
		l.claim = nil
	}
	l.cond.Broadcast()
	l.mu.Unlock()
}

// deliver routes one scanned line: to the approval claim when
// the line was scanned after the claim registered, else the
// REPL queue (blocking at the queue bound until the REPL
// drains; a claim registering meanwhile never reroutes a
// pre-typed line into the prompt — review P2-4).
func (l *CLILines) deliver(res lineResult) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for {
		if l.claim != nil && res.seq > l.claim.afterSeq {
			l.claim.ch <- res
			l.claim = nil
			return
		}
		if len(l.queue) < maxQueuedLines {
			l.queue = append(l.queue, res)
			l.cond.Broadcast()
			return
		}
		l.cond.Wait()
	}
}

// next pops the REPL's next line, waiting for input, the terminal
// state, or ctx cancellation. ok=false means EOF (queue drained,
// input closed). A scanner error is returned as a lineResult with
// err set, once the queue ahead of it has drained.
func (l *CLILines) next(ctx context.Context) (res lineResult, ok bool, err error) {
	// Wake the cond wait on ctx cancellation.
	stop := context.AfterFunc(ctx, func() {
		l.mu.Lock()
		l.cond.Broadcast()
		l.mu.Unlock()
	})
	defer stop()
	l.mu.Lock()
	defer l.mu.Unlock()
	for {
		if len(l.queue) > 0 {
			res = l.queue[0]
			l.queue = l.queue[1:]
			l.cond.Broadcast() // space for a blocked delivery
			return res, true, nil
		}
		if l.terminal != nil {
			if l.terminal.err != nil {
				return *l.terminal, true, nil
			}
			return lineResult{}, false, nil
		}
		if cerr := ctx.Err(); cerr != nil {
			return lineResult{}, false, cerr
		}
		l.cond.Wait()
	}
}

// claimPrompt registers the single approval claim. Callers
// serialise prompts (CLIApprover.promptMu), so a claim is never
// already registered. If stdin already reached its terminal
// state (EOF/scanner error), the terminal result is delivered
// immediately and no claim is registered: nobody can answer, so
// the prompt denies at once instead of hanging out the approval
// window (review P2-2). No cond broadcast: a delivery blocked on
// a full queue is pre-prompt input and must not wake into this
// claim (review P2-4); the sequence check in deliver also keeps
// it REPL-bound when a queue drain wakes it.
func (l *CLILines) claimPrompt() *promptClaim {
	l.mu.Lock()
	defer l.mu.Unlock()
	c := &promptClaim{ch: make(chan lineResult, 1), afterSeq: l.seq}
	if l.terminal != nil {
		c.ch <- *l.terminal
		return c
	}
	l.claim = c
	return c
}

// withdrawClaim unregisters c if it is still the active claim. A
// line that already raced into c (delivered in the same instant
// the gate expired) is pushed back to the front of the REPL
// queue, so the operator's input is processed as chat, not lost
// — even if EOF landed right after the line (review P3). Only
// the terminal result itself (EOF marker or scanner error) is
// not pushed back: next() observes the terminal state directly.
func (l *CLILines) withdrawClaim(c *promptClaim) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.claim == c {
		l.claim = nil
	}
	select {
	case res := <-c.ch:
		if res.err == nil && !res.eof {
			l.queue = append([]lineResult{res}, l.queue...)
			l.cond.Broadcast()
		}
	default:
	}
}

// CLIApprover is the approval surface for the local CLI. Three
// modes, one shape (Prompter + Bind):
//
//   - terminal (NewTerminalApprover): prompt on out, read the
//     answer from the shared CLILines, Resolve from the spawned
//     goroutine. Only "y"/"yes" approve; anything else — "n", an
//     empty line, garbage, EOF — denies. No standing rule is ever
//     persisted from the terminal (persist is always nil): every
//     gated call is its own decision.
//   - auto (NewAutoApprover, `orion run/chat --yes`): approve
//     every gated call, logging each one to out. The gate still
//     runs first: denylisted commands, unclassified tools and
//     unattended turns are denied before the prompter is called,
//     so --yes never authorises those.
//   - fail-closed (NewFailClosedApprover, non-TTY stdin without
//     --yes): the prompter returns an error, so the gate denies
//     promptly instead of waiting out the approval window for an
//     answer nobody can give. Safe tools never reach the
//     prompter, so safe-only scripted runs still work.
type CLIApprover struct {
	mode   string // "terminal", "auto", "fail-closed"
	lines  *CLILines
	out    io.Writer
	reason string // fail-closed explanation

	mu      sync.Mutex
	gate    *permissions.Gate
	pending map[string]chan struct{} // request ID -> expiry signal

	// promptMu serialises terminal prompts: approvals are decided
	// sequentially by the agent loop, but a second prompter call
	// (a future parallel path) must queue behind the first
	// prompt rather than interleave two questions on one stdin.
	// The queued prompt's gate timer keeps running while it
	// waits — the expiry hook withdraws it like any other.
	promptMu sync.Mutex
	// outMu serialises prompt/result writes.
	outMu sync.Mutex
}

// NewTerminalApprover builds the interactive approver over the
// shared lines, writing prompts to out (stderr in production, so
// `orion run > reply.txt` keeps the prompt on the terminal).
func NewTerminalApprover(lines *CLILines, out io.Writer) *CLIApprover {
	return &CLIApprover{mode: "terminal", lines: lines, out: out, pending: map[string]chan struct{}{}}
}

// NewAutoApprover builds the --yes approver: every gated call is
// approved once and logged to out.
func NewAutoApprover(out io.Writer) *CLIApprover {
	return &CLIApprover{mode: "auto", out: out, pending: map[string]chan struct{}{}}
}

// NewFailClosedApprover builds the non-TTY approver: the prompter
// fails with reason, and the gate denies the call.
func NewFailClosedApprover(reason string) *CLIApprover {
	return &CLIApprover{mode: "fail-closed", reason: reason, pending: map[string]chan struct{}{}}
}

// Bind connects the approver to the gate built with its Prompter:
// the spawned read resolves through this gate, and the gate's
// expiry hook withdraws a prompt whose approval window elapsed
// (or whose turn was cancelled) so its claim never eats the next
// line of user input.
func (a *CLIApprover) Bind(gate *permissions.Gate) {
	a.mu.Lock()
	a.gate = gate
	a.mu.Unlock()
	if gate == nil {
		return
	}
	// Audit-source prefix (review P3): CLI decisions must be
	// distinguishable from Telegram card decisions in the audit
	// log, and a --yes auto-approval from a terminal answer.
	if a.mode == "auto" {
		gate.SetSourcePrefix("cli-yes-")
	} else {
		gate.SetSourcePrefix("cli-")
	}
	if a.mode == "terminal" {
		gate.SetOnExpire(a.expire)
	}
}

// Prompter returns the gate prompter. It never blocks on input:
// terminal/auto modes spawn the answer goroutine and return.
func (a *CLIApprover) Prompter() permissions.Prompter {
	return func(ctx context.Context, req permissions.ApprovalRequest) error {
		switch a.mode {
		case "fail-closed":
			return fmt.Errorf("%s", a.reason)
		case "auto":
			go a.resolve(req, true)
			return nil
		default:
			expired := make(chan struct{})
			a.mu.Lock()
			a.pending[req.ID] = expired
			a.mu.Unlock()
			go a.promptAndResolve(ctx, req, expired)
			return nil
		}
	}
}

// expire is the gate's onExpire hook: signal the waiting prompt
// goroutine to withdraw its claim. It must return promptly (the
// gate calls it before returning the denial).
func (a *CLIApprover) expire(req permissions.ApprovalRequest) {
	a.mu.Lock()
	ch, ok := a.pending[req.ID]
	if ok {
		delete(a.pending, req.ID)
	}
	a.mu.Unlock()
	if ok {
		close(ch)
		a.writef("\n⏰ Approval expired for %s — denied.\n", req.Summary())
	}
}

func (a *CLIApprover) promptAndResolve(ctx context.Context, req permissions.ApprovalRequest, expired chan struct{}) {
	a.promptMu.Lock()
	defer a.promptMu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.pending, req.ID)
		a.mu.Unlock()
	}()
	// A prompt queued behind another may already be settled
	// (expired/cancelled while it waited on promptMu): never
	// claim stdin or print a stale question for it (review P3).
	select {
	case <-expired:
		return
	case <-ctx.Done():
		return
	default:
	}
	// Claim before printing: a line typed the instant the prompt
	// appears must route to the prompt, not the REPL queue. Lines
	// already queued (typed/pasted before the prompt) stay REPL
	// input — only a fresh line answers.
	claim := a.lines.claimPrompt()
	if err := a.writef("\n⚠️ Approval needed: %s\nApprove? [y/N] ", req.Summary()); err != nil {
		a.lines.withdrawClaim(claim)
		a.resolve(req, false)
		return
	}
	select {
	case res := <-claim.ch:
		if res.err != nil {
			// Scanner error (e.g. overlong line): nobody
			// answered — deny.
			a.resolve(req, false)
			return
		}
		// An empty line and the EOF terminal marker both arrive
		// as text "" and both deny (the [y/N] default is No).
		approved := isYes(res.text)
		if approved {
			a.writef("Approved.\n")
		} else {
			a.writef("Denied.\n")
		}
		a.resolve(req, approved)
	case <-expired:
		a.lines.withdrawClaim(claim)
	case <-ctx.Done():
		a.lines.withdrawClaim(claim)
	}
}

// resolve delivers the answer to the gate. A false return means
// the request already settled (timeout/cancel won) — the gate's
// denial stands and there is nothing to undo.
func (a *CLIApprover) resolve(req permissions.ApprovalRequest, approved bool) {
	if a.mode == "auto" {
		a.writef("orion: --yes: auto-approved %s\n", req.Summary())
	}
	a.mu.Lock()
	gate := a.gate
	a.mu.Unlock()
	if gate != nil {
		gate.Resolve(req.ID, approved, nil)
	}
}

func (a *CLIApprover) writef(format string, args ...any) error {
	if a.out == nil {
		return nil
	}
	a.outMu.Lock()
	defer a.outMu.Unlock()
	_, err := fmt.Fprintf(a.out, format, args...)
	return err
}

// isYes reports whether an answer line approves. Only y/yes
// (any case, surrounding space ignored); the default is No.
func isYes(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "y", "yes":
		return true
	}
	return false
}
