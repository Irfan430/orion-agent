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

// Keep/removal framing is structural (fix round 3, P1-2S), decided
// by analyzeFraming below: forget preceded within a window by any
// negator or aversion verb is keep-this, never removal; removal is
// only the bare imperative / no-longer shape. The extractor checks
// framing before these content-marker rules.
var heuristicRules = []heuristicRule{
	{regexp.MustCompile(`(?i)\b(my name is|i live in|i work as|i am from)\b|আমার নাম`), TypeUser, 0.9},
	{regexp.MustCompile(`(?i)\b(decided|decision|we will use|let'?s use|going with)\b|সিদ্ধান্ত`), TypeProject, 0.8},
	{regexp.MustCompile(`(?i)\b(i prefer|my preference|i like|i don'?t like|i hate|always|never|from now on)\b|পছন্দ|সবসময়`), TypeUser, 0.8},
}

// rememberPrefixRe strips remember-framing so the statement is
// the fact, not the request to store it: bare "remember that…",
// modal wrappers ("I want/must/need/should remember that…", fix
// round 4 P2), "keep in mind", "remind me that…", the fix
// round 5 P2 variants "help me remember that…" and
// "note that…/note: …", the fix round 6 P2 variants
// "just so you know, …", "for the record, …", "by the way, …"
// and "please note I …" (note + fact subject, no "that"), and
// the fix round 7 P2 variants "quick note: …", "FYI …",
// "heads up, …" and "keep this/that/it in mind: …", and the
// fix round 8 P2 residue "note to self: …", "reminder: …",
// "just a reminder, …", "important: …", "memo: …", "quick
// heads up, …" and "forgetfulness aside, …", and the fix
// round 9 P2 residue "small/gentle/friendly reminder, …",
// "just noting, …", "for future reference, …", "save/keep
// this: …" and "one thing: …", and the fix round 10 P2
// residue "tiny/brief reminder, …", "just a note / a small
// note: …", "bear in mind, …", "for your information, …",
// "worth noting / take note / also note, …", "one more
// thing / another thing: …", "do remember, …", and the
// fix round 11 P2 discourse markers "oh and …", "also,
// …", "incidentally/actually/well, …", "one last thing:
// …" and "PS: …" (the
// note/reminder/important/memo/noting/save/keep/thing heads
// require their separator, so an ordinary sentence starting
// with those words is not stripped; the reminder/note
// adjective is any single word, not an enumeration). Fix
// round 13 (P2): "quick one:", "one quick thing:",
// "brief thing:" (any adjective + thing with separator),
// "quick point/question:", "quick question aside,". Fix
// round 14 (P2): the framing head is structural —
// optional just/a/one + optional adjective + a framing
// noun (one/thing/point/aside/question/note/reminder) +
// optional "for you" + separator ("quick one for you:",
// "one quick one:", "just a quick one:", "side point:",
// "brief aside:"). Fix round 15 (P2): the head
// generalises — quantifiers (two/three things), up to
// two adjectives (very quick / tiny little / quick
// little), the word/heads-up nouns, an optional
// for-you-all/everyone tail, and a here-is/here's or
// for-you lead ("Quick one for you all:", "A very
// quick one:", "Two quick things:", "Brief word:",
// "Here is a small thing:", "Here's a quick one:",
// "For you, a quick one:"). Fix round 16 (P2): up to
// three adjective words ("A couple of quick things:"),
// FYI as a framing noun ("Quick FYI:", "Just an FYI:"),
// a wait/hey lead ("Wait, quick thing:", "Hey, quick
// one:"), and "While I remember:". Fix round 17 (P2):
// "While I still remember:", "Before I forget:", and a
// yo/listen/look lead ("Yo, quick one:", "Listen, quick
// thing:"). Fix round 19 (P2): "While that's in my
// head:", "While I have you:", "Before it slips out of
// my mind:", and any vocative lead ("Buddy/Cuz/Chief,
// quick one:"). Fix round 20 (P2): "Off the top of my
// head:", "Remind me later/tomorrow:", "Jot/Write/Note
// this down:", and the reversed "Quick one while I
// remember:" / "While I remember, quick one:". Fix
// round 18 (P2): "Before I forget it:",
// "While it's on my mind:", and a bro/mate/alright or
// stacked lead ("Bro, quick one:", "Okay listen, quick
// one:", "Look here, quick one:"). The separator is
// still required, so ordinary
// sentences are not stripped.
var rememberPrefixRe = regexp.MustCompile(`(?i)^(please\s+)?(?:(?:pin|bookmark|flag|stash|park|file|store|set|save|keep|tuck|mark|star|archive|seal|etch|lock|commit|burn|carve|engrave|guard|preserve|retain|memorise|memorize|hold|note)\s+(?:this|that|it)(?:\s+(?:down|away|aside|somewhere|handy|safe|well|forever|in))?(?:\s+(?:in|into|to|on)\s+(?:your\s+|my\s+|our\s+)?(?:memory|mind|brain|heart|head|stone))?(?:\s+(?:well|forever))?(?:\s+with\s+your\s+life)?(?:\s+for\s+(?:later|tomorrow|posterity|me|a\s+rainy\s+day))?\s*[:,—–-]\s*|(?:pin|bookmark|flag|stash|park|file|store|set|save|keep|tuck|mark|star|archive|seal|etch|lock|commit|burn|carve|engrave|guard|preserve|retain|memorise|memorize|hold|note)\s+(?:in|into|to|on)\s+(?:your\s+|my\s+|our\s+)?(?:memory|mind|brain|heart|head|stone)(?:\s+(?:this|that|it))?\s*[:,—–-]\s*|take\s+note\s+of\s+(?:this|that|it)\s*[:,—–-]\s*|(?:save|keep|pin|bookmark|flag|stash|park|file|store)\s+for\s+(?:later|posterity)\s*[:,—–-]\s*|for\s+later\s*[:,—–-]\s*|hold\s+(?:onto|on\s+to)\s+(?:this|that|it)\s*[:,—–-]\s*|(?:hang|cling)\s+(?:onto|on\s+to|to)\s+(?:this|that|it)\s*[:,—–-]\s*|keep\s+(?:a\s+)?hold\s+of\s+(?:this|that|it)\s*[:,—–-]\s*|note\s+for\s+(?:tomorrow|later|future\s+me)\s*[:,—–-]\s*|reminder\s+(?:for|to)\s+future\s+me\s*[:,—–-]\s*|(?:note\s+(?:for|to)\s+|for\s+)?future\s+me\s*[:,—–-]\s*|memory\s+jogger\s*[:,—–-]\s*|brain\s+dump\s*[:,—–-]\s*|before\s+it\s+escapes\s+(?:me|us)\s*[:,—–-]\s*|while\s+(?:it(?:'s|\s+is)|that(?:'s|\s+is))\s+(?:still\s+)?fresh\s*[:,—–-]\s*|oh(?:\s+and)?\s*[:,—–-]?\s*|also\s+note\s*[:,—–-]|(?:and\s+)?also(?:\s*[:,—–-]|\s+)|(?:[a-z]+\s+)?question\s+aside\s*[:,—–-]\s*|(?:off|from)\s+the\s+top\s+of\s+(?:my|our)\s+heads?\s*[:,—–-]\s*|remind\s+(?:me|us)\s+(?:later(?:\s+today)?|tomorrow|tonight|soon|afterwards?|in\s+the\s+(?:morning|evening|afternoon))\s*[:,—–-]\s*|(?:jot|write|note|scribble)\s+(?:(?:this|that|it)\s+down|down(?:\s+(?:this|that|it))?)\s*[:,—–-]\s*|while\s+(?:i|we)\s+(?:still\s+)?remember(?:\s+it)?(?:,\s*(?:[a-z]+\s+){0,2}(?:one|things?)\s*[:,—–-]\s*|\s*[:,—–-]\s*)|while\s+(?:it(?:'s|\s+is)|that(?:'s|\s+is))\s+(?:on|in)\s+(?:my|our)\s+(?:mind|head)\s*[:,—–-]\s*|while\s+(?:i|we)\s+have\s+(?:you|your\s+attention)\s*[:,—–-]\s*|while\s+you(?:'re|\s+are)\s+here\s*[:,—–-]\s*|before\s+(?:i|we)\s+forget(?:\s+(?:it|this|that))?\s*[:,—–-]\s*|before\s+it\s+slips\s+(?:out\s+of\s+)?(?:my|our)\s+(?:mind|head)\s*[:,—–-]\s*|(?:[a-z]+(?:\s+[a-z]+)?\s*,\s+|(?:bro|mate|alright|dude|fam|sis|man)\s+|(?:wait|hey|hi|hello|yo|listen|look|okay|ok|right|then|so)(?:\s+(?:here|up|listen|look|bro|mate|then|so))?\s*[:,—–-]\s*){0,2}(?:here(?:'s|\s+is)\s+|for\s+you\s*[:,—–-]\s*)?(?:just\s+)?(?:a\s+|an\s+|one\s+|two\s+|three\s+|another\s+)?(?:[a-z]+\s+){0,3}(?:one|things?|point|aside|question|note|reminder|word|fyi|heads[ -]up)(?:\s+for\s+(?:you(?:\s+all)?|everyone|everybody))?(?:\s+while\s+(?:i|we)\s+(?:still\s+)?remember(?:\s+it)?|\s+before\s+(?:i|we)\s+forget(?:\s+(?:it|this|that))?)?\s*[:,—–-]\s*|one\s+(?:[a-z]+\s+)?thing\s*[:,—–-]?\s*|speaking\s+of\s+which\s*[:,—–-]?\s*|(?:incidentally|actually|well|right|okay|ok|so|now)\s*[:,—–-]|(?:one\s+last\s+thing|last\s+thing)\s*[:,—–-]|p\.?s\.?\s*[:,—–-]|just so you know|for the record|by the way|for future reference\s*[:,—–-]|for your information\s*[:,—–-]|bear in mind|(?:worth noting|take note|also note)\s*[:,—–-]|(?:just\s+)?noting\s*[:,—–-]|(?:save|keep)\s+(?:this|that|it)\s*[:,—–-]|(?:save|keep)\s*[:,—–-]\s*|(?:one(?:\s+more)?\s+thing|another thing)\s*[:,—–-]|note to self\s*[:,—–-]?|memo(?:\s+to self)?\s*[:,—–-]|(?:just\s+)?(?:a\s+)?(?:[a-z]+\s+)?reminder\s*[:,—–-]|(?:just\s+)?(?:a\s+)?(?:[a-z]+\s+)?note\s*[:,—–-]|important(?:\s+note)?\s*[:,—–-]|forgetfulness aside\s*[:,—–-]?|(?:a\s+)?quick[ -]note|fyi|(?:(?:just|quick)\s+)?(?:a\s+)?heads[ -]up|keep\s+(?:this|that|it)\s+in mind|help\s+me\s+(?:to\s+)?remember(?:ing)?|note(?:\s+that|\s*:)|(?:(?:i|we)\s+)?(?:(?:want|need|must|should|will|would\s+like|have|ought|try|hope|wish)\s+(?:to\s+)?)?(?:do\s+)?(?:remember(?:ing)?|keep in mind|remind me))(\s+that)?\s*[:,—–-]?\s*`)

