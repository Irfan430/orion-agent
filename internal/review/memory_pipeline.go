package review

import (
	"fmt"
	"strings"
	"time"

	"github.com/irfan/orion/internal/memory"
)

// The memory write pipeline (M-I1) on the owner gate.
//
// Candidates (memory.Candidate, from any Extractor) are filtered
// (never-store, then the derivable-content gate), resolved against
// the existing typed memories (ADD/UPDATE/DELETE/NOOP), and stored
// as PENDING proposals. Nothing here writes, rewrites or deletes a
// memory: that happens only when the owner applies a proposal
// (Engine.Apply). NOOP duplicates and refused candidates never
// become proposals; every run appends one audit line with the
// resolution counts (refusals by category only, never content).

// ProposalSourceMemoryPipeline marks a proposal created by the
// deterministic memory pipeline (extraction → resolution), as
// opposed to a model background review ("") or the mistake ledger.
const ProposalSourceMemoryPipeline = "memory-pipeline"

// Refusal is one candidate the pipeline dropped before proposal.
// Category only — the refused content is never retained.
type Refusal struct {
	Index    int    // candidate index in the batch
	Category string // never-store category, "derivable", "invalid", "feedback-target"
}

// PipelineResult is one pipeline run's outcome.
type PipelineResult struct {
	Proposals   []Proposal          // newly stored pending proposals
	Resolutions []memory.Resolution // every accepted candidate, resolved
	Refused     []Refusal
	Deduped     int // proposals already stored (same substance, any status)
}

// ProposeCandidates runs one candidate batch through the pipeline
// and stores the resulting ADD/UPDATE/DELETE proposals as pending.
// sessionID is provenance for the proposals and the audit line.
func (e *Engine) ProposeCandidates(cands []memory.Candidate, sessionID string) (PipelineResult, error) {
	if e.Store == nil || e.Typed == nil {
		return PipelineResult{}, fmt.Errorf("review: memory pipeline needs a proposal store and a typed-memory store")
	}
	existing, err := e.Typed.List()
	if err != nil {
		return PipelineResult{}, fmt.Errorf("review: list memories for resolution: %w", err)
	}
	bySlug := map[string]memory.TypedMemory{}
	for _, m := range existing {
		bySlug[memory.Slugify(m.Name)] = m
	}

	var res PipelineResult
	var accepted []memory.Candidate
	var acceptedIdx []int
	for i, c := range cands {
		stmt := strings.TrimSpace(c.Statement)
		if stmt == "" || c.Confidence < 0 || c.Confidence > 1 ||
			(c.Type != "" && !memory.ValidMemoryType(c.Type)) || c.Type == memory.TypeFeedback {
			res.Refused = append(res.Refused, Refusal{Index: i, Category: "invalid"})
			continue
		}
		// Never-store first, over statement and title alike: a
		// secret in either is refused before any proposal exists.
		if category, refused := memory.NeverStoreCategory(stmt + "\n" + c.Title); refused {
			res.Refused = append(res.Refused, Refusal{Index: i, Category: category})
			continue
		}
		// Derivable-content gate (memory.Gate): repo-derivable
		// notes are not memories, whoever proposed them.
		if !memory.Gate(stmt).Save {
			res.Refused = append(res.Refused, Refusal{Index: i, Category: "derivable"})
			continue
		}
		c.Statement = stmt
		accepted = append(accepted, c)
		acceptedIdx = append(acceptedIdx, i)
	}

	res.Resolutions = memory.ResolveBatch(accepted, existing)
	counts := map[memory.ResolutionOp]int{}
	for i, r := range res.Resolutions {
		// A memory update must never rewrite guidance: feedback
		// changes go through feedback proposals. Refuse here so
		// the owner is never asked to approve what apply rejects.
		if r.Op == memory.OpUpdate {
			if target, ok := bySlug[r.TargetSlug]; ok && target.Type == memory.TypeFeedback {
				res.Refused = append(res.Refused, Refusal{Index: acceptedIdx[i], Category: "feedback-target"})
				continue
			}
		}
		counts[r.Op]++
		if r.Op == memory.OpNoop {
			continue // already stored: nothing to approve
		}
		p := proposalForResolution(r, sessionID)
		stored, deduped, err := e.Store.Add(p)
		if err != nil {
			return res, fmt.Errorf("review: store pipeline proposal: %w", err)
		}
		if deduped {
			res.Deduped++
			continue
		}
		res.Proposals = append(res.Proposals, stored)
	}
	if err := e.appendPipelineLog("memory-pipeline", sessionID, counts, res); err != nil {
		return res, err
	}
	return res, nil
}

