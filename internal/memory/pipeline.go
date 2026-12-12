// Package memory — the memory write pipeline (M-I1).
//
// Learning is owner-signed: this pipeline only ever produces
// CANDIDATES and RESOLUTIONS (ADD / UPDATE / DELETE / NOOP against
// the existing typed memories). Turning a resolution into a stored
// proposal, and a proposal into a memory, is the review package's
// owner gate (internal/review) — nothing here writes a memory.
//
// Stages, mirroring the persistent-memory write pipeline:
//  1. Extract candidates (Extractor seam; HeuristicExtractor is the
//     deterministic, provider-free implementation).
//  2. Never-store filter (NeverStoreCategory): secrets, credentials
//     and government/financial identifiers are refused outright,
//     before any proposal exists, and only the category is ever
//     reported — never the matched content.
//  3. Resolve each candidate against existing memories
//     (ResolveCandidate / ResolveBatch): a duplicate fact is NOOP,
//     a changed fact UPDATEs the memory it changes, a removal
//     DELETEs it, a new fact ADDs. Resolution is deterministic
//     token similarity, not a model judgement, so the duplicate
//     behaviour is testable exactly.
//  4. Consolidation/prune planning (ConsolidationPlan) and the
//     footprint report (TypedStore.Footprint) are likewise pure
//     reads: they propose, the owner disposes.
package memory

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/security"
)

// Candidate is one extracted fact offered to the pipeline. It is
// not a memory: it becomes one only as a proposal the owner
// applies (internal/review).
type Candidate struct {
	// Title names the memory this fact belongs to; empty means
	// derive one from the statement. A title whose slug matches an
	// existing memory addresses that memory's fact slot.
	Title string
	// Statement is the fact, one sentence, in the owner's words
	// where possible. The pipeline never rewords it.
	Statement string
	// Type is the typed-memory type (user/project/reference).
	// Feedback is refused by the pipeline: guidance goes through
	// the feedback proposal kind and its constructor.
	Type MemoryType
	// Confidence in (0,1]: explicit owner statement high, inferred
	// lower. 0 means unset (the pipeline defaults it).
	Confidence float64
	// Source says where the candidate came from ("user-stated",
	// "heuristic", a provider name, ...). Recorded for audit.
	Source string
	// TurnRef cites the transcript turn the fact came from, when
	// known (provenance for the proposal).
	TurnRef int
}

// SourceTurn is one transcript message offered to an Extractor.
type SourceTurn struct {
	Ref     int
	Role    string
	Content string
}

// Extractor turns transcript turns into memory candidates. It is
// the provider-agnostic seam: HeuristicExtractor is deterministic
// and needs no model; a provider-backed extractor (the review
// engine's model call is the existing one) can implement the same
// interface. Extractors must only extract from USER turns — only
// the owner creates standing memory.
type Extractor interface {
	Extract(turns []SourceTurn) []Candidate
}

// heuristicRule is one durable-content marker: a sentence matching
// it is a candidate of the given type at the given confidence.
type heuristicRule struct {
	re         *regexp.Regexp
	typ        MemoryType
	confidence float64
}

var heuristicRules = []heuristicRule{
	{regexp.MustCompile(`(?i)\b(remember|don'?t forget|do not forget|keep in mind)\b|মনে র(া|ে)খ`), TypeUser, 0.95},
	{regexp.MustCompile(`(?i)\b(no longer|not anymore|forget)\b|আর না|ভুলে যাও`), TypeUser, 0.9},
	{regexp.MustCompile(`(?i)\b(my name is|i live in|i work as|i am from)\b|আমার নাম`), TypeUser, 0.9},
	{regexp.MustCompile(`(?i)\b(decided|decision|we will use|let'?s use|going with)\b|সিদ্ধান্ত`), TypeProject, 0.8},
	{regexp.MustCompile(`(?i)\b(i prefer|my preference|i like|i don'?t like|i hate|always|never|from now on)\b|পছন্দ|সবসময়`), TypeUser, 0.8},
}