// forgettingBadRe / terribleForgetRe: "Forgetting that <fact>
// would be terrible" and "It would be terrible to forget that
// <fact>" are keep-framing; the fact is captured without the
// aversion tail, so an unchanged fact NOOPs instead of updating
// the memory into the framed sentence (fix round 4, P2).
var forgettingBadRe = regexp.MustCompile(`(?i)^forgetting\s+(?:that\s+)?(.+?)\s+(?:(?:would be|is|was)\s+(?:terrible|awful|bad|sad|a shame|a pity|unfortunate|horrible|dreadful|not an option|no option)|isn'?t an option)\b.*$`)
var terribleForgetRe = regexp.MustCompile(`(?i)^it would be\s+(?:terrible|awful|bad|sad|a shame|a pity|unfortunate|horrible|dreadful)(?:\s+for me)?\s+to forget\s+(?:that\s+)?(.+)$`)

// lostForgetRe: "I'd be lost if I forgot that <fact>" is
// keep-framing (fix round 6, P2); the fact follows forgot.
var lostForgetRe = regexp.MustCompile(`(?i)^i(?:'d| would| will)? be lost if i forgot\s+(?:that\s+)?(.+)$`)

// beforeForgetRe: "Before I forget it: <fact>" is keep
// framing (fix round 18, P2); the generic forget scan
// would otherwise capture "it: <fact>" as the fact.
var beforeForgetRe = regexp.MustCompile(`(?i)^before\s+(?:i|we)\s+forget(?:\s+(?:it|this|that))?\s*[:,—–-]\s*(.+)$`)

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
			// Framing first: keep-this (negated/aversive forget,
			// remember) and removal (bare imperative forget,
			// no-longer) sentences are candidates whose statement
			// keeps the framing decision resolution needs.
			framing := analyzeFraming(stmt)
			type ruleMatch struct {
				typ        MemoryType
				confidence float64
			}
			var match *ruleMatch
			switch {
			case framing.keep:
				match = &ruleMatch{TypeUser, 0.95}
			case framing.removal:
				match = &ruleMatch{TypeUser, 0.9}
			default:
				for _, rule := range heuristicRules {
					if rule.re.MatchString(stmt) {
						match = &ruleMatch{rule.typ, rule.confidence}
						break
					}
				}
			}
			if match == nil {
				continue
			}
			clean := stripKeepFraming(stmt)
			if len(strings.Fields(clean)) < 3 {
				clean = stmt
			}
			key := strings.ToLower(clean)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, Candidate{
				Title:      DeriveTitle(clean),
				Statement:  clean,
				Type:       match.typ,
				Confidence: match.confidence,
				Source:     "heuristic",
				TurnRef:    turn.Ref,
			})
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
	return neverStoreCategory(text, true)
}

