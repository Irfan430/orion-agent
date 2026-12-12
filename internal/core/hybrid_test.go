package core

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

// M-I2 hybrid retrieval: RRF fusion of the selector leg with the
// BM25 keyword leg (internal/memory). Off by default
// (hybrid_retrieval config); when off, recall is byte-for-byte
// the pre-M-I2 behaviour.

// testRRFWeights are the production leg weights (selector, BM25).
var testRRFWeights = []float64{selectorRRFWeight, bm25RRFWeight}

func TestFuseRRF(t *testing.T) {
	// k=1, weights 1.0/1.5: c is in both lists (1/4 + 1.5/2 =
	// 1.0) and must win; a (selector #1, 1/2) and d (BM25 #2,
	// 1.5/3) tie at 0.5 and the better single-leg rank wins;
	// b (selector #2, 1/3) last.
	got := fuseRRF([][]string{{"a", "b", "c"}, {"c", "d"}}, testRRFWeights, 5)
	want := []string{"c", "a", "d", "b"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("fuseRRF = %v, want %v", got, want)
	}
	// Cap applies after fusion.
	if got := fuseRRF([][]string{{"a", "b", "c"}, {"c", "d"}}, testRRFWeights, 2); !reflect.DeepEqual(got, []string{"c", "a"}) {
		t.Errorf("fuseRRF capped = %v, want [c a]", got)
	}
	// A name repeated inside one list counts once, at its best rank.
	if got := fuseRRF([][]string{{"a", "a", "b"}}, []float64{selectorRRFWeight}, 5); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("fuseRRF dup = %v, want [a b]", got)
	}
	// Empty legs fuse to nothing; one empty leg is a pass-through.
	if got := fuseRRF([][]string{nil, nil}, testRRFWeights, 5); len(got) != 0 {
		t.Errorf("fuseRRF empty = %v, want []", got)
	}
	if got := fuseRRF([][]string{nil, {"x", "y"}}, testRRFWeights, 5); !reflect.DeepEqual(got, []string{"x", "y"}) {
		t.Errorf("fuseRRF one leg = %v, want [x y]", got)
	}
	// Rank-1-only names: the weighted BM25 leg's exact top hit
	// (1.5/2) beats the selector's top pick (1/2) — deliberate,
	// see bm25RRFWeight.
	if got := fuseRRF([][]string{{"sel"}, {"bm25"}}, testRRFWeights, 5); !reflect.DeepEqual(got, []string{"bm25", "sel"}) {
		t.Errorf("fuseRRF top picks = %v, want [bm25 sel]", got)
	}
}

func hybridTestMemories() []TypedMemory {
	now := time.Now()
	return []TypedMemory{
		{Name: "scaffold-route", Description: "Metal scaffold erection certificate", Type: "project",
			Body: "PMSE first, then SEC(K) at ATTC. Employer registration needed for the R1 benefit.", UpdatedAt: now.Add(-time.Hour)},
		{Name: "deploy-notes", Description: "How to deploy the web service", Type: "project",
			Body: "Deploy with the deploy script.", UpdatedAt: now.Add(-2 * time.Hour)},
		{Name: "calculator-usage", Description: "How to use the calculator tool", Type: "reference",
			Body: "Use the calculator tool for arithmetic.", UpdatedAt: now.Add(-3 * time.Hour)},
		{Name: "favourite-number", Description: "User favourite number is 17", Type: "user",
			Body: "Favourite number is 17.", UpdatedAt: now.Add(-4 * time.Hour)},
	}
}

func TestBM25SelectMemoriesFilters(t *testing.T) {
	manifest := typedMemoryManifest(hybridTestMemories())
	// Exact code living only in the body is found.
	got := bm25SelectMemories(manifest, "SEC(K) ATTC তে হবে?", nil, nil)
	if len(got) == 0 || got[0] != "scaffold-route" {
		t.Errorf("bm25SelectMemories = %v, want scaffold-route first", got)
	}
	// Surfaced memories are excluded, same as the fallback leg.
	got = bm25SelectMemories(manifest, "SEC(K) ATTC", nil, []string{"scaffold-route"})
	for _, n := range got {
		if n == "scaffold-route" {
			t.Errorf("bm25SelectMemories surfaced leak: %v", got)
		}
	}
	// Tool-usage docs for a tool in active use are excluded.
	got = bm25SelectMemories(manifest, "calculator arithmetic", []string{"calculator"}, nil)
	for _, n := range got {
		if n == "calculator-usage" {
			t.Errorf("bm25SelectMemories tool-doc leak: %v", got)
		}
	}
}

func TestRecallTypedForHybridOffByDefault(t *testing.T) {
	a := newV2TestAgent(t)
	a.SetTypedMemorySource(&fakeTypedSource{memories: hybridTestMemories()})
	if a.HybridRetrievalEnabled() {
		t.Fatal("hybrid retrieval on by default, want off (opt-in config)")
	}
	// Selector picks deploy-notes; the query also exact-matches
	// scaffold-route's body, but with hybrid off nothing is added.
	a.SetMemorySelector(func(ctx context.Context, manifest []TypedMemory, input string, recentTools []string, surfaced []string) ([]string, error) {
		return []string{"deploy-notes"}, nil
	})
	got := a.recallTypedFor(context.Background(), "SEC(K) ATTC deploy", nil)
	if want := []string{"deploy-notes"}; !reflect.DeepEqual(namesOf(got), want) {
		t.Errorf("hybrid off recall = %v, want %v (pre-M-I2 behaviour)", namesOf(got), want)
	}
}

