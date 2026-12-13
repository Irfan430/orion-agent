package memory

// BM25 keyword retrieval over typed memories (M-I2, hybrid
// retrieval). Pure Go, stdlib only: no embeddings, no vector DB,
// no new dependencies. This is the keyword leg that protects
// exact names, codes and Bengali terms — the things a semantic /
// LLM selector over headers (name + description only, see
// core/recall_v2.go) can miss when the distinctive term lives
// only in a memory's body.
//
// Design choices, deliberately simple and deterministic:
//   - Field weighting by term-frequency multiplier: name x3,
//     description x2, body x1. A name match is the strongest
//     signal a memory is about the query term; the body is where
//     exact codes hide. Document length is the weighted length,
//     so the length normalisation stays consistent.
//   - Standard BM25 (k1=1.2, b=0.75) with the non-negative IDF
//     variant ln(1 + (N-n+0.5)/(n+0.5)): a term present in every
//     document still contributes a little instead of going
//     negative on a small corpus (a personal memory store is
//     tens to hundreds of documents, not millions).
//   - The index is built per query over the already-capped
//     manifest (<=200 memories), so there is no index file to
//     keep in sync with the store — correctness over caching.
//     Measured build cost at 200 docs: ~7.5-10ms per turn with
//     80-word bodies, ~27ms with 300-word bodies (search itself
//     ~0.2ms); it grows linearly with total body size and there
//     is no body-size cap in the typed store, so if bodies grow
//     large this is the place to cache keyed on manifest
//     identity, or add a persistent index.

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

// BM25 parameters (the textbook defaults; not tuned per-corpus —
// the golden-question test in internal/core measures the result
// with these values).
const (
	bm25K1 = 1.2  // term-frequency saturation
	bm25B  = 0.75 // document-length normalisation strength
)

// Field weights for BM25Document term frequencies.
const (
	bm25NameWeight        = 3
	bm25DescriptionWeight = 2
	bm25BodyWeight        = 1
)

// BM25Document is one indexable memory: the fields recall knows
// about, weighted name > description > body.
type BM25Document struct {
	Name        string
	Description string
	Body        string
}

// BM25Hit is one scored search result.
type BM25Hit struct {
	Name  string
	Score float64
}

// BM25Index is an in-memory BM25 index over a fixed document set.
// It is safe for concurrent Search calls (read-only after build).
type BM25Index struct {
	names   []string
	tf      []map[string]int // weighted term frequencies per doc
	docLen  []int            // weighted length per doc
	avgLen  float64
	docFreq map[string]int // documents containing each term
}

// NewBM25Index builds an index over docs. Documents with no
// indexable tokens are kept (they simply never match) so hit
// names always line up with the input set.
func NewBM25Index(docs []BM25Document) *BM25Index {
	ix := &BM25Index{
		names:   make([]string, len(docs)),
		tf:      make([]map[string]int, len(docs)),
		docLen:  make([]int, len(docs)),
		docFreq: map[string]int{},
	}
	total := 0
	for i, d := range docs {
		ix.names[i] = d.Name
		tf := map[string]int{}
		add := func(text string, weight int) {
			for _, tok := range TokenizeBM25(text) {
				tf[tok] += weight
				ix.docLen[i] += weight
			}
		}
		add(d.Name, bm25NameWeight)
		add(d.Description, bm25DescriptionWeight)
		add(d.Body, bm25BodyWeight)
		ix.tf[i] = tf
		total += ix.docLen[i]
		for tok := range tf {
			ix.docFreq[tok]++
		}
	}
	if len(docs) > 0 {
		ix.avgLen = float64(total) / float64(len(docs))
	}
	return ix
}