// NeverStoreCategoryWithoutMnemonic is NeverStoreCategory without
// the mnemonic word-run detector, for pair-concatenation checks
// in proposal validation: joining two fields manufactures word
// runs out of innocent prose and the pipeline's own redaction
// notes, which must not refuse a legitimate proposal (fix round
// 3). Individual fields are always checked with the full
// detector, mnemonic included; split-token/label secrets across
// fields are still caught here.
func NeverStoreCategoryWithoutMnemonic(text string) (category string, refused bool) {
	return neverStoreCategory(text, false)
}

func neverStoreCategory(text string, includeMnemonic bool) (category string, refused bool) {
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
	// Value-verb shapes state a value with no label at all
	// ("4821 unlocks my phone", "sunshine logs me into the wifi").
	if valueVerbRefuses(text) {
		return "credential", true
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
	if includeMnemonic && mnemonicLike(text) {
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

// Similarity thresholds are for TARGETING only (which memory a
// candidate is about, and whether a removal matches one). NOOP is
// never similarity-based (fix round 3, P1-3S): isDuplicate decides
// it strictly, and anything merely similar proposes UPDATE.
const (
	updateSimilarity = 0.45
	deleteSimilarity = 0.35
)

// --- Keep/removal framing (structural, fix round 3 P1-2S) ---
//
// Forget preceded within a bounded window by ANY negator or
// aversion verb (never/not/can't/cannot/mustn't/shouldn't/hate/
// afraid/afford/…) is keep-this phrasing: never removal, never a
// negation flip. Removal is only the bare imperative shape
// (forget/remove/delete at the head of the clause, please/want-to/
// remember-to wrappers) or no-longer phrasing, with no negator or
// aversion verb in the window. Any other forget ("try to forget",
// "I forget…") is non-removal framing. This is a window rule, not
// an enumeration of keep phrases: the next ordinary negated or
// aversive verb phrase cannot walk around it.

type framing struct {
	keep    bool
	removal bool
	fact    string // statement with framing stripped, when extractable
}

// negatorAversionWords: any of these in the window before forget
// (or remove/delete) makes it keep-this. Contractions are
// normalised to "… not" before tokenising, so mustn't/shouldn't/
// can't all arrive as the negator "not".
var negatorAversionWords = map[string]bool{
	"never": true, "not": true, "no": true, "none": true,
	"nobody": true, "nothing": true, "nowhere": true,
	"neither": true, "nor": true, "hate": true, "hates": true,
	"hated": true, "afraid": true, "fear": true, "fears": true,
	"feared": true, "scared": true, "dread": true, "dreads": true,
	"dreaded": true, "reluctant": true, "unwilling": true,
	"refuse": true, "refuses": true, "refused": true,
	"avoid": true, "avoids": true, "avoided": true,
	"afford": true, "bear": true, "unable": true,
	"impossible": true, "না": true, "নয়": true,
}

// imperativePrefixWords may precede a bare imperative forget/
// remove/delete without changing its shape ("please forget…",
// "I want to forget…", "remember to forget…", "let me forget…").
var imperativePrefixWords = map[string]bool{
	"please": true, "just": true, "now": true, "kindly": true,
	"remember": true, "to": true, "want": true, "wants": true,
	"need": true, "needs": true, "going": true, "i": true,
	"we": true, "you": true, "let": true, "me": true,
	"us": true, "help": true,
}

var negationRe = regexp.MustCompile(`(?i)\b(not|no|never|cannot|\w+n'?t)\b|(?:^|\s)(?:না|নয়)(?:\s|$|[।,.])`)

// clauseWords tokenises a statement for framing analysis:
// lowercase words, contractions normalised ("can't" → "can not",
// "mustn't" → "must not"), clause boundaries kept as markers.
func clauseWords(stmt string) []string {
	s := strings.ToLower(stmt)
	s = strings.ReplaceAll(s, "’", "'")
	s = strings.ReplaceAll(s, "can't", "can not")
	s = strings.ReplaceAll(s, "cannot", "can not")
	s = strings.ReplaceAll(s, "won't", "will not")
	s = strings.ReplaceAll(s, "shan't", "shall not")
	s = strings.ReplaceAll(s, "n't", " not")
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, string(cur))
			cur = nil
		}
	}
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
			cur = append(cur, r)
		case strings.ContainsRune(",;:!?।.", r):
			flush()
			out = append(out, string(r))
		default:
			flush()
		}
	}
	flush()
	return out
}

