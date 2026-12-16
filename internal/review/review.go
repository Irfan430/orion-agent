// Package review is Orion's background-review / self-improvement
// loop (P2-10): after a session, a model may PROPOSE durable
// updates — a typed memory, a feedback memory, or a skill — but it
// can never apply one. Proposals are structured files the owner
// lists, applies, or rejects explicitly (`orion review ...`).
// The same gate carries deterministic proposers that never call
// a model: the mistake ledger (M-D4) and skill-lifecycle
// prune/improve proposals from usage stats (M-I4, lifecycle.go).
//
// This is deliberately stricter than the reference design (Orion Core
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
//     the owner's explicit command. Apply never overwrites: an
//     existing memory with the proposal's slug refuses the apply
//     (explicit --force overrides, memory only) and a skill file
//     is hard-linked into place so it cannot clobber. Title and
//     description are single-line (frontmatter fields), and a
//     skill's effective ## Tools list must equal its declared one,
//     so a proposal can never load back as something other than
//     what the owner approved.
//   - Every run appends one line to an append-only review log with
//     its outcome (proposals N / none / skipped_* / disabled /
//     error) and the tokens used, so the loop is auditable.
//
// Trigger (M-I3): the daemon reviews the rotated-away session on
// /new and sweeps grown sessions nightly (internal/app
// review_loop.go), delivering each proposal as a Telegram
// approve/deny card (review_cards.go) — still opt-in, still
// owner-gated, nothing applies without the tap. The CLI
// (`orion review run|list|apply|reject`) remains as the manual
// path.
package review

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/irfan/orion/internal/memory"
	"github.com/irfan/orion/internal/skills"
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
	// KindSkillLifecycle proposes pruning or improving an
	// EXISTING skill (M-I4). It is created only by the
	// deterministic lifecycle proposer (lifecycle.go) from
	// usage stats or an explicit improve draft — never by a
	// model review — and applying it archives the previous
	// file version, so the owner's approval is reversible.
	KindSkillLifecycle Kind = "skill_lifecycle"
)

// Proposal operations (M-I1): what applying a KindMemory proposal
// does to existing memory. "" is the legacy add. Update/delete
// proposals come only from the deterministic memory pipeline
// (memory.ResolveCandidate) — a model reply can never forge one
// (parseProposals clears Op/TargetSlug), and applying one is still
// the owner's explicit act.
const (
	ProposalOpAdd    = "add"
	ProposalOpUpdate = "update"
	ProposalOpDelete = "delete"
)

// Lifecycle actions for KindSkillLifecycle proposals.
const (
	LifecyclePrune   = "prune"
	LifecycleImprove = "improve"
)