// Search ranks documents against query and returns at most limit
// hits with score > 0, best first (score descending, name
// ascending as a deterministic tiebreak). A limit <= 0 returns
// every matching document. Query terms are deduplicated: typing
// a word three times does not triple its weight. A query with no
// indexable terms (empty, punctuation, stopwords only) matches
// nothing.
func (ix *BM25Index) Search(query string, limit int) []BM25Hit {
	if ix == nil || len(ix.names) == 0 || ix.avgLen == 0 {
		return nil
	}
	terms := map[string]struct{}{}
	for _, tok := range TokenizeBM25(query) {
		terms[tok] = struct{}{}
	}
	if len(terms) == 0 {
		return nil
	}
	n := float64(len(ix.names))
	var hits []BM25Hit
	for i := range ix.names {
		score := 0.0
		for term := range terms {
			tf := ix.tf[i][term]
			if tf == 0 {
				continue
			}
			df := float64(ix.docFreq[term])
			idf := math.Log(1 + (n-df+0.5)/(df+0.5))
			norm := 1 - bm25B + bm25B*float64(ix.docLen[i])/ix.avgLen
			score += idf * float64(tf) * (bm25K1 + 1) / (float64(tf) + bm25K1*norm)
		}
		if score > 0 {
			hits = append(hits, BM25Hit{Name: ix.names[i], Score: score})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Name < hits[j].Name
	})
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// bm25Stopwords are dropped before indexing and querying. English
// function words mirror core's recallStopwords (duplicated
// because memory must not import core — core imports memory);
// Bengali function words are the equivalent set for the owner's
// first language. Only true function words are listed: content
// words are left to IDF, which is the point of BM25. Note "or"
// is a stopword but the whole code token "or-free" is not —
// whole tokens are checked against this set as-is.
var bm25Stopwords = map[string]struct{}{
	// English.
	"the": {}, "is": {}, "a": {}, "an": {}, "my": {}, "what": {},
	"do": {}, "you": {}, "your": {}, "i": {}, "me": {}, "it": {},
	"to": {}, "of": {}, "and": {}, "in": {}, "on": {}, "for": {},
	"please": {}, "just": {}, "briefly": {}, "with": {}, "reply": {},
	"answer": {}, "tell": {}, "say": {}, "so": {}, "then": {},
	"that": {}, "this": {}, "are": {}, "was": {}, "were": {},
	"be": {}, "been": {}, "have": {}, "has": {}, "had": {},
	"can": {}, "could": {}, "would": {}, "should": {}, "very": {},
	"really": {}, "now": {}, "here": {}, "there": {}, "back": {},
	"again": {}, "after": {}, "before": {}, "earlier": {}, "look": {},
	"our": {}, "conversation": {}, "or": {}, "at": {}, "by": {},
	"from": {}, "as": {}, "into": {}, "about": {}, "over": {},
	"when": {}, "where": {}, "which": {}, "who": {}, "how": {},
	"why": {}, "all": {}, "any": {}, "each": {}, "other": {},
	"some": {}, "such": {}, "only": {}, "own": {}, "same": {},
	"than": {}, "too": {}, "if": {}, "but": {}, "not": {},
	"am": {}, "will": {},
	// Bengali function words (pronouns, question words,
	// conjunctions, auxiliaries). Content words stay.
	"আমি": {}, "আমার": {}, "তুমি": {}, "তোমার": {}, "সে": {},
	"তার": {}, "আমরা": {}, "কি": {}, "কী": {}, "কেন": {},
	"কখন": {}, "কোথায়": {}, "কীভাবে": {}, "কিভাবে": {},
	"এবং": {}, "আর": {}, "হয়": {}, "আছে": {}, "ছিল": {},
	"না": {}, "তো": {}, "যে": {}, "এই": {}, "ওই": {},
	"এটা": {}, "ওটা": {}, "জন্য": {}, "থেকে": {}, "দিয়ে": {},
	"করে": {}, "করা": {}, "হবে": {}, "হলে": {}, "যদি": {},
	"কিন্তু": {}, "বা": {}, "ও": {}, "এ": {},
}

// isBM25TokenRune reports whether r can be part of a token:
// letters, digits and combining marks. Marks are load-bearing
// for Bengali: vowel signs (া ি ী ে ো) and the virama (্) are
// unicode.Mc/Mn, not letters, so a letter/digit-only split
// fragments আমার into আ/ম/র. ZWJ/ZWNJ join Bengali conjuncts;
// they are token-internal for scanning but stripped from the
// emitted token so both spellings match.
func isBM25TokenRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) ||
		r == '\u200c' || r == '\u200d'
}

