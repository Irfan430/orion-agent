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

// keepForgetPattern is negated-forget intent, not an enumeration of
// exact phrases: a negator, optional ever/really, optional
// want/wish/intend/plan/hope/need-to, optional ever, then forget —
// "never want to forget", "never ever forget", "do not ever forget",
// "don't want to ever forget" all match (fix round 2, P1-2R). The
// want-to-never-forget order matches too.
const keepForgetPattern = `(?:never|must\s+never|should\s+never|will\s+never|can\s+never|don'?t|do\s+not|must\s+not|should\s+not|won'?t|will\s+not|can'?t|cannot|not)\s+(?:ever\s+|really\s+)?(?:(?:want|wish|intend|plan|hope|need)\s+to\s+)?(?:ever\s+)?(?:to\s+)?forget|(?:want|wish|hope)\s+(?:to\s+)?never\s+(?:ever\s+)?forget`

var heuristicRules = []heuristicRule{
	// Keep-this phrasing first: negated-forget variants ("never
	// want to forget", "never ever forget", "do not ever forget")
	// are remember instructions, never removals (P1-4/P1-2R).
	{keepRe, TypeUser, 0.95},
	{regexp.MustCompile(`(?i)\b(no longer|not anymore)\b|(?:^|\s)আর না(?:\s|$|[।,.])|ভুলে যাও`), TypeUser, 0.9},
	{regexp.MustCompile(`(?i)(?:^|\bplease\s+|\bto\s+)forget\b`), TypeUser, 0.9},
	{regexp.MustCompile(`(?i)\b(my name is|i live in|i work as|i am from)\b|আমার নাম`), TypeUser, 0.9},
	{regexp.MustCompile(`(?i)\b(decided|decision|we will use|let'?s use|going with)\b|সিদ্ধান্ত`), TypeProject, 0.8},
	{regexp.MustCompile(`(?i)\b(i prefer|my preference|i like|i don'?t like|i hate|always|never|from now on)\b|পছন্দ|সবসময়`), TypeUser, 0.8},
}

// rememberPrefixRe strips the "remember that ..." framing so the
// statement is the fact, not the request to store it.
var rememberPrefixRe = regexp.MustCompile(`(?i)^(please\s+)?(?:i\s+|we\s+)?(remember(?:ing)?|keep in mind|` + keepForgetPattern + `)(\s+that)?\s*[:,-]?\s*`)

// rememberToForgetRe is removal intent wearing remember framing:
// "remember to forget X" asks for deletion, not keeping (P3).
var rememberToForgetRe = regexp.MustCompile(`(?i)\bremember\s+to\s+forget\b`)

// quotedOrLogRe marks sentences that are quoted/pasted third-party
// text or transcript log lines, not the owner's own statement: a
// "remember…" inside a quote must not become a 0.95-confidence
// candidate (fix round 1, P3).
var quotedOrLogRe = regexp.MustCompile(`(?i)^\s*(["'“”>]|(user|assistant|system|human|ai)\s*:)`)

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
			// 4000 runes is the proposal body cap: longer sentences
			// cannot become proposals, so they are skipped here
			// rather than stored unapplyable.
			if len(strings.Fields(stmt)) < 3 || len([]rune(stmt)) > 4000 || quotedOrLogRe.MatchString(stmt) {
				continue
			}
			for _, rule := range heuristicRules {
				if !rule.re.MatchString(stmt) {
					continue
				}
				clean := stripKeepFraming(stmt)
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
	// along (the security scanner needs the whole block). The bare
	// "BEGIN PRIVATE KEY" prose form counts too.
	pemHeaderRe = regexp.MustCompile(`(?i)-----BEGIN [A-Z ]*PRIVATE KEY-----|\bBEGIN (?:RSA |EC |OPENSSH |PGP |ENCRYPTED )?PRIVATE KEY\b`)
	// Digit runs that could be a card number (space/dash/dot
	// grouped); Luhn decides.
	cardCandidateRe = regexp.MustCompile(`\b(?:\d[ ./-]?){12,18}\d\b`)
	// US SSN shape, dashed or spaced.
	ssnRe = regexp.MustCompile(`\b\d{3}[ .-]\d{2}[ .-]\d{4}\b`)
	// Singapore NRIC/FIN shape: distinctive enough standalone.
	nricRe = regexp.MustCompile(`\b[STFGM]\d{7}[A-Z]\b`)
	// IBAN candidate; mod-97 decides, so ordinary words with a
	// country-code prefix are not refused.
	ibanRe = regexp.MustCompile(`(?i)\b[A-Z]{2}\d{2}(?:[ ]?[A-Z0-9]{4}){2,7}(?:[ ]?[A-Z0-9]{1,3})?\b`)
	// A bare 64-char hex string is a private key (or a SHA-256,
	// indistinguishable from one): refused either way.
	hexKeyRe = regexp.MustCompile(`\b(?:0x)?[0-9a-fA-F]{64}\b|\b0x[0-9a-fA-F]{40,}\b`)
)

