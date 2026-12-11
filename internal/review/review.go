// Package review is Orion's background-review / self-improvement
// loop (P2-10): after a session, a model may PROPOSE durable
// updates — a typed memory, a feedback memory, or a skill — but it
// can never apply one. Proposals are structured files the owner
// lists, applies, or rejects explicitly (`orion review ...`).
//
// This is deliberately stricter than the reference design (Hermes
// agent/background_review.py), which prompts a model post-session
// and silently maintains MEMORY.md/skills itself with no token
// budget, no provenance, and no owner approval. Here:
//
//   - Opt-in only: config background_review.enabled, default OFF.
//     A disabled run makes no model call.
//   - A deterministic signal pre-filter runs first: a session with
//     no correction/preference/decision/repeated-failure signal
//     (English or Bengali) costs no model call at all.
//   - A hard per-review token budget bounds the call before it is
//     made: estimated prompt tokens + max_tokens never exceed it.
//   - Every proposal carries provenance (session id + turn refs,
//     validated against the actual session), a confidence, and a
//     dedup hash; re-reviewing the same session stores no copies.
//   - Nothing is applied silently. Apply goes through the existing
//     constructors (memory.NewFeedbackMemory, TypedStore.Save with
//     model-derived provenance, skill-file validation) and only on
//     the owner's explicit command. A skill apply never overwrites
//     an existing skill file.
//   - Every run appends one line to an append-only review log with
//     its outcome (proposals N / none / skipped_* / disabled /
//     error) and the tokens used, so the loop is auditable.
//
// Trigger: command-triggered (`orion review run [session]`) for
// now. The daemon's session-rotation points (App.NewSession /
// NewSessionForChat) are the documented future trigger: they know
// the old transcript, but wiring an async, budget-metered model
// call into rotation (per-chat roots, provider switching, drain
// semantics) deserves its own milestone rather than a fragile hook
// bolted onto /new.
package review

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// Kind is what a proposal would create if the owner applies it.
type Kind string

const (
	// KindMemory proposes a typed memory (user/project/reference;
	// never feedback — feedback has its own kind and constructor).
	KindMemory Kind = "memory"
	// KindFeedback proposes a feedback memory (rule/Why/How),
	// built by memory.NewFeedbackMemory at apply time. The owner's
	// explicit apply is the user confirmation that constructor's
	// provenance rule requires.
	KindFeedback Kind = "feedback"
	// KindSkill proposes a new skill file in the skills dir.
	KindSkill Kind = "skill"
)

// Status is a proposal's lifecycle state. Proposals are born
// pending; only the owner moves them, exactly once.
type Status string

const (
	StatusPending  Status = "pending"
	StatusApplied  Status = "applied"
	StatusRejected Status = "rejected"
)

// Outcome is one review run's recorded result.
type Outcome string

const (
	OutcomeDisabled        Outcome = "disabled"
	OutcomeSkippedMinTurns Outcome = "skipped_min_turns"
	OutcomeSkippedNoSignal Outcome = "skipped_no_signal"
	OutcomeSkippedBudget   Outcome = "skipped_budget"
	OutcomeProposals       Outcome = "proposals"
	OutcomeNone            Outcome = "none"
	OutcomeError           Outcome = "error"
)

// Settings is the resolved background_review configuration.
type Settings struct {
	Enabled     bool
	TokenBudget int // hard per-review cap: prompt estimate + max_tokens
	MinTurns    int // minimum user turns before a session is reviewable
}

// Defaults applied by config when the section leaves a field unset.
const (
	DefaultTokenBudget = 4000
	DefaultMinTurns    = 3
)

// Turn is one transcript message offered for review. Ref is the
// transcript sequence number — the provenance anchor proposals
// must cite.
type Turn struct {
	Ref     int
	Role    string
	Content string
}

// Session is one reviewable conversation.
type Session struct {
	ID    string
	Turns []Turn
}

// Proposal is one structured, owner-gated update. It is stored as
// JSON under <dataDir>/review/proposals/<id>.json.
type Proposal struct {
	ID          string `json:"id"`
	Kind        Kind   `json:"kind"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Body        string `json:"body"`
	// MemoryType is set for KindMemory: user|project|reference.
	MemoryType string `json:"memory_type,omitempty"`
	// Rule/Why/How/SaveKind are set for KindFeedback.
	Rule     string `json:"rule,omitempty"`
	Why      string `json:"why,omitempty"`
	How      string `json:"how,omitempty"`
	SaveKind string `json:"save_kind,omitempty"` // correction|confirmation
	// Tools is set for KindSkill: the skill's ## Tools list.
	Tools []string `json:"tools,omitempty"`
	// Provenance: the session and the exact turns cited.
	SessionID  string    `json:"session_id"`
	TurnRefs   []int     `json:"turn_refs"`
	Confidence float64   `json:"confidence"`
	DedupHash  string    `json:"dedup_hash"`
	Status     Status    `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
	DecidedAt  time.Time `json:"decided_at,omitempty"`
	// AppliedTarget names what apply created (memory name / skill path).
	AppliedTarget string `json:"applied_target,omitempty"`
}

