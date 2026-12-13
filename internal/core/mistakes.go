package core

// Mistake-ledger finding sources (M-D4, P3-3).
//
// Core produces two deterministic findings whose kind/subject/rule
// are known exactly where they occur, and reports them to a wired
// recorder (app adapts review.Ledger; see internal/review
// mistakes.go for the counting/proposal rules):
//
//   - drift: recall's drift verification condemns a typed memory
//     (recall_v2.go). Flag/symbol-only drift recurs turn after
//     turn because the memory is dropped, not marked stale —
//     exactly the repeated pattern the ledger exists to catch.
//     File-evidence drift is recorded too, though the persisted
//     stale marker usually stops it recurring.
//   - extraction-gate: background session extraction produced a
//     summary the what-not-to-save gate dropped whole
//     (extraction.go) — the extractor keeps summarising derivable
//     content instead of durable decisions.
//   - tool-failure (M-I3): a tool RAN and failed
//     (executePreparedToolCall). Subject is the tool name only —
//     arguments and raw error text may carry secrets and are never
//     recorded. Gate/security denials and user cancellation are
//     decisions/interruptions, not failures, and record nothing.
//     The ledger's distinct-source threshold is what makes it
//     "repeated": one failure in one session proposes nothing.
//   - user-correction (M-I3): an interactive user turn carrying an
//     extractable imperative don't/stop/never correction (or
//     Bengali "…করো না") — tightened in fix round 1 so ordinary
//     speech ("I don't know", "never been to", "stop by",
//     questions, translate requests) records nothing.
//     Only the bounded corrected-behaviour phrase is recorded; a
//     bare signal with no extractable rule ("that's wrong")
//     records nothing, and unattended (scheduled) turns are
//     excluded — their prompt is not the user correcting anyone.
//     The app adapter never-store-checks the phrase before it is
//     persisted (see mistakeLedgerAdapter).
//
// Recording is best-effort and never breaks a turn: no recorder
// wired (the default, and whenever background_review is disabled)
// means findings are produced and discarded exactly as before,
// and a recorder error is logged, not returned.
//
// Source identity: the app marks each turn's context with
// WithMistakeSource ("session:<id>"), so occurrences count per
// distinct session/chat. Without a marked context (CLI paths that
// do not set one, tests), the agent falls back to a stable
// per-agent source: repeats within this agent's lifetime count
// once, and a restarted daemon is a new source. Known sharp edge
// (m-d4-review.md P3-4, documented): on unmarked paths each agent
// REBUILD (provider switch, chat-agent rebuild, ephemeral chats
// with no session id) is likewise a new "distinct source", so
// rebuilds alone can cross the threshold there. The app marks
// every turn path it owns with the real session id, so the
// fallback only governs unmarked paths; giving ephemeral chats a
// durable identity is future work.

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/irfan/orion/internal/permissions"
	"github.com/irfan/orion/internal/tools"
)

// mistakeRecorder is the ledger sink core reports findings to. It
// is satisfied structurally by app's adapter over review.Ledger,
// matching the typedMemorySource pattern: core names no review
// types.
type mistakeRecorder interface {
	RecordMistake(kind, subject, rule, how, source string) error
}

// mistakeSourceKey is the context key for the turn's
// session/chat source ref (see WithMistakeSource).
type mistakeSourceKey struct{}

// WithMistakeSource marks ctx with the session/chat identity
// mistake findings from this turn are attributed to. The ledger
// counts occurrences per distinct source, so the app sets this
// from the live session id on every turn path it owns.
func WithMistakeSource(ctx context.Context, source string) context.Context {
	if strings.TrimSpace(source) == "" {
		return ctx
	}
	return context.WithValue(ctx, mistakeSourceKey{}, source)
}

// mistakeSourceFromContext reads the source WithMistakeSource set.
func mistakeSourceFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	source, _ := ctx.Value(mistakeSourceKey{}).(string)
	return source
}

// SetMistakeRecorder wires the mistake-ledger sink. Nil disables
// recording (findings are discarded as before M-D4).
func (a *Agent) SetMistakeRecorder(rec mistakeRecorder) {
	a.typedMu.Lock()
	defer a.typedMu.Unlock()
	a.mistakeRec = rec
}

func (a *Agent) mistakeRecorder() mistakeRecorder {
	a.typedMu.RLock()
	defer a.typedMu.RUnlock()
	return a.mistakeRec
}

// agentSourceCounter distinguishes fallback sources between
// agents built in the same nanosecond.
var agentSourceCounter atomic.Uint64