func isClauseBoundary(tok string) bool {
	return len(tok) == 1 && strings.ContainsRune(",;:!?।.", []rune(tok)[0])
}

// negatorAversionBefore reports whether a negator/aversion word
// appears within the bounded window before tokens[idx], in the
// same clause.
func negatorAversionBefore(tokens []string, idx int) bool {
	words := 0
	for i := idx - 1; i >= 0 && words < 8; i-- {
		if isClauseBoundary(tokens[i]) {
			return false
		}
		words++
		if negatorAversionWords[tokens[i]] {
			return true
		}
	}
	return false
}

// imperativeShape reports whether tokens[idx] heads its clause
// modulo imperative prefix words.
func imperativeShape(tokens []string, idx int) bool {
	for i := idx - 1; i >= 0; i-- {
		if isClauseBoundary(tokens[i]) {
			return true
		}
		if !imperativePrefixWords[tokens[i]] {
			return false
		}
	}
	return true
}

var forgetWordRe = regexp.MustCompile(`(?i)\bforget(?:ting)?\b`)

// factAfterWord extracts the text after the nth occurrence of a
// verb pattern, stripping leading that/about and punctuation.
func factAfterWord(stmt string, re *regexp.Regexp, occurrence int) string {
	locs := re.FindAllStringIndex(stmt, -1)
	if occurrence >= len(locs) {
		return ""
	}
	rest := strings.TrimSpace(stmt[locs[occurrence][1]:])
	rest = strings.TrimLeft(rest, " :,-")
	for _, prefix := range []string{"that ", "about "} {
		if strings.HasPrefix(strings.ToLower(rest), prefix) {
			rest = strings.TrimSpace(rest[len(prefix):])
		}
	}
	return strings.TrimSpace(rest)
}

// bengaliFramingRe is the Bengali framing head (fix round
// 14, P2): একটা/আরেকটা + optional ছোট/ছোট্ট/বড় adjective +
// কথা/জিনিস/ব্যাপার, or ছোট্ট/ছোট একটা কথা — "একটা ছোট
// কথা, …" and "ছোট্ট একটা কথা, …" strip to the fact like
// the round-8 একটা কথা head. Fix round 16 (P2): the
// urgent/needed adjectives জরুরি/দরকারি/প্রয়োজনীয়
// ("একটা জরুরি কথা, …", "আরেকটা কথা, …").
var bengaliFramingRe = regexp.MustCompile(`^(?:(?:একটা|আরেকটা)\s+(?:(?:ছোট্ট|ছোট|বড়|গুরুত্বপূর্ণ|জরুরি|দরকারি|প্রয়োজনীয়)\s+)?|(?:ছোট্ট|ছোট|জরুরি)\s+একটা\s+)(?:কথা|জিনিস|ব্যাপার)(?:\s+বলি)?\s*[:,—–-]?\s*`)

// bengaliFact extracts the fact from a Bengali keep/removal
// statement: after যে when present, else after the first comma
// ("আমি ভুলে যেতে চাই না, <fact>"), else the statement with a
// known framing prefix stripped.
func bengaliFact(stmt string) string {
	if idx := strings.Index(stmt, "যে "); idx >= 0 {
		return strings.TrimSpace(stmt[idx+len("যে "):])
	}
	if loc := bengaliFramingRe.FindStringIndex(stmt); loc != nil {
		if fact := strings.TrimSpace(stmt[loc[1]:]); fact != "" {
			return fact
		}
	}
	if idx := strings.Index(stmt, ","); idx >= 0 {
		if fact := strings.TrimSpace(stmt[idx+1:]); fact != "" {
			return fact
		}
	}
	fact := stmt
	for _, prefix := range []string{
		"একটা কথা বলি", "একটা কথা", "একটা জিনিস",
		"আরেকটা জিনিস", "একটা ব্যাপার", "শোনো", "শুনো", "শোন",
		"আমি ভুলে যেতে চাই না", "আমি ভুলতে চাই না", "ভুলে যেতে চাই না",
		"ভুলতে চাই না", "আমি মনে রাখতে চাই", "মনে রাখতে চাই",
		"মনে রাখবেন", "মনে রাখবে", "মনে রাখিস", "মনে রাখো", "মনে রেখো",
		"খেয়াল রাখবেন", "খেয়াল রাখবে", "খেয়াল রেখো", "খেয়াল রাখো",
		"জেনে রাখবেন", "জেনে রাখবে", "জেনে রাখিস", "জেনে রাখো", "জেনে রেখো",
		"মাথায় রাখবেন", "মাথায় রাখবে", "মাথায় রাখিস", "মাথায় রাখো", "মাথায় রেখো",
		"ভুলে যাও", "ভুলে যান", "ভুলে যা",
		"আমি ভুলতে চাই", "ভুলতে চাই", "মুছে ফেলো", "মুছে দাও",
		"সরিয়ে ফেলো", "বাদ দাও",
	} {
		if strings.HasPrefix(fact, prefix) {
			fact = strings.TrimSpace(strings.TrimPrefix(fact, prefix))
			break
		}
	}
	return strings.TrimLeft(fact, " :,-")
}