// ProposalSourceSkillLifecycle marks a proposal created by the
// deterministic skill-lifecycle proposer (M-I4) rather than a
// model review. Its provenance is the usage-stats evidence in
// the proposal, not session turns.
const ProposalSourceSkillLifecycle = "skill-lifecycle"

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
	OutcomeSkippedBusy     Outcome = "skipped_busy" // another run holds the run lock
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
	// MemoryType is set for KindMemory: user|project|reference
	// (a delete proposal may also carry feedback or be empty: it
	// creates nothing, so the type only labels what goes away).
	MemoryType string `json:"memory_type,omitempty"`
	// Op is the memory operation (M-I1): ""/add creates, update
	// rewrites TargetSlug, delete removes TargetSlug.
	Op string `json:"op,omitempty"`
	// TargetSlug is the existing memory an update/delete
	// proposal addresses, by slug. Empty for adds.
	TargetSlug string `json:"target_slug,omitempty"`
	// TargetHash is the hash of the target memory's content when
	// the proposal was stored (TargetHash). Apply refuses if the
	// memory changed since — the owner signed the version shown,
	// not whatever it became. Empty on legacy proposals (no check).
	TargetHash string `json:"target_hash,omitempty"`
	// KeepSlug/KeepHash name the consolidation survivor that must
	// still exist unchanged when a drop applies, so deleting the
	// survivor first cannot take both copies.
	KeepSlug string `json:"keep_slug,omitempty"`
	KeepHash string `json:"keep_hash,omitempty"`
	// Preview is the current content an update/delete would
	// replace/remove, redacted when it matches the never-store
	// list (memory.RedactedPreview). Display only: never applied,
	// never copied into a memory.
	Preview string `json:"preview,omitempty"`
	// CandidateSource is the extractor's claimed origin for a
	// pipeline candidate ("heuristic", "user-stated", a provider
	// name), sanitised and shown to the owner. A claim, not proof:
	// the owner gate is the defence.
	CandidateSource string `json:"candidate_source,omitempty"`
	// Rule/Why/How/SaveKind are set for KindFeedback.
	Rule     string `json:"rule,omitempty"`
	Why      string `json:"why,omitempty"`
	How      string `json:"how,omitempty"`
	SaveKind string `json:"save_kind,omitempty"` // correction|confirmation
	// Tools is set for KindSkill: the skill's ## Tools list.
	Tools []string `json:"tools,omitempty"`
	// TargetSkill/LifecycleAction/Evidence are set for
	// KindSkillLifecycle (M-I4): the existing skill the
	// proposal acts on, prune|improve, and the usage-stats
	// evidence behind it. Evidence is volatile (counts grow),
	// so it never feeds the dedup hash.
	TargetSkill     string `json:"target_skill,omitempty"`
	LifecycleAction string `json:"lifecycle_action,omitempty"`
	Evidence        string `json:"evidence,omitempty"`
	// Provenance: the session and the exact turns cited.
	SessionID  string  `json:"session_id"`
	TurnRefs   []int   `json:"turn_refs"`
	Confidence float64 `json:"confidence"`
	// Source says who proposed this: "" for a model background
	// review, ProposalSourceMistakeLedger for the deterministic
	// mistake ledger (M-D4). Ledger proposals cite occurrence
	// refs (distinct session/chat sources) instead of turn refs.
	Source string `json:"source,omitempty"`
	// Fingerprint/Occurrences/OccurrenceCount are set for
	// mistake-ledger proposals: the finding's deterministic
	// fingerprint, the distinct sources it was seen in, and the
	// live distinct-source count (updated as it recurs, while
	// the proposal stays pending). None of them feed the dedup
	// hash, so updating the count never forks the proposal.
	Fingerprint     string    `json:"fingerprint,omitempty"`
	Occurrences     []string  `json:"occurrences,omitempty"`
	OccurrenceCount int       `json:"occurrence_count,omitempty"`
	DedupHash       string    `json:"dedup_hash"`
	Status          Status    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
	DecidedAt       time.Time `json:"decided_at,omitempty"`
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
	Event      string    `json:"event"` // run|apply|reject|card-delivered|card-tap-refused|mistake-proposal
	SessionID  string    `json:"session_id,omitempty"`
	Outcome    Outcome   `json:"outcome,omitempty"`
	Proposals  int       `json:"proposals,omitempty"`
	Deduped    int       `json:"deduped,omitempty"`
	Dropped    int       `json:"dropped,omitempty"`
	TokensUsed int       `json:"tokens_used"`
	Budget     int       `json:"budget,omitempty"`
	ProposalID string    `json:"proposal_id,omitempty"`
	Detail     string    `json:"detail,omitempty"`
	// Memory-pipeline resolution counts (M-I1): how the batch
	// resolved, including NOOP duplicates and never-store
	// refusals (category only in Detail, never content).
	Added   int `json:"added,omitempty"`
	Updated int `json:"updated,omitempty"`
	Deleted int `json:"deleted,omitempty"`
	Noop    int `json:"noop,omitempty"`
	Refused int `json:"refused,omitempty"`
}

