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
	// A capitalised multiword phrase is a title
	// ("Short Bengali replies", "Morning tea"), not
	// a bare value phrase.
	if len(fields) > 1 {
		for _, f := range fields {
			r := []rune(strings.Trim(f, ".,;:!?\"'()[]{}"))
			if len(r) > 1 && r[0] >= 'A' && r[0] <= 'Z' {
				return false
			}
		}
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
// fieldTokens tokenises a field for label/value
// judgement: lowercase words split on punctuation,
// hyphens and underscores ("password_hint" ->
// password hint, "pass-phrase" -> pass phrase,
// `"password"` -> password), filler "by the way"
// removed.
func fieldTokens(a string) []string {
	parts := strings.FieldsFunc(strings.ToLower(a), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' ||
			r > 127)
	})
	var out []string
	for i := 0; i < len(parts); i++ {
		if parts[i] == "by" && i+2 < len(parts) &&
			parts[i+1] == "the" && parts[i+2] == "way" {
			i += 2
			continue
		}
		out = append(out, parts[i])
	}
	return out
}

// labelNouns are credential/access label nouns in
// label position (fix round 27, P1-1AT): the family
// is structural — any of these as an NP head or
// modifier before a copula/colon/descriptive
// complement, quoted, plural or filler-separated,
// is a label awaiting its value.
var labelNouns = map[string]bool{
	"password": true, "passwd": true, "passphrase": true,
	"passcode": true, "pwd": true, "pin": true,
	"code": true, "secret": true, "token": true,
	"key": true, "otp": true, "cvv": true, "cvc": true,
	"credential": true, "credentials": true, "hint": true,
	"combo": true, "combination": true, "keycode": true,
	"login": true, "username": true, "account": true,
	"wifi": true, "access": true, "entry": true,
	"auth": true, "authentication": true, "pass": true,
	"seed": true, "recovery": true, "master": true,
	"safe": true, "gate": true, "door": true,
	"lock": true, "alarm": true, "phone": true,
	"app": true, "gmail": true, "network": true,
	"server": true, "device": true, "router": true,
	"hotspot": true, "ssid": true, "userid": true,
	"fingerprint": true, "badge": true, "fob": true,
	"dongle": true, "passkey": true,
	"authenticator": true, "yubikey": true,
	"wallet": true, "vault": true, "mnemonic": true,
	"phrase": true, "combinationlock": true,
}

func isLabelNoun(w string) bool {
	if labelNouns[w] {
		return true
	}
	// Plural label ("my passwords are shiny").
	if strings.HasSuffix(w, "s") && labelNouns[w[:len(w)-1]] {
		return true
	}
	if strings.HasSuffix(w, "es") && labelNouns[w[:len(w)-2]] {
		return true
	}
	return false
}

func isCopulaWord(w string) bool {
	switch w {
	case "is", "are", "was", "were", "be", "equals", "am":
		return true
	}
	return false
}

// credentialLabelField reports whether a field names a
// credential in label position awaiting its value
// (fix round 25, P1-1AP; structural fix round 27,
// P1-1AT): a label noun as NP head/modifier before a
// copula, colon or descriptive complement, a label +
// hint compound, or a trailing label fragment —
// quoted, plural, underscore/hyphen compounds and
// filler ("by the way") included, bare label subjects
// ("password is shiny", "hint is shiny") included.
// The core scan allows the hint/descriptive value
// itself, so beside a value in another field this is
// the split secret.
func credentialLabelField(a string) bool {
	toks := fieldTokens(a)
	// Predicate mention, not a label awaiting a
	// value: "credentials are checked at the gate
	// every morning" states a rule. A possessive/
	// hint label with the same complement still
	// counts ("my credentials are checked" beside a
	// value is judged by the NP shape below only
	// when a hint/possessive is present — here the
	// bare generic subject + status + prep tail is
	// ordinary prose).
	if len(toks) >= 5 &&
		(toks[0] == "credentials" || toks[0] == "credential") &&
		isCopulaWord(toks[1]) &&
		memory.DescriptiveAdjectiveWord(toks[2]) {
		for _, w := range toks[3:] {
			if w == "at" || w == "in" || w == "for" ||
				w == "on" || w == "every" {
				return false
			}
		}
	}
	for k, w := range toks {
		if !isLabelNoun(w) {
			continue
		}
		// Trailing label, optionally + copula
		// ("…my password", "…my password is").
		if k == len(toks)-1 {
			return true
		}
		if k == len(toks)-2 && isCopulaWord(toks[k+1]) {
			return true
		}
		// Label + hint ("password hint …",
		// "login hint is shiny").
		if toks[k+1] == "hint" {
			return true
		}
		// Label noun in an NP before a copula
		// within the next three words ("my gate
		// password is shiny", "my seed phrase is
		// shiny", "my safe combination is shiny",
		// "password is shiny").
		for j := k + 1; j < len(toks) && j <= k+3; j++ {
			if isCopulaWord(toks[j]) {
				return true
			}
			if !isLabelNoun(toks[j]) &&
				toks[j] != "phrase" && toks[j] != "words" &&
				toks[j] != "word" && toks[j] != "number" {
				break
			}
		}
		// Label + colon fragment ("pin: shiny",
		// "seed phrase: shiny"): the colon is lost
		// in tokenisation, so a short field whose
		// label noun is followed by a descriptive
		// complement is the same shape.
		if len(toks) <= 5 && k+1 < len(toks) &&
			memory.DescriptiveAdjectiveWord(toks[k+1]) {
			return true
		}
	}
	return false
}