// noteSubjectFact strips "please note I …" / "note I …" framing
// (note + fact subject, no "that"): RE2 has no lookahead, so the
// subject word is checked by hand and kept in the fact.
func noteSubjectFact(stmt string) (string, bool) {
	fields := strings.Fields(stmt)
	i := 0
	if len(fields) > 0 && strings.EqualFold(fields[0], "please") {
		i++
	}
	if len(fields) <= i+1 || !strings.EqualFold(fields[i], "note") {
		return "", false
	}
	switch strings.ToLower(fields[i+1]) {
	case "i", "we", "my", "the", "this":
	default:
		return "", false
	}
	// "Note this down: <fact>" is jot-down framing
	// (fix round 20, P2), not a note-subject fact;
	// rememberPrefixRe strips it whole.
	if len(fields) > i+2 &&
		strings.HasPrefix(strings.ToLower(fields[i+2]), "down") {
		return "", false
	}
	// "Note this well/in memory/forever: <fact>" is
	// destination framing (fix round 25, P2), not a
	// note-subject fact; rememberPrefixRe strips it.
	if len(fields) > i+2 {
		switch strings.Trim(strings.ToLower(fields[i+2]), ":,") {
		case "well", "forever", "in", "into", "to", "on",
			"away", "aside", "safe", "handy":
			return "", false
		}
	}
	// Fact starts at the subject word in the original text.
	rest := stmt
	for n := 0; n <= i; n++ {
		idx := strings.Index(rest, fields[n])
		rest = rest[idx+len(fields[n]):]
	}
	return strings.TrimSpace(rest), true
}

// analyzeFraming decides keep vs removal vs neither for one
// statement, structurally (see the section comment).
// keepFramingRe: will/must-always-remember and
// never-part-with / never-lose-track keep framing
// (fix round 27, P2): the fact follows, so an
// unchanged fact NOOPs instead of updating.
var keepFramingRe = regexp.MustCompile(`(?i)^(?:(?:i|we)\s+(?:will|must|shall|should|can|could|would)\s+(?:always\s+|forever\s+)?remember|always\s+remember|(?:i|we)\s+(?:could|can|would|will)\s+never\s+part\s+with|never\s+part\s+with|never\s+lose\s+track\s+of|(?:i|we)\s+(?:could|can|would|will)\s+never\s+lose\s+track\s+of)\s+(?:the\s+fact\s+that\s+|that\s+)?(.+)$`)

func analyzeFraming(stmt string) framing {
	tokens := clauseWords(stmt)
	if m := keepFramingRe.FindStringSubmatch(stmt); m != nil {
		return framing{keep: true, fact: strings.TrimSpace(m[1])}
	}
	// Forgetting-would-be-terrible keep framing.
	if m := forgettingBadRe.FindStringSubmatch(stmt); m != nil {
		return framing{keep: true, fact: strings.TrimSpace(m[1])}
	}
	if m := terribleForgetRe.FindStringSubmatch(stmt); m != nil {
		return framing{keep: true, fact: strings.TrimSpace(m[1])}
	}
	if m := lostForgetRe.FindStringSubmatch(stmt); m != nil {
		return framing{keep: true, fact: strings.TrimSpace(m[1])}
	}
	if m := beforeForgetRe.FindStringSubmatch(stmt); m != nil {
		return framing{keep: true, fact: strings.TrimSpace(m[1])}
	}
	// Bengali একটা কথা/একটা জিনিস framing (fix rounds 8-9,
	// P2), আরেকটা জিনিস/একটা ব্যাপার/শোনো (fix round 10,
	// P2), and একটা ছোট কথা/ছোট্ট একটা কথা (fix round 14,
	// P2): "<head>, <fact>" is keep-this.
	if bengaliFramingRe.MatchString(stmt) ||
		strings.HasPrefix(stmt, "শোনো") ||
		strings.HasPrefix(stmt, "শুনো") {
		return framing{keep: true, fact: bengaliFact(stmt)}
	}
	// Bengali keep/removal shapes (fix round 4, P2): মনে রাখা /
	// ভুলতে চাই না is keep, ভুলে যাও / ভুলতে চাই / মুছে ফেলো is
	// removal, with the fact extracted either way.
	if strings.Contains(stmt, "মনে রা") || strings.Contains(stmt, "মনে রে") ||
		strings.Contains(stmt, "খেয়াল রে") || strings.Contains(stmt, "খেয়াল রা") ||
		strings.Contains(stmt, "জেনে রা") || strings.Contains(stmt, "জেনে রে") ||
		strings.Contains(stmt, "মাথায় রা") || strings.Contains(stmt, "মাথায় রে") {
		return framing{keep: true, fact: bengaliFact(stmt)}
	}
	if strings.Contains(stmt, "ভুল") {
		if strings.Contains(stmt, " না") || strings.Contains(stmt, "না।") ||
			strings.Contains(stmt, "না,") {
			return framing{keep: true, fact: bengaliFact(stmt)}
		}
		if strings.Contains(stmt, "ভুলে যাও") || strings.Contains(stmt, "ভুলে যান") ||
			strings.Contains(stmt, "ভুলতে চাই") {
			return framing{removal: true, fact: bengaliFact(stmt)}
		}
	}
	for _, phrase := range []string{"মুছে ফেলো", "মুছে দাও", "সরিয়ে ফেলো", "বাদ দাও"} {
		if strings.Contains(stmt, phrase) {
			return framing{removal: true, fact: bengaliFact(stmt)}
		}
	}
	// Forget: first occurrence decides.
	forgetOccurrence := 0
	for i, tok := range tokens {
		if tok != "forget" && tok != "forgetting" {
			continue
		}
		fact := factAfterWord(stmt, forgetWordRe, forgetOccurrence)
		switch {
		case negatorAversionBefore(tokens, i):
			return framing{keep: true, fact: fact}
		case tok == "forget" && imperativeShape(tokens, i):
			return framing{removal: true, fact: fact}
		default:
			// Non-imperative forget is never removal.
			return framing{keep: true, fact: fact}
		}
	}
	// No-longer shapes are removal in themselves (their own
	// no/not is the shape, not a negator in the window).
	for i, tok := range tokens {
		if i+1 < len(tokens) &&
			((tok == "no" && tokens[i+1] == "longer") ||
				(tok == "not" && tokens[i+1] == "anymore") ||
				(tok == "আর" && tokens[i+1] == "না")) {
			if negatorAversionBefore(tokens, i) {
				return framing{keep: true, fact: stmt}
			}
			fact := regexp.MustCompile(`(?i)\b(no longer|not anymore)\b|আর না`).ReplaceAllString(stmt, "")
			return framing{removal: true, fact: strings.Join(strings.Fields(fact), " ")}
		}
	}
	// Remove/delete and past-removal verbs.
	for i, tok := range tokens {
		switch tok {
		case "remove", "delete", "erase", "removed", "deleted", "stopped", "quit":
		default:
			continue
		}
		if negatorAversionBefore(tokens, i) {
			return framing{keep: true, fact: stmt}
		}
		return framing{removal: true, fact: stmt}
	}
	// Remember framing is keep-this.
	if fact, ok := noteSubjectFact(stmt); ok {
		return framing{keep: true, fact: fact}
	}
	if loc := rememberPrefixRe.FindStringIndex(stmt); loc != nil {
		return framing{keep: true, fact: strings.TrimSpace(stmt[loc[1]:])}
	}
	if strings.Contains(strings.ToLower(stmt), "keep in mind") {
		return framing{keep: true, fact: stmt}
	}
	return framing{}
}