// labelValueRe builds a prose detector: a secret/ID label, an
// optional connector ("is", ":", "=", "number is", ...), then the
// value captured in group 1. Owners state secrets in prose ("my
// wifi password is …"), not assignments, so the label+value shape
// is the detector (fix round 1, P1-1). Value-shape requirements
// per label keep innocent mentions ("the password is hard to
// remember", "my passport expires in 2028") allowed.
func labelValueRe(label, value string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)\b(?:` + label + `)\b\s*(?:number|no\.?|code)?\s*(?:is|:|=|—|-)?\s*["']?(` + value + `)`)
}

var (
	// With a connector ("password is …") a long plain word is a
	// plausible passphrase; bare adjacency ("password hunter2…")
	// must look secret-shaped, so "changed my password yesterday"
	// stays innocent.
	passwordValueRe = regexp.MustCompile(`(?i)\b(?:password|passwd|passphrase|passcode|pwd|পাসওয়ার্ড|পাসকোড)\b\s*(?:is|:|=|—|-|হলো)\s*["']?([^\s"']{4,})`)
	passwordBareRe  = regexp.MustCompile(`(?i)\b(?:password|passwd|passphrase|passcode|pwd|পাসওয়ার্ড|পাসকোড)\b\s+["']?([^\s"']{4,})`)
	pinValueRe      = labelValueRe(`pin|পিন`, `\d{4,8}\b`)
	otpValueRe      = labelValueRe(`otp|one[- ]time (?:code|password)|verification code|auth(?:entication)? code|2fa code`, `[A-Za-z0-9]{4,8}\b`)
	cvvValueRe      = labelValueRe(`cvv|cvc`, `\d{3,4}\b`)
	secretValueRe   = labelValueRe(`api[- ]?key|access token|auth token|secret key|private key|client secret`, `[^\s"']{6,}`)
	// "the secret is …" only: bare "secret" is an ordinary word.
	secretIsRe  = regexp.MustCompile(`(?i)\bsecret\s+(?:is|:|=)\s*["']?([^\s"']{6,})`)
	seedLabelRe = regexp.MustCompile(`(?i)\b(?:seed phrase|mnemonic(?: phrase)?|recovery phrase)\b\s*(?:is|:|=)?\s*["']?([a-z]+(?:\s+[a-z]+){3,})`)

	nidValueRe      = labelValueRe(`nid|national id(?:entity)?(?: card)?|identity card`, `\d[\d -]{7,}\d`)
	passportValueRe = labelValueRe(`passport`, `[A-Za-z0-9]{6,12}\b`)
	nricLabelRe     = labelValueRe(`nric|fin`, `[A-Za-z0-9]{6,12}\b`)
	bankValueRe     = labelValueRe(`bank account|account`, `\d[\d -]{6,}\d`)
	ibanLabelRe     = labelValueRe(`iban`, `[A-Za-z0-9][A-Za-z0-9 ]{12,}[A-Za-z0-9]`)
	cardLabelRe     = labelValueRe(`credit card|debit card|card`, `\d[\d ./-]{10,}\d`)
	tinValueRe      = labelValueRe(`e-?tin|tax id(?:entification)?`, `\d[\d -]{5,}\d`)
	licenceValueRe  = labelValueRe(`driving licen[cs]e|driver'?s licen[cs]e`, `[A-Za-z0-9-]{6,}\b`)
	routingValueRe  = labelValueRe(`routing`, `\d{9}\b`)
)

// innocentValues are words that follow a secret label in ordinary
// prose without being the secret ("password is hard/required/…").
var innocentValues = map[string]bool{
	"hard": true, "long": true, "short": true, "weak": true,
	"strong": true, "changed": true, "expired": true, "reset": true,
	"forgotten": true, "required": true, "protected": true,
	"policy": true, "manager": true, "field": true, "stored": true,
	"kept": true, "written": true, "sent": true, "wrong": true,
	"correct": true, "incorrect": true, "invalid": true,
	"the": true, "a": true, "an": true, "not": true, "in": true,
	"on": true, "with": true, "for": true, "to": true, "of": true,
	"expires": true, "expiring": true, "office": true,
	"number": true, "code": true, "is": true, "was": true,
	"missing": true, "unknown": true, "same": true, "different": true,
	"new": true, "old": true, "valid": true, "accepted": true,
	"rejected": true, "locked": true, "visible": true, "hidden": true,
	"shown": true, "entered": true, "saved": true, "strict": true,
	"safe": true, "out": true, "offline": true, "very": true,
	"yesterday": true, "today": true, "tomorrow": true, "recently": true,
	"now": true, "every": true, "month": true, "week": true,
	"year": true, "day": true, "time": true, "regularly": true, "often": true,
	"easy": true, "simple": true, "difficult": true, "memorable": true,
	"unique": true, "reused": true, "shared": true, "personal": true,
	"temporary": true, "permanent": true, "right": true, "set": true,
	"unset": true, "configured": true, "enabled": true, "disabled": true,
	"active": true, "inactive": true, "guess": true, "remember": true, "কঠিন": true, "ভুলে": true, "মনে": true,
	"নেই": true, "নিরাপদ": true,
}