// dedupHashFor hashes the proposal's full substance (kind +
// normalised title/description/body/rule/why/how/save_kind/
// memory_type/tools), so the same suggestion from a later review of
// the same or another session is recognised as a duplicate — while
// a suggestion differing in why/how/tools is a different proposal,
// never silently deduped away.
func dedupHashFor(p Proposal) string {
	norm := func(s string) string {
		return strings.Join(strings.Fields(strings.ToLower(s)), " ")
	}
	// "" and "add" are the same operation (legacy model add vs
	// pipeline add): identical substance must dedup together.
	op := p.Op
	if op == "" {
		op = ProposalOpAdd
	}
	if p.Kind == KindSkillLifecycle {
		// Lifecycle identity is the target + action (+ the
		// replacement substance for improve). The evidence
		// counts change as stats grow; hashing them would
		// re-propose the same prune forever, including after
		// the owner rejected it.
		parts := []string{string(p.Kind), p.LifecycleAction, norm(p.TargetSkill)}
		if p.LifecycleAction == LifecycleImprove {
			parts = append(parts, norm(p.Description), norm(p.Body), strings.Join(p.Tools, "\x01"))
		}
		h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
		return hex.EncodeToString(h[:])
	}
	h := sha256.Sum256([]byte(strings.Join([]string{
		string(p.Kind), norm(p.Title), norm(p.Description), norm(p.Body),
		norm(p.Rule), norm(p.Why), norm(p.How), norm(p.SaveKind),
		norm(p.MemoryType), strings.Join(p.Tools, "\x01"),
		// Op+target are substance (M-I1): an update and a delete
		// of the same memory with the same wording are different
		// proposals, never deduped into each other. TargetHash and
		// KeepHash are substance too: the same drop against a
		// changed target or survivor is a new decision, not a
		// duplicate of the stale/rejected one (fix round 2).
		norm(op), norm(p.TargetSlug), norm(p.TargetHash), norm(p.KeepSlug), norm(p.KeepHash),
	}, "\x00")))
	return hex.EncodeToString(h[:])
}

// TargetHash hashes a memory's decision-relevant content. A
// proposal stores it at propose time; apply compares it so an
// owner signature covers exactly the version that was shown.
func TargetHash(m memory.TypedMemory) string {
	h := sha256.Sum256([]byte(strings.Join([]string{
		m.Name, m.Description, string(m.Type), m.Body,
		string(m.Provenance), fmt.Sprintf("%v", m.Stale),
		// Source/confidence are decision-relevant provenance: a
		// change to either is a changed memory (fix round 2, P3).
		m.Source, fmt.Sprintf("%.4f", m.Confidence), m.ContentHash,
	}, "\x00")))
	return hex.EncodeToString(h[:])
}

// PreviewMatchesTarget reports whether a proposal's stored
// Preview is exactly the preview the pipeline would render for
// the target (and consolidation survivor) as they are now —
// candidate/forget form, or consolidation dropped/survivor form,
// truncated as ProposeConsolidation truncates. A hand-edited
// fake preview does not match: apply refuses it and the CLI
// marks it unverified and shows the recomputed content instead
// (fix round 3). TargetHash binds the version; this binds the
// display the owner signed.
func PreviewMatchesTarget(p Proposal, target memory.TypedMemory, keep *memory.TypedMemory) bool {
	if strings.TrimSpace(p.Preview) == "" {
		return false
	}
	forms := []string{memory.RedactedPreview(target)}
	dropped := "Dropped memory:\n" + memory.RedactedPreview(target)
	forms = append(forms, truncateRunes(dropped, 4000))
	if keep != nil {
		forms = append(forms, truncateRunes(
			dropped+"\n\nSurvivor kept:\n"+memory.RedactedPreview(*keep), 4000))
	}
	for _, form := range forms {
		if p.Preview == form {
			return true
		}
	}
	return false
}

