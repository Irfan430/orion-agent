package memory

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

// M-I2 hybrid retrieval: BM25 keyword leg. The tokeniser is the
// load-bearing part — it must keep Bengali words intact (vowel
// signs are unicode marks, not letters, so a letter/digit split
// fragments them) and keep exact codes/names whole (or-free,
// SEC(K), file paths) while still emitting their parts.

func TestTokenizeBM25BengaliWordsStayIntact(t *testing.T) {
	got := TokenizeBM25("আমার ফোন নম্বর কীভাবে পাবো")
	// আমার/কীভাবে are function words (stopwords); the content
	// words must survive as single tokens, vowel signs included.
	want := []string{"ফোন", "নম্বর", "পাবো"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TokenizeBM25 Bengali = %q, want %q", got, want)
	}
	// Conjuncts and ZWJ: র‍্য (র + ZWJ + য + া) and ক্ষ (ক + ্ + ষ)
	// must not fragment; ZWJ is stripped so the ZWJ and non-ZWJ
	// spellings of the same word tokenise identically.
	a := TokenizeBM25("র\u200d্যাব ক্ষমা")
	b := TokenizeBM25("র্যাব ক্ষমা")
	if !reflect.DeepEqual(a, b) {
		t.Errorf("ZWJ spelling %q != plain spelling %q", a, b)
	}
	if len(a) != 2 {
		t.Errorf("conjunct tokens = %q, want 2 intact tokens", a)
	}
}

func TestTokenizeBM25ExactCodesWholeAndParts(t *testing.T) {
	got := TokenizeBM25("SEC(K) or-free internal/core/recall.go bKash")
	// Whole code first, then its parts; case-folded. "or" is a
	// stopword part and is dropped, the whole "or-free" is kept.
	want := []string{"sec(k)", "sec", "k", "or-free", "free",
		"internal/core/recall.go", "internal", "core", "recall", "go", "bkash"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TokenizeBM25 codes = %q, want %q", got, want)
	}
}

func TestTokenizeBM25StopwordsAndPunctuation(t *testing.T) {
	got := TokenizeBM25("What is the forklift, please? (see notes.)")
	want := []string{"forklift", "see", "notes"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TokenizeBM25 = %q, want %q", got, want)
	}
	if got := TokenizeBM25("  — …  "); len(got) != 0 {
		t.Errorf("punctuation-only = %q, want no tokens", got)
	}
	if got := TokenizeBM25(""); len(got) != 0 {
		t.Errorf("empty = %q, want no tokens", got)
	}
}

func bm25Docs() []BM25Document {
	return []BM25Document{
		{Name: "Forklift certificate", Description: "WSQ forklift course plan",
			Body: "Four day WSQ Operate Forklift course. No Class 3 licence needed. Refresher every three years."},
		{Name: "Scaffold SEC(K)", Description: "Metal scaffold erection route",
			Body: "PMSE first, then SEC(K) Metal Scaffold Erection at ATTC. Employer must register for R1 benefit."},
		{Name: "Orion provider routing", Description: "Free model pool for Orion",
			Body: "The or-free aggregator cascades across free OpenRouter models and never falls back to a paid route."},
		{Name: "Phone repair", Description: "OnePlus 11 display quote",
			Body: "Mobile Life Queenstown quoted 235 for a Grade AA display with 100-day warranty."},
		{Name: "বিকাশ পেমেন্ট", Description: "Sp Fashion checkout payment",
			Body: "Checkout accepts bKash and Nagad Send Money with TrxID, plus cash on delivery."},
	}
}

func TestBM25SearchExactCodeInBody(t *testing.T) {
	ix := NewBM25Index(bm25Docs())
	// The exact code appears only in a body, not in any
	// description — the case the header-only selector misses.
	hits := ix.Search("SEC(K) কোথায় করবো", 5)
	if len(hits) == 0 || hits[0].Name != "Scaffold SEC(K)" {
		t.Fatalf("Search SEC(K) = %+v, want Scaffold SEC(K) first", hits)
	}
	hits = ix.Search("or-free paid fallback", 5)
	if len(hits) == 0 || hits[0].Name != "Orion provider routing" {
		t.Fatalf("Search or-free = %+v, want Orion provider routing first", hits)
	}
}

func TestBM25SearchBengaliAndNameWeight(t *testing.T) {
	ix := NewBM25Index(bm25Docs())
	hits := ix.Search("বিকাশ দিয়ে পেমেন্ট করা যাবে", 5)
	if len(hits) == 0 || hits[0].Name != "বিকাশ পেমেন্ট" {
		t.Fatalf("Search Bengali = %+v, want বিকাশ পেমেন্ট first", hits)
	}
	// A name match outranks a body-only mention of the same term:
	// "forklift" is in doc 1's name+description+body, and nowhere
	// else here, so also check a synthetic pair for the weighting.
	ix2 := NewBM25Index([]BM25Document{
		{Name: "Alpha", Description: "unrelated header", Body: "the quokka appears once in this body text here"},
		{Name: "Quokka facts", Description: "unrelated header", Body: "nothing relevant in this body text here"},
	})
	hits = ix2.Search("quokka", 5)
	if len(hits) != 2 || hits[0].Name != "Quokka facts" {
		t.Fatalf("name-weighted Search = %+v, want Quokka facts first", hits)
	}
}

func TestBM25SearchRareTermBeatsCommonTerm(t *testing.T) {
	// IDF: matching the rare term (attc, 1 doc) must outrank
	// matching only the common term (course, 3 docs) — the
	// property plain token-overlap counting does not have.
	ix := NewBM25Index([]BM25Document{
		{Name: "A", Description: "course", Body: "course course course"},
		{Name: "B", Description: "course", Body: "course notes"},
		{Name: "C", Description: "course", Body: "course notes"},
		{Name: "D", Description: "venue", Body: "attc"},
	})
	hits := ix.Search("course attc", 5)
	if len(hits) == 0 || hits[0].Name != "D" {
		t.Fatalf("Search = %+v, want D (rare term) first", hits)
	}
}