// proposalForResolution renders one resolution as a pending
// proposal the owner can read: what changes, which memory, why.
func proposalForResolution(r memory.Resolution, sessionID string) Proposal {
	c := r.Candidate
	conf := c.Confidence
	if conf == 0 {
		conf = 0.7
	}
	typ := c.Type
	if typ == "" {
		typ = memory.TypeUser
	}
	p := Proposal{
		Kind:       KindMemory,
		MemoryType: string(typ),
		SessionID:  sessionID,
		Confidence: conf,
		Source:     ProposalSourceMemoryPipeline,
	}
	if c.TurnRef > 0 {
		p.TurnRefs = []int{c.TurnRef}
	}
	desc := c.Statement
	if r := []rune(desc); len(r) > 300 {
		desc = string(r[:300])
	}
	switch r.Op {
	case memory.OpUpdate:
		p.Op = ProposalOpUpdate
		p.TargetSlug = r.TargetSlug
		p.Title = r.TargetName
		p.Description = desc
		p.Body = c.Statement
	case memory.OpDelete:
		p.Op = ProposalOpDelete
		p.TargetSlug = r.TargetSlug
		p.Title = r.TargetName
		p.Description = "Forget: " + desc
		if len([]rune(p.Description)) > 300 {
			p.Description = string([]rune(p.Description)[:300])
		}
		p.Body = c.Statement + "\n\n(Resolution: " + r.Reason + ".)"
	default: // add
		p.Op = ProposalOpAdd
		p.Title = strings.TrimSpace(c.Title)
		if p.Title == "" {
			p.Title = memory.DeriveTitle(c.Statement)
		}
		p.Description = desc
		p.Body = c.Statement
	}
	return p
}

// ForgetPreview resolves a forget query to the memories it would
// touch, for the owner to see before anything is proposed. An
// exact slug/name resolves to one; a query matching several
// returns them all for disambiguation.
func (e *Engine) ForgetPreview(query string) ([]memory.TypedMemory, error) {
	if e.Typed == nil {
		return nil, fmt.Errorf("review: forget needs a typed-memory store")
	}
	existing, err := e.Typed.List()
	if err != nil {
		return nil, fmt.Errorf("review: list memories for forget: %w", err)
	}
	return memory.FindForgetTargets(existing, query), nil
}

// ProposeForget proposes forgetting exactly one memory, resolved
// by slug/name or an unambiguous query. Ambiguity is an error
// listing the candidates — forget never guesses, and the deletion
// itself still waits for the owner's Apply.
func (e *Engine) ProposeForget(query string) (Proposal, error) {
	if e.Store == nil {
		return Proposal{}, fmt.Errorf("review: forget needs a proposal store")
	}
	targets, err := e.ForgetPreview(query)
	if err != nil {
		return Proposal{}, err
	}
	switch len(targets) {
	case 0:
		return Proposal{}, fmt.Errorf("review: forget %q matches no memory", query)
	case 1:
	default:
		names := make([]string, len(targets))
		for i, m := range targets {
			names[i] = memory.Slugify(m.Name)
		}
		return Proposal{}, fmt.Errorf("review: forget %q is ambiguous (%s); name one by slug", query, strings.Join(names, ", "))
	}
	m := targets[0]
	p := Proposal{
		Kind:        KindMemory,
		Op:          ProposalOpDelete,
		TargetSlug:  memory.Slugify(m.Name),
		Title:       m.Name,
		Description: "Forget: " + m.Description,
		Body:        "Forget this memory (owner request).\n\nCurrent content:\n" + m.Body,
		MemoryType:  string(m.Type),
		Confidence:  1,
		Source:      ProposalSourceMemoryPipeline,
	}
	if len([]rune(p.Description)) > 300 {
		p.Description = string([]rune(p.Description)[:300])
	}
	if len([]rune(p.Body)) > 4000 {
		p.Body = string([]rune(p.Body)[:4000])
	}
	stored, deduped, err := e.Store.Add(p)
	if err != nil {
		return Proposal{}, fmt.Errorf("review: store forget proposal: %w", err)
	}
	counts := map[memory.ResolutionOp]int{memory.OpDelete: 1}
	res := PipelineResult{}
	if deduped {
		res.Deduped = 1
	} else {
		res.Proposals = []Proposal{stored}
	}
	if err := e.appendPipelineLog("memory-forget", "", counts, res); err != nil {
		return stored, err
	}
	return stored, nil
}