// plausibleSecretValue reports whether a captured label value looks
// like an actual secret rather than the next word of a sentence:
// not an innocent word, and either digit-bearing, mixed-case, or
// long enough to be a passphrase word.
func plausibleSecretValue(v string) bool {
	v = strings.Trim(v, ".,;:!?\"'")
	lower := strings.ToLower(v)
	if innocentValues[lower] || len([]rune(v)) < 4 {
		return false
	}
	hasDigit, hasUpper, hasLower := false, false, false
	for _, r := range v {
		switch {
		case r >= '0' && r <= '9':
			hasDigit = true
		case r >= 'A' && r <= 'Z':
			hasUpper = true
		case r >= 'a' && r <= 'z':
			hasLower = true
		}
	}
	return hasDigit || (hasUpper && hasLower) || len([]rune(v)) >= 6
}

// strongSecretValue is plausibleSecretValue without the
// long-plain-word arm: digit-bearing or mixed-case only.
func strongSecretValue(v string) bool {
	if !plausibleSecretValue(v) {
		return false
	}
	hasDigit, hasUpper, hasLower := false, false, false
	for _, r := range v {
		switch {
		case r >= '0' && r <= '9':
			hasDigit = true
		case r >= 'A' && r <= 'Z':
			hasUpper = true
		case r >= 'a' && r <= 'z':
			hasLower = true
		}
	}
	return hasDigit || (hasUpper && hasLower)
}

func hasDigit(s string) bool {
	for _, r := range s {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}

func digitsOnly(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// ibanValid is the IBAN mod-97 check.
func ibanValid(s string) bool {
	s = strings.ReplaceAll(strings.ToUpper(s), " ", "")
	if len(s) < 15 || len(s) > 34 {
		return false
	}
	rearranged := s[4:] + s[:4]
	rem := 0
	for _, r := range rearranged {
		switch {
		case r >= '0' && r <= '9':
			rem = (rem*10 + int(r-'0')) % 97
		case r >= 'A' && r <= 'Z':
			v := int(r-'A') + 10
			rem = (rem*10 + v/10) % 97
			rem = (rem*10 + v%10) % 97
		default:
			return false
		}
	}
	return rem == 1
}

// mnemonicLike reports whether text contains a run of 12+ distinct
// short lowercase words with no stopwords — the shape of a BIP39
// seed phrase. Ordinary prose breaks the run with stopwords and
// longer words; a bare list of 12+ short distinct nouns would be
// refused too, which is the safe direction for seed material.
func mnemonicLike(text string) bool {
	// A run of eligible short lowercase words (no stopwords) whose
	// last-12 window holds at least 11 distinct words is seed-shaped:
	// one repeated word in a 12-word phrase does not evade it, while
	// a genuinely repetitive list does. A bare list of 12+ short
	// distinct nouns is refused too — the safe direction for seed
	// material, documented here.
	var run []string
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r)
	}) {
		if len(w) < 3 || len(w) > 8 || stopwords[w] {
			run = nil
			continue
		}
		run = append(run, w)
		if len(run) >= 12 {
			distinct := map[string]bool{}
			for _, x := range run[len(run)-12:] {
				distinct[x] = true
			}
			if len(distinct) >= 11 {
				return true
			}
		}
	}
	return false
}

// NeverStoreCategory reports whether text matches the never-store
// list — authentication secrets, private key material, financial
// credentials, government IDs — and if so, the category only.
// The matched content is never returned, logged or stored: a
// refusal is auditable by category and count, nothing more.
// Detection layers prose label+value detectors (how an owner
// actually states a secret) over the security scanner (the same
// detectors that redact tool output) plus card/SSN/IBAN/NRIC/
// hex-key/mnemonic shapes.
func NeverStoreCategory(text string) (category string, refused bool) {
	text = normalizeBengaliDigits(text)
	if pemHeaderRe.MatchString(text) || hexKeyRe.MatchString(text) {
		return "credential", true
	}
	for _, m := range cardCandidateRe.FindAllString(text, -1) {
		digits := digitsOnly(m)
		if len(digits) >= 13 && len(digits) <= 19 && luhnValid(digits) {
			return "credit-card", true
		}
	}
	if ssnRe.MatchString(text) || nricRe.MatchString(text) {
		return "government-id", true
	}
	for _, m := range ibanRe.FindAllString(text, -1) {
		if ibanValid(m) {
			return "financial-account", true
		}
	}
	// Prose label scan: intervening words, multiword passphrases,
	// passcode/pwd/secret-code, Bengali connectors (pipeline_neverstore.go).
	if category, refused := neverStoreLabelScan(text); refused {
		return category, true
	}
	// Prose label+value detectors (assignment-shaped backstops).
	if m := passwordValueRe.FindStringSubmatch(text); m != nil && plausibleSecretValue(m[1]) {
		return "credential", true
	}
	if m := passwordBareRe.FindStringSubmatch(text); m != nil && strongSecretValue(m[1]) {
		return "credential", true
	}
	if pinValueRe.MatchString(text) || cvvValueRe.MatchString(text) {
		return "credential", true
	}
	if m := otpValueRe.FindStringSubmatch(text); m != nil && hasDigit(m[1]) {
		return "credential", true
	}
	if m := secretValueRe.FindStringSubmatch(text); m != nil && plausibleSecretValue(m[1]) {
		return "credential", true
	}
	if m := secretIsRe.FindStringSubmatch(text); m != nil && plausibleSecretValue(m[1]) {
		return "credential", true
	}
	if m := seedLabelRe.FindStringSubmatch(text); m != nil {
		first := strings.Fields(m[1])[0]
		if !innocentValues[first] {
			return "credential", true
		}
	}
	if mnemonicLike(text) {
		return "credential", true
	}
	if m := nidValueRe.FindStringSubmatch(text); m != nil && len(digitsOnly(m[1])) >= 8 {
		return "government-id", true
	}
	if m := passportValueRe.FindStringSubmatch(text); m != nil && hasDigit(m[1]) && !innocentValues[strings.ToLower(m[1])] {
		return "government-id", true
	}
	if m := nricLabelRe.FindStringSubmatch(text); m != nil && hasDigit(m[1]) {
		return "government-id", true
	}
	if m := tinValueRe.FindStringSubmatch(text); m != nil && len(digitsOnly(m[1])) >= 6 {
		return "government-id", true
	}
	if m := licenceValueRe.FindStringSubmatch(text); m != nil && hasDigit(m[1]) {
		return "government-id", true
	}
	if m := bankValueRe.FindStringSubmatch(text); m != nil && len(digitsOnly(m[1])) >= 8 {
		return "financial-account", true
	}
	if m := ibanLabelRe.FindStringSubmatch(text); m != nil && ibanValid(m[1]) {
		return "financial-account", true
	}
	if m := cardLabelRe.FindStringSubmatch(text); m != nil {
		if d := digitsOnly(m[1]); len(d) >= 12 && len(d) <= 19 {
			return "credit-card", true
		}
	}
	if routingValueRe.MatchString(text) {
		return "financial-account", true
	}
	if findings := security.ScanSecrets(text); len(findings) > 0 {
		return "credential", true
	}
	return "", false
}

