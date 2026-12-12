// Package room implements multi-agent rooms (M-E7, P2-19): durable,
// hosted collaboration surfaces where configured provider/model
// personas work a task together under explicit routing and hard
// budgets.
//
// Design, and how it goes beyond a chat-surface room:
//
//   - Durable store: room metadata (JSON) + transcript (JSONL) under
//     <dataDir>/rooms, both 0600 in a 0700 directory, every write
//     atomic (temp file + fsync + rename + dir fsync). A crash
//     mid-round leaves the transcript exactly as far as it got.
//   - Roles: one lead (assigns sub-questions, synthesises), one or
//     more peers (answer), and a router that is DETERMINISTIC RULES
//     ONLY — @mention routing and assignment validation, no model
//     call, zero tokens. The lead's assignment protocol is explicit
//     text ("ASSIGN @peer: question" / "ANSWER: ..."), parsed, never
//     guessed.
//   - Safety bounds: a per-room token budget (terminal when spent)
//     and a per-agent step cap per round. Budget exhaustion stops
//     the room cleanly — recorded in the transcript, no error, no
//     further agent calls.
//   - Isolation: members are provider/model personas; each agent is
//     built from its own configured provider entry (no secret is
//     copied into the room or shared between members), and each
//     receives its own read-only snapshot of memory facts — the
//     engine holds no memory store handle, so a room agent cannot
//     write memory at all.
//   - No tools: room agents are offered no tools, so the approval
//     gate is unchanged — there is no tool-execution path in a
//     room. A model that returns tool calls anyway is refused and
//     the refusal is recorded. For the same reason a room cannot
//     spawn rooms (depth 1): SpawnRoom always fails.
//   - Provenance: every transcript message records agent, role,
//     provider, model and token usage (estimated, and marked, when
//     the provider reports none).
//
// Rooms are opt-in (config rooms.enabled) and CLI-only in this
// milestone: there is deliberately no Telegram surface.
package room

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/irfan/orion/internal/model"
)

// Roles.
const (
	RoleLead   = "lead"
	RolePeer   = "peer"
	RoleRouter = "router"
)

// Room statuses.
const (
	StatusOpen            = "open"
	StatusBudgetExhausted = "budget_exhausted"
)

// Transcript message kinds.
const (
	KindUser      = "user"
	KindRoute     = "route"
	KindAssign    = "assign"
	KindAnswer    = "answer"
	KindSynthesis = "synthesis"
	KindSystem    = "system"
)

// Defaults and bounds. A zero TokenBudget means DefaultTokenBudget;
// a zero StepCap means DefaultStepCap.
const (
	DefaultTokenBudget = 20000
	DefaultStepCap     = 4
	MaxMembers         = 8
	MaxStepCap         = 20
	MaxPersonaRunes    = 2000
	// Size bounds feeding the hard token budget: no single input
	// can make a prompt or a transcript line arbitrarily large.
	MaxSayBytes            = 32 << 10 // one Say text
	MaxReplyBytes          = 64 << 10 // one agent reply (truncated)
	MaxFactBytes           = 2 << 10  // one memory-snapshot fact
	MaxMemoryViewBytes     = 16 << 10 // whole memory snapshot
	MaxTranscriptLineBytes = 1 << 20  // one JSONL line on save
	// systemPromptAllowanceBytes covers the fixed system-prompt
	// framing/protocol text the Agent adds around persona+memory+
	// transcript, for the pre-call prompt estimate.
	systemPromptAllowanceBytes = 512
)

var (
	// ErrBudgetExhausted is returned by Say on a room whose token
	// budget is spent. The stop itself is clean (see Say); this
	// error only refuses NEW work.
	ErrBudgetExhausted = errors.New("room: token budget exhausted")
	// ErrDepth is returned by SpawnRoom: rooms are depth 1.
	ErrDepth = errors.New("room: a room cannot spawn rooms (depth 1)")
	// ErrToolRefused is returned when a room agent returns tool
	// calls. Rooms offer no tools; nothing is executed.
	ErrToolRefused = errors.New("room: tool calls are refused in rooms (no tools are offered)")
	// ErrNotFound is returned for an unknown room id.
	ErrNotFound = errors.New("room: not found")
)

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// Member is one room participant: a configured provider/model
// persona. The router member carries no provider/model — it is
// deterministic rules, never a model. No secret ever lives here:
// Provider names a config entry, resolved at call time.
type Member struct {
	Name     string `json:"name"`
	Role     string `json:"role"` // lead | peer | router
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
	Persona  string `json:"persona,omitempty"`
	StepCap  int    `json:"step_cap,omitempty"` // per round; 0 = DefaultStepCap
}