// rememberPrefixRe strips the "remember that ..." framing so the
// statement is the fact, not the request to store it.
var rememberPrefixRe = regexp.MustCompile(`(?i)^(please\s+)?(remember|don'?t forget|do not forget|keep in mind)(\s+that)?\s*[:,-]?\s*`)

// HeuristicExtractor is the deterministic Extractor: user-turn
// sentences carrying a durable-content marker (remember / prefer /
// decided / identity / removal, English or Bengali) become
// candidates verbatim. No model call, same input → same output.
type HeuristicExtractor struct{}

// Extract implements Extractor.
func (HeuristicExtractor) Extract(turns []SourceTurn) []Candidate {
	var out []Candidate
	seen := map[string]bool{}
	for _, turn := range turns {
		if turn.Role != "user" {
			continue // only the owner creates standing memory
		}
		for _, sentence := range splitSentences(turn.Content) {
			stmt := strings.TrimSpace(sentence)
			if len(strings.Fields(stmt)) < 3 || len([]rune(stmt)) > 1000 {
				continue
			}
			for _, rule := range heuristicRules {
				if !rule.re.MatchString(stmt) {
					continue
				}
				clean := strings.TrimSpace(rememberPrefixRe.ReplaceAllString(stmt, ""))
				if len(strings.Fields(clean)) < 3 {
					clean = stmt
				}
				key := strings.ToLower(clean)
				if seen[key] {
					break
				}
				seen[key] = true
				out = append(out, Candidate{
					Title:      DeriveTitle(clean),
					Statement:  clean,
					Type:       rule.typ,
					Confidence: rule.confidence,
					Source:     "heuristic",
					TurnRef:    turn.Ref,
				})
				break
			}
		}
	}
	return out
}

// DeriveTitle names a candidate from its statement: the first six
// words, punctuation trimmed, capped at 80 runes. It is a label
// for the owner to recognise, never a rewording of the fact.
func DeriveTitle(statement string) string {
	words := strings.Fields(statement)
	if len(words) > 6 {
		words = words[:6]
	}
	title := strings.Trim(strings.Join(words, " "), " .,;:!?\"'")
	if r := []rune(title); len(r) > 80 {
		title = strings.TrimSpace(string(r[:80]))
	}
	if title == "" {
		return "Memory"
	}
	return title
}

// --- Never-store filter ---

var (
	// A PEM private-key header alone is enough: the block that
	// follows is key material whether or not the END line came
	// along (the security scanner needs the whole block).
	pemHeaderRe = regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`)
	// Digit runs that could be a card number; Luhn decides.
	cardCandidateRe = regexp.MustCompile(`\b(?:\d[ -]?){12,18}\d\b`)
	// US SSN shape. Other government IDs have no single shape;
	// the credential detectors cover the secret-bearing ones.
	ssnRe = regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}\b`)
)

// NeverStoreCategory reports whether text matches the never-store
// list — authentication secrets, private key material, financial
// credentials, government IDs — and if so, the category only.
// The matched content is never returned, logged or stored: a
// refusal is auditable by category and count, nothing more.
// Detection reuses the security scanner (the same detectors that
// redact tool output) plus card/SSN/PEM-header shapes the scanner
// deliberately leaves alone in prose.
func NeverStoreCategory(text string) (category string, refused bool) {
	if pemHeaderRe.MatchString(text) {
		return "credential", true
	}
	for _, m := range cardCandidateRe.FindAllString(text, -1) {
		digits := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, m)
		if len(digits) >= 13 && len(digits) <= 19 && luhnValid(digits) {
			return "credit-card", true
		}
	}
	if ssnRe.MatchString(text) {
		return "government-id", true
	}
	if findings := security.ScanSecrets(text); len(findings) > 0 {
		return "credential", true
	}
	return "", false
}