// isBM25Connector reports whether r joins token parts into an
// exact code/name token: or-free, my_file, recall.go,
// internal/core, SEC(K). A connector is only kept when flanked
// by token runes (with ')' also allowed to close a '(' already
// in the token), so sentence punctuation never glues words
// together: "notes." stays "notes", "(see" stays "see".
func isBM25Connector(r rune) bool {
	switch r {
	case '-', '_', '.', '/', '(', ')':
		return true
	}
	return false
}

// bm25NuktaFold folds the precomposed Bengali nukta letters
// (U+09DF, U+09DC, U+09DD) to their decomposed forms (base
// letter + nukta U+09BC). The two spellings are canonically
// equivalent but produced by different keyboards and models, and
// words containing them are extremely common in Bengali, so
// without this fold a query in one spelling silently misses a
// memory written in the other. Stdlib has no NFC normalisation;
// these three letters are the Bengali cases that matter. Escapes
// are used so an editor cannot normalise the pairs into one form.
var bm25NuktaFold = strings.NewReplacer(
	"\u09df", "\u09af\u09bc",
	"\u09dc", "\u09a1\u09bc",
	"\u09dd", "\u09a2\u09bc",
)

// TokenizeBM25 splits text into indexable tokens: case-folded,
// stopwords dropped, Bengali words intact (nukta spellings
// folded, see bm25NuktaFold), exact codes kept whole with their
// parts also emitted (SEC(K) -> sec(k), sec, k;
// internal/core/recall.go -> the whole path plus internal, core,
// recall, go). Emitting both forms means an exact-code query
// gets the rare whole-token IDF boost while a partial query
// ("recall file") still matches the parts.
func TokenizeBM25(s string) []string {
	runes := []rune(strings.ToLower(s))
	var out []string
	var tok []rune
	// hasParen tracks whether tok contains '(' so a closing ')'
	// can be kept without rescanning the token: rescanning made
	// a long ')' run after a '(' token quadratic (200k ')' did
	// not finish in 2 minutes), and this runs per turn on user
	// input and on every memory body with no cancellation.
	hasParen := false
	flush := func() {
		hasParen = false
		if len(tok) == 0 {
			return
		}
		whole := strings.Map(func(r rune) rune {
			if r == '\u200c' || r == '\u200d' {
				return -1
			}
			return r
		}, string(tok))
		tok = tok[:0]
		if strings.ContainsAny(whole, "\u09df\u09dc\u09dd") {
			whole = bm25NuktaFold.Replace(whole)
		}
		if whole == "" {
			return
		}
		if _, stop := bm25Stopwords[whole]; !stop {
			out = append(out, whole)
		}
		// Emit connector-separated parts as their own tokens.
		if strings.ContainsAny(whole, "-_./()") {
			for _, part := range strings.FieldsFunc(whole, isBM25Connector) {
				if part == whole {
					continue
				}
				if _, stop := bm25Stopwords[part]; !stop {
					out = append(out, part)
				}
			}
		}
	}
	for i, r := range runes {
		switch {
		case isBM25TokenRune(r):
			tok = append(tok, r)
		case isBM25Connector(r) && len(tok) > 0 && i+1 < len(runes) && isBM25TokenRune(runes[i+1]):
			if r == '(' {
				hasParen = true
			}
			tok = append(tok, r)
		case r == ')' && len(tok) > 0 && hasParen:
			tok = append(tok, r)
		default:
			flush()
		}
	}
	flush()
	return out
}