// descriptiveLabelField reports whether a field is a
// determiner/possessive NP or short fragment with a
// descriptive/status complement ("my badge is shiny",
// "serial number: checked", "my seed words are
// written", "the candid is honest"): substituting any
// value for the complement states a credential shape
// on the core scan, so beside value-bearing content
// in another field it is a split secret (fix round
// 27, P1-1AT — not bare-value gated).
func descriptiveLabelField(a string) bool {
	toks := fieldTokens(a)
	// Template/preview prose ("type: user
	// description: long … long body") is not a
	// descriptive label fragment.
	for _, w := range toks {
		switch w {
		case "type", "description", "title", "status",
			"consolidation", "consolidate", "dropped",
			"survivor", "removal", "redacted":
			return credentialLabelField(a)
		}
	}
	if len(toks) < 3 {
		return credentialLabelField(a)
	}
	// No token-count or complement-length bound
	// (fix round 28, P1-1AV): a long unknown-head
	// NP with a descriptive complement of any
	// length ("my very old wooden brass zorblax
	// thing is shiny", "my zorblax is shiny bright
	// warm soft smooth") is the same label awaiting
	// its value in another field.
	for c := 1; c < len(toks); c++ {
		if !isCopulaWord(toks[c]) {
			continue
		}
		complement := toks[c+1:]
		if len(complement) == 0 {
			continue
		}
		descriptive := true
		for _, w := range complement {
			if memory.DescriptiveAdjectiveWord(w) ||
				w == "and" || w == "but" {
				continue
			}
			descriptive = false
			break
		}
		if descriptive {
			return true
		}
	}
	// Descriptive fragment without a copula ("my
	// zorblax shiny bright"): label-like phrase +
	// descriptive tail, no grammar.
	if !strings.ContainsAny(a, ":=") &&
		(toks[0] == "my" || toks[0] == "the" ||
			toks[0] == "our" || toks[0] == "your" ||
			toks[0] == "his" || toks[0] == "her" ||
			toks[0] == "their") {
		for i := 1; i < len(toks); i++ {
			descriptive := true
			for _, w := range toks[i:] {
				if memory.DescriptiveAdjectiveWord(w) ||
					w == "and" || w == "but" {
					continue
				}
				descriptive = false
				break
			}
			if !descriptive {
				continue
			}
			label := toks[:i]
			if label[0] == "my" || label[0] == "the" ||
				label[0] == "a" || label[0] == "an" ||
				label[0] == "our" || label[0] == "your" {
				label = label[1:]
			}
			if len(label) == 0 {
				continue
			}
			grammar := false
			for _, w := range label {
				switch w {
				case "is", "are", "was", "were", "be",
					"in", "on", "at", "for", "with",
					"of", "to", "and", "but", "i",
					"you", "he", "she", "we", "they",
					"it", "this", "that":
					grammar = true
				}
			}
			if !grammar {
				return true
			}
		}
	}
	// Colon fragment with a descriptive complement
	// ("serial number: checked", "did: pending").
	if strings.ContainsAny(a, ":=") &&
		memory.DescriptiveAdjectiveWord(toks[len(toks)-1]) {
		return true
	}
	return false
}

func labelField(a string) bool {
	return credentialLabelField(a) || descriptiveLabelField(a)
}