// luhnValid is the card-number checksum, so order numbers and
// dates that merely look digit-heavy are not refused as cards.
func luhnValid(digits string) bool {
	sum := 0
	double := false
	for i := len(digits) - 1; i >= 0; i-- {
		d := int(digits[i] - '0')
		if double {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return sum%10 == 0
}

// --- Resolution ---

// ResolutionOp is what a candidate would do to existing memory.
type ResolutionOp string

const (
	OpAdd    ResolutionOp = "add"
	OpUpdate ResolutionOp = "update"
	OpDelete ResolutionOp = "delete"
	OpNoop   ResolutionOp = "noop"
)

// Resolution is one candidate resolved against existing memories.
type Resolution struct {
	Op         ResolutionOp
	Candidate  Candidate
	TargetSlug string // existing memory addressed (update/delete/noop)
	TargetName string
	Reason     string
	Similarity float64 // best token similarity found, 0..1
}

// Similarity thresholds. At or above noopSimilarity the candidate
// says what the memory already says; at or above updateSimilarity
// it is about the same fact with different content. Between them
// sits the changed-value case ("green tea" → "black tea" shares
// most tokens but is not the same fact), which is why negation
// flips and refinements are checked before the NOOP band.
const (
	noopSimilarity   = 0.85
	updateSimilarity = 0.45
	deleteSimilarity = 0.35
)

var removalRe = regexp.MustCompile(`(?i)\b(no longer|not anymore|forget|remove|removed|stopped|quit|delete|deleted)\b|আর না|ভুলে যাও`)
var negationRe = regexp.MustCompile(`(?i)\b(not|no|never|don'?t|doesn'?t|didn'?t|isn'?t|aren'?t|won'?t|can'?t)\b|না|নয়`)

// stopwords are dropped before similarity so shared grammar does
// not make two different facts look alike.
var stopwords = map[string]bool{
	"the": true, "a": true, "an": true, "is": true, "are": true,
	"was": true, "were": true, "to": true, "of": true, "in": true,
	"on": true, "for": true, "and": true, "or": true, "i": true,
	"my": true, "me": true, "it": true, "this": true, "that": true,
	"at": true, "by": true, "with": true, "from": true, "as": true,
	"be": true, "has": true, "have": true, "had": true, "do": true,
	"does": true, "will": true, "would": true, "can": true,
	"could": true, "he": true, "she": true, "they": true, "we": true,
	"you": true, "his": true, "her": true, "their": true, "our": true,
	"your": true,
}

// contentTokens is the normalised token set of a statement:
// lowercase letter/digit runs (Bengali words survive whole),
// stopwords dropped.
func contentTokens(text string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if w != "" && !stopwords[w] {
			out[w] = true
		}
	}
	return out
}

// StatementSimilarity is the Jaccard similarity of two statements'
// content-token sets, 0..1. Deterministic and symmetric.
func StatementSimilarity(a, b string) float64 {
	ta, tb := contentTokens(a), contentTokens(b)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	inter := 0
	for tok := range ta {
		if tb[tok] {
			inter++
		}
	}
	union := len(ta) + len(tb) - inter
	return float64(inter) / float64(union)
}

// tokenSubset reports whether every token of sub is in super.
func tokenSubset(sub, super map[string]bool) bool {
	if len(sub) == 0 {
		return false
	}
	for tok := range sub {
		if !super[tok] {
			return false
		}
	}
	return true
}

// memorySimilarity scores a candidate statement against one memory:
// the best of description, body, and name+description, with exact
// containment treated as identity (a stored body carries provenance
// notes around the fact, which must not dilute a duplicate).
func memorySimilarity(stmt string, m TypedMemory) float64 {
	stmtTokens := contentTokens(stmt)
	best := 0.0
	for _, field := range []string{m.Description, m.Body, m.Name + " " + m.Description} {
		if s := StatementSimilarity(stmt, field); s > best {
			best = s
		}
		if tokenSubset(stmtTokens, contentTokens(field)) {
			return 1
		}
	}
	return best
}

// ResolveCandidate resolves one candidate against the existing
// memories. It never writes; the resolution is a proposal input.
func ResolveCandidate(c Candidate, existing []TypedMemory) Resolution {
	res := Resolution{Candidate: c}
	stmt := strings.TrimSpace(c.Statement)
	if stmt == "" {
		res.Op, res.Reason = OpNoop, "empty statement"
		return res
	}
	// Best-matching existing memory, deterministic on ties
	// (existing order is name-sorted from TypedStore.List).
	bestIdx, bestSim := -1, 0.0
	for i, m := range existing {
		if s := memorySimilarity(stmt, m); s > bestSim {
			bestIdx, bestSim = i, s
		}
	}
	res.Similarity = bestSim
	// A title addressing an existing slug names that fact slot
	// directly, even when the new wording shares few tokens.
	slugIdx := -1
	if strings.TrimSpace(c.Title) != "" {
		slug := Slugify(c.Title)
		for i, m := range existing {
			if Slugify(m.Name) == slug {
				slugIdx = i
				break
			}
		}
	}
	target := func(idx int) {
		res.TargetSlug = Slugify(existing[idx].Name)
		res.TargetName = existing[idx].Name
	}

	if removalRe.MatchString(stmt) {
		if bestIdx >= 0 && bestSim >= deleteSimilarity {
			target(bestIdx)
			res.Op, res.Reason = OpDelete, "removal statement matches existing memory"
		} else if slugIdx >= 0 {
			target(slugIdx)
			res.Op, res.Reason = OpDelete, "removal statement addresses existing memory by title"
		} else {
			res.Op, res.Reason = OpNoop, "removal statement matches no existing memory; nothing to delete"
		}
		return res
	}

	if slugIdx >= 0 {
		target(slugIdx)
		if bestSim >= noopSimilarity && bestIdx == slugIdx {
			res.Op, res.Reason = OpNoop, "same title and same fact already stored"
		} else {
			res.Op, res.Reason = OpUpdate, "same title, changed fact"
		}
		return res
	}
	if bestIdx < 0 || bestSim < updateSimilarity {
		res.Op, res.Reason = OpAdd, "no existing memory covers this fact"
		return res
	}
	target(bestIdx)
	m := existing[bestIdx]
	// A negation flip is a contradiction, never a duplicate, however
	// many tokens the two statements share.
	if negationRe.MatchString(stmt) != negationRe.MatchString(m.Description+" "+m.Body) {
		res.Op, res.Reason = OpUpdate, "contradicts existing memory (negation flip)"
		return res
	}
	// A refinement keeps every stored token and adds detail: that
	// is new information, so UPDATE rather than NOOP.
	descTokens := contentTokens(m.Description)
	stmtTokens := contentTokens(stmt)
	if tokenSubset(descTokens, stmtTokens) && len(stmtTokens) >= len(descTokens)+3 {
		res.Op, res.Reason = OpUpdate, "refines existing memory with new detail"
		return res
	}
	if bestSim >= noopSimilarity {
		res.Op, res.Reason = OpNoop, "fact already stored"
		return res
	}
	res.Op, res.Reason = OpUpdate, "same fact, changed content"
	return res
}

// ResolveBatch resolves candidates sequentially against a working
// set. An ADD joins the set (so a fact repeated inside one batch
// resolves NOOP/UPDATE against its own first copy instead of
// proposing the same memory twice), and updates/deletes of those
// batch-added entries mutate the set. Updates/deletes of
// PRE-EXISTING memories do not: they are only proposals until the
// owner applies them, so a later candidate still resolves against
// what is actually stored (a duplicate of the stored fact stays
// NOOP even when an earlier candidate proposed changing it).
func ResolveBatch(cands []Candidate, existing []TypedMemory) []Resolution {
	working := append([]TypedMemory(nil), existing...)
	batchAdded := make([]bool, len(existing))
	out := make([]Resolution, 0, len(cands))
	for _, c := range cands {
		res := ResolveCandidate(c, working)
		out = append(out, res)
		title := strings.TrimSpace(c.Title)
		if title == "" {
			title = DeriveTitle(c.Statement)
		}
		switch res.Op {
		case OpAdd:
			typ := c.Type
			if !ValidMemoryType(typ) || typ == TypeFeedback {
				typ = TypeUser
			}
			working = append(working, TypedMemory{
				Name: title, Description: c.Statement, Type: typ, Body: c.Statement,
			})
			batchAdded = append(batchAdded, true)
		case OpUpdate:
			for i := range working {
				if batchAdded[i] && Slugify(working[i].Name) == res.TargetSlug {
					working[i].Description = c.Statement
					working[i].Body = c.Statement
				}
			}
		case OpDelete:
			kept := working[:0]
			keptAdded := batchAdded[:0]
			for i, m := range working {
				if batchAdded[i] && Slugify(m.Name) == res.TargetSlug {
					continue
				}
				kept = append(kept, m)
				keptAdded = append(keptAdded, batchAdded[i])
			}
			working, batchAdded = kept, keptAdded
		}
	}
	return out
}

// --- Forget target resolution ---

// FindForgetTargets resolves a forget query to candidate memories:
// an exact slug/name match wins outright; otherwise every memory
// whose name, description or body contains the query (or all its
// content tokens) is returned for the owner to disambiguate. An
// empty query matches nothing — forget never defaults to all.
func FindForgetTargets(existing []TypedMemory, query string) []TypedMemory {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil
	}
	slug := Slugify(q)
	for _, m := range existing {
		if Slugify(m.Name) == slug || strings.EqualFold(m.Name, q) {
			return []TypedMemory{m}
		}
	}
	lower := strings.ToLower(q)
	qTokens := contentTokens(q)
	var out []TypedMemory
	for _, m := range existing {
		hay := strings.ToLower(m.Name + " " + m.Description + " " + m.Body)
		if strings.Contains(hay, lower) || tokenSubset(qTokens, contentTokens(hay)) {
			out = append(out, m)
		}
	}
	return out
}