// stripKeepFraming renders a statement for candidate storage:
// keep framing is stripped to the fact; removal framing is kept
// as a bare "forget <fact>" so resolution still sees removal.
func stripKeepFraming(stmt string) string {
	f := analyzeFraming(stmt)
	switch {
	case f.removal:
		if len(strings.Fields(f.fact)) >= 2 && !strings.EqualFold(f.fact, stmt) {
			return "forget " + f.fact
		}
		return stmt
	case f.keep:
		if len(strings.Fields(f.fact)) >= 3 {
			return f.fact
		}
		return stmt
	default:
		return stmt
	}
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

// seqContiguous reports whether sub appears as a contiguous run in
// super, in order.
func seqContiguous(sub, super []string) bool {
	return len(seqContiguousStarts(sub, super)) > 0
}

// seqContiguousStarts returns every start index where sub appears
// as a contiguous ordered run in super.
func seqContiguousStarts(sub, super []string) []int {
	if len(sub) == 0 || len(sub) > len(super) {
		return nil
	}
	var starts []int
	for i := 0; i+len(sub) <= len(super); i++ {
		if seqEqual(sub, super[i:i+len(sub)]) {
			starts = append(starts, i)
		}
	}
	return starts
}

// Containment NOOP is an ALLOWLIST, not a qualifier denylist
// (fix round 5, P1-3U): the round-4 qualifier/modal lists were
// enumerations the next ordinary sentence walked around
// (must/should, generally/normally/typically, only-on-Sundays,
// when-sick, trying/needs/supposed/wishes, gave-up/avoids/hates).
// Now a contained statement NOOPs only when EVERY token outside
// the contained span is allowlisted subject/framing grammar —
// subject pronoun or name, article, copula, framing word — and
// the auxiliary/modal grammar inside the span matches the
// candidate's. Any other outside token (qualifier, modal, scope,
// anything) is a changed fact and proposes UPDATE for the owner,
// never a silent NOOP. There is no qualifier list to walk around.
// Subject/possessive identity must also MATCH (fix round 6,
// P1-3V): identity tokens join the matched sequence, so
// "Alice/Mother/He prefers…" never NOOPs against "I prefer…"
// and "at his home" never NOOPs against "at home"; the only
// equivalence is the owner (I/me/Irfan/user/owner/আমি).

// outsideSpanAllowlist is the complete set of tokens that may sit
// outside a contained span without changing what the memory
// asserts: subject pronouns/role nouns, possessive subject
// framing, articles, copula, and framing words. Bengali subject
// pronouns included. Anything else outside the span refuses the
// NOOP.
var outsideSpanAllowlist = map[string]bool{
	// Subject pronouns and role nouns.
	"i": true, "you": true, "he": true, "she": true, "it": true,
	"we": true, "they": true, "me": true, "him": true,
	"her": true, "us": true, "them": true,
	"user": true, "owner": true,
	"আমি": true, "তুমি": true, "আপনি": true, "সে": true,
	"তিনি": true, "আমরা": true, "তারা": true,
	// Possessive/demonstrative subject framing.
	"my": true, "your": true, "his": true, "their": true,
	"our": true, "mine": true, "yours": true, "hers": true,
	"ours": true, "theirs": true, "this": true, "that": true,
	"these": true, "those": true,
	"আমার": true, "তোমার": true, "তার": true,
	// Articles.
	"the": true, "a": true, "an": true,
	// Copula.
	"am": true, "is": true, "are": true, "was": true,
	"were": true, "be": true, "been": true, "being": true,
	// Framing words.
	"note": true, "reminder": true, "fact": true,
}

// auxModalTokens is the closed class of auxiliary/modal grammar.
// These are never allowlisted outside a span, and inside a span
// their multiset must match between candidate and memory: a
// modal/aspect difference (will/must/has…) is a changed fact even
// when the content tokens match, while the same modal on both
// sides is the same fact. This is grammar, not a qualifier
// enumeration: open-class qualifiers are refused by the
// allowlist itself, whatever word they are.
var auxModalTokens = map[string]bool{
	"will": true, "would": true, "shall": true, "can": true,
	"could": true, "must": true, "should": true, "may": true,
	"might": true, "ought": true, "has": true, "have": true,
	"had": true, "do": true, "does": true, "did": true,
}

// dupToken is one raw token for duplicate judgement: original
// case (name detection), lowercase, light stem, and whether it
// is a content token (not a stopword).
type dupToken struct {
	orig    string
	lower   string
	stem    string
	content bool
}

func dupTokens(text string) []dupToken {
	var out []dupToken
	// Marks stay inside tokens so Bengali words (vowel signs are
	// combining marks) survive whole, as in clauseWords.
	for _, w := range strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	}) {
		lower := strings.ToLower(w)
		stem := lower
		if len(stem) > 3 && strings.HasSuffix(stem, "s") && !strings.HasSuffix(stem, "ss") {
			stem = stem[:len(stem)-1]
		}
		out = append(out, dupToken{orig: w, lower: lower, stem: stem, content: !stopwords[lower]})
	}
	return out
}