func TestBM25SearchEdgeCases(t *testing.T) {
	if hits := NewBM25Index(nil).Search("anything", 5); len(hits) != 0 {
		t.Errorf("empty index = %+v, want no hits", hits)
	}
	ix := NewBM25Index(bm25Docs())
	if hits := ix.Search("what is the", 5); len(hits) != 0 {
		t.Errorf("stopword-only query = %+v, want no hits", hits)
	}
	if hits := ix.Search("zzzznotpresent", 5); len(hits) != 0 {
		t.Errorf("absent term = %+v, want no hits", hits)
	}
	if hits := ix.Search("course", 1); len(hits) > 1 {
		t.Errorf("limit 1 = %+v, want at most 1 hit", hits)
	}
	// Deterministic: same query twice, identical order; scores
	// strictly positive and non-increasing.
	h1 := ix.Search("course licence display", 5)
	h2 := ix.Search("course licence display", 5)
	if !reflect.DeepEqual(h1, h2) {
		t.Errorf("non-deterministic: %+v vs %+v", h1, h2)
	}
	for i, h := range h1 {
		if h.Score <= 0 {
			t.Errorf("hit %d score %v, want > 0", i, h.Score)
		}
		if i > 0 && h1[i-1].Score < h.Score {
			t.Errorf("hits not sorted by score desc: %+v", h1)
		}
	}
	// Duplicate query terms do not double-count.
	d1 := ix.Search("forklift", 5)
	d2 := ix.Search("forklift forklift forklift", 5)
	if !reflect.DeepEqual(d1, d2) {
		t.Errorf("duplicate query terms changed result: %+v vs %+v", d1, d2)
	}
}

// Bengali nukta letters have two canonically equivalent
// spellings: precomposed (য় U+09DF, ড় U+09DC, ঢ় U+09DD) and
// decomposed (base + nukta U+09BC), produced by different
// keyboards/models. Both must tokenise identically or a query
// in one spelling silently misses a memory in the other.
// Escapes are used so the two spellings cannot be normalised
// into one by an editor.
func TestTokenizeBM25NuktaSpellingsFold(t *testing.T) {
	pairs := []struct{ precomposed, decomposed string }{
		{"\u09b9\u09df\u09c7\u099b\u09c7", "\u09b9\u09af\u09bc\u09c7\u099b\u09c7"}, // হয়েছে: য় precomposed vs য+়
		{"\u09ac\u09dc", "\u09ac\u09a1\u09bc"},                                     // বড়: ড় vs ড+়
		{"\u0997\u09be\u09dd", "\u0997\u09be\u09a2\u09bc"},                         // গাঢ়: ঢ় vs ঢ+়
	}
	for _, p := range pairs {
		a := TokenizeBM25(p.precomposed)
		b := TokenizeBM25(p.decomposed)
		if !reflect.DeepEqual(a, b) {
			t.Errorf("nukta spellings differ: %q -> %q, %q -> %q",
				p.precomposed, a, p.decomposed, b)
		}
		if len(a) != 1 {
			t.Errorf("TokenizeBM25(%q) = %q, want one intact token", p.precomposed, a)
		}
	}
	// Cross-spelling search: memory written decomposed, query
	// precomposed (and vice versa) must still hit.
	ix := NewBM25Index([]BM25Document{
		{Name: "কাজের অবস্থা", Description: "status", Body: "কাজটা শেষ \u09b9\u09af\u09bc\u09c7\u099b\u09c7 কাল"},
		{Name: "অন্য বিষয়", Description: "other", Body: "সম্পূর্ণ আলাদা কথা"},
	})
	if hits := ix.Search("\u09b9\u09df\u09c7\u099b\u09c7", 5); len(hits) == 0 || hits[0].Name != "কাজের অবস্থা" {
		t.Errorf("precomposed query vs decomposed doc = %+v, want কাজের অবস্থা first", hits)
	}
	ix2 := NewBM25Index([]BM25Document{
		{Name: "কাজের অবস্থা", Description: "status", Body: "কাজটা শেষ \u09b9\u09df\u09c7\u099b\u09c7 কাল"},
		{Name: "অন্য বিষয়", Description: "other", Body: "সম্পূর্ণ আলাদা কথা"},
	})
	if hits := ix2.Search("\u09b9\u09af\u09bc\u09c7\u099b\u09c7", 5); len(hits) == 0 || hits[0].Name != "কাজের অবস্থা" {
		t.Errorf("decomposed query vs precomposed doc = %+v, want কাজের অবস্থা first", hits)
	}
}

// Pathological input: a long ')' run after a '(' token must not
// make the tokeniser quadratic (it rescanned the whole token for
// '(' on every ')'). The tokeniser runs per turn on user input
// and on every memory body, with no cancellation.
func TestTokenizeBM25PathologicalParenRun(t *testing.T) {
	const n = 200000
	input := "x(a" + strings.Repeat(")", n)
	start := time.Now()
	got := TokenizeBM25(input)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("TokenizeBM25 with %d ')' took %v, want linear time (<2s)", n, elapsed)
	}
	// Whole token plus its parts, exactly as for a short code
	// (the part "a" is a stopword and is dropped).
	want := []string{"x(a" + strings.Repeat(")", n), "x"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TokenizeBM25 pathological = %d tokens, want whole+parts %q...", len(got), want[1:])
	}
}