// RedactedPreview renders existing memory content for an owner
// proposal preview without ever copying a secret into the proposal:
// clean content is shown (truncated with a marker), secret-bearing
// content is replaced by a category-only redaction note. The owner
// still sees which memory, its type and that content is withheld.
func RedactedPreview(m TypedMemory) string {
	joined := m.Name + "\n" + m.Description + "\n" + m.Body
	if category, refused := NeverStoreCategory(joined); refused {
		// No slug here: when the name itself is the secret, its slug
		// is the secret with hyphens. Type and category are enough
		// for the owner to know what applying acts on; the proposal
		// id addresses the decision.
		return fmt.Sprintf("[redacted: type %s; current content matches the never-store list (%s) and is withheld from this proposal; applying acts on this memory without copying it]",
			m.Type, category)
	}
	preview := "type: " + string(m.Type) + "\ndescription: " + m.Description + "\n" + strings.TrimSpace(m.Body)
	if r := []rune(preview); len(r) > 1500 {
		preview = string(r[:1500]) + "\n[…truncated in preview; full current content is in the memory file]"
	}
	return preview
}

// SafeSlugLabel renders a memory slug for proposal text, audit logs
// and CLI warnings without embedding a secret-shaped name or slug:
// when either matches the never-store list the label is redacted.
// Addressing still uses the real slug in structured fields; only
// human/log rendering goes through here.
func SafeSlugLabel(name, slug string) string {
	if _, refused := NeverStoreCategory(name); refused {
		return "[redacted slug]"
	}
	if _, refused := NeverStoreCategory(slug); refused {
		return "[redacted slug]"
	}
	return slug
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

// removalRe is removal INTENT, not the bare token "forget":
// imperative forget ("forget that…", "please forget…", "want to
// forget…"), no-longer phrasing, and explicit remove/delete.
// Keep-this phrasing ("never forget", "don't want to forget") is
// checked first and never resolves to deletion (fix round 1, P1-4).
var removalRe = regexp.MustCompile(`(?i)\b(no longer|not anymore|remove|removed|stopped|quit|delete|deleted)\b|(?:^|\bplease\s+|\bto\s+)forget\b|(?:^|\s)আর না(?:\s|$|[।,.])|ভুলে যাও`)
var keepRe = regexp.MustCompile(`(?i)\b(remember(?:ing)?|keep in mind|` + keepForgetPattern + `)\b|মনে র(া|ে)খ`)
var negationRe = regexp.MustCompile(`(?i)\b(not|no|never|don'?t|doesn'?t|didn'?t|isn'?t|aren'?t|won'?t|can'?t)\b|(?:^|\s)(?:না|নয়)(?:\s|$|[।,.])`)

// stripKeepFraming removes remember/never-forget framing so the
// fact itself is what resolution compares.
func stripKeepFraming(stmt string) string {
	if rememberToForgetRe.MatchString(stmt) {
		// Removal intent: strip only the remember-to wrapper so
		// the forget imperative is what resolution sees.
		loc := rememberToForgetRe.FindStringIndex(stmt)
		return strings.TrimSpace("forget " + stmt[loc[1]:])
	}
	clean := strings.TrimSpace(rememberPrefixRe.ReplaceAllString(stmt, ""))
	// Mid-sentence framing: "I don't want to forget that I prefer…"
	if loc := keepRe.FindStringIndex(clean); loc != nil && loc[0] > 0 {
		rest := strings.TrimSpace(clean[loc[1]:])
		rest = strings.TrimSpace(strings.TrimPrefix(rest, "that"))
		if len(strings.Fields(rest)) >= 3 {
			return rest
		}
	}
	if len(strings.Fields(clean)) >= 3 {
		return clean
	}
	return stmt
}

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
// stopwords dropped, a light trailing-s stem so "prefers" and
// "prefer" are the same token.
func contentTokens(text string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if w == "" || stopwords[w] {
			continue
		}
		if len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = w[:len(w)-1]
		}
		out[w] = true
	}
	return out
}