// --- Consolidation / prune planning ---

// ConsolidationFinding is one proposed prune: drop DropSlug,
// keeping KeepSlug (empty for stale findings, where nothing
// replaces the dropped memory). Findings are proposals only.
type ConsolidationFinding struct {
	Kind       string // exact-duplicate | near-duplicate | stale
	KeepSlug   string
	DropSlug   string
	DropName   string
	DropType   MemoryType
	Reason     string
	Similarity float64
}

// nearDuplicateSimilarity is the consolidation merge band: two
// memories this alike describe one fact twice.
const nearDuplicateSimilarity = 0.85

// ConsolidationPlan finds exact/near duplicates and stale memories
// deterministically. The survivor of a duplicate pair is the most
// recently updated (ties: the name-sorted first, matching
// TypedStore.List order). Stale means drift-flagged (any type), or
// a project memory untouched for longer than staleAfter — durable
// user/feedback/reference facts never age out by time alone. Each
// memory is dropped at most once, and a survivor is never also
// dropped. Nothing is deleted here; the owner approves each drop.
func ConsolidationPlan(existing []TypedMemory, now time.Time, staleAfter time.Duration) []ConsolidationFinding {
	type pair struct {
		keep, drop int
		kind       string
		sim        float64
	}
	var pairs []pair
	for i := 0; i < len(existing); i++ {
		for j := i + 1; j < len(existing); j++ {
			a, b := existing[i], existing[j]
			sim := StatementSimilarity(a.Description, b.Description)
			if s := StatementSimilarity(a.Body, b.Body); s > sim {
				sim = s
			}
			exact := (a.Description != "" && strings.EqualFold(strings.TrimSpace(a.Description), strings.TrimSpace(b.Description))) ||
				(a.Body != "" && strings.EqualFold(strings.TrimSpace(a.Body), strings.TrimSpace(b.Body)))
			if !exact && sim < nearDuplicateSimilarity {
				continue
			}
			keep, drop := i, j
			if b.UpdatedAt.After(a.UpdatedAt) {
				keep, drop = j, i
			}
			kind := "near-duplicate"
			if exact {
				kind = "exact-duplicate"
				sim = 1
			}
			pairs = append(pairs, pair{keep: keep, drop: drop, kind: kind, sim: sim})
		}
	}
	sort.Slice(pairs, func(x, y int) bool {
		if pairs[x].sim != pairs[y].sim {
			return pairs[x].sim > pairs[y].sim
		}
		return Slugify(existing[pairs[x].drop].Name) < Slugify(existing[pairs[y].drop].Name)
	})
	dropped := map[string]bool{}
	kept := map[string]bool{}
	var findings []ConsolidationFinding
	for _, p := range pairs {
		keepSlug := Slugify(existing[p.keep].Name)
		dropSlug := Slugify(existing[p.drop].Name)
		if dropped[dropSlug] || dropped[keepSlug] || kept[dropSlug] {
			continue
		}
		dropped[dropSlug] = true
		kept[keepSlug] = true
		findings = append(findings, ConsolidationFinding{
			Kind: p.kind, KeepSlug: keepSlug, DropSlug: dropSlug,
			DropName: existing[p.drop].Name, DropType: existing[p.drop].Type,
			Reason:     fmt.Sprintf("%s of %q", p.kind, existing[p.keep].Name),
			Similarity: p.sim,
		})
	}
	for _, m := range existing {
		slug := Slugify(m.Name)
		if dropped[slug] || kept[slug] {
			continue
		}
		stale := m.Stale ||
			(m.Type == TypeProject && staleAfter > 0 && !m.UpdatedAt.IsZero() &&
				now.Sub(m.UpdatedAt) > staleAfter)
		if !stale {
			continue
		}
		reason := "drift-flagged stale"
		if !m.Stale {
			reason = fmt.Sprintf("project memory untouched for over %s", staleAfter.Round(24*time.Hour))
		}
		dropped[slug] = true
		findings = append(findings, ConsolidationFinding{
			Kind: "stale", DropSlug: slug, DropName: m.Name,
			DropType: m.Type, Reason: reason,
		})
	}
	sort.Slice(findings, func(i, j int) bool { return findings[i].DropSlug < findings[j].DropSlug })
	return findings
}

