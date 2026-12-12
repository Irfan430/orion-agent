package tools

import (
	"strings"
	"testing"
)

// M-H7: a usable search result carries a generic snippet signal —
// result count, snippet volume, source spread — at the point of
// decision, so "answer from snippets when they suffice" is judged
// on the evidence in front of the model, not only on a system
// prompt read many steps ago. The signal is aggregate and
// question-agnostic: rich snippets steer to answering, thin ones
// say a fetch may be needed. It never forbids fetching.
func TestSearchRenderSnippetSignalRich(t *testing.T) {
	env := searchEnvelope{results: []searchResult{
		{Title: "A", URL: "https://a.example/1", Text: strings.Repeat("alpha fact with numbers 123. ", 6)},
		{Title: "B", URL: "https://b.example/2", Text: strings.Repeat("beta fact with numbers 456. ", 6)},
		{Title: "C", URL: "https://c.example/3", Text: strings.Repeat("gamma fact with numbers 789. ", 6)},
		{Title: "D", URL: "https://a.example/4", Text: strings.Repeat("delta fact with numbers 012. ", 6)},
	}}
	out := env.render("some question")
	for _, want := range []string{"[snippet signal:", "4 results", "3 sources", "answer now without fetching"} {
		if !strings.Contains(out, want) {
			t.Errorf("rich render missing %q:\n%s", want, out)
		}
	}
	if !strings.HasPrefix(out, "Search results for ") {
		t.Errorf("header changed, fetch-budget usability check would break:\n%s", out)
	}
}

func TestSearchRenderSnippetSignalThin(t *testing.T) {
	env := searchEnvelope{results: []searchResult{
		{Title: "Only", URL: "https://a.example/1", Text: "short"},
	}}
	out := env.render("some question")
	for _, want := range []string{"[snippet signal:", "1 result", "thin"} {
		if !strings.Contains(out, want) {
			t.Errorf("thin render missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "answer now without fetching") {
		t.Errorf("thin snippets must not steer away from fetching:\n%s", out)
	}
}

// Fix round 1 (F1): rich snippet VOLUME must never be labelled
// thin just because the result count or source spread is narrow —
// 2 results carrying 4,720 chars and 5 results carrying 11,800
// chars from one source are not thin evidence. The signal goes
// neutral instead: judge sufficiency, fetch the single best source
// only if the snippets do not answer.
func TestSearchRenderSnippetSignalNeutralWhenVolumeRich(t *testing.T) {
	two := searchEnvelope{results: []searchResult{
		{Title: "A", URL: "https://a.example/1", Text: strings.Repeat("a", 2360)},
		{Title: "B", URL: "https://b.example/2", Text: strings.Repeat("b", 2360)},
	}}
	out := two.render("some question")
	for _, want := range []string{"2 results", "~4720 chars", "2 sources", "Judge whether"} {
		if !strings.Contains(out, want) {
			t.Errorf("2-result rich-volume render missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "thin") {
		t.Errorf("4,720 chars of snippets labelled thin:\n%s", out)
	}

	five := searchEnvelope{results: []searchResult{
		{Title: "A", URL: "https://a.example/1", Text: strings.Repeat("a", 2360)},
		{Title: "B", URL: "https://a.example/2", Text: strings.Repeat("b", 2360)},
		{Title: "C", URL: "https://a.example/3", Text: strings.Repeat("c", 2360)},
		{Title: "D", URL: "https://a.example/4", Text: strings.Repeat("d", 2360)},
		{Title: "E", URL: "https://a.example/5", Text: strings.Repeat("e", 2360)},
	}}
	out = five.render("some question")
	for _, want := range []string{"5 results", "~11800 chars", "1 source", "Judge whether"} {
		if !strings.Contains(out, want) {
			t.Errorf("5-result single-source render missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "thin") {
		t.Errorf("11,800 chars of snippets labelled thin:\n%s", out)
	}
}

// Fix round 1 (F1): source spread counts registrable-ish hosts —
// www., ports, trailing dots and subdomains of one site are one
// source, not several; distinct registrable domains (including
// second-level public suffixes like co.uk) stay distinct.
func TestSnippetSignalCountsRegistrableHosts(t *testing.T) {
	text := strings.Repeat("fact with numbers 123. ", 6)
	env := searchEnvelope{results: []searchResult{
		{Title: "A", URL: "https://www.example.com:443/a", Text: text},
		{Title: "B", URL: "https://example.com./b", Text: text},
		{Title: "C", URL: "https://news.example.com/c", Text: text},
		{Title: "D", URL: "https://blog.example.com:8080/d", Text: text},
		{Title: "E", URL: "https://other.co.uk/e", Text: text},
		{Title: "F", URL: "https://www.other.co.uk/f", Text: text},
		{Title: "G", URL: "https://third.co.uk/g", Text: text},
	}}
	out := env.render("some question")
	if !strings.Contains(out, "3 sources") {
		t.Errorf("host spread inflated, want 3 sources (example.com, other.co.uk, third.co.uk):\n%s", out)
	}
}