// effectiveStepCap resolves the member's per-round step cap.
func (m Member) effectiveStepCap() int {
	if m.StepCap <= 0 {
		return DefaultStepCap
	}
	return m.StepCap
}

// Room is the durable room metadata.
type Room struct {
	ID          string    `json:"id"`
	CreatedAt   time.Time `json:"created_at"`
	Status      string    `json:"status"`
	Depth       int       `json:"depth"` // always 1
	Members     []Member  `json:"members"`
	TokenBudget int       `json:"token_budget"`
	TokensUsed  int       `json:"tokens_used"`
}

// Message is one transcript entry with full provenance.
type Message struct {
	Seq              int       `json:"seq"`
	Time             time.Time `json:"time"`
	Kind             string    `json:"kind"`
	Agent            string    `json:"agent"`
	Role             string    `json:"role,omitempty"`
	To               string    `json:"to,omitempty"`
	Content          string    `json:"content"`
	Provider         string    `json:"provider,omitempty"`
	Model            string    `json:"model,omitempty"`
	PromptTokens     int       `json:"prompt_tokens,omitempty"`
	CompletionTokens int       `json:"completion_tokens,omitempty"`
	TotalTokens      int       `json:"total_tokens,omitempty"`
	// Estimated marks token counts the engine estimated because
	// the provider reported no usage — provenance must never pass
	// an estimate off as a billed count.
	Estimated bool `json:"estimated,omitempty"`
}

// Reply is one agent turn as the engine consumes it.
type Reply struct {
	Content   string
	Provider  string
	Model     string
	Usage     model.Usage
	ToolCalls []model.ToolCall
}

// validate checks a room definition and normalises it in place:
// defaults applied, router member auto-added when absent. It is
// the single gate for Create and for rooms read back from disk, so
// a hand-edited metadata file cannot smuggle in a second lead or a
// model-backed router.
func (r *Room) validate() error {
	if !nameRe.MatchString(r.ID) {
		return fmt.Errorf("room: id %q must match %s", r.ID, nameRe)
	}
	if r.TokensUsed < 0 {
		return fmt.Errorf("room: tokens_used must be >= 0, got %d", r.TokensUsed)
	}
	if r.TokenBudget < 0 {
		return fmt.Errorf("room: token_budget must be >= 0 (0 means the %d default)", DefaultTokenBudget)
	}
	if r.TokenBudget == 0 {
		r.TokenBudget = DefaultTokenBudget
	}
	if len(r.Members) == 0 || len(r.Members) > MaxMembers {
		return fmt.Errorf("room: members must be 1-%d, got %d", MaxMembers, len(r.Members))
	}
	seen := map[string]bool{}
	leads, peers, routers := 0, 0, 0
	for _, m := range r.Members {
		if !nameRe.MatchString(m.Name) {
			return fmt.Errorf("room: member name %q must match %s", m.Name, nameRe)
		}
		if seen[m.Name] {
			return fmt.Errorf("room: duplicate member name %q", m.Name)
		}
		seen[m.Name] = true
		if m.Name == "router" && m.Role != RoleRouter {
			return fmt.Errorf("room: member name %q is reserved for the router", "router")
		}
		if m.StepCap < 0 || m.StepCap > MaxStepCap {
			return fmt.Errorf("room: member %q step_cap must be 0-%d", m.Name, MaxStepCap)
		}
		if len([]rune(m.Persona)) > MaxPersonaRunes {
			return fmt.Errorf("room: member %q persona exceeds %d characters", m.Name, MaxPersonaRunes)
		}
		switch m.Role {
		case RoleLead:
			leads++
		case RolePeer:
			peers++
		case RoleRouter:
			routers++
			if strings.TrimSpace(m.Provider) != "" || strings.TrimSpace(m.Model) != "" {
				return fmt.Errorf("room: router %q must not carry a provider/model (routing is deterministic, no model)", m.Name)
			}
			continue
		default:
			return fmt.Errorf("room: member %q has unknown role %q (lead|peer|router)", m.Name, m.Role)
		}
		if strings.TrimSpace(m.Provider) == "" || strings.TrimSpace(m.Model) == "" {
			return fmt.Errorf("room: member %q (%s) needs a provider and model", m.Name, m.Role)
		}
	}
	if leads != 1 {
		return fmt.Errorf("room: exactly one lead required, got %d", leads)
	}
	if peers < 1 {
		return fmt.Errorf("room: at least one peer required")
	}
	if routers > 1 {
		return fmt.Errorf("room: at most one router, got %d", routers)
	}
	if routers == 0 {
		r.Members = append(r.Members, Member{Name: "router", Role: RoleRouter})
	}
	if r.Depth == 0 {
		r.Depth = 1
	}
	if r.Depth != 1 {
		return fmt.Errorf("room: depth must be 1, got %d", r.Depth)
	}
	if r.Status == "" {
		r.Status = StatusOpen
	}
	if r.Status != StatusOpen && r.Status != StatusBudgetExhausted {
		return fmt.Errorf("room: unknown status %q", r.Status)
	}
	return nil
}