// valueFreeWords are tokens that cannot carry a split
// secret value: grammar and meta/template words only
// (fix round 28, P1-1AV — beside a credential label
// there are no value-test exemptions: descriptive
// phrases, digit-in-prose and authored innocent
// titles like "Morning tea" are all value-bearing,
// because that is exactly where a split value hides).
// A field whose every token is value-free ("a note")
// states no value beside a label; any other token
// can carry it ("sunshine", "note 4821", "shiny
// bright", "session-sunshine"). Genuine derived and
// template fields keep their relief in
// crossFieldSplit.
var valueFreeWords = map[string]bool{
	"a": true, "an": true, "the": true, "my": true,
	"your": true, "his": true, "her": true, "our": true,
	"their": true, "i": true, "you": true, "he": true,
	"she": true, "we": true, "they": true, "it": true,
	"this": true, "that": true, "is": true, "are": true,
	"was": true, "were": true, "be": true, "been": true,
	"and": true, "or": true, "of": true, "to": true,
	"in": true, "on": true, "for": true, "with": true,
	"at": true, "by": true, "from": true, "as": true,
	"not": true, "no": true, "yes": true, "now": true,
	"note": true, "notes": true, "memory": true,
	"memories": true, "reminder": true, "fact": true,
	"facts": true, "preference": true,
	"preferences": true, "user": true,
	"stated": true, "session": true, "source": true,
	"type": true, "description": true, "title": true,
	"consolidation": true, "consolidate": true,
	"exact": true, "near": true, "duplicate": true,
	"duplicates": true, "dropped": true, "survivor": true,
	"kept": true, "forget": true, "removal": true,
	"statement": true, "resolution": true,
	"redacted": true, "name": true, "current": true,
	"content": true, "matches": true, "never": true,
	"store": true, "list": true, "withheld": true,
	"applying": true, "acts": true, "without": true,
	"copying": true, "owner": true, "request": true,
	"deletes": true, "permanently": true, "shown": true,
	"preview": true, "stale": true, "drift": true,
	"flagged": true, "project": true, "reference": true,
	"feedback": true, "skill": true, "add": true,
	"update": true, "delete": true, "correction": true,
	"confirmation": true, "pending": true,
	"applied": true, "rejected": true, "heuristic": true,
	"model": true, "manual": true, "imported": true,
	"pipeline": true, "mistake": true, "ledger": true,
	"background": true, "review": true, "sess": true,
	"chat": true, "rev": true, "word": true, "words": true,
	"number": true, "serial": true, "prefer": true,
	"prefers": true, "like": true, "likes": true,
	"lives": true, "live": true,
	"repeated": true, "deploy": true,
	"proposed": true, "deterministic": true,
	"finding": true, "recurred": true, "distinct": true,
	"sessions": true, "chats": true, "recorded": true,
	"pattern": true, "occurrence": true, "refs": true,
	"provenance": true, "counted": true, "apply": true,
	"rule": true, "whenever": true, "comes": true,
	"underlying": true, "cause": true, "fixed": true,
	"reject": true, "stays": true, "quiet": true,
	"unless": true, "doubles": true, "again": true,
	"verify": true, "relying": true, "rely": true,
	"references": true, "tree": true, "against": true,
	"verifying": true,
}

func valueBearingField(b string) bool {
	toks := fieldTokens(b)
	// A lone content word beside a label is the
	// value, even a descriptive one ("shiny" beside
	// "my password hint is bright", fix round 26).
	if len(toks) == 1 && !valueFreeWords[toks[0]] &&
		!isLabelNoun(toks[0]) {
		return true
	}
	for _, w := range toks {
		if valueFreeWords[w] || isLabelNoun(w) {
			continue
		}
		// No exemptions beside a label (fix round
		// 28, P1-1AV): a descriptive phrase
		// ("shiny bright", "warm green") and a
		// digit token inside prose ("note 4821",
		// "a 918273") carry a split value exactly
		// like a bare word does.
		return true
	}
	return false
}