// nameClassToken reports whether a token outside the span can be
// the subject name: capitalised (not all-caps), letter-only, not
// auxiliary/modal grammar, and not an -ly adverb shape. At most
// one such token may sit before the span, in subject position;
// a qualifier beside the name ("Irfan generally…", "Sometimes
// Irfan…") is a second outside token and refuses the NOOP.
func nameClassToken(t dupToken) bool {
	if !t.content || auxModalTokens[t.lower] || strings.HasSuffix(t.lower, "ly") {
		return false
	}
	r := []rune(t.orig)
	if len(r) < 2 || !unicode.IsUpper(r[0]) || t.orig == strings.ToUpper(t.orig) {
		return false
	}
	for _, c := range r {
		if !unicode.IsLetter(c) {
			return false
		}
	}
	return true
}

// identityToken maps a subject/object pronoun, possessive, or
// demonstrative to the identity it asserts, for containment
// matching (fix round 6, P1-3V): these tokens are stopwords, so
// without this a contained span never sees them and any subject
// outside the span was allowlisted as framing — "Alice/Mother/He
// prefers…" NOOPed against "I prefer…", and "at his home" NOOPed
// against "at home". Identity tokens join the matched sequence
// itself, so a subject/possessive must MATCH the candidate's,
// not merely be allowlisted. The only equivalence is the owner:
// I/me/Irfan/user/owner/আমি (possessive my/mine/আমার). A
// subjectless fragment asserts no identity and still NOOPs
// against its memory; every other identity is its own.
func identityToken(t dupToken) (string, bool) {
	switch t.lower {
	case "i", "me", "irfan", "user", "owner", "আমি":
		return "\x00owner", true
	case "my", "mine", "আমার":
		return "\x00owner-poss", true
	case "your", "yours":
		return "\x00you-poss", true
	case "his":
		return "\x00his-poss", true
	case "her", "hers":
		return "\x00her", true
	case "their", "theirs":
		return "\x00their-poss", true
	case "our", "ours":
		return "\x00our-poss", true
	case "you", "he", "she", "we", "they", "him", "us", "them",
		"it", "this", "that", "these", "those":
		return "\x00" + t.lower, true
	}
	return "", false
}