// Result is one Run's outcome.
type Result struct {
	Outcome    Outcome
	Proposals  []Proposal // newly stored pending proposals
	Deduped    int        // proposals dropped as duplicates of stored ones
	Dropped    int        // proposals dropped as invalid
	TokensUsed int
	Signals    []string // deterministic signals that passed the pre-filter
}

// LogEntry is one append-only review-log line
// (<dataDir>/review/review-log.jsonl).
type LogEntry struct {
	Time       time.Time `json:"time"`
	Event      string    `json:"event"` // run|apply|reject
	SessionID  string    `json:"session_id,omitempty"`
	Outcome    Outcome   `json:"outcome,omitempty"`
	Proposals  int       `json:"proposals,omitempty"`
	Deduped    int       `json:"deduped,omitempty"`
	Dropped    int       `json:"dropped,omitempty"`
	TokensUsed int       `json:"tokens_used"`
	Budget     int       `json:"budget,omitempty"`
	ProposalID string    `json:"proposal_id,omitempty"`
	Detail     string    `json:"detail,omitempty"`
}

// dedupHashFor hashes the proposal's substance (kind + normalised
// title/body/rule), so the same suggestion from a later review of
// the same or another session is recognised as a duplicate.
func dedupHashFor(p Proposal) string {
	norm := func(s string) string {
		return strings.Join(strings.Fields(strings.ToLower(s)), " ")
	}
	h := sha256.Sum256([]byte(strings.Join([]string{
		string(p.Kind), norm(p.Title), norm(p.Body), norm(p.Rule), norm(p.MemoryType),
	}, "\x00")))
	return hex.EncodeToString(h[:])
}

// validateProposal checks one model-proposed update against the
// session it claims to come from. Anything malformed is dropped by
// the caller, never stored and never "fixed up" silently.
func validateProposal(p Proposal, validRefs map[int]bool) error {
	if strings.TrimSpace(p.Title) == "" || len([]rune(p.Title)) > 120 {
		return fmt.Errorf("title empty or over 120 runes")
	}
	if strings.ContainsAny(p.Title, "\r\n") {
		return fmt.Errorf("title must be one line")
	}
	if len([]rune(p.Description)) > 300 {
		return fmt.Errorf("description over 300 runes")
	}
	if p.Confidence <= 0 || p.Confidence > 1 {
		return fmt.Errorf("confidence %v outside (0,1]", p.Confidence)
	}
	if len(p.TurnRefs) == 0 {
		return fmt.Errorf("no turn_refs: provenance is required")
	}
	for _, ref := range p.TurnRefs {
		if !validRefs[ref] {
			return fmt.Errorf("turn_ref %d is not in the reviewed session", ref)
		}
	}
	switch p.Kind {
	case KindMemory:
		switch p.MemoryType {
		case "user", "project", "reference":
		default:
			return fmt.Errorf("memory_type %q is not user|project|reference (feedback proposals use kind=feedback)", p.MemoryType)
		}
		if strings.TrimSpace(p.Body) == "" || len([]rune(p.Body)) > 4000 {
			return fmt.Errorf("body empty or over 4000 runes")
		}
	case KindFeedback:
		if strings.TrimSpace(p.Rule) == "" || strings.TrimSpace(p.Why) == "" || strings.TrimSpace(p.How) == "" {
			return fmt.Errorf("feedback proposal needs rule, why and how")
		}
		if len([]rune(p.Rule))+len([]rune(p.Why))+len([]rune(p.How)) > 4000 {
			return fmt.Errorf("feedback rule/why/how over 4000 runes total")
		}
		switch p.SaveKind {
		case "", "correction", "confirmation":
		default:
			return fmt.Errorf("save_kind %q is not correction|confirmation", p.SaveKind)
		}
	case KindSkill:
		if strings.TrimSpace(p.Description) == "" {
			return fmt.Errorf("skill proposal needs a description")
		}
		if strings.TrimSpace(p.Body) == "" || len([]rune(p.Body)) > 8000 {
			return fmt.Errorf("skill body empty or over 8000 runes")
		}
		if len(p.Tools) > 20 {
			return fmt.Errorf("skill tools list over 20 entries")
		}
	default:
		return fmt.Errorf("unknown kind %q", p.Kind)
	}
	return nil
}