// numericTokens is the set of digit-bearing tokens (dates, amounts,
// counts): a changed number is a changed fact however alike the
// surrounding words are.
func numericTokens(text string) map[string]bool {
	out := map[string]bool{}
	for tok := range contentTokens(text) {
		if hasDigit(tok) {
			out[tok] = true
		}
	}
	return out
}

// StatementSimilarity is the Jaccard similarity of two statements'
// content-token sets, 0..1. Deterministic and symmetric.
func StatementSimilarity(a, b string) float64 {
	return tokenSimilarity(contentTokens(a), contentTokens(b))
}

func tokenSimilarity(ta, tb map[string]bool) float64 {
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

func tokenEqual(a, b map[string]bool) bool {
	// Two empty sets are equal (near-duplicate numeric comparison:
	// no numbers on either side is agreement, not difference).
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	return len(a) == len(b) && tokenSubset(a, b)
}

// contentTokenSeq is contentTokens as an ordered sequence (with
// duplicates): word order carries relation meaning that a token set
// loses — "Alice gave Bob" vs "Bob gave Alice" (fix round 2, P1-3R).
func contentTokenSeq(text string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if w == "" || stopwords[w] {
			continue
		}
		if len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = w[:len(w)-1]
		}
		out = append(out, w)
	}
	return out
}

func seqEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func seqMultisetEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	counts := map[string]int{}
	for _, x := range a {
		counts[x]++
	}
	for _, x := range b {
		counts[x]--
		if counts[x] < 0 {
			return false
		}
	}
	return true
}

// seqContiguous reports whether sub appears as a contiguous run in
// super, in order.
func seqContiguous(sub, super []string) bool {
	if len(sub) == 0 || len(sub) > len(super) {
		return false
	}
	for i := 0; i+len(sub) <= len(super); i++ {
		if seqEqual(sub, super[i:i+len(sub)]) {
			return true
		}
	}
	return false
}

// relationMarkers are words whose presence makes order/subset
// unsafe to call identity: comparatives and preference relations
// ("green tea over black tea", "more than"), transfer verbs with
// two roles ("gave", "sent", "paid"), and ordering words. A
// relation-bearing statement NOOPs only on exact ordered equality
// with the stored field; anything else proposes UPDATE for the
// owner. When in doubt, UPDATE — never a silent NOOP.
var relationMarkers = map[string]bool{
	"than": true, "over": true, "more": true, "less": true,
	"better": true, "worse": true, "rather": true, "instead": true,
	"gave": true, "give": true, "given": true, "sent": true,
	"send": true, "paid": true, "pay": true, "owe": true,
	"owed": true, "borrowed": true, "lent": true, "taught": true,
	"told": true, "asked": true, "before": true, "after": true,
	"above": true, "below": true, "higher": true, "lower": true,
	"older": true, "younger": true, "first": true, "last": true,
}

func hasRelationMarker(seq []string) bool {
	for _, tok := range seq {
		if relationMarkers[tok] {
			return true
		}
	}
	return false
}

// currentBody is the memory body without its ## History section:
// history holds superseded facts, and a fact that only survives
// there must be re-assertable, never NOOPed as already stored
// (fix round 1, P1-5).
func currentBody(body string) string {
	if idx := strings.Index(body, "\n## History"); idx >= 0 {
		return body[:idx]
	}
	if strings.HasPrefix(body, "## History") {
		return ""
	}
	return body
}

// memorySimilarity scores a candidate statement against one memory
// for TARGETING (which memory is this about): the best Jaccard of
// description, current body, name+description, and each body line.
// Containment alone is not identity — a short statement contained
// in a long body scores its Jaccard, not 1.0; isDuplicate decides
// NOOP separately and strictly.
func memorySimilarity(stmt string, m TypedMemory) float64 {
	best := 0.0
	body := currentBody(m.Body)
	for _, field := range []string{m.Description, body, m.Name + " " + m.Description} {
		if s := StatementSimilarity(stmt, field); s > best {
			best = s
		}
	}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "(") {
			continue // provenance notes are not facts
		}
		if s := StatementSimilarity(stmt, line); s > best {
			best = s
		}
	}
	return best
}

