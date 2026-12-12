package room

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Agent is the engine's seam to a member's model. Implementations
// build the member's provider from its own configured entry and
// send the persona + read-only memory snapshot + transcript as
// context. No tools are ever offered; a Reply carrying ToolCalls
// is refused by the engine. Tests inject a fake agent — the proof
// path never touches a live provider.
type Agent interface {
	// maxTokens is the completion cap for this call: the room's
	// remaining budget minus the estimated prompt, so prompt +
	// completion cannot exceed the remaining budget. Implementations
	// must pass it to the provider (ChatRequest.MaxTokens).
	Reply(ctx context.Context, m Member, history []Message, prompt string, memoryView []string, maxTokens int) (Reply, error)
}

// Engine runs room rounds over a Store with an Agent.
type Engine struct {
	Store *Store
	Agent Agent
	// MemoryView is the read-only memory snapshot handed (as a
	// fresh copy) to each agent. The engine holds no memory store,
	// so room agents cannot write memory.
	MemoryView []string
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// Create validates and persists a new room.
func (e *Engine) Create(r Room) (Room, error) {
	if err := r.validate(); err != nil {
		return Room{}, err
	}
	if r.CreatedAt.IsZero() {
		r.CreatedAt = e.now().UTC()
	}
	if err := e.Store.Create(r); err != nil {
		return Room{}, err
	}
	return r, nil
}

// SpawnRoom always fails: rooms are depth 1. It exists as an
// explicit, tested refusal rather than an absent feature a future
// tool could quietly add.
func (e *Engine) SpawnRoom(parentID string, _ Room) error {
	return fmt.Errorf("%w (parent %q)", ErrDepth, parentID)
}

// Result is one Say round's outcome.
type Result struct {
	Room     Room
	Messages []Message // messages appended this round
	Final    string    // lead synthesis (or direct answer); "" when stopped early
	// Stopped names a clean early stop: "budget" or "step_cap".
	// Empty means the round completed.
	Stopped string
}

// Say runs one round: the user message is recorded, the router
// decides deterministically, then either
//
//   - @peer mention: peer answers, lead synthesises; or
//   - lead first: the lead either assigns a sub-question
//     ("ASSIGN @peer: ...") — peer answers, lead synthesises, and
//     may assign again — or answers directly.
//
// Bounds are checked before every agent call: the per-room token
// budget as a HARD bound (the estimated full prompt must fit the
// remaining budget and the Agent's completion cap is the rest;
// terminal: status becomes budget_exhausted, recorded, clean stop)
// and the member's per-round step cap (stops the round, room stays
// open). Usage is charged after every call as
// max(Total, Prompt+Completion); a provider reporting no usage is
// charged a full-prompt estimate, marked as such in the
// transcript. The transcript is persisted after every step.
func (e *Engine) Say(ctx context.Context, id, text string) (Result, error) {
	if strings.TrimSpace(text) == "" {
		return Result{}, fmt.Errorf("room: say text is empty")
	}
	if len(text) > MaxSayBytes {
		return Result{}, fmt.Errorf("room: say text is %d bytes, max %d", len(text), MaxSayBytes)
	}
	unlock, err := e.Store.Lock(id)
	if err != nil {
		return Result{}, err
	}
	defer unlock()
	room, msgs, err := e.Store.Get(id)
	if err != nil {
		return Result{}, err
	}
	if room.Status == StatusBudgetExhausted || room.TokensUsed >= room.TokenBudget {
		return Result{}, fmt.Errorf("%w: room %q used %d of %d tokens", ErrBudgetExhausted, id, room.TokensUsed, room.TokenBudget)
	}
	r := &round{eng: e, room: &room, msgs: msgs, start: len(msgs), steps: map[string]int{}}
	r.append(Message{Kind: KindUser, Agent: "user", Content: text})
	if err := r.persist(); err != nil {
		return Result{}, err
	}

	target, reason := Route(text, room.Members)
	r.append(Message{Kind: KindRoute, Agent: "router", Role: RoleRouter, To: target,
		Content: "route to @" + target + " (" + reason + ")"})
	if err := r.persist(); err != nil {
		return Result{}, err
	}

	lead := room.lead()
	if target != lead.Name {
		// Direct peer route: peer answers, lead synthesises.
		peer, _ := room.member(target)
		answer, stopped, err := r.ask(ctx, peer, text, KindAnswer)
		if err != nil || stopped != "" {
			return r.result("", stopped), err
		}
		return r.synthesise(ctx, lead, text, peer, answer)
	}
	return r.leadTurn(ctx, lead, text, text)
}

// leadTurn runs the lead on prompt: assign (loop through peer +
// synthesis) or answer directly.
func (r *round) leadTurn(ctx context.Context, lead Member, task, prompt string) (Result, error) {
	reply, stopped, err := r.ask(ctx, lead, prompt, KindAssign)
	if err != nil || stopped != "" {
		return r.result("", stopped), err
	}
	peerName, question, isAssign := parseAssign(reply.Content)
	if !isAssign {
		// Direct answer: rewrite the just-recorded message kind
		// from assign-candidate to synthesis and finish.
		r.msgs[len(r.msgs)-1].Kind = KindSynthesis
		r.msgs[len(r.msgs)-1].Content = stripAnswer(reply.Content)
		if r.room.TokensUsed >= r.room.TokenBudget {
			// The synthesis landed over budget: deliver it, then
			// record the terminal stop so status is honest.
			r.room.Status = StatusBudgetExhausted
			r.append(Message{Kind: KindSystem, Agent: "router", Role: RoleRouter,
				Content: fmt.Sprintf("token budget exhausted (%d of %d used); room stopped cleanly", r.room.TokensUsed, r.room.TokenBudget)})
		}
		if err := r.persist(); err != nil {
			return Result{}, err
		}
		return r.result(stripAnswer(reply.Content), ""), nil
	}
	peer, ok := r.room.member(peerName)
	if !ok || peer.Role != RolePeer {
		// Router validation, deterministic: an assignment to a
		// non-peer is refused and recorded, never rerouted by guess.
		r.append(Message{Kind: KindSystem, Agent: "router", Role: RoleRouter,
			Content: fmt.Sprintf("assignment to @%s refused: not a peer in this room", peerName)})
		if err := r.persist(); err != nil {
			return Result{}, err
		}
		return r.result("", ""), fmt.Errorf("room: lead assigned to @%s, who is not a peer in room %q", peerName, r.room.ID)
	}
	r.msgs[len(r.msgs)-1].To = peerName
	r.msgs[len(r.msgs)-1].Content = question
	if err := r.persist(); err != nil {
		return Result{}, err
	}
	answer, stopped, err := r.ask(ctx, peer, question, KindAnswer)
	if err != nil || stopped != "" {
		return r.result("", stopped), err
	}
	return r.synthesise(ctx, lead, task, peer, answer)
}

// synthesise asks the lead for the final answer given a peer's
// answer. The lead may assign again (another peer round) — the
// step cap and budget bound the loop.
func (r *round) synthesise(ctx context.Context, lead Member, task string, peer Member, answer Reply) (Result, error) {
	prompt := fmt.Sprintf("Task: %s\n\n@%s answered: %s\n\nSynthesise the final answer for the user, or assign a further sub-question with ASSIGN @peer: question.", task, peer.Name, answer.Content)
	return r.leadTurn(ctx, lead, task, prompt)
}

// round carries one Say's mutable state.
type round struct {
	eng   *Engine
	room  *Room
	msgs  []Message
	start int // index where this round's messages begin
	steps map[string]int
}

func (r *round) append(m Message) {
	m.Seq = len(r.msgs) + 1
	m.Time = r.eng.now().UTC()
	r.msgs = append(r.msgs, m)
}

func (r *round) persist() error { return r.eng.Store.Save(*r.room, r.msgs) }

func (r *round) result(final, stopped string) Result {
	return Result{Room: *r.room, Messages: append([]Message(nil), r.msgs[r.start:]...), Final: final, Stopped: stopped}
}

// ask calls one member under the budget + step-cap bounds, records
// the reply with provenance, charges usage and persists. A clean
// bound stop returns stopped != "" with no error.
func (r *round) ask(ctx context.Context, m Member, prompt, kind string) (Reply, string, error) {
	if r.room.TokensUsed >= r.room.TokenBudget {
		return Reply{}, "budget", r.stopBudget(fmt.Sprintf("token budget exhausted (%d of %d used); room stopped cleanly", r.room.TokensUsed, r.room.TokenBudget))
	}
	if r.steps[m.Name] >= m.effectiveStepCap() {
		r.append(Message{Kind: KindSystem, Agent: "router", Role: RoleRouter,
			Content: fmt.Sprintf("step cap reached for @%s (%d per round); round stopped", m.Name, m.effectiveStepCap())})
		if err := r.persist(); err != nil {
			return Reply{}, "", err
		}
		return Reply{}, "step_cap", nil
	}
	history := append([]Message(nil), r.msgs...)
	view := capMemoryView(r.eng.MemoryView)
	// Hard budget bound, checked BEFORE the call: the estimated
	// full prompt (system+persona+memory+transcript+task) must fit
	// the remaining budget with room for at least one completion
	// token, and the Agent's completion cap is what is left. A
	// prompt that cannot fit stops the room cleanly — the
	// transcript only grows, so it could never fit later either.
	remaining := r.room.TokenBudget - r.room.TokensUsed
	promptEst := estimatePromptTokens(m, history, prompt, view)
	if promptEst >= remaining {
		return Reply{}, "budget", r.stopBudget(fmt.Sprintf(
			"token budget exhausted (next prompt estimated %d tokens, only %d of %d remain); room stopped cleanly",
			promptEst, remaining, r.room.TokenBudget))
	}
	r.steps[m.Name]++
	reply, err := r.eng.Agent.Reply(ctx, m, history, prompt, view, remaining-promptEst)
	if err != nil {
		r.append(Message{Kind: KindSystem, Agent: m.Name, Role: m.Role,
			Content: fmt.Sprintf("@%s failed: %v", m.Name, err)})
		_ = r.persist()
		return Reply{}, "", fmt.Errorf("room: @%s: %w", m.Name, err)
	}
	reply.Content = truncateBytes(reply.Content, MaxReplyBytes)
	// Charge max(Total, Prompt+Completion): a partial or lying
	// usage report must not under-charge the budget.
	promptTok := max(reply.Usage.PromptTokens, 0)
	completionTok := max(reply.Usage.CompletionTokens, 0)
	total := max(reply.Usage.TotalTokens, promptTok+completionTok)
	estimated := false
	if total <= 0 {
		// No reported usage: charge an estimate of the FULL sent
		// prompt (system+persona+memory+transcript+task) plus the
		// reply, and mark it estimated.
		promptTok = promptEst
		completionTok = (len(reply.Content) + 3) / 4
		total = promptTok + completionTok
		estimated = true
	}
	r.room.TokensUsed += total
	if len(reply.ToolCalls) > 0 {
		names := make([]string, len(reply.ToolCalls))
		for i, tc := range reply.ToolCalls {
			names[i] = tc.Name
		}
		r.append(Message{Kind: KindSystem, Agent: m.Name, Role: m.Role, Provider: reply.Provider, Model: reply.Model,
			PromptTokens: promptTok, CompletionTokens: completionTok,
			TotalTokens: total, Estimated: estimated,
			Content: fmt.Sprintf("tool call(s) refused (%s): rooms offer no tools, nothing was executed", strings.Join(names, ", "))})
		if err := r.persist(); err != nil {
			return Reply{}, "", err
		}
		return Reply{}, "", ErrToolRefused
	}
	r.append(Message{Kind: kind, Agent: m.Name, Role: m.Role, Content: reply.Content,
		Provider: reply.Provider, Model: reply.Model,
		PromptTokens: promptTok, CompletionTokens: completionTok,
		TotalTokens: total, Estimated: estimated})
	if err := r.persist(); err != nil {
		return Reply{}, "", err
	}
	// Budget spent by this call is acted on by the next ask
	// (stopBudget) or, for a final synthesis, by leadTurn — the
	// reply itself is always recorded and delivered.
	return reply, "", nil
}

// stopBudget records the terminal budget stop and persists it.
func (r *round) stopBudget(note string) error {
	r.room.Status = StatusBudgetExhausted
	r.append(Message{Kind: KindSystem, Agent: "router", Role: RoleRouter, Content: note})
	return r.persist()
}