func TestRecallTypedForHybridRescuesExactCode(t *testing.T) {
	a := newV2TestAgent(t)
	a.SetTypedMemorySource(&fakeTypedSource{memories: hybridTestMemories()})
	a.SetHybridRetrieval(true)
	if !a.HybridRetrievalEnabled() {
		t.Fatal("SetHybridRetrieval(true) did not enable")
	}
	// Selector misses entirely (returns nothing relevant); the
	// BM25 leg still surfaces the exact-code memory.
	a.SetMemorySelector(func(ctx context.Context, manifest []TypedMemory, input string, recentTools []string, surfaced []string) ([]string, error) {
		return nil, nil
	})
	got := a.recallTypedFor(context.Background(), "SEC(K) ATTC তে কত খরচ?", nil)
	if len(got) == 0 || got[0].Name != "scaffold-route" {
		t.Errorf("hybrid rescue = %v, want scaffold-route first", namesOf(got))
	}

	// Selector pick + BM25 pick fuse within the unchanged cap.
	a2 := newV2TestAgent(t)
	a2.SetTypedMemorySource(&fakeTypedSource{memories: hybridTestMemories()})
	a2.SetHybridRetrieval(true)
	a2.SetMemorySelector(func(ctx context.Context, manifest []TypedMemory, input string, recentTools []string, surfaced []string) ([]string, error) {
		return []string{"deploy-notes"}, nil
	})
	got = a2.recallTypedFor(context.Background(), "SEC(K) ATTC deploy", nil)
	names := namesOf(got)
	if len(names) > maxTypedRecallItems {
		t.Errorf("hybrid recall len %d exceeds cap %d: %v", len(names), maxTypedRecallItems, names)
	}
	found := map[string]bool{}
	for _, n := range names {
		found[n] = true
	}
	if !found["deploy-notes"] || !found["scaffold-route"] {
		t.Errorf("hybrid fused = %v, want both deploy-notes and scaffold-route", names)
	}
}

// Selector unavailable + hybrid on: the BM25 leg replaces the
// keyword fallback instead of fusing with it (golden-measured:
// RRF(fallback, BM25) < BM25 alone, because fallback common-token
// matches drag junk up). Here the fallback's only pick is
// calculator-usage (one shared header token); BM25 ranks the
// exact-code memory first, and fusion would have put the
// fallback pick first (present in both legs).
func TestRecallTypedForHybridSelectorErrorUsesBM25Alone(t *testing.T) {
	a := newV2TestAgent(t)
	a.SetTypedMemorySource(&fakeTypedSource{memories: hybridTestMemories()})
	a.SetHybridRetrieval(true)
	a.SetMemorySelector(func(ctx context.Context, manifest []TypedMemory, input string, recentTools []string, surfaced []string) ([]string, error) {
		return nil, errors.New("provider down")
	})
	got := a.recallTypedFor(context.Background(), "calculator SEC(K) ATTC", nil)
	if len(got) == 0 || got[0].Name != "scaffold-route" {
		t.Errorf("hybrid selector-error recall = %v, want scaffold-route first (BM25 alone, not fused with fallback)", namesOf(got))
	}
}

// Short lists (selector <=5, BM25 <=10) need RRF tuned for their
// length: with the textbook k=60, 1/(60+r) barely varies by rank,
// so ANY item present in both legs beats ANY single-leg #1 — a
// selector#5+BM25#10 intersection outranked the selector's exact
// #1, and both-legs-#5 beat both #1s. With 2 feedback memories
// prepended only the top-3 topical picks survive the injection
// cap, so that inversion decides survival, not just order.
func TestFuseRRFLowRankIntersectionDoesNotBeatTopPick(t *testing.T) {
	got := fuseRRF([][]string{
		{"exact", "a", "b", "c", "junk"},
		{"w", "x", "y", "z", "p", "q", "r", "s", "t", "junk"},
	}, testRRFWeights, 5)
	// The weighted BM25 #1 (w) legitimately beats the selector
	// #1 (exact); what must not happen is the low-rank
	// intersection (junk, selector#5+BM25#10) beating either #1.
	// At k=60 junk was first; now it does not make the top 5.
	if len(got) < 2 || got[1] != "exact" {
		t.Errorf("fuseRRF inversion = %v, want exact (selector #1) second behind BM25 #1", got)
	}
	for _, n := range got {
		if n == "junk" {
			t.Errorf("fuseRRF inversion = %v, want junk (selector#5+BM25#10) out of the top 5", got)
		}
	}
	// Both-legs-#5 must not beat either leg's #1.
	got = fuseRRF([][]string{
		{"sel1", "a", "b", "c", "both5"},
		{"bm1", "d", "e", "f", "both5"},
	}, testRRFWeights, 5)
	if len(got) < 2 || got[0] == "both5" || got[1] == "both5" {
		t.Errorf("fuseRRF both5 = %v, want both #1s ahead of both-legs-#5", got)
	}
	// Agreement near the top still wins: an item both legs rank
	// #2 beats either single-leg #1.
	got = fuseRRF([][]string{
		{"sel1", "agreed"},
		{"bm1", "agreed"},
	}, testRRFWeights, 5)
	if len(got) == 0 || got[0] != "agreed" {
		t.Errorf("fuseRRF agreement = %v, want agreed (both #2) first", got)
	}
}