// isDuplicate reports whether the statement says exactly what the
// memory already says — the only NOOP case. Strict and
// order-sensitive by design (fix rounds 1-2, P1-5/P1-3R): exact
// ordered equality with the description or a current-body line;
// relation-free reordering; or ordered contiguous containment
// (a body line must be mostly covered). Relation-bearing
// statements (comparative/preference/role) NOOP only on exact
// ordered equality, negation parity is checked per matched
// field/line, and numeric tokens must agree. Anything else that
// is merely similar is a changed fact and proposes an UPDATE for
// the owner, never a silent NOOP.
func isDuplicate(stmt string, m TypedMemory) bool {
	stmtSeq := contentTokenSeq(stmt)
	if len(stmtSeq) < 3 {
		return false
	}
	if nums := numericTokens(stmt); len(nums) > 0 &&
		!tokenSubset(nums, numericTokens(m.Description+" "+currentBody(m.Body))) {
		return false
	}
	// Fields a duplicate may match: the description, and each
	// current-body line (never history, never provenance notes).
	type field struct {
		text string
		seq  []string
		line bool
	}
	fields := []field{{m.Description, contentTokenSeq(m.Description), false}}
	for _, line := range strings.Split(currentBody(m.Body), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "(") {
			continue
		}
		fields = append(fields, field{line, contentTokenSeq(line), true})
	}
	for _, f := range fields {
		if len(f.seq) == 0 {
			continue
		}
		// Negation parity is per matched field/line, not
		// description-only: a negated body line must not NOOP its
		// positive restatement (P1-3R).
		if negationRe.MatchString(stmt) != negationRe.MatchString(f.text) {
			continue
		}
		if seqEqual(stmtSeq, f.seq) {
			return true
		}
		if hasRelationMarker(stmtSeq) || hasRelationMarker(f.seq) {
			// Comparative/preference/role statements: subset or
			// reordered tokens can reverse the relation
			// ("prefers black tea" inside "prefers green tea over
			// black tea"; "Bob gave Alice" vs "Alice gave Bob").
			// Only exact ordered equality (above) is identity.
			continue
		}
		if seqMultisetEqual(stmtSeq, f.seq) {
			return true // reordered, relation-free: same fact
		}
		if seqContiguous(stmtSeq, f.seq) {
			// Ordered contiguous containment. A body line must
			// also be mostly covered, so a short statement inside
			// a long line is not identity.
			if !f.line || float64(len(stmtSeq)) >= 0.6*float64(len(f.seq)) {
				return true
			}
		}
	}
	return false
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
	keep := keepRe.MatchString(stmt) && !rememberToForgetRe.MatchString(stmt)
	matchStmt := stmt
	if keep {
		matchStmt = stripKeepFraming(stmt)
	}
	// Best-matching existing memory, deterministic on ties
	// (existing order is name-sorted from TypedStore.List).
	bestIdx, bestSim := -1, 0.0
	for i, m := range existing {
		if s := memorySimilarity(matchStmt, m); s > bestSim {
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

	if !keep && removalRe.MatchString(stmt) {
		if bestIdx >= 0 && bestSim >= deleteSimilarity {
			target(bestIdx)
			res.Op, res.Reason = OpDelete, "removal statement matches existing memory"
		} else if slugIdx >= 0 && tokenSubset(contentTokens(existing[slugIdx].Name), contentTokens(stmt)) {
			// Title-addressed deletion additionally requires the
			// statement itself to name the memory: an extractor
			// must not target an arbitrary slug with an unrelated
			// removal statement (fix round 1, P2-3).
			target(slugIdx)
			res.Op, res.Reason = OpDelete, "removal statement names the memory it addresses by title"
		} else {
			res.Op, res.Reason = OpNoop, "removal statement matches no existing memory; nothing to delete"
		}
		return res
	}

	if slugIdx >= 0 {
		target(slugIdx)
		if isDuplicate(matchStmt, existing[slugIdx]) {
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
	if isDuplicate(matchStmt, m) {
		res.Op, res.Reason = OpNoop, "fact already stored"
		return res
	}
	// Similar but not identical is a changed fact: negation flip,
	// refinement, changed value/number, or rewording with different
	// content. All propose UPDATE; the owner decides.
	switch {
	case negationRe.MatchString(matchStmt) != negationRe.MatchString(m.Description):
		res.Reason = "contradicts existing memory (negation flip)"
	case tokenSubset(contentTokens(m.Description), contentTokens(matchStmt)):
		res.Reason = "refines existing memory with new detail"
	default:
		res.Reason = "same fact, changed content"
	}
	res.Op = OpUpdate
	return res
}

// ResolveBatch resolves candidates sequentially against a working
// set, then collapses dependent operations so no proposal dangles
// on another proposal's outcome (fix round 1, P2-5): ADD+UPDATE of
// a batch-added memory becomes one ADD with the final statement,
// ADD+DELETE cancels both, DELETE+re-ADD of an existing slug
// becomes one UPDATE, and a second UPDATE/DELETE of the same slug
// supersedes the first. Updates/deletes of PRE-EXISTING memories
// do not mutate the working set — they are only proposals until
// the owner applies them, so a later candidate still resolves
// against what is actually stored.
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
	return collapseBatch(out)
}

// collapseBatch merges dependent resolutions on the same slug into
// a single order-independent proposal (see ResolveBatch).
func collapseBatch(out []Resolution) []Resolution {
	pending := map[string]int{} // slug -> index of effective proposal
	slugOf := func(r Resolution) string {
		if r.TargetSlug != "" {
			return r.TargetSlug
		}
		title := strings.TrimSpace(r.Candidate.Title)
		if title == "" {
			title = DeriveTitle(r.Candidate.Statement)
		}
		return Slugify(title)
	}
	supersede := func(i int, reason string) {
		out[i].Op = OpNoop
		out[i].Reason = reason
	}
	for i := range out {
		if out[i].Op == OpNoop {
			continue
		}
		slug := slugOf(out[i])
		prevIdx, hasPrev := pending[slug]
		if !hasPrev {
			pending[slug] = i
			continue
		}
		prev := out[prevIdx]
		switch {
		case prev.Op == OpAdd && out[i].Op == OpUpdate:
			// One ADD carrying the final statement/title.
			out[i].Op = OpAdd
			out[i].TargetSlug, out[i].TargetName = "", ""
			out[i].Candidate.Title = prev.Candidate.Title
			out[i].Reason = "batch add with later in-batch update collapsed to one add"
			supersede(prevIdx, "superseded by later statement in the same batch")
			pending[slug] = i
		case prev.Op == OpAdd && out[i].Op == OpDelete:
			supersede(prevIdx, "added and removed within the same batch; nothing to store")
			supersede(i, "added and removed within the same batch; nothing to store")
			delete(pending, slug)
		case prev.Op == OpDelete && out[i].Op == OpAdd:
			out[i].Op = OpUpdate
			out[i].TargetSlug = prev.TargetSlug
			out[i].TargetName = prev.TargetName
			out[i].Reason = "batch delete and re-add collapsed to one update"
			supersede(prevIdx, "superseded by re-add in the same batch (collapsed to update)")
			pending[slug] = i
		case prev.Op == OpDelete && out[i].Op == OpUpdate:
			supersede(prevIdx, "superseded by later update in the same batch")
			pending[slug] = i
		case prev.Op == OpUpdate && out[i].Op == OpDelete:
			supersede(prevIdx, "superseded by deletion in the same batch")
			pending[slug] = i
		case prev.Op == OpUpdate && out[i].Op == OpUpdate:
			supersede(prevIdx, "superseded by later update in the same batch")
			pending[slug] = i
		case out[i].Op == OpDelete && prev.Op == OpDelete:
			supersede(i, "already proposed for deletion in the same batch")
		default:
			pending[slug] = i
		}
	}
	return out
}

// --- Forget target resolution ---

// FindForgetTargets resolves a forget query to candidate memories:
// an exact slug/name match wins outright (all of them, if several
// memories slug-collide — ambiguity is the owner's to resolve, not
// first-wins); otherwise every memory whose name/description/body
// contains all the query's content tokens as whole tokens ("tea"
// does not match "steak"). An empty query matches nothing — forget
// never defaults to all.
func FindForgetTargets(existing []TypedMemory, query string) []TypedMemory {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil
	}
	slug := Slugify(q)
	var exact []TypedMemory
	for _, m := range existing {
		if Slugify(m.Name) == slug || strings.EqualFold(m.Name, q) {
			exact = append(exact, m)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	qTokens := contentTokens(q)
	if len(qTokens) == 0 {
		return nil
	}
	var out []TypedMemory
	for _, m := range existing {
		hay := contentTokens(m.Name + " " + m.Description + " " + currentBody(m.Body))
		if tokenSubset(qTokens, hay) {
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
	KeepName   string
	DropSlug   string
	DropName   string
	DropType   MemoryType
	Reason     string
	Similarity float64
}

// nearDuplicateSimilarity is the consolidation merge band: two
// memories this alike in BOTH description and body describe one
// fact twice.
const nearDuplicateSimilarity = 0.85

// survivorRank orders duplicate copies by what must not be lost:
// guidance/durable TYPE first (feedback guidance is never dropped
// for a user note, whatever the provenance), then owner provenance,
// then the copy carrying more body detail. Recency is only a
// tiebreak — touching a file must not flip the survivor.
func survivorRank(m TypedMemory) (typ, prov, bodyLen int) {
	switch m.Type {
	case TypeFeedback:
		typ = 4
	case TypeUser:
		typ = 3
	case TypeReference:
		typ = 2
	default:
		typ = 1
	}
	switch m.Provenance {
	case ProvenanceUser, "":
		prov = 3
	case ProvenanceMigrated:
		prov = 2
	default:
		prov = 1
	}
	return typ, prov, len([]rune(m.Body))
}

func survivorIs(a, b TypedMemory) bool { // is a the better survivor than b?
	at, ap, ab := survivorRank(a)
	bt, bp, bb := survivorRank(b)
	if at != bt {
		return at > bt
	}
	if ap != bp {
		return ap > bp
	}
	if ab != bb {
		return ab > bb
	}
	if !a.UpdatedAt.Equal(b.UpdatedAt) {
		return a.UpdatedAt.After(b.UpdatedAt)
	}
	return Slugify(a.Name) < Slugify(b.Name)
}

// ConsolidationPlan finds exact/near duplicates and stale memories
// deterministically. Exact means description AND current body both
// equal; near means both description and body similarity in the
// merge band with identical numeric tokens (empty on both sides is
// agreement) and negation parity. Either way a drop is proposed
// only in a direction that loses nothing: the dropped copy's
// description/body tokens must be a subset of the survivor's (a
// one-token substitution — Monday vs Tuesday in a long body — is a
// changed fact, not a duplicate, however high the similarity), its
// ## History tokens must survive in the keeper, and the keeper's
// type must rank at least the drop's. The survivor is the copy
// that loses least (type, provenance, detail), not merely the
// newest. Stale means drift-flagged project/reference, or a
// project memory untouched for longer than staleAfter —
// user/feedback memories are never dropped for staleness. Each
// memory is dropped at most once, and a survivor is never also
// dropped. Nothing is deleted here; the owner approves each drop.
func ConsolidationPlan(existing []TypedMemory, now time.Time, staleAfter time.Duration) []ConsolidationFinding {
	type prepared struct {
		descTokens, bodyTokens, historyTokens, allTokens, numeric map[string]bool
		negated                                                   bool
	}
	prep := make([]prepared, len(existing))
	for i, m := range existing {
		history := ""
		if idx := strings.Index(m.Body, "\n## History"); idx >= 0 {
			history = m.Body[idx:]
		}
		prep[i] = prepared{
			descTokens:    contentTokens(m.Description),
			bodyTokens:    contentTokens(currentBody(m.Body)),
			historyTokens: contentTokens(history),
			allTokens:     contentTokens(m.Description + " " + m.Body),
			numeric:       numericTokens(m.Description + " " + currentBody(m.Body)),
			negated:       negationRe.MatchString(m.Description + " " + currentBody(m.Body)),
		}
	}
	subsetOrEmpty := func(sub, super map[string]bool) bool {
		return len(sub) == 0 || tokenSubset(sub, super)
	}
	type pair struct {
		keep, drop int
		kind       string
		sim        float64
	}
	var pairs []pair
	for i := 0; i < len(existing); i++ {
		for j := i + 1; j < len(existing); j++ {
			a, b := existing[i], existing[j]
			exact := a.Description != "" && a.Body != "" &&
				strings.EqualFold(strings.TrimSpace(a.Description), strings.TrimSpace(b.Description)) &&
				strings.EqualFold(strings.TrimSpace(currentBody(a.Body)), strings.TrimSpace(currentBody(b.Body)))
			descSim := tokenSimilarity(prep[i].descTokens, prep[j].descTokens)
			bodySim := tokenSimilarity(prep[i].bodyTokens, prep[j].bodyTokens)
			near := descSim >= nearDuplicateSimilarity && bodySim >= nearDuplicateSimilarity &&
				tokenEqual(prep[i].numeric, prep[j].numeric) && prep[i].negated == prep[j].negated
			if !exact && !near {
				continue
			}
			// Directions in survivor-preference order; the first
			// direction that loses nothing wins. No such direction
			// (substitution difference, distinct history on the
			// would-be drop, guidance would be dropped) = no pair.
			directions := [][2]int{{i, j}, {j, i}}
			if survivorIs(b, a) {
				directions = [][2]int{{j, i}, {i, j}}
			}
			chosen := -1
			for di, d := range directions {
				keep, drop := d[0], d[1]
				keepType, _, _ := survivorRank(existing[keep])
				dropType, _, _ := survivorRank(existing[drop])
				if keepType < dropType {
					continue
				}
				if !exact && !(subsetOrEmpty(prep[drop].descTokens, prep[keep].descTokens) &&
					subsetOrEmpty(prep[drop].bodyTokens, prep[keep].bodyTokens)) {
					continue
				}
				if !subsetOrEmpty(prep[drop].historyTokens, prep[keep].allTokens) {
					continue
				}
				chosen = di
				break
			}
			if chosen < 0 {
				continue
			}
			keep, drop := directions[chosen][0], directions[chosen][1]
			kind, sim := "near-duplicate", descSim
			if bodySim < sim {
				sim = bodySim
			}
			if exact {
				kind, sim = "exact-duplicate", 1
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
		// Reason is embedded in the proposal body: a secret-shaped
		// survivor name is redacted, never copied (fix round 2).
		reason := fmt.Sprintf("%s of %q", p.kind, existing[p.keep].Name)
		if _, refused := NeverStoreCategory(existing[p.keep].Name); refused {
			reason = p.kind + " of [redacted memory name]"
		}
		findings = append(findings, ConsolidationFinding{
			Kind: p.kind, KeepSlug: keepSlug, KeepName: existing[p.keep].Name,
			DropSlug: dropSlug, DropName: existing[p.drop].Name, DropType: existing[p.drop].Type,
			Reason:     reason,
			Similarity: p.sim,
		})
	}
	for _, m := range existing {
		slug := Slugify(m.Name)
		if dropped[slug] || kept[slug] {
			continue
		}
		// User/feedback facts never age or drift out via prune:
		// only project/reference memories are stale-droppable.
		if m.Type == TypeUser || m.Type == TypeFeedback {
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