func isAllDigits(w string) bool {
	if w == "" {
		return false
	}
	for _, r := range w {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func labelValueSplit(a, b string) bool {
	if !labelField(a) {
		return false
	}
	// Authored content beside a label gets no
	// metadata-pattern relief (fix round 29, P3).
	return valueBearingField(b) &&
		!innocentMetadataFieldFor(b, fieldContent)
}

// fieldRole distinguishes authored content from
// provenance/metadata for metadata-pattern relief
// (fix round 29, P3): a short-digit or sess-<n>
// pattern in an authored/hand-edited content field
// beside a label is a value mimic and refuses; only
// the strict provenance session field may carry
// the sess-<n> pattern, and only metadata fields
// (proposal id, hashes) carry their strict
// patterns. The pattern alone never exempts —
// the field role does.
type fieldRole int

const (
	fieldContent fieldRole = iota
	fieldSession
	fieldMetadata
)

type crossField struct {
	text string
	role fieldRole
}

// sessionPatternField reports whether b is the
// short provenance pattern: a single alphanumeric
// or a sess-/session-/chat: ref with a 1-2 digit
// group.
func sessionPatternField(b string) bool {
	t := strings.TrimSpace(b)
	if len(t) == 1 {
		c := t[0]
		return c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
	}
	for _, prefix := range []string{"sess-", "session-", "chat:", "session:"} {
		if rest, ok := strings.CutPrefix(t, prefix); ok {
			return isAllDigits(rest) && len(rest) <= 2 ||
				len(rest) == 1 && rest[0] >= 'a' && rest[0] <= 'z'
		}
	}
	return false
}

// innocentMetadataField reports whether a field is
// exactly known metadata that cannot carry a split
// secret value (fix round 27, P1-1AT): a known enum,
// an exact redaction placeholder, or an identifier
// matching its strict pattern (session id, proposal
// id, sha256 hash). Prefix mimics ("session-sunshine",
// "consolidation: sunshine", "forget this memory
// sunshine", "[redacted] sunshine") are NOT innocent:
// relief exempts only the exact known form with no
// tail. Template/meta prose is judged token-wise by
// valueBearingField instead of by prefix.
func innocentMetadataField(b string) bool {
	return innocentMetadataFieldFor(b, fieldMetadata)
}

func innocentMetadataFieldFor(b string, role fieldRole) bool {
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
		"[redacted description]",
		"[redacted slug]":
		return true
	}
	// Pattern relief is role-bound (fix round 29,
	// P3): content fields get none — "4", "sess-12"
	// and "sess-48" as a title/description/why/rule/
	// how/preview beside a label refuse. The
	// sess-<n> pattern is carried only by the
	// strict provenance session field; timestamp/
	// proposal/hash patterns only by metadata or
	// session fields.
	if role == fieldContent {
		return false
	}
	if sessionPatternField(t) {
		return role == fieldSession
	}
	return strictMetadataIDField(t) ||
		proposalIDPattern(t) ||
		isLowerHex64(t)
}

// strictMetadataIDField is the session-id shape that
// is innocent BESIDE A LABEL (fix round 28, P1-1AV):
// the minted timestamp-hex id, or a sess-/session-/
// chat: ref with a 1-2 digit group. A longer digit
// group ("sess-4821", "chat:4821") can carry a PIN
// beside the label and refuses there, exactly like
// a digit-bearing slug ("note-4821"); beside an
// ordinary statement it remains normal provenance
// (validSessionIDField).
func strictMetadataIDField(id string) bool {
	if len(id) == 1 {
		c := id[0]
		return c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
	}
	for _, prefix := range []string{"sess-", "session-", "chat:", "session:"} {
		if rest, ok := strings.CutPrefix(id, prefix); ok {
			return isAllDigits(rest) && len(rest) <= 2 ||
				len(rest) == 1 && rest[0] >= 'a' && rest[0] <= 'z'
		}
	}
	parts := strings.Split(id, "-")
	if len(parts) == 3 && len(parts[0]) == 8 &&
		len(parts[1]) == 6 && len(parts[2]) == 8 &&
		isAllDigits(parts[0]) && isAllDigits(parts[1]) {
		for _, c := range parts[2] {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
				return false
			}
		}
		return true
	}
	return false
}

// validSessionIDField is the strict session-id shape:
// the timestamp-hex id the session store mints, the
// sess-<n> test/provenance form, or a session:/chat:
// source ref. "user-sunshine" / "memory-sunshine" /
// "session-sunshine" do not match.
func validSessionIDField(id string) bool {
	if id == "" {
		return true
	}
	if len(id) == 1 {
		c := id[0]
		return c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
	}
	if rest, ok := strings.CutPrefix(id, "session:"); ok {
		return validSessionIDField(rest)
	}
	if rest, ok := strings.CutPrefix(id, "chat:"); ok {
		return isAllDigits(strings.TrimPrefix(rest, "-"))
	}
	for _, prefix := range []string{"sess-", "session-"} {
		if rest, ok := strings.CutPrefix(id, prefix); ok {
			return isAllDigits(rest) ||
				(len(rest) == 1 && rest[0] >= 'a' && rest[0] <= 'z')
		}
	}
	// Timestamp-hex: 20060102-150405-<8 hex>.
	parts := strings.Split(id, "-")
	if len(parts) == 3 && len(parts[0]) == 8 &&
		len(parts[1]) == 6 && len(parts[2]) == 8 &&
		isAllDigits(parts[0]) && isAllDigits(parts[1]) {
		for _, c := range parts[2] {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
				return false
			}
		}
		return true
	}
	return false
}