// ProposeConsolidation runs the deterministic consolidation plan
// (exact/near duplicates, stale) and stores each drop as a pending
// DELETE proposal. Scheduling is the caller's (memory.
// ConsolidationDue); applying is the owner's. Re-running while a
// drop is pending/rejected dedupes instead of re-proposing.
func (e *Engine) ProposeConsolidation(now time.Time, staleAfter time.Duration) (PipelineResult, error) {
	if e.Store == nil || e.Typed == nil {
		return PipelineResult{}, fmt.Errorf("review: consolidation needs a proposal store and a typed-memory store")
	}
	existing, err := e.Typed.List()
	if err != nil {
		return PipelineResult{}, fmt.Errorf("review: list memories for consolidation: %w", err)
	}
	var res PipelineResult
	counts := map[memory.ResolutionOp]int{}
	for _, f := range memory.ConsolidationPlan(existing, now, staleAfter) {
		body := "Consolidation: " + f.Reason + "."
		if f.KeepSlug != "" {
			body += "\nSurvivor kept: " + f.KeepSlug + "."
		}
		p := Proposal{
			Kind:        KindMemory,
			Op:          ProposalOpDelete,
			TargetSlug:  f.DropSlug,
			Title:       f.DropName,
			Description: "Consolidate (" + f.Kind + "): " + f.DropName,
			Body:        body,
			MemoryType:  string(f.DropType),
			Confidence:  0.9,
			Source:      ProposalSourceMemoryPipeline,
		}
		stored, deduped, err := e.Store.Add(p)
		if err != nil {
			return res, fmt.Errorf("review: store consolidation proposal: %w", err)
		}
		counts[memory.OpDelete]++
		if deduped {
			res.Deduped++
			continue
		}
		res.Proposals = append(res.Proposals, stored)
	}
	if err := e.appendPipelineLog("memory-consolidate", "", counts, res); err != nil {
		return res, err
	}
	return res, nil
}

// appendPipelineLog appends the audit line for one pipeline run:
// resolution counts and refusal categories, never content. A
// failed append is surfaced — the log must not silently have holes.
func (e *Engine) appendPipelineLog(event, sessionID string, counts map[memory.ResolutionOp]int, res PipelineResult) error {
	var cats []string
	for _, r := range res.Refused {
		cats = append(cats, r.Category)
	}
	detail := ""
	if len(cats) > 0 {
		detail = "refused: " + strings.Join(cats, ",")
	}
	if err := e.Store.AppendLog(LogEntry{
		Time: e.now(), Event: event, SessionID: sessionID,
		Proposals: len(res.Proposals), Deduped: res.Deduped,
		Added: counts[memory.OpAdd], Updated: counts[memory.OpUpdate],
		Deleted: counts[memory.OpDelete], Noop: counts[memory.OpNoop],
		Refused: len(res.Refused), Detail: detail,
	}); err != nil {
		return fmt.Errorf("review: append pipeline audit log: %w", err)
	}
	return nil
}