// mistakeSource resolves the source ref for a finding: the
// context's session/chat identity when the app set one, else a
// stable per-agent fallback generated once.
func (a *Agent) mistakeSource(ctx context.Context) string {
	if source := mistakeSourceFromContext(ctx); source != "" {
		return source
	}
	a.typedMu.Lock()
	defer a.typedMu.Unlock()
	if a.mistakeSourceID == "" {
		a.mistakeSourceID = fmt.Sprintf("agent:%d-%d",
			time.Now().UnixNano(), agentSourceCounter.Add(1))
	}
	return a.mistakeSourceID
}

// recordMistake reports one finding from a turn context.
func (a *Agent) recordMistake(ctx context.Context, kind, subject, rule, how string) {
	a.recordMistakeFromSource(a.mistakeSource(ctx), kind, subject, rule, how)
}

// recordMistakeFromSource reports one finding with an explicit
// source (background extraction, whose goroutine outlives the
// turn context). Best-effort: errors are logged, never returned.
func (a *Agent) recordMistakeFromSource(source, kind, subject, rule, how string) {
	rec := a.mistakeRecorder()
	if rec == nil {
		return
	}
	if strings.TrimSpace(source) == "" {
		source = a.mistakeSource(context.Background())
	}
	if err := rec.RecordMistake(kind, subject, rule, how, source); err != nil {
		a.logf("mistake ledger: record %s finding for %q failed: %v", kind, subject, err)
	}
}

// driftMistakeRule renders the deterministic rule for a drift
// finding: the memory and its missing references, capped so a
// memory naming dozens of dead refs still yields a bounded rule.
// The missing set is part of the rule (and fingerprint): the same
// memory drifting on different refs is a different finding.
func driftMistakeRule(name string, missing []codeReference) string {
	const maxRefs = 8
	refs := missing
	suffix := ""
	if len(refs) > maxRefs {
		suffix = fmt.Sprintf(", +%d more", len(refs)-maxRefs)
		refs = refs[:maxRefs]
	}
	return fmt.Sprintf("Do not rely on memory %q without re-verifying its references (%s%s) against the current tree.",
		name, formatMissingRefs(refs), suffix)
}

const driftMistakeHow = "Re-verify the named references against the current tree before relying on this memory; update or forget the memory if they are gone."

const extractionGateRule = "Extract only durable decisions, facts and preferences into session memory; derivable code, file-structure and git-history content is dropped by the save gate."

const extractionGateHow = "When summarising a session, keep only what cannot be re-derived from the tree or git history."

// recordToolFailure reports one executed-and-failed tool call
// (M-I3). Called only from executePreparedToolCall's error branch,
// so gate denials (which never execute) cannot reach it; the
// registry's security-denied kind and a cancelled context are
// filtered by the caller.
func (a *Agent) recordToolFailure(ctx context.Context, toolName, kind string) {
	// ask_user_question timing out is the user not answering,
	// not a tool failure (M-I3 fix 2, P3): repeated unanswered
	// questions must not become a "repeated mistake" proposal.
	if toolName == "ask_user_question" && kind == "timeout" {
		return
	}
	// Bound/sanitise before splicing into the finding (M-I3 fix
	// 1 P2-6): an MCP/model-supplied name is arbitrary text and
	// must not enter the ledger unbounded or secret-shaped.
	name := tools.BoundEchoedName(strings.TrimSpace(toolName))
	if name == "" || a.mistakeRecorder() == nil {
		return
	}
	// Subject is "the <tool> tool", not the bare name: the bare
	// name spliced into the ledger proposal's title/why fields
	// false-refuses on the frozen never-store gate for common
	// tools (web_fetch, shell_exec, browser — verified), which
	// would silently make those findings unproposable.
	a.recordMistake(ctx, "tool-failure", "the "+name+" tool",
		fmt.Sprintf("Tool %q has failed in multiple sessions; verify its inputs and preconditions before retrying, and do not repeat the same failing call unchanged.", name),
		fmt.Sprintf("Before calling %q, check the arguments and environment it needs; after a failure, change something material or report the blocker instead of retrying identically.", name))
}