// proposalIDPattern: rev-<24 lowercase hex>, the shape
// Store.Add mints. "rev-sunshine" does not match.
func proposalIDPattern(id string) bool {
	rest, ok := strings.CutPrefix(id, "rev-")
	if !ok || len(rest) != 24 {
		return false
	}
	for _, c := range rest {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// validCandidateSourceField is the candidate-source
// allowlist: the extractor origins the pipeline
// actually produces. A provider-shaped arbitrary
// string could carry a split value, so it is dropped
// at propose time and refused in a stored proposal.
func validCandidateSourceField(s string) bool {
	switch s {
	case "", "heuristic", "user-stated", "model",
		"manual", "imported", "background-review":
		return true
	}
	return false
}

// derivedTailValueBearing reports whether field b,
// claimed as derived from a, carries value-bearing
// tokens beyond a (fix round 27, P1-1AT): derivation
// relief covers only the whole field — a 300-rune
// prefix with a " sunshine" tail, a delete template
// with a trailing value, or a DeriveTitle title whose
// body carries label+value all refuse. Template/meta
// tokens and tokens already in a are not a tail.
func derivedTailValueBearing(a, b string) bool {
	inA := map[string]int{}
	for _, w := range fieldTokens(a) {
		inA[w]++
	}
	for _, w := range fieldTokens(b) {
		if inA[w] > 0 {
			inA[w]--
			continue
		}
		if valueFreeWords[w] || isLabelNoun(w) {
			continue
		}
		// No descriptive/digit exemption in the
		// tail either (fix round 28, P1-1AV): a
		// " shiny bright" or " 4821" tail on a
		// derived field is the split value.
		return true
	}
	return false
}

// templateField reports whether b has a pipeline
// template shape (consolidation/delete/preview
// constructors). Template fields are derived, not
// authored: their tail is judged against the label
// field's own tokens plus template/descriptive/
// innocent vocabulary, and a digit or unknown
// content tail still refuses.
func templateField(b string) bool {
	t := strings.ToLower(strings.TrimSpace(b))
	for _, prefix := range []string{
		"consolidation:", "consolidate (",
		"survivor kept:", "dropped memory:",
		"forget this memory", "removal statement:",
		"current content", "type:", "[redacted",
		"forget:",
	} {
		if strings.HasPrefix(t, prefix) {
			return true
		}
	}
	return false
}

func templateTailValueBearing(a, b string) bool {
	inA := map[string]int{}
	for _, w := range fieldTokens(a) {
		inA[w]++
	}
	for _, w := range fieldTokens(b) {
		if inA[w] > 0 {
			inA[w]--
			continue
		}
		if valueFreeWords[w] || isLabelNoun(w) ||
			memory.DescriptiveComplementWord(w) {
			continue
		}
		switch w {
		case "morning", "evening", "afternoon",
			"night", "today", "tomorrow", "yesterday",
			"daily", "weekly", "monthly", "yearly":
			continue
		}
		return true
	}
	return false
}

// valuePhraseLikeField reports whether b is shaped
// like a carried value rather than ordinary prose: a
// short content phrase, a digit-bearing token, or a
// bare tail after and/but.
func valuePhraseLikeField(b string) bool {
	toks := fieldTokens(b)
	for _, w := range toks {
		hasDigit, hasLetter := false, false
		for _, r := range w {
			if r >= '0' && r <= '9' {
				hasDigit = true
			} else {
				hasLetter = true
			}
		}
		if hasDigit && hasLetter {
			return true
		}
	}
	if len(toks) >= 2 &&
		(toks[len(toks)-2] == "and" || toks[len(toks)-2] == "but") &&
		valueBearingField(toks[len(toks)-1]) {
		return true
	}
	if len(toks) > 6 {
		return false
	}
	for _, w := range toks {
		if isCopulaWord(w) {
			return false
		}
		switch w {
		case "in", "on", "at", "for", "with", "from",
			"by", "of", "to", "into", "about", "after",
			"before", "when", "whenever", "because":
			return false
		}
	}
	return true
}

// crossFieldSplit reports whether any ordered pair of
// fields splits a credential/descriptive label and a
// value across fields (fix round 25, P1-1AP;
// structural fix round 27, P1-1AT). Beside a label
// field, ANY other field that is not wholly derived
// from it, not exactly innocent metadata for its
// field role and not value-free refuses — whatever
// its shape (digits, hyphens, sunshine42, template
// mimics, slugs, tools, occurrences). Every retained
// field belongs in the checked set; callers pass
// them all with their roles (fix round 29, P3).
func crossFieldSplit(fields []string, extra ...string) bool {
	all := make([]crossField, 0, len(fields)+len(extra))
	for _, f := range fields {
		all = append(all, crossField{f, fieldContent})
	}
	for _, f := range extra {
		all = append(all, crossField{f, fieldMetadata})
	}
	return crossFieldSplitTyped(all)
}

func crossFieldSplitTyped(all []crossField) bool {
	for i, fa := range all {
		a := fa.text
		// Known credential/descriptive labels and
		// unknown label-like fields alike (fix
		// round 30, P1-1AY): a hand-edited split
		// "my zorblax" + "sunshine" refuses like
		// the candidate path, not only beside a
		// known label. An unknown label splits
		// only against a value-like content field;
		// provenance/metadata beside it keeps its
		// strict-pattern relief.
		knownLabel := labelField(a)
		// Unknown-content mechanism (fix round 32,
		// P1-1BC): a field containing unknown
		// content beside a value-like other field
		// refuses even when it also classifies as a
		// descriptive known label ("my zorblax is
		// shiny" + "weather is sunshine"); the known
		// strict rule still judges non-value-like
		// fields beside a credential label below.
		unknownLabel := fa.role == fieldContent &&
			memory.UnknownLabelField(a)
		if strings.TrimSpace(a) == "" ||
			(!knownLabel && !unknownLabel) {
			continue
		}
		for j, fb := range all {
			b := fb.text
			if i == j || strings.TrimSpace(b) == "" {
				continue
			}
			// Single-char SessionID beside a label
			// (fix round 30, P3): below the strict
			// session-pattern minimum, a lone
			// character in the provenance role can
			// carry the split value ("4"/"a"/"x"
			// beside the hint label refuse; the
			// candidate path sanitises it to empty).
			if fb.role == fieldSession &&
				len(strings.TrimSpace(b)) == 1 {
				return true
			}
			if unknownLabel &&
				fb.role == fieldContent &&
				memory.ValueLikeField(b) &&
				!innocentMetadataFieldFor(b, fb.role) &&
				normField(a) != normField(b) {
				if templateField(b) &&
					!templateTailValueBearing(a, b) {
					continue
				}
				if exactDerivedPair(i, j, a, b) &&
					!derivedTailValueBearing(a, b) {
					continue
				}
				return true
			}
			if unknownLabel && !knownLabel {
				continue
			}
			if innocentMetadataFieldFor(b, fb.role) ||
				!valueBearingField(b) {
				continue
			}
			if normField(a) == normField(b) {
				continue // wholly derived copy
			}
			// A descriptive-only label beside long
			// ordinary prose (feedback why/how
			// beside a descriptive rule) is not a
			// split value: the value shapes are
			// value phrases, digit-bearing tokens
			// and bare tails, judged below. A
			// credential label keeps the strict
			// any-content rule.
			if !credentialLabelField(a) &&
				!valuePhraseLikeField(b) {
				continue
			}
			if templateField(b) &&
				!templateTailValueBearing(a, b) {
				continue // derived template field
			}
			if exactDerivedPair(i, j, a, b) &&
				!derivedTailValueBearing(a, b) {
				continue
			}
			return true
		}
	}
	return false
}

// sanitizeSessionID keeps a strict-shape session id and
// drops anything else to "": dropped provenance is
// honest, a retained secret is not.
func sanitizeSessionID(id string) string {
	// A single character is below the strict
	// session-pattern minimum (fix round 30, P3):
	// dropped provenance, never retained beside a
	// label statement.
	if len(strings.TrimSpace(id)) <= 1 ||
		!validSessionIDField(id) {
		return ""
	}
	if _, refused := memory.NeverStoreCategory(id); refused {
		return ""
	}
	return id
}

func sanitizeCandidateSource(s string) string {
	if !validCandidateSourceField(s) {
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
