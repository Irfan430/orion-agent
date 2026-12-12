package review

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/irfan/orion/internal/memory"
)

// The memory write pipeline (M-I1) on the owner gate.
//
// Candidates (memory.Candidate, from any Extractor) are filtered
// (never-store, then the derivable-content gate), resolved against
// the existing typed memories (ADD/UPDATE/DELETE/NOOP), validated,
// and stored as PENDING proposals the owner can read in full:
// operation, target, source, and the current content an
// update/delete would replace or remove (redacted when it matches
// the never-store list — a secret is never copied into a proposal,
// and a secret-bearing memory stays deletable). Nothing here
// writes, rewrites or deletes a memory: that happens only when
// the owner applies a proposal (Engine.Apply), which re-checks
// that the target is still the version the proposal showed.
// NOOP duplicates and refused candidates never become proposals;
// every run appends one audit line with honest counts (newly
// stored proposals only; deduped counted separately; refusals by
// category only, never content) — including runs that fail
// partway, so the log has no silent holes.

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

// normField normalises a field for derivation comparison:
// case-folded, whitespace-collapsed.
func normField(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// exactDerivedPair reports whether fields a (index i) and
// b (index j) stand in an ACTUAL pipeline derivation
// relation (fix round 25, P1-1AP): equal copies
// (description = body = statement), title =
// DeriveTitle(statement), description = the 300-rune
// truncation of body, or the delete template embedding
// the description's statement. Mere containment is NOT
// derivation: an authored title contained in the
// statement ("sunshine" in "sunshine is my favourite
// word and my password is") keeps the splice check, so
// a secret split across fields cannot mimic derivation.
// Splicing a genuinely derived pair manufactures
// adjacency that was never authored ("my badge is
// shiny" + itself -> badge value "shinymy"), so join
// checks skip it; individual-field checks are
// unaffected.
func exactDerivedPair(i, j int, a, b string) bool {
	na, nb := normField(a), normField(b)
	if na == "" || nb == "" {
		return false
	}
	if na == nb {
		return true
	}
	// Title (field 0) derived from the other field.
	if i == 0 && na == normField(memory.DeriveTitle(b)) {
		return true
	}
	if j == 0 && nb == normField(memory.DeriveTitle(a)) {
		return true
	}
	// Description (1) / body (2): 300-rune truncation
	// or the delete template.
	if (i == 1 && j == 2) || (i == 2 && j == 1) {
		desc, body := a, b
		if i == 2 {
			desc, body = b, a
		}
		if len([]rune(desc)) >= 300 &&
			strings.HasPrefix(body, desc) {
			return true
		}
		if stmt, ok := strings.CutPrefix(desc, "Forget: "); ok &&
			strings.Contains(body, "Removal statement: "+stmt) {
			return true
		}
	}
	return false
}

// derivedTitle reports whether a candidate title is the
// pipeline derivation of the statement (empty, the
// statement itself, or DeriveTitle(statement)) — not
// merely contained in it (fix round 25, P1-1AP).
func derivedTitle(title, stmt string) bool {
	if strings.TrimSpace(title) == "" {
		return true
	}
	return normField(title) == normField(stmt) ||
		normField(title) == normField(memory.DeriveTitle(stmt))
}

// bareValuePhrase reports whether a field is a bare value
// phrase: 1-4 value-like tokens with no grammar, meta,
// descriptive/status or label word among them
// ("sunshine", "blue tiger"). Provenance identifiers
// ("sess-1", "user-stated"), authored meta titles
// ("Badge note") and descriptive complements ("shiny")
// are not bare values.
func bareValuePhrase(s string) bool {
	if strings.ContainsAny(s, ":=") {
		return false // label:value shape, not a bare value
	}
	fields := strings.Fields(s)
	if len(fields) < 1 || len(fields) > 4 {
		return false
	}
	content := 0
	for _, f := range fields {
		tok := strings.ToLower(strings.Trim(f, ".,;:!?\"'()[]{}"))
		if tok == "" {
			return false
		}
		for _, part := range strings.FieldsFunc(tok, func(r rune) bool {
			return r == '-' || r == '_'
		}) {
			if part == "" || strings.ContainsAny(part, "0123456789") {
				return false
			}
			// A single descriptive/status word is
			// no bare value ("shiny", "pending");
			// inside a multi-token phrase a
			// descriptive word is part of the
			// value ("blue tiger").
			if memory.DescriptiveComplementWord(part) {
				if len(fields) == 1 {
					return false
				}
			} else {
				content++
			}
			if strings.HasSuffix(part, "id") && len(part) <= 10 {
				return false // identifier label token
			}
			switch part {
			case "the", "a", "an", "is", "are", "was", "were",
				"be", "been", "my", "your", "his", "her",
				"their", "our", "i", "you", "we", "he",
				"she", "they", "it", "this", "that",
				"and", "or", "of", "to", "in", "on", "for",
				"with", "at", "by", "from", "as", "not",
				"note", "notes", "memory", "reminder",
				"fact", "preference", "preferences",
				"user", "stated", "session", "source",
				"heuristic", "model", "background",
				"review", "pipeline", "extractor",
				"manual", "imported", "system",
				"password", "passcode", "passphrase",
				"pin", "code", "secret", "token", "key",
				"otp", "cvv", "credential", "hint",
				"badge", "fob", "dongle", "login",
				"username", "account", "wifi", "gate",
				"door", "lock", "phone", "alarm", "bell",
				"farewell", "parting", "goodbye",
				"word", "words", "line", "name", "id",
				"number", "serial", "yes", "no":
				return false
			}
			for _, r := range part {
				if r < 'a' || r > 'z' {
					return false
				}
			}
		}
	}
	return content > 0
}

// labelValueSplit reports whether label field a and bare
// value field b state a credential split across fields
// (fix round 25, P1-1AP): splicing them, or substituting
// the bare value for a descriptive/status complement in
// the label field ("my password hint is shiny" +
// "sunshine" -> "my password hint is sunshine"),
// refuses on the core scan. A descriptive/hint field
// therefore never exempts a bare value in another
// field, whatever the containment; an ordinary field
// beside a bare title ("sunshine is my favourite word"
// + "sunshine") substitutes to no credential and
// allows.
// credentialLabelField reports whether a field names a
// credential in label position awaiting its value (fix
// round 25, P1-1AP): trailing label fragment ("…and my
// password is", "…my password"), label + hint, label +
// colon, or determiner/possessive + label + connector
// ("my password hint is shiny", "the pin is shiny").
// A predicate mention ("credentials are checked at the
// gate") is ordinary prose, not a label fragment. The
// core scan allows the hint value itself ("my password
// hint is sunshine" states the hint), so beside a bare
// value in another field this is the split secret.
func credentialLabelField(a string) bool {
	fields := strings.Fields(strings.ToLower(a))
	trim := func(f string) string {
		return strings.Trim(f, ".,;:!?\"'()[]{}")
	}
	isLabel := func(w string) bool {
		switch w {
		case "password", "passcode", "passphrase", "pin",
			"code", "secret", "token", "key", "otp",
			"cvv", "credential", "hint",
			// Fix round 26 (P1-1AR): pwd/passwd/
			// combination/combo label kin.
			"pwd", "passwd", "combination", "combo":
			return true
		}
		return false
	}
	for k, f := range fields {
		if !isLabel(trim(f)) {
			continue
		}
		// Label + colon ("pin: shiny").
		if strings.HasSuffix(f, ":") ||
			strings.HasSuffix(f, "=") {
			return true
		}
		// Label + hint ("password hint …").
		if k+1 < len(fields) && trim(fields[k+1]) == "hint" {
			return true
		}
		// Trailing label, optionally + connector
		// ("…my password", "…my password is").
		if k == len(fields)-1 {
			return true
		}
		if k == len(fields)-2 {
			switch trim(fields[k+1]) {
			case "is", "are", "was", "were", "be", "equals":
				return true
			}
		}
		// Determiner/possessive + label + connector
		// ("my password is shiny").
		if k > 0 && k+1 < len(fields) {
			switch trim(fields[k-1]) {
			case "my", "the", "your", "his", "her",
				"our", "their", "a", "an":
				switch trim(fields[k+1]) {
				case "is", "are", "was", "were",
					"be", "equals", "hint":
					return true
				}
			}
		}
	}
	return false
}

func labelValueSplit(a, b string) bool {
	if !bareValuePhrase(b) {
		return false
	}
	if credentialLabelField(a) {
		return true
	}
	// Descriptive-complement substitution, only in
	// complement position (after is/are/:/equals):
	// "my badge is shiny" + "sunshine" substitutes to
	// the credential shape; replacing an ordinary
	// descriptive word elsewhere ("Irfan lives in
	// Kaki Bukit" + title "Home") manufactures one.
	fields := strings.Fields(a)
	// Only a determiner/possessive-led label phrase
	// ("my badge is shiny", "the farewell is tearful")
	// or a short label fragment ("serial number:
	// checked") has a complement slot a bare value can
	// split into; a bare predicate mention
	// ("credentials are checked at the gate") or long
	// preview prose does not.
	if len(fields) > 6 {
		switch strings.ToLower(strings.Trim(fields[0], ".,;:!?\"'()[]{}")) {
		case "my", "the", "your", "his", "her", "our",
			"their", "a", "an":
		default:
			return false
		}
	}
	for k, f := range fields {
		if k == 0 {
			continue
		}
		tok := strings.Trim(f, ".,;:!?\"'()[]{}")
		if !memory.DescriptiveComplementWord(tok) {
			continue
		}
		prev := strings.ToLower(fields[k-1])
		switch strings.Trim(prev, ".,;!?\"'()[]{}") {
		case "is", "are", "was", "were", "be", "equals":
		default:
			// Colon complement only in a short
			// label fragment ("serial number:
			// checked", "did: pending"); a colon
			// inside long preview prose ("type:
			// user") is not a complement slot.
			if len(fields) > 6 ||
				(!strings.HasSuffix(prev, ":") &&
					!strings.HasSuffix(prev, "=")) {
				continue
			}
		}
		sub := append([]string{}, fields...)
		sub[k] = b
		if _, refused := memory.NeverStoreCategory(
			strings.Join(sub, " ")); refused {
			return true
		}
	}
	return false
}

// innocentMetadataField reports whether a field is
// clearly innocent metadata that cannot carry a split
// secret value (fix round 26, P1-1AR): a known enum
// (kind/op/memory-type/save-kind/source), a provenance
// identifier with a known prefix (sess-1, user-stated,
// memory-pipeline), redaction/template prose the
// pipeline itself generates, or a meta-only phrase
// ("a note", "Badge note"). Anything else beside a
// credential label could carry the value, whatever
// its shape — digits, hyphens, long token runs,
// meta-word padding, *-id suffixes, colon shapes and
// descriptive words included.
func innocentMetadataField(b string) bool {
	t := strings.TrimSpace(b)
	if t == "" {
		return true
	}
	switch strings.ToLower(t) {
	case "memory", "feedback", "skill",
		"user", "project", "reference",
		"add", "update", "delete",
		"correction", "confirmation",
		"memory-pipeline", "mistake-ledger",
		"user-stated", "heuristic", "model",
		"background-review", "manual", "imported",
		"pending", "applied", "rejected",
		"[redacted memory name]",
		"[redacted description]":
		return true
	}
	lower := strings.ToLower(t)
	for _, prefix := range []string{
		"sess-", "session-", "sess_", "session_",
		"user-", "model-", "heuristic-",
		"manual-", "imported-", "system-",
		"background-", "review-", "pipeline-",
		"extractor-", "memory-", "mistake-",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	// Pipeline template prose (delete/consolidation
	// bodies and previews, redacted previews).
	for _, prefix := range []string{
		"forget this memory",
		"consolidation:",
		"dropped memory:",
		"survivor kept:",
		"[redacted",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	if strings.Contains(lower, "[redacted") {
		return true
	}
	// Meta-only phrase: every token is a meta,
	// function or descriptive word, with no digit
	// or colon shape that could carry a value.
	if strings.ContainsAny(t, "0123456789:=") {
		return false
	}
	for _, f := range strings.Fields(lower) {
		tok := strings.Trim(f, ".,;:!?\"'()[]{}")
		switch tok {
		case "a", "an", "the", "note", "notes",
			"memory", "reminder", "fact", "facts",
			"preference", "preferences", "badge",
			"morning", "tea", "home", "user",
			"stated", "session", "source":
			continue
		}
		return false
	}
	return true
}

// crossFieldSplit reports whether any ordered pair of
// fields splits a credential label and a value across
// fields (fix round 25, P1-1AP; generalised fix round
// 26, P1-1AR). Beside a credential-label/hint
// fragment, ANY other field that is not exactly
// derived from it and not clearly innocent metadata
// refuses: the value is recognised by the label it
// sits beside, not by a narrow token shape. The
// descriptive-complement substitution check still
// covers non-credential labels ("my badge is shiny"
// + "sunshine").
func crossFieldSplit(fields []string, extra ...string) bool {
	all := append(append([]string{}, fields...), extra...)
	for i, a := range all {
		if strings.TrimSpace(a) == "" {
			continue
		}
		if credentialLabelField(a) {
			for j, b := range all {
				if i == j || strings.TrimSpace(b) == "" {
					continue
				}
				if exactDerivedPair(i, j, a, b) ||
					innocentMetadataField(b) {
					continue
				}
				return true
			}
		}
		// Descriptive-complement substitution
		// only among the content fields: an enum
		// extra ("add") substituted into "my
		// badge is shiny" manufactures a value.
		if i < len(fields) {
			for j, b := range fields {
				if i == j || strings.TrimSpace(b) == "" {
					continue
				}
				if labelValueSplit(a, b) {
					return true
				}
			}
		}
	}
	return false
}

// sanitizeSessionID keeps a plain identifier session id and drops
// anything else (secret-shaped, padded, over-long) to "": dropped
// provenance is honest, a retained secret is not.
func sanitizeSessionID(id string) string {
	if id == "" || !safeIdentifierRe.MatchString(id) {
		return ""
	}
	if _, refused := memory.NeverStoreCategory(id); refused {
		return ""
	}
	return id
}

func sanitizeCandidateSource(s string) string {
	if s == "" || !safeCandidateSourceRe.MatchString(s) {
		return ""
	}
	if _, refused := memory.NeverStoreCategory(s); refused {
		return ""
	}
	return s
}

// safeTitle renders an existing memory's name as a proposal title:
// one line, at most 120 runes, redacted when the name itself is
// secret-shaped. The target slug, not the title, addresses the
// memory, so truncation/redaction loses no addressing.
func safeTitle(name string) string {
	title := strings.Join(strings.Fields(name), " ")
	if _, refused := memory.NeverStoreCategory(title); refused {
		return "[redacted memory name]"
	}
	if r := []rune(title); len(r) > 120 {
		title = strings.TrimSpace(string(r[:120]))
	}
	if title == "" {
		return "Memory"
	}
	return title
}

// safeDescription renders one-line description text within the
// 300-rune cap, redacted when secret-shaped.
func safeDescription(prefix, text string) string {
	desc := strings.Join(strings.Fields(text), " ")
	if _, refused := memory.NeverStoreCategory(desc); refused {
		desc = "[redacted description]"
	}
	desc = prefix + desc
	if r := []rune(desc); len(r) > 300 {
		desc = string(r[:300])
	}
	return desc
}

// validateForStore is the store-time gate: a proposal that could
// never be applied is refused here and counted, never stored
// pending forever (fix round 1, P2-2).
func (e *Engine) validateForStore(p Proposal) error {
	validRefs := make(map[int]bool, len(p.TurnRefs))
	for _, ref := range p.TurnRefs {
		validRefs[ref] = true
	}
	return validateProposal(p, validRefs, nil, e.knownToolSet())
}

// ProposeCandidates runs one candidate batch through the pipeline
// and stores the resulting ADD/UPDATE/DELETE proposals as pending.
// sessionID is provenance for the proposals and the audit line
// (sanitised; an unsafe id is dropped, never retained).
func (e *Engine) ProposeCandidates(cands []memory.Candidate, sessionID string) (PipelineResult, error) {
	if e.Store == nil || e.Typed == nil {
		return PipelineResult{}, fmt.Errorf("review: memory pipeline needs a proposal store and a typed-memory store")
	}
	sessionID = sanitizeSessionID(sessionID)
	var res PipelineResult
	counts := map[memory.ResolutionOp]int{}
	// Every exit path appends the audit line, failures included.
	finish := func(err error) (PipelineResult, error) {
		if logErr := e.appendPipelineLog("memory-pipeline", sessionID, counts, res, err); logErr != nil {
			err = errors.Join(err, logErr)
		}
		return res, err
	}
	existing, err := e.Typed.List()
	if err != nil {
		return finish(fmt.Errorf("review: list memories for resolution: %w", err))
	}
	bySlug := map[string]memory.TypedMemory{}
	for _, m := range existing {
		bySlug[memory.Slugify(m.Name)] = m
	}

	var accepted []memory.Candidate
	var acceptedIdx []int
	for i, c := range cands {
		stmt := strings.TrimSpace(c.Statement)
		if stmt == "" || c.Confidence < 0 || c.Confidence > 1 ||
			(c.Type != "" && !memory.ValidMemoryType(c.Type)) || c.Type == memory.TypeFeedback {
			res.Refused = append(res.Refused, Refusal{Index: i, Category: "invalid"})
			continue
		}
		// Never-store first, over statement and title alike (and
		// concatenated, against split secrets): a secret in either
		// is refused before any proposal exists. A title derived
		// from the statement (its first words, or the statement
		// repeated) is checked clause-separated only — splicing
		// the derivation back onto its source manufactures a
		// value never authored ("my badge is shiny" title +
		// statement -> badge value "shinymy", fix round 24 P2);
		// the statement and title are still each checked
		// individually, and an authored (non-derived)
		// title keeps the splice check. Derivation is
		// exact (fix round 25, P1-1AP), not containment.
		if crossFieldSplit([]string{c.Title, stmt}) {
			// Bare value title beside a label
			// fragment statement (fix round 25,
			// P1-1AP): containment/descriptive
			// ending never exempts the split.
			res.Refused = append(res.Refused, Refusal{Index: i, Category: "credential"})
			continue
		}
		if derivedTitle(c.Title, stmt) {
			// Derived title: validate as authored —
			// statement and title individually.
			if category, refused := memory.NeverStoreCategory(stmt); refused {
				res.Refused = append(res.Refused, Refusal{Index: i, Category: category})
				continue
			}
			if category, refused := memory.NeverStoreCategory(c.Title); refused {
				res.Refused = append(res.Refused, Refusal{Index: i, Category: category})
				continue
			}
		} else {
			if category, refused := memory.NeverStoreCategory(stmt + "\n" + c.Title); refused {
				res.Refused = append(res.Refused, Refusal{Index: i, Category: category})
				continue
			}
			if category, refused := memory.NeverStoreCategory(c.Title + stmt); refused {
				res.Refused = append(res.Refused, Refusal{Index: i, Category: category})
				continue
			}
		}
		// Derivable-content gate (memory.Gate): repo-derivable
		// notes are not memories, whoever proposed them.
		if !memory.Gate(stmt).Save {
			res.Refused = append(res.Refused, Refusal{Index: i, Category: "derivable"})
			continue
		}
		c.Statement = stmt
		c.Title = strings.Join(strings.Fields(c.Title), " ")
		c.Source = sanitizeCandidateSource(c.Source)
		if c.TurnRef <= 0 || c.TurnRef > maxTurnRef {
			c.TurnRef = 0 // unusable provenance claim: dropped, not stored
		}
		accepted = append(accepted, c)
		acceptedIdx = append(acceptedIdx, i)
	}

	res.Resolutions = memory.ResolveBatch(accepted, existing)
	for i, r := range res.Resolutions {
		if r.Op == memory.OpNoop {
			counts[r.Op]++
			continue // already stored: nothing to approve
		}
		// A memory update must never rewrite guidance: feedback
		// changes go through feedback proposals. Refused here (and
		// counted as refused, not as an update) so the owner is
		// never asked to approve what apply rejects. There is no
		// valid proposal shape for it — a candidate statement is
		// not rule/why/how — so the refusal category in the audit
		// log is the record.
		if r.Op == memory.OpUpdate {
			if target, ok := bySlug[r.TargetSlug]; ok && target.Type == memory.TypeFeedback {
				res.Refused = append(res.Refused, Refusal{Index: acceptedIdx[i], Category: "feedback-target"})
				continue
			}
		}
		p := proposalForResolution(r, sessionID, bySlug)
		if err := e.validateForStore(p); err != nil {
			res.Refused = append(res.Refused, Refusal{Index: acceptedIdx[i], Category: "invalid"})
			continue
		}
		stored, deduped, err := e.Store.Add(p)
		if err != nil {
			return finish(fmt.Errorf("review: store pipeline proposal: %w", err))
		}
		if deduped {
			res.Deduped++
			continue
		}
		counts[r.Op]++ // honest counts: newly stored only
		res.Proposals = append(res.Proposals, stored)
	}
	return finish(nil)
}

// proposalForResolution renders one resolution as a pending
// proposal the owner can read: what changes, which memory, why,
// and the current content being replaced/removed (redacted when
// secret-bearing). Update/delete carry the TARGET's type and a
// hash of its current content for the apply-time version check.
func proposalForResolution(r memory.Resolution, sessionID string, bySlug map[string]memory.TypedMemory) Proposal {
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
		Kind:            KindMemory,
		MemoryType:      string(typ),
		SessionID:       sessionID,
		Confidence:      conf,
		Source:          ProposalSourceMemoryPipeline,
		CandidateSource: c.Source,
	}
	if c.TurnRef > 0 {
		p.TurnRefs = []int{c.TurnRef}
	}
	switch r.Op {
	case memory.OpUpdate, memory.OpDelete:
		target := bySlug[r.TargetSlug]
		p.TargetSlug = r.TargetSlug
		p.TargetHash = TargetHash(target)
		p.Title = safeTitle(target.Name)
		p.MemoryType = string(target.Type)
		p.Preview = memory.RedactedPreview(target)
		if r.Op == memory.OpUpdate {
			p.Op = ProposalOpUpdate
			p.Description = safeDescription("", c.Statement)
			p.Body = c.Statement
		} else {
			p.Op = ProposalOpDelete
			p.Description = safeDescription("Forget: ", c.Statement)
			p.Body = "Forget this memory (removal statement).\n\nRemoval statement: " + c.Statement +
				"\n\n(Resolution: " + r.Reason + ".)"
			if len([]rune(p.Body)) > 4000 {
				p.Body = string([]rune(p.Body)[:4000])
			}
		}
	default: // add
		p.Op = ProposalOpAdd
		title := strings.TrimSpace(c.Title)
		if title == "" {
			title = memory.DeriveTitle(c.Statement)
		}
		p.Title = safeTitle(title)
		p.Description = safeDescription("", c.Statement)
		p.Body = c.Statement
	}
	return p
}

// ForgetPreview resolves a forget query to the memories it would
// touch, for the owner to see before anything is proposed. An
// exact slug/name resolves to one (or all slug-colliding copies);
// a query matching several returns them all for disambiguation.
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
// listing the candidate slugs — forget never guesses, the query
// itself is never echoed (it may be secret-shaped), and the
// deletion still waits for the owner's Apply. The proposal never
// copies the memory's content: the preview is redacted when the
// content matches the never-store list, so a secret-bearing
// memory is deletable without duplicating the secret.
func (e *Engine) ProposeForget(query string) (Proposal, error) {
	if e.Store == nil {
		return Proposal{}, fmt.Errorf("review: forget needs a proposal store")
	}
	var res PipelineResult
	counts := map[memory.ResolutionOp]int{}
	finish := func(p Proposal, err error) (Proposal, error) {
		if logErr := e.appendPipelineLog("memory-forget", "", counts, res, err); logErr != nil {
			err = errors.Join(err, logErr)
		}
		return p, err
	}
	targets, err := e.ForgetPreview(query)
	if err != nil {
		res.Refused = append(res.Refused, Refusal{Category: "invalid"})
		return finish(Proposal{}, err)
	}
	switch len(targets) {
	case 0:
		res.Refused = append(res.Refused, Refusal{Category: "no-match"})
		return finish(Proposal{}, fmt.Errorf("review: forget query matches no memory"))
	case 1:
	default:
		names := make([]string, len(targets))
		for i, m := range targets {
			names[i] = memory.SafeSlugLabel(m.Name, memory.Slugify(m.Name))
		}
		res.Refused = append(res.Refused, Refusal{Category: "ambiguous"})
		return finish(Proposal{}, fmt.Errorf("review: forget query is ambiguous (%s); name one by slug", strings.Join(names, ", ")))
	}
	m := targets[0]
	p := Proposal{
		Kind:        KindMemory,
		Op:          ProposalOpDelete,
		TargetSlug:  memory.Slugify(m.Name),
		TargetHash:  TargetHash(m),
		Title:       safeTitle(m.Name),
		Description: safeDescription("Forget: ", m.Description),
		Body:        "Forget this memory (owner request). Applying deletes it permanently; the current content is shown in the preview, redacted if it matches the never-store list.",
		Preview:     memory.RedactedPreview(m),
		MemoryType:  string(m.Type),
		Confidence:  1,
		Source:      ProposalSourceMemoryPipeline,
	}
	if err := e.validateForStore(p); err != nil {
		res.Refused = append(res.Refused, Refusal{Category: "invalid"})
		return finish(Proposal{}, fmt.Errorf("review: forget proposal for %q is not applyable: %w", memory.SafeSlugLabel(m.Name, p.TargetSlug), err))
	}
	stored, deduped, err := e.Store.Add(p)
	if err != nil {
		return finish(Proposal{}, fmt.Errorf("review: store forget proposal: %w", err))
	}
	if deduped {
		res.Deduped = 1
	} else {
		counts[memory.OpDelete] = 1
		res.Proposals = []Proposal{stored}
	}
	return finish(stored, nil)
}

// ProposeConsolidation runs the deterministic consolidation plan
// (exact/near duplicates, stale) and stores each drop as a pending
// DELETE proposal showing both the dropped and the surviving
// content (redacted when secret-bearing), with hashes so apply
// refuses if either side changed or the survivor vanished.
// Scheduling is the caller's (memory.ConsolidationDue); applying
// is the owner's. Re-running while a drop is pending/rejected
// dedupes instead of re-proposing.
func (e *Engine) ProposeConsolidation(now time.Time, staleAfter time.Duration) (PipelineResult, error) {
	if e.Store == nil || e.Typed == nil {
		return PipelineResult{}, fmt.Errorf("review: consolidation needs a proposal store and a typed-memory store")
	}
	var res PipelineResult
	counts := map[memory.ResolutionOp]int{}
	finish := func(err error) (PipelineResult, error) {
		if logErr := e.appendPipelineLog("memory-consolidate", "", counts, res, err); logErr != nil {
			err = errors.Join(err, logErr)
		}
		return res, err
	}
	existing, err := e.Typed.List()
	if err != nil {
		return finish(fmt.Errorf("review: list memories for consolidation: %w", err))
	}
	bySlug := map[string]memory.TypedMemory{}
	for _, m := range existing {
		bySlug[memory.Slugify(m.Name)] = m
	}
	for idx, f := range memory.ConsolidationPlan(existing, now, staleAfter) {
		drop := bySlug[f.DropSlug]
		body := "Consolidation: " + f.Reason + "."
		preview := "Dropped memory:\n" + memory.RedactedPreview(drop)
		p := Proposal{
			Kind:        KindMemory,
			Op:          ProposalOpDelete,
			TargetSlug:  f.DropSlug,
			TargetHash:  TargetHash(drop),
			Title:       safeTitle(f.DropName),
			Description: safeDescription("Consolidate ("+f.Kind+"): ", f.DropName),
			MemoryType:  string(f.DropType),
			Confidence:  0.9,
			Source:      ProposalSourceMemoryPipeline,
		}
		if f.KeepSlug != "" {
			keep := bySlug[f.KeepSlug]
			p.KeepSlug = f.KeepSlug
			p.KeepHash = TargetHash(keep)
			body += "\nSurvivor kept: " + memory.SafeSlugLabel(keep.Name, f.KeepSlug) + "."
			preview += "\n\nSurvivor kept:\n" + memory.RedactedPreview(keep)
		}
		p.Body = body
		if r := []rune(preview); len(r) > 4000 {
			preview = string(r[:4000])
		}
		p.Preview = preview
		if err := e.validateForStore(p); err != nil {
			res.Refused = append(res.Refused, Refusal{Index: idx, Category: "invalid"})
			continue
		}
		stored, deduped, err := e.Store.Add(p)
		if err != nil {
			return finish(fmt.Errorf("review: store consolidation proposal: %w", err))
		}
		if deduped {
			res.Deduped++
			continue
		}
		counts[memory.OpDelete]++
		res.Proposals = append(res.Proposals, stored)
	}
	return finish(nil)
}

// appendPipelineLog appends the audit line for one pipeline run:
// honest resolution counts (newly stored proposals; deduped and
// refused separate, so they sum to the batch), refusal categories
// and any run error — never content. A failed append is surfaced
// — the log must not silently have holes.
func (e *Engine) appendPipelineLog(event, sessionID string, counts map[memory.ResolutionOp]int, res PipelineResult, runErr error) error {
	var cats []string
	for _, r := range res.Refused {
		cats = append(cats, r.Category)
	}
	var detailParts []string
	if len(cats) > 0 {
		detailParts = append(detailParts, "refused: "+strings.Join(cats, ","))
	}
	if runErr != nil {
		detailParts = append(detailParts, "error: "+runErr.Error())
	}
	if err := e.Store.AppendLog(LogEntry{
		Time: e.now(), Event: event, SessionID: sessionID,
		Proposals: len(res.Proposals), Deduped: res.Deduped,
		Added: counts[memory.OpAdd], Updated: counts[memory.OpUpdate],
		Deleted: counts[memory.OpDelete], Noop: counts[memory.OpNoop],
		Refused: len(res.Refused), Detail: strings.Join(detailParts, "; "),
	}); err != nil {
		return fmt.Errorf("review: append pipeline audit log: %w", err)
	}
	return nil
}