// ConsolidationDue is the prune schedule check: due when memories
// exist and the interval since the last consolidation (zero =
// never) has elapsed. Scheduling a run is the caller's job; the
// run itself only ever proposes.
func ConsolidationDue(lastRun, now time.Time, interval time.Duration, memoryCount int) bool {
	if memoryCount == 0 {
		return false
	}
	if lastRun.IsZero() {
		return true
	}
	if interval <= 0 {
		interval = 30 * 24 * time.Hour
	}
	return now.Sub(lastRun) >= interval
}

// --- Footprint ---

// TypeFootprint is one memory type's share of the footprint.
type TypeFootprint struct {
	Count     int
	Bytes     int64
	EstTokens int
}

// Footprint is the memory size/token report: how many memories,
// how many bytes on disk, and roughly how many tokens loading
// them all would cost.
type Footprint struct {
	Count     int
	Stale     int
	Bytes     int64
	EstTokens int
	ByType    map[MemoryType]TypeFootprint
}

// String renders the one-line footprint summary.
func (f Footprint) String() string {
	return fmt.Sprintf("%d memories (%d stale), %d bytes on disk, ~%d tokens if loaded whole",
		f.Count, f.Stale, f.Bytes, f.EstTokens)
}

// Footprint measures the typed memories on disk. A corrupt file is
// an error, matching List: a bad memory file must be noticed.
func (s *TypedStore) Footprint() (Footprint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries, err := s.listEntriesLocked()
	if err != nil {
		return Footprint{}, err
	}
	fp := Footprint{ByType: map[MemoryType]TypeFootprint{}}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(s.memoriesDir, e.Name()))
		if err != nil {
			return Footprint{}, fmt.Errorf("memory: read typed memory %q: %w", e.Name(), err)
		}
		m, err := ParseTypedMemory(data)
		if err != nil {
			return Footprint{}, fmt.Errorf("memory: parse typed memory %q: %w", e.Name(), err)
		}
		tokens := model.CountTokens(string(data))
		fp.Count++
		fp.Bytes += int64(len(data))
		fp.EstTokens += tokens
		if m.Stale {
			fp.Stale++
		}
		tf := fp.ByType[m.Type]
		tf.Count++
		tf.Bytes += int64(len(data))
		tf.EstTokens += tokens
		fp.ByType[m.Type] = tf
	}
	return fp, nil
}