// containmentAllowlisted reports whether the candidate's content
// sequence is contained in the field's at some position with
// only allowlisted tokens outside the span (see the section
// comment), matching auxiliary/modal grammar inside it, and
// matching subject/possessive identity (identityToken).
func containmentAllowlisted(stmt, field string) bool {
	stmtToks, fieldToks := dupTokens(stmt), dupTokens(field)
	var stmtSeq, fieldSeq []string
	var fieldRaw []int // raw index of each field content token
	for _, t := range stmtToks {
		if id, ok := identityToken(t); ok {
			stmtSeq = append(stmtSeq, id)
		} else if t.content {
			stmtSeq = append(stmtSeq, t.stem)
		}
	}
	for i, t := range fieldToks {
		if id, ok := identityToken(t); ok {
			fieldSeq = append(fieldSeq, id)
			fieldRaw = append(fieldRaw, i)
		} else if t.content {
			fieldSeq = append(fieldSeq, t.stem)
			fieldRaw = append(fieldRaw, i)
		}
	}
	if len(stmtSeq) == 0 {
		return false
	}
	stmtAux := map[string]int{}
	for _, t := range stmtToks {
		if auxModalTokens[t.lower] {
			stmtAux[t.lower]++
		}
	}
	for _, start := range seqContiguousStarts(stmtSeq, fieldSeq) {
		spanStart := fieldRaw[start]
		// Auxiliary/modal grammar immediately before the first
		// span token belongs to the span ("Irfan will prefer…"
		// vs candidate "I will prefer…"): expand over it so
		// the aux-multiset match below judges it, instead of
		// the outside-span allowlist refusing a matched modal.
		for spanStart > 0 && auxModalTokens[fieldToks[spanStart-1].lower] {
			spanStart--
		}
		spanEnd := fieldRaw[start+len(stmtSeq)-1]
		clean := true
		names := 0
		for _, t := range fieldToks[:spanStart] {
			switch {
			case outsideSpanAllowlist[t.lower] || outsideSpanAllowlist[t.stem]:
			case nameClassToken(t) && names == 0:
				names++
			default:
				clean = false
			}
			if !clean {
				break
			}
		}
		if clean {
			// After the span only allowlisted grammar may
			// follow: scope/detail tokens ("only on
			// Sundays", "when sick", "with ginger") are
			// changed facts.
			for _, t := range fieldToks[spanEnd+1:] {
				if !outsideSpanAllowlist[t.lower] && !outsideSpanAllowlist[t.stem] {
					clean = false
					break
				}
			}
		}
		if !clean {
			continue
		}
		// Auxiliary/modal grammar inside the span must match
		// the candidate's exactly (multiset): will/must/has
		// on one side only is a changed fact.
		fieldAux := map[string]int{}
		for _, t := range fieldToks[spanStart : spanEnd+1] {
			if auxModalTokens[t.lower] {
				fieldAux[t.lower]++
			}
		}
		if len(fieldAux) != len(stmtAux) {
			continue
		}
		match := true
		for tok, n := range stmtAux {
			if fieldAux[tok] != n {
				match = false
				break
			}
		}
		if match {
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
// memory already says — the only NOOP case, and strictly so (fix
// round 3, P1-3S): exact ordered token equality (normalised:
// case, punctuation, stopwords, light stemming) with the
// description or a current-body line, or strict ordered
// containment — the statement's token sequence appears as a
// contiguous ordered run inside the field (a body line must also
// be mostly covered, so a short statement inside a long line is
// not identity), with ONLY allowlisted subject/framing grammar
// outside the contained span, matching auxiliary/modal grammar
// inside it (fix round 5, P1-3U: the allowlist replaces the
// round-4 qualifier denylist — any other outside token,
// qualifier/modal/scope/anything, is a changed fact), and
// matching subject/possessive identity (fix round 6, P1-3V:
// I<->Irfan equivalence only) — with
// negation parity per matched field/line and numeric agreement.
// There is no similarity-based NOOP and no relation-marker
// list: reordered, role-reversed, or merely similar statements
// are changed facts and propose UPDATE for the owner, never a
// silent NOOP.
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
		// Negation parity is per matched field/line: a negated
		// body line must not NOOP its positive restatement.
		if negationRe.MatchString(stmt) != negationRe.MatchString(f.text) {
			continue
		}
		// Exact equality and containment both go through the
		// outside-span allowlist: a qualifier/modal/scope
		// token outside the span, or auxiliary grammar that
		// differs inside it, is a changed fact (fix round 5,
		// P1-3U). Identical statements carry the same tokens
		// on both sides and still NOOP.
		if containmentAllowlisted(stmt, f.text) {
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
	framing := analyzeFraming(stmt)
	matchStmt := stmt
	if (framing.keep || framing.removal) && len(strings.Fields(framing.fact)) >= 2 {
		// Match on the fact, not the framing: keep phrasing must
		// not read as a negation flip, removal phrasing must not
		// dilute the match.
		matchStmt = framing.fact
	}
	if framing.keep && len(strings.Fields(framing.fact)) >= 2 {
		// A keep-framed candidate carries the fact itself, so
		// an ADD/UPDATE proposal stores the fact, never the
		// framing sentence ("মনে রাখবে, …" / "just so you
		// know, …" added verbatim, fix round 6 P2).
		res.Candidate.Statement = framing.fact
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

	if framing.removal {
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
		// The resolved candidate carries the unframed fact for
		// keep framing; the working set must match what a
		// proposal would store.
		c = res.Candidate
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
// description/body token sequences must be ordered-contained in
// the survivor's (order-sensitive, fix round 3: a one-token
// substitution — Monday vs Tuesday — or a role reversal — "Alice
// hired Bob" vs "Bob hired Alice" — is a changed fact, not a
// duplicate, however high the token similarity), its ## History
// sequence must survive in the keeper, and the keeper's
// type must rank at least the drop's. The survivor is the copy
// that loses least (type, provenance, detail), not merely the
// newest. Stale means drift-flagged project/reference, or a
// project memory untouched for longer than staleAfter —
// user/feedback memories are never dropped for staleness. Each
// memory is dropped at most once, and a survivor is never also
// dropped. Nothing is deleted here; the owner approves each drop.
func ConsolidationPlan(existing []TypedMemory, now time.Time, staleAfter time.Duration) []ConsolidationFinding {
	type prepared struct {
		descTokens, bodyTokens, numeric map[string]bool
		descSeq, bodySeq                []string
		historySeq, allSeq              []string
		negated                         bool
	}
	prep := make([]prepared, len(existing))
	for i, m := range existing {
		history := ""
		if idx := strings.Index(m.Body, "\n## History"); idx >= 0 {
			history = m.Body[idx:]
		}
		historySeq := contentTokenSeq(history)
		// Strip the section heading tokens; the fact sequence is
		// what must survive in the keeper.
		for len(historySeq) > 0 && (historySeq[0] == "history" ||
			historySeq[0] == "previous" || historySeq[0] == "version") {
			historySeq = historySeq[1:]
		}
		prep[i] = prepared{
			descTokens: contentTokens(m.Description),
			bodyTokens: contentTokens(currentBody(m.Body)),
			descSeq:    contentTokenSeq(m.Description),
			bodySeq:    contentTokenSeq(currentBody(m.Body)),
			historySeq: historySeq,
			allSeq:     contentTokenSeq(m.Description + " " + m.Body),
			numeric:    numericTokens(m.Description + " " + currentBody(m.Body)),
			negated:    negationRe.MatchString(m.Description + " " + currentBody(m.Body)),
		}
	}
	// orderedOrEmpty: the drop sequence appears in the keeper in
	// order, contiguously — token-set subset is not enough, it
	// cannot see role reversal.
	orderedOrEmpty := func(sub, super []string) bool {
		return len(sub) == 0 || seqEqual(sub, super) || seqContiguous(sub, super)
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
				if !exact && !(orderedOrEmpty(prep[drop].descSeq, prep[keep].descSeq) &&
					orderedOrEmpty(prep[drop].bodySeq, prep[keep].bodySeq)) {
					continue
				}
				if !orderedOrEmpty(prep[drop].historySeq, prep[keep].allSeq) {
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
