package core

// Hybrid retrieval (M-I2): the selector leg fused with a BM25
// keyword leg over typed memories (internal/memory/bm25.go).
//
// Why: the selector (LLM side-query, or the keyword fallback
// when it is unavailable) only ever sees memory headers — name,
// description, type. An exact name, code or Bengali term that
// lives only in a memory's body (SEC(K) at ATTC, port 8791,
// বিকাশ নম্বর) is invisible to it. The BM25 leg indexes name +
// description + body with a Bengali-safe, code-aware tokeniser,
// so those exact terms are protected. Fusion is Reciprocal Rank
// Fusion (RRF), the standard hybrid-search combiner: it needs
// no score normalisation between an LLM ranking and a BM25
// ranking, which have incomparable scales.
//
// The feature is opt-in config ("hybrid_retrieval": true),
// following the side_calls precedent: it changes which memories
// are injected, so the owner flips it deliberately. Absent or
// false = exactly the pre-M-I2 recall path. The injected-item
// caps are unchanged (maxTypedRecallItems, feedback bypass,
// surfaced set, tool-usage filter, drift check all still apply
// after fusion), so token cost per turn does not grow; the BM25
// leg itself is local CPU over the <=200-memory manifest and
// spends no model tokens.
//
// Measured on the golden-question set in hybrid_golden_test.go
// (24 memories, 24 questions; the deterministic fallback
// selector standing in for the LLM leg, which cannot run in a
// test — see that file's honesty note for exactly what is and
// is not measured). Numbers are recorded there and in the
// M-I2 commit message; they are not repeated here so they
// cannot drift from the test that produces them.

import (
	"sort"

	"github.com/irfan/orion/internal/memory"
)

// rrfK is the Reciprocal Rank Fusion constant: a name at rank r
// (1-based) in one leg contributes weight/(rrfK+r). The textbook
// value 60 (original RRF paper) is tuned for long result lists;
// here the legs are short (selector <=5, BM25 <=10), and at k=60
// 1/(60+r) barely varies by rank, so ANY item present in both
// legs beat ANY single-leg #1 — a selector#5+BM25#10
// intersection outranked the selector's exact #1, and
// both-legs-#5 beat both #1s. With 2 feedback memories prepended
// only the top-3 topical picks survive the injection cap, so
// that inversion decided survival, not just order. k=1 makes
// rank matter at this list length: a low-rank intersection no
// longer beats a top pick, while agreement near the top (both
// legs #2) still beats either single-leg #1. Swept k in
// {0,1,2,3,4,5,8,10,20,60} on the golden set: equal-weight
// golden numbers were identical at every k (the fallback
// stand-in's junk sits in both legs), so k is chosen on the
// inversion property, not golden overfitting.
const rrfK = 1

// Leg weights for fuseRRF. The BM25 leg is weighted 1.5x: it
// indexes bodies as well as headers, so its top hit is an exact
// rare-term match — the high-precision signal this feature
// exists to protect — while the selector leg sees headers only.
// At k=1 with these weights a selector #1 (0.50) still outranks
// BM25 #3 and below and any low-rank intersection, so a purely
// semantic selector pick is not buried; a BM25 #1 (0.75) beats a
// selector #1. On the golden set the weight is what moves
// hybrid MRR 0.792 -> 0.938 (recall unchanged at 0.917; BM25
// alone is 0.938/0.958 — see hybrid_golden_test.go). Caveat: the
// golden selector leg is the deterministic fallback stand-in,
// weaker than the production LLM selector, so the weight is
// justified by the exact-match argument above and only
// corroborated, not proven, by the golden numbers.
const (
	selectorRRFWeight = 1.0
	bm25RRFWeight     = 1.5
)

// bm25CandidateCap bounds how many BM25 hits enter fusion: twice
// the injection cap. Enough for a body-only exact match to
// displace a weak selector pick, without letting a long keyword
// tail crowd the fused list. It does not change how many
// memories are injected (maxTypedRecallItems still caps that).
const bm25CandidateCap = 2 * maxTypedRecallItems

// SetHybridRetrieval enables or disables BM25 hybrid fusion in
// typed-memory recall. Default off; the app wires it from the
// hybrid_retrieval config key.
func (a *Agent) SetHybridRetrieval(on bool) {
	a.typedMu.Lock()
	defer a.typedMu.Unlock()
	a.hybridRetrieval = on
}

// HybridRetrievalEnabled reports whether hybrid fusion is on.
func (a *Agent) HybridRetrievalEnabled() bool {
	a.typedMu.RLock()
	defer a.typedMu.RUnlock()
	return a.hybridRetrieval
}

// bm25SelectMemories is the BM25 keyword leg: it ranks the
// manifest (name+description+body) against the input and
// returns up to bm25CandidateCap names, best first. The surfaced
// set and the tool-usage-doc rule are applied exactly as in
// fallbackSelectMemories, so fusion can never resurrect a memory
// the other legs excluded.
func bm25SelectMemories(manifest []TypedMemory, input string, recentTools []string, surfaced []string) []string {
	excluded := make(map[string]struct{}, len(surfaced))
	for _, name := range surfaced {
		excluded[name] = struct{}{}
	}
	docs := make([]memory.BM25Document, 0, len(manifest))
	for _, m := range manifest {
		if _, skip := excluded[m.Name]; skip {
			continue
		}
		if memoryIsToolUsageDoc(m, recentTools) {
			continue
		}
		docs = append(docs, memory.BM25Document{Name: m.Name, Description: m.Description, Body: m.Body})
	}
	if len(docs) == 0 {
		return nil
	}
	hits := memory.NewBM25Index(docs).Search(input, bm25CandidateCap)
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.Name
	}
	return out
}

// fuseRRF merges ranked name lists by weighted Reciprocal Rank
// Fusion (weights[i] scales lists[i]; see selectorRRFWeight /
// bm25RRFWeight) and returns at most limit names, best first. A
// name repeated inside one list counts once, at its best rank.
// Ties break by best single-leg rank, then by first appearance
// (earlier leg, then earlier rank). The result is fully
// deterministic for identical inputs.
func fuseRRF(lists [][]string, weights []float64, limit int) []string {
	type entry struct {
		name      string
		score     float64
		bestRank  int
		firstList int
		firstRank int
	}
	byName := map[string]*entry{}
	var order []*entry
	for li, list := range lists {
		seen := map[string]struct{}{}
		for ri, name := range list {
			if _, dup := seen[name]; dup {
				continue
			}
			seen[name] = struct{}{}
			rank := ri + 1
			e, ok := byName[name]
			if !ok {
				e = &entry{name: name, bestRank: rank, firstList: li, firstRank: rank}
				byName[name] = e
				order = append(order, e)
			}
			e.score += weights[li] / float64(rrfK+rank)
			if rank < e.bestRank {
				e.bestRank = rank
			}
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := order[i], order[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if a.bestRank != b.bestRank {
			return a.bestRank < b.bestRank
		}
		if a.firstList != b.firstList {
			return a.firstList < b.firstList
		}
		return a.firstRank < b.firstRank
	})
	if limit > 0 && len(order) > limit {
		order = order[:limit]
	}
	out := make([]string, len(order))
	for i, e := range order {
		out[i] = e.name
	}
	return out
}