// maxTurnRef bounds a claimed transcript turn ref; anything beyond
// is a forged or corrupt provenance claim, dropped at propose time
// and refused here.
const maxTurnRef = 1000000

// validateProposal checks one model-proposed update against the
// session it claims to come from. Anything malformed is dropped by
// the caller, never stored and never "fixed up" silently.
//
// validRefs is every turn ref in the session; userRefs (when
// non-nil) is the subset from user turns — provenance must cite at
// least one user turn, since only the owner creates standing
// guidance. knownTools (when non-nil) bounds a skill proposal's
// declared tools. Apply re-runs this with userRefs nil (the session
// is not reloaded at decision time) as defence in depth against a
// hand-edited stored proposal.
func validateProposal(p Proposal, validRefs, userRefs map[int]bool, knownTools map[string]bool) error {
	if strings.TrimSpace(p.Title) == "" || len([]rune(p.Title)) > 120 {
		return fmt.Errorf("title empty or over 120 runes")
	}
	// Title and Description are frontmatter fields on apply (memory
	// name/description; skill heading/description line). A newline
	// in either could inject "type: feedback" / "provenance: user"
	// / "---" lines and make the applied memory load back as a
	// different type with laundered provenance (M-D1 review P1), or
	// smuggle a "## Tools" section into a skill. One line, always.
	if strings.ContainsAny(p.Title, "\r\n") {
		return fmt.Errorf("title must be one line")
	}
	if strings.ContainsAny(p.Description, "\r\n") {
		return fmt.Errorf("description must be one line")
	}
	if len([]rune(p.Description)) > 300 {
		return fmt.Errorf("description over 300 runes")
	}
	if p.Confidence <= 0 || p.Confidence > 1 {
		return fmt.Errorf("confidence %v outside (0,1]", p.Confidence)
	}
	// Never-store (M-I1, round-38 gate): content fields are
	// gated as a field set — each alone, all joined, and every
	// ordered pairwise splice — so a secret-label lexeme or a
	// secret format anywhere refuses, whatever the syntax, and
	// a lexeme/format split across a field boundary is caught
	// by the splice. Only the category is reported. This runs
	// for every op including delete: our constructors redact
	// secret-bearing titles/descriptions/previews (with
	// lexeme-free redaction notes), so a gated field here is
	// hand-edited, and never-store must not make a
	// secret-bearing memory undeletable. Metadata fields
	// (session/source/slugs/hashes/enums) are not gated here:
	// they are allowlist/shape-validated below — hashes are
	// hex by design, and the target slug must still address a
	// secret-bearing memory so it can be forgotten.
	// Merge reconcile (M-I1 x M-I4): Evidence is deterministic
	// provenance metadata, never applied to any file, and a
	// prune proposal's Body is that same stats evidence (apply
	// only archives the skill file) — the gate false-refuses
	// the counters prose, so neither is gated. An improve
	// Body IS applied to the skill file and stays gated, as do
	// title/description/tools for every lifecycle proposal.
	// Only the deterministic proposer / owner CLI can set
	// Evidence (model replies have it cleared, other sources
	// refuse it below), and the CLI renders it redacted.
	{
		fields := []string{p.Title, p.Description, p.Rule, p.Why, p.How, p.Preview}
		if !(p.Source == ProposalSourceSkillLifecycle && p.Kind == KindSkillLifecycle && p.LifecycleAction == LifecyclePrune) {
			fields = append(fields, p.Body)
		}
		fields = append(fields, p.Tools...)
		if category, refused := memory.NeverStoreCategoryFields(fields...); refused {
			return fmt.Errorf("proposal matches the never-store list (%s); refused", category)
		}
	}
	// Provenance shapes: session id and candidate source are
	// embedded in applied memory text and audit logs, so they must
	// be plain identifiers, never secret-shaped free text — for
	// deletes too, whose session id lands in the apply audit log.
	// Strict metadata allowlist/patterns (fix round
	// 27, P1-1AT): every retained metadata/enum field
	// is validated against its exact known forms —
	// prefix mimics ("session-sunshine",
	// "user-sunshine", "morning tea" as save_kind)
	// refuse, nothing is retained verbatim unchecked.
	if !validSessionIDField(p.SessionID) {
		return fmt.Errorf("session_id is not a known session identifier shape; refused")
	}
	if !validCandidateSourceField(p.CandidateSource) {
		return fmt.Errorf("candidate_source is not a known extractor origin; refused")
	}
	switch p.SaveKind {
	case "", "correction", "confirmation":
	default:
		return fmt.Errorf("save_kind %q is not correction|confirmation", p.SaveKind)
	}
	switch p.MemoryType {
	case "", "user", "project", "reference", "feedback":
	default:
		return fmt.Errorf("memory_type %q is not a known memory type", p.MemoryType)
	}
	if p.ID != "" && !proposalIDPattern(p.ID) {
		return fmt.Errorf("proposal id is not rev-<24 hex>; refused")
	}
	if p.DedupHash != "" && !isLowerHex64(p.DedupHash) {
		return fmt.Errorf("dedup_hash is not a sha256 hex digest; refused")
	}
	switch p.Status {
	case "", StatusPending, StatusApplied, StatusRejected:
	default:
		return fmt.Errorf("status %q is not a known proposal status", p.Status)
	}
	if p.AppliedTarget != "" && p.Status != StatusApplied {
		return fmt.Errorf("applied_target set on a non-applied proposal; refused")
	}
	if p.Kind != KindSkill && p.Kind != KindSkillLifecycle && len(p.Tools) > 0 {
		return fmt.Errorf("tools set on a non-skill proposal; refused")
	}
	for _, occ := range p.Occurrences {
		if !validSessionIDField(occ) {
			return fmt.Errorf("occurrence ref is not a known session/chat source shape; refused")
		}
	}
	// Pipeline update/delete proposals must carry the version hash
	// and current-content preview the owner signed; a hand-edited
	// proposal with either stripped is refused, not applied blind.
	// Legacy proposals (no pipeline source) predate both and still
	// validate — the CLI warns on them instead.
	if p.Source == ProposalSourceMemoryPipeline &&
		(p.Op == ProposalOpUpdate || p.Op == ProposalOpDelete) {
		if p.TargetHash == "" {
			return fmt.Errorf("memory-pipeline %s proposal carries no target_hash; refused", p.Op)
		}
		if strings.TrimSpace(p.Preview) == "" {
			return fmt.Errorf("memory-pipeline %s proposal carries no current-content preview; refused", p.Op)
		}
	}
	if (p.KeepSlug == "") != (p.KeepHash == "") {
		return fmt.Errorf("keep_slug and keep_hash must be set together; refused")
	}
	if p.TargetHash != "" && !isLowerHex64(p.TargetHash) {
		return fmt.Errorf("target_hash is not a sha256 hex digest; refused")
	}
	if p.KeepHash != "" && !isLowerHex64(p.KeepHash) {
		return fmt.Errorf("keep_hash is not a sha256 hex digest; refused")
	}
	if p.KeepSlug != "" && memory.Slugify(p.KeepSlug) != p.KeepSlug {
		return fmt.Errorf("keep_slug %q is not a valid slug; refused", p.KeepSlug)
	}
	if len([]rune(p.Preview)) > 4000 {
		return fmt.Errorf("preview over 4000 runes")
	}
	for _, ref := range p.TurnRefs {
		if ref <= 0 || ref > maxTurnRef {
			return fmt.Errorf("turn_ref %d is out of range; refused", ref)
		}
	}
	// Operation shape (M-I1): update/delete address an existing
	// memory by slug and are memory-only; an add addresses
	// nothing. Half-claimed operations are refused, not guessed.
	switch p.Op {
	case "", ProposalOpAdd:
		if p.TargetSlug != "" {
			return fmt.Errorf("add proposal carries target_slug %q; only update/delete address a memory", p.TargetSlug)
		}
	case ProposalOpUpdate, ProposalOpDelete:
		if p.Kind != KindMemory {
			return fmt.Errorf("op %q is memory-only, not kind %q", p.Op, p.Kind)
		}
		if p.TargetSlug == "" || memory.Slugify(p.TargetSlug) != p.TargetSlug {
			return fmt.Errorf("op %q needs a valid target_slug, got %q", p.Op, p.TargetSlug)
		}
	default:
		return fmt.Errorf("unknown proposal op %q", p.Op)
	}
	if err := validateLedgerProvenance(p); err != nil {
		return err
	}
	if len(p.TurnRefs) == 0 && p.Source != ProposalSourceMistakeLedger && p.Source != ProposalSourceMemoryPipeline && p.Source != ProposalSourceSkillLifecycle {
		// Mistake-ledger proposals (M-D4) have no turns to cite:
		// their provenance is the occurrence refs — the distinct
		// sessions/chats the deterministic finding recurred in
		// (shape-checked above). Skill-lifecycle proposals
		// (M-I4) likewise cite usage-stats evidence, not turns.
		// Anything else without turn refs has no provenance.
		return fmt.Errorf("no turn_refs: provenance is required")
	}
	citesUser := userRefs == nil
	for _, ref := range p.TurnRefs {
		if !validRefs[ref] {
			return fmt.Errorf("turn_ref %d is not in the reviewed session", ref)
		}
		if userRefs[ref] {
			citesUser = true
		}
	}
	if !citesUser {
		return fmt.Errorf("turn_refs cite no user turn: only user-stated content may become a proposal")
	}
	switch p.Kind {
	case KindMemory:
		if p.Op == ProposalOpDelete {
			// A delete creates nothing; its type only labels what
			// goes away, so feedback/empty are honest labels here.
			switch p.MemoryType {
			case "", "user", "project", "reference", "feedback":
			default:
				return fmt.Errorf("memory_type %q is not a known memory type", p.MemoryType)
			}
		} else {
			switch p.MemoryType {
			case "user", "project", "reference":
			default:
				return fmt.Errorf("memory_type %q is not user|project|reference (feedback proposals use kind=feedback)", p.MemoryType)
			}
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
		for _, tool := range p.Tools {
			if tool == "" || strings.ContainsAny(tool, " \t\r\n") {
				return fmt.Errorf("skill tool name %q is not a single token", tool)
			}
			if knownTools != nil && !knownTools[tool] {
				return fmt.Errorf("skill proposal names unknown tool %q", tool)
			}
		}
		// The rendered skill is "# Title / Description / Body /
		// ## Tools…", so a description or body carrying its own
		// Tools section (any heading variant the real parser
		// recognises) would set the effective tool list to
		// something the owner was never shown under tools:.
		// Tools are declared in the tools field, nowhere else.
		if embedded := skills.ExtractTools(p.Description + "\n\n" + p.Body); len(embedded) > 0 {
			return fmt.Errorf("skill description/body embeds a ## Tools section (%s); declare tools in the tools field instead", strings.Join(embedded, ", "))
		}
	case KindSkillLifecycle:
		if err := validateLifecycleProposal(p, knownTools); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown kind %q", p.Kind)
	}
	return nil
}

// validateLedgerProvenance shape-checks the mistake-ledger
// provenance fields wherever they appear (m-d4-review.md P2,
// defence in depth behind parseProposals clearing them from model
// replies): the ledger source is feedback-only, its fingerprint is
// the 64-char lowercase hex MistakeFingerprint produces, and its
// occurrence refs are at least MistakeThreshold distinct non-empty
// sources with a count consistent with the retained list (the
// count may exceed it only by overflowed, unretained sources).
// Ledger fields without the ledger source, and unknown sources,
// are rejected outright — provenance is never half-claimed.
func validateLedgerProvenance(p Proposal) error {
	switch p.Source {
	case "":
		if p.Fingerprint != "" || len(p.Occurrences) != 0 || p.OccurrenceCount != 0 {
			return fmt.Errorf("mistake-ledger provenance fields set without source %q", ProposalSourceMistakeLedger)
		}
		if p.TargetSkill != "" || p.LifecycleAction != "" || p.Evidence != "" {
			return fmt.Errorf("skill-lifecycle fields set without source %q", ProposalSourceSkillLifecycle)
		}
		return nil
	case ProposalSourceSkillLifecycle:
		if p.Kind != KindSkillLifecycle {
			return fmt.Errorf("skill-lifecycle proposals are kind %q only, not %q", KindSkillLifecycle, p.Kind)
		}
		if p.Fingerprint != "" || len(p.Occurrences) != 0 || p.OccurrenceCount != 0 {
			return fmt.Errorf("mistake-ledger provenance fields set on a skill-lifecycle proposal")
		}
		if p.Op != "" || p.TargetSlug != "" || p.TargetHash != "" || p.KeepSlug != "" || p.KeepHash != "" || p.Preview != "" || p.CandidateSource != "" {
			return fmt.Errorf("memory-pipeline fields set on a skill-lifecycle proposal")
		}
		return nil
	case ProposalSourceMemoryPipeline:
		// Deterministic pipeline proposals (M-I1): memory-only,
		// and never carrying mistake-ledger provenance.
		if p.Kind != KindMemory {
			return fmt.Errorf("memory-pipeline proposals are memory-only, not %q", p.Kind)
		}
		if p.Fingerprint != "" || len(p.Occurrences) != 0 || p.OccurrenceCount != 0 {
			return fmt.Errorf("memory-pipeline proposal carries mistake-ledger provenance fields")
		}
		if p.TargetSkill != "" || p.LifecycleAction != "" || p.Evidence != "" {
			return fmt.Errorf("skill-lifecycle fields set on a memory-pipeline proposal")
		}
		return nil
	case ProposalSourceMistakeLedger:
	default:
		return fmt.Errorf("unknown proposal source %q", p.Source)
	}
	if p.TargetSkill != "" || p.LifecycleAction != "" || p.Evidence != "" {
		return fmt.Errorf("skill-lifecycle fields set on a mistake-ledger proposal")
	}
	if p.Kind != KindFeedback {
		return fmt.Errorf("mistake-ledger proposals are feedback-only, not %q", p.Kind)
	}
	if !isLowerHex64(p.Fingerprint) {
		return fmt.Errorf("mistake-ledger fingerprint %q is not 64 lowercase hex chars", p.Fingerprint)
	}
	if len(p.Occurrences) < MistakeThreshold {
		return fmt.Errorf("mistake-ledger proposal needs at least %d occurrence refs, got %d",
			MistakeThreshold, len(p.Occurrences))
	}
	seen := make(map[string]bool, len(p.Occurrences))
	for _, occ := range p.Occurrences {
		if occ == "" || occ != strings.TrimSpace(occ) {
			return fmt.Errorf("mistake-ledger occurrence ref %q is empty or padded", occ)
		}
		if seen[occ] {
			return fmt.Errorf("mistake-ledger occurrence ref %q is duplicated; occurrences are distinct sources", occ)
		}
		seen[occ] = true
	}
	if p.OccurrenceCount < len(p.Occurrences) {
		return fmt.Errorf("mistake-ledger occurrence_count %d is below its %d occurrence refs",
			p.OccurrenceCount, len(p.Occurrences))
	}
	return nil
}

// isLowerHex64 reports whether s is exactly 64 lowercase hex
// chars — the shape of a sha256 hex digest (MistakeFingerprint).
func isLowerHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