// Correction extraction (tightened M-I3 fix 1, P2-5).
//
// The original patterns fired on ordinary speech — "I don't
// know", "never been to Poland", "stop by the shop", questions
// ("don't you think…?", "why don't we…?"), translation requests
// ("translate: don't use tabs") — and innocent phrases repeated
// across sessions could cross the ledger threshold and spam the
// owner with nonsense proposals. Extraction is now
// imperative-only:
//
//   - don't/do not/never must be CLAUSE-INITIAL (start, or after
//     sentence/clause punctuation, optionally behind no/please/
//     hey/ok/and/but/next time/from now on), or follow
//     should/must for never ("you should never force-push").
//     "I don't…", "why don't we…", "the train never…" cannot
//     match: a subject before the marker makes it a statement
//     or question, not a correction addressed to the agent.
//   - stop requires a verb-ing ("stop using tabs"); "stop by/at"
//     and "stop it" record nothing.
//   - the captured first word must be a base-form verb: pronouns,
//     stative/mental verbs (know/think/like/want/…), auxiliaries
//     (been/have/…), past-tense (-ed) and third-person (-s) forms
//     are excluded, as are vague do-that/it objects with no
//     extractable behaviour.
//   - a match inside double quotes is quoted speech, not a
//     correction; a translate request is never a correction.
//   - Bengali "…করো না" keeps its pattern with reassurance
//     exclusions (চিন্তা/ভয় করো না = don't worry/be afraid).
//
// Owner-sender scoping: the turn context carries a sender id
// (permissions.ApprovalContextFrom) but core has no owner id to
// compare it against — that identity lives in cmd wiring — so a
// non-owner group member's imperative correction can still
// record a finding. It can only ever become a PENDING proposal
// the owner approves or denies on the card, never applied
// guidance; the tightened patterns above are the spam defence.
// Wiring the owner id into core is future work if group use grows.
var correctionPatterns = []*regexp.Regexp{
	// Clause-initial don't/do not/never (+ optional ever/always).
	regexp.MustCompile(`(?i)(?:^|[.!?;:\n]\s*|,\s*)(?:no,?\s+|please\s+|hey,?\s+|ok(?:ay)?,?\s+|and\s+|but\s+|next time,?\s+|from now on,?\s+)*(?:don'?t|do not|never)\s+(?:ever\s+|always\s+)?(.{3,120})`),
	// Modal never: "you should/must never <verb> …".
	regexp.MustCompile(`(?i)(?:^|[.!?;:\n]\s*|,\s*|\byou\s+)(?:should|must)\s+never\s+(?:ever\s+)?(.{3,120})`),
	// stop + verb-ing only.
	regexp.MustCompile(`(?i)(?:^|[.!?;:\n]\s*|,\s*)(?:no,?\s+|please\s+|hey,?\s+|ok(?:ay)?,?\s+|and\s+|but\s+)*stop\s+([a-z]+ing\b.{0,110})`),
	// Bengali: <phrase> করো না / কোরো না / করবেন না.
	regexp.MustCompile(`(.{3,80}?)\s*(?:করো না|কোরো না|করবেন না)`),
}

// correctionExclusions are first words that make a don't/never
// phrase not a correction: reminders, reassurances, stative and
// mental verbs, auxiliaries, and pronouns (a pronoun first means
// the marker was not imperative after all).
var correctionExclusions = map[string]bool{
	"forget": true, "worry": true, "mind": true, "bother": true,
	"disturb": true, "will": true, "would": true, "shall": true,
	"can": true, "could": true, "may": true, "might": true,
	"must": true, "should": true, "do": true, "does": true, "did": true,
	"hesitate": true, "know": true, "think": true, "believe": true,
	"understand": true, "remember": true, "care": true, "like": true,
	"love": true, "hate": true, "want": true, "need": true,
	"feel": true, "see": true, "hear": true, "mean": true,
	"suppose": true, "guess": true, "imagine": true, "expect": true,
	"hope": true, "doubt": true, "be": true, "been": true,
	"have": true, "has": true, "had": true, "was": true, "were": true,
	"you": true, "we": true, "i": true, "he": true, "she": true,
	"they": true, "it": true, "that": true, "this": true, "there": true,
	"by": true, "at": true, "for": true, "to": true,
}

// bengaliCorrectionExclusions are reassurance phrases, not
// corrections ("চিন্তা করো না" = don't worry).
var bengaliCorrectionExclusions = []string{"চিন্তা", "ভয়", "টেনশন"}