// member returns the named member.
func (r *Room) member(name string) (Member, bool) {
	for _, m := range r.Members {
		if m.Name == name {
			return m, true
		}
	}
	return Member{}, false
}

// lead returns the lead member (validate guarantees exactly one).
func (r *Room) lead() Member {
	for _, m := range r.Members {
		if m.Role == RoleLead {
			return m
		}
	}
	return Member{}
}

var mentionRe = regexp.MustCompile(`@([a-z0-9][a-z0-9_-]*)`)

// Route is the router's deterministic decision for a user message:
// an @mention of a peer (or the lead) routes straight to them;
// anything else — including a mention of nobody in the room — goes
// to the lead. No model is consulted and no tokens are spent.
func Route(text string, members []Member) (target, reason string) {
	lead := ""
	byName := map[string]Member{}
	for _, m := range members {
		byName[m.Name] = m
		if m.Role == RoleLead {
			lead = m.Name
		}
	}
	for _, hit := range mentionRe.FindAllStringSubmatch(text, -1) {
		if m, ok := byName[hit[1]]; ok && m.Role != RoleRouter {
			return m.Name, "mention @" + m.Name
		}
	}
	return lead, "default to lead"
}

// parseAssign extracts the lead's explicit assignment protocol:
// a reply whose first line is "ASSIGN @peer: question". Anything
// else is not an assignment (the lead answered directly).
func parseAssign(content string) (peer, question string, ok bool) {
	line := strings.TrimSpace(content)
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	rest, found := strings.CutPrefix(line, "ASSIGN @")
	if !found {
		return "", "", false
	}
	name, q, found := strings.Cut(rest, ":")
	if !found {
		return "", "", false
	}
	name, q = strings.TrimSpace(name), strings.TrimSpace(q)
	if !nameRe.MatchString(name) || q == "" {
		return "", "", false
	}
	return name, q, true
}

// stripAnswer removes the lead's "ANSWER:" protocol prefix.
func stripAnswer(content string) string {
	c := strings.TrimSpace(content)
	if rest, found := strings.CutPrefix(c, "ANSWER:"); found {
		return strings.TrimSpace(rest)
	}
	return c
}

// truncateBytes caps s at n bytes (rune-safe), marking truncation.
func truncateBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	const marker = "\n[truncated]"
	cut := n - len(marker)
	if cut < 0 {
		cut = 0
	}
	for cut > 0 && (s[cut]&0xC0) == 0x80 { // UTF-8 continuation byte
		cut--
	}
	return s[:cut] + marker
}

// capMemoryView bounds the read-only memory snapshot handed to
// every member: each fact at MaxFactBytes, the whole snapshot at
// MaxMemoryViewBytes. The same capped snapshot goes to every
// member's provider (documented in CLI help/README).
func capMemoryView(view []string) []string {
	out := make([]string, 0, len(view))
	total := 0
	for _, f := range view {
		f = truncateBytes(f, MaxFactBytes)
		if total+len(f) > MaxMemoryViewBytes {
			break
		}
		total += len(f)
		out = append(out, f)
	}
	return out
}

// estimatePromptTokens estimates the full prompt an Agent will
// send for one call: system framing allowance + persona + memory
// snapshot + transcript history + the task prompt, at ~4
// bytes/token. It is the pre-call half of the hard budget bound
// (the other half is the completion cap handed to the Agent).
func estimatePromptTokens(m Member, history []Message, prompt string, view []string) int {
	n := systemPromptAllowanceBytes + len(m.Persona) + len(prompt)
	for _, f := range view {
		n += len(f) + 3 // "- " bullet + newline
	}
	for _, h := range history {
		n += len(h.Content) + len(h.Kind) + len(h.Agent) + 16 // "[kind @agent] " framing
	}
	return (n + 3) / 4
}