// correctionSubject normalises an extracted phrase into a bounded
// subject: single line, at most 8 words / 60 runes, trailing
// clause punctuation dropped. "" means not extractable.
func correctionSubject(phrase string) string {
	phrase = strings.Join(strings.Fields(phrase), " ")
	// Cut at the first clause boundary: "use tabs, use spaces"
	// corrects tab use; the rest is the replacement, not the
	// corrected behaviour.
	if i := strings.IndexAny(phrase, ",.;"); i >= 0 {
		phrase = phrase[:i]
	}
	phrase = strings.Trim(phrase, " .!?\"'")
	words := strings.Fields(phrase)
	// "never again <verb>": again is an adverb, not the verb.
	// Strip it and let the verb checks judge what follows —
	// "never again use tabs" is a correction, "never again will
	// I trust that script" is a statement (will is excluded).
	if len(words) > 1 && strings.ToLower(words[0]) == "again" {
		words = words[1:]
	}
	if len(words) == 0 {
		return ""
	}
	// Idiom, not a correction: "don't look now, but...".
	if len(words) >= 2 && strings.ToLower(words[0]) == "look" &&
		strings.ToLower(strings.Trim(words[1], " .!?")) == "now" {
		return ""
	}
	verb := strings.ToLower(strings.Trim(words[0], "\"'"))
	if correctionExclusions[verb] {
		return ""
	}
	// Verb-form only: past tense (-ed) and third-person singular
	// (-s, except -ss/-us base forms like pass/focus) are
	// statements about the past/others, not imperatives.
	if strings.HasSuffix(verb, "ed") && verb != "need" {
		return ""
	}
	if strings.HasSuffix(verb, "s") && !strings.HasSuffix(verb, "ss") &&
		!strings.HasSuffix(verb, "us") && !strings.HasSuffix(verb, "is") {
		return ""
	}
	// Vague object: "do that/it/this (again)" names no behaviour.
	if len(words) >= 2 && (verb == "do" || verb == "stop") {
		obj := strings.ToLower(strings.Trim(words[1], " .!?"))
		if obj == "that" || obj == "it" || obj == "this" || obj == "anything" {
			return ""
		}
	}
	if len(words) > 8 {
		words = words[:8]
	}
	subject := strings.Join(words, " ")
	if r := []rune(subject); len(r) > 60 {
		subject = strings.TrimSpace(string(r[:60]))
	}
	if len([]rune(subject)) < 3 {
		return ""
	}
	return subject
}

// insideQuotes reports whether byte offset pos in s falls inside
// a double-quoted span (straight or curly): quoted speech is not
// the user correcting the agent.
func insideQuotes(s string, pos int) bool {
	inQ := false
	for i, r := range s {
		if i >= pos {
			break
		}
		if r == '"' || r == '“' || r == '”' {
			inQ = !inQ
		}
	}
	return inQ
}

// insideCodeFence reports whether byte offset pos in s falls
// inside a ``` fenced block (odd fence count before pos).
func insideCodeFence(s string, pos int) bool {
	return strings.Count(s[:pos], "```")%2 == 1
}

var translateRequest = regexp.MustCompile(`(?i)^\s*(?:please\s+)?translat(?:e|ion)\b|(?i)\btranslate\s*:`)

// recordUserCorrection reports an extractable correction in one
// interactive user turn (M-I3). Best-effort like every finding:
// no recorder, an unattended turn, or no extractable phrase all
// record nothing and never affect the turn.
func (a *Agent) recordUserCorrection(ctx context.Context, input string) {
	if a.mistakeRecorder() == nil || permissions.UnattendedFrom(ctx) {
		return
	}
	if translateRequest.MatchString(input) {
		return
	}
	for pi, re := range correctionPatterns {
		loc := re.FindStringSubmatchIndex(input)
		if loc == nil {
			continue
		}
		// The capture group start: quoted speech never records,
		// and neither does code inside a fenced block (pasted
		// snippets/comments are not the user correcting anyone).
		if insideQuotes(input, loc[2]) || insideCodeFence(input, loc[2]) {
			continue
		}
		phrase := input[loc[2]:loc[3]]
		if pi == len(correctionPatterns)-1 {
			// Bengali reassurance exclusions.
			skip := false
			for _, ex := range bengaliCorrectionExclusions {
				if strings.Contains(phrase, ex) {
					skip = true
				}
			}
			if skip {
				return
			}
		}
		subject := correctionSubject(phrase)
		if subject == "" {
			continue
		}
		a.recordMistake(ctx, "user-correction", subject,
			fmt.Sprintf("The user has corrected this in multiple sessions: do not %s.", subject),
			"Follow the correction as standing guidance; if it conflicts with a later explicit instruction, the later instruction wins and this proposal should be rejected.")
		return
	}
}
