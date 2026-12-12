package tools

// M-H6 fix round 2 (re-review FAIL): long-line footer compositions
// at the exact-budget and 1MB-window boundaries, and omitted
// summary boundary exactness (span starting/ending on a line
// break).

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

// --- 1a. Exact-budget line is not cut ---

func TestFileReadExactBudgetLineNotCut(t *testing.T) {
	const budget = 100
	// Line 1 content is exactly the budget; only its newline
	// pushes the line past it. The whole content is shown, so
	// the footer must not claim a cut or an unreachable
	// remainder.
	content := strings.Repeat("x", budget) + "\nsecond line\nthird line\n"
	info := fakeFileInfo{size: int64(len(content))}

	out, err := renderFileRead("file_read", []byte(content), info, fileReadArgs{Path: "x"}, budget)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, strings.Repeat("x", budget)) {
		t.Fatalf("exact-budget content not shown whole: %.80q", out)
	}
	for _, bad := range []string{"was cut", "not reachable"} {
		if strings.Contains(out, bad) {
			t.Errorf("unranged exact-budget footer falsely claims %q: tail %q", bad, out[budget:])
		}
	}
	if !strings.Contains(out, "showing lines 1-1") {
		t.Errorf("unranged exact-budget footer missing shown range: tail %q", out[budget:])
	}

	// Ranged: continuation to line 2 skips nothing, so it must
	// be offered plainly, without a skipping disclosure.
	start, end := 1, 3
	out, err = renderFileRead("file_read", []byte(content), info,
		fileReadArgs{Path: "x", StartLine: &start, EndLine: &end}, budget)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "was cut") || strings.Contains(out, "skipping the rest") {
		t.Errorf("ranged exact-budget footer falsely claims a cut: tail %q", out[budget:])
	}
	if !strings.Contains(out, "Continue with start_line=2") {
		t.Errorf("ranged exact-budget footer missing plain continuation: tail %q", out[budget:])
	}

	// Sole exact-budget line: everything is shown; no cut claim
	// and no guidance to go search for the rest.
	sole := strings.Repeat("x", budget) + "\n"
	out, err = renderFileRead("file_read", []byte(sole),
		fakeFileInfo{size: int64(len(sole))}, fileReadArgs{Path: "x"}, budget)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "was cut") || strings.Contains(out, "not reachable") ||
		strings.Contains(out, "Use grep") {
		t.Errorf("sole exact-budget line footer overclaims: tail %q", out[budget:])
	}
}

// --- 1b. Cut line reaching the 1MB window end: no exact total ---

func TestFileReadCutLineReachingWindowEndAtLeast(t *testing.T) {
	const budget = 100

	// Single line filling the whole window and continuing past
	// it: its in-window length is not its total.
	data := []byte(strings.Repeat("x", maxFileRead+1))
	for _, info := range []fakeFileInfo{
		{size: 3 * 1024 * 1024},           // known size
		{size: 0, mode: os.ModeNamedPipe}, // unknown size (FIFO)
		{size: 500000, mode: 0},           // unknown size (grew)
	} {
		out, err := renderFileRead("file_read", data, info, fileReadArgs{Path: "x"}, budget)
		if err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf("first %d of at least %d bytes within the first 1MB", budget, maxFileRead)
		if !strings.Contains(out, want) {
			t.Errorf("info size %d: cut footer missing %q: tail %q", info.size, want, out[budget:])
		}
		if strings.Contains(out, fmt.Sprintf("of %d bytes)", maxFileRead)) {
			t.Errorf("info size %d: cut footer states in-window length as line total: tail %q", info.size, out[budget:])
		}
	}

	// Ranged read whose range crosses the window end on a cut
	// final line: same at-least disclosure, sized to the line's
	// in-window content.
	prefix := "a\n"
	finalInWindow := maxFileRead - len(prefix)
	ranged := []byte(prefix + strings.Repeat("x", finalInWindow+1))
	start := 2
	out, err := renderFileRead("file_read", ranged, fakeFileInfo{size: 3 * 1024 * 1024},
		fileReadArgs{Path: "x", StartLine: &start}, budget)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("first %d of at least %d bytes within the first 1MB", budget, finalInWindow)
	if !strings.Contains(out, want) {
		t.Errorf("ranged window-crossing cut footer missing %q: tail %q", want, out[budget:])
	}

	// A cut line that ends inside the window keeps its exact
	// total even when the file continues past 1MB.
	full := strings.Repeat("x", 100000) + "\n" + strings.Repeat("filler line here\n", 70000)
	if len(full) <= maxFileRead {
		t.Fatalf("fixture %d bytes not past cap", len(full))
	}
	out, err = renderFileRead("file_read", []byte(full[:maxFileRead+1]),
		fakeFileInfo{size: int64(len(full))}, fileReadArgs{Path: "x"}, budget)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, fmt.Sprintf("first %d of %d bytes)", budget, 100000)) {
		t.Errorf("in-window cut line lost exact total: tail %q", out[budget:])
	}
	if strings.Contains(out, "at least") {
		t.Errorf("in-window cut line hedged as at-least: tail %q", out[budget:])
	}
}

// --- 1c. Ranged window-truncated final line is disclosed ---

func TestFileReadRangedWindowTruncatedFinalLineDisclosed(t *testing.T) {
	// Line 1 fills the window up to 50 bytes from its end; line
	// 2's first 50 bytes fill the rest and it continues past
	// the window with no newline read.
	prefix := strings.Repeat("a", maxFileRead-51) + "\n" // maxFileRead-50 bytes
	data := []byte(prefix + strings.Repeat("x", 51))     // 50 in window + 1 past
	start, end := 2, 2
	for _, info := range []fakeFileInfo{
		{size: 3 * 1024 * 1024},
		{size: 0, mode: os.ModeNamedPipe},
	} {
		// Budget fits the in-window part whole: no budget cut,
		// but the line itself is cut off by the window and the
		// footer must say so instead of claiming the whole line.
		out, err := renderFileRead("file_read", data, info,
			fileReadArgs{Path: "x", StartLine: &start, EndLine: &end}, 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"line 2 continues past the 1MB read window",
			"only its first 50 bytes",
			"not reachable with start_line/end_line",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("info size %d: footer missing %q: tail %q", info.size, want, out[50:])
			}
		}
		if strings.Contains(out, "was cut at the") {
			t.Errorf("info size %d: footer falsely claims a budget cut: tail %q", info.size, out[50:])
		}
	}

	// Exact-budget in-window part: still a window truncation,
	// still not a budget cut.
	out, err := renderFileRead("file_read", data, fakeFileInfo{size: 3 * 1024 * 1024},
		fileReadArgs{Path: "x", StartLine: &start, EndLine: &end}, 50)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "line 2 continues past the 1MB read window") {
		t.Errorf("exact-budget window line missing disclosure: tail %q", out[50:])
	}
	if strings.Contains(out, "was cut at the 50-byte read budget") {
		t.Errorf("exact-budget window line falsely claimed budget-cut: tail %q", out[50:])
	}

	// Final line ending with its newline exactly at the window
	// end is whole: no window-truncation disclosure for it.
	whole := []byte(prefix + strings.Repeat("x", 49) + "\n" + "y")
	out, err = renderFileRead("file_read", whole, fakeFileInfo{size: 3 * 1024 * 1024},
		fileReadArgs{Path: "x", StartLine: &start, EndLine: &end}, 100)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "continues past the 1MB read window") {
		t.Errorf("whole final line falsely disclosed as window-truncated: tail %q", out[49:])
	}
}

// --- 2. Omitted summary boundary exactness (sweep) ---

// expectedOmittedCounts derives the omitted-summary counts by
// enumerating the lines of s directly — deliberately not the
// production formula. A line is complete when its content lies
// wholly in the span (an empty line counts when its position
// and terminating break lie in the span); it is a partial
// fragment when at least one of its content bytes lies in the
// span but its content is not wholly there.
func expectedOmittedCounts(s string, headEnd, tailStart int) (complete, partial, breaks int) {
	breaks = strings.Count(s[headEnd:tailStart], "\n")
	lineStart := 0
	for lineStart <= len(s) {
		nl := strings.IndexByte(s[lineStart:], '\n')
		var contentEnd, next int
		if nl < 0 {
			contentEnd, next = len(s), len(s)+1
		} else {
			contentEnd, next = lineStart+nl, lineStart+nl+1
		}
		if lineStart == len(s) && nl < 0 {
			break // no line after a trailing break / in empty input
		}
		if contentEnd == lineStart {
			// Empty line: wholly omitted only when its break
			// is inside the span.
			if lineStart >= headEnd && lineStart < tailStart {
				complete++
			}
		} else {
			overlapStart := max(lineStart, headEnd)
			overlapEnd := min(contentEnd, tailStart)
			switch {
			case overlapEnd <= overlapStart:
				// No content byte omitted.
			case lineStart >= headEnd && contentEnd <= tailStart:
				complete++
			default:
				partial++
			}
		}
		lineStart = next
	}
	return complete, partial, breaks
}

func TestTruncateOmittedSummaryBoundarySweep(t *testing.T) {
	patterns := [][]int{
		{0, 1, 3, 7, 16, 40},
		{5, 0, 0, 13, 1, 29},
		{20, 20, 0, 2, 11},
	}
	cases, spanStartsBreakHeadMid, tailStartsBreak := 0, 0, 0
	for pi, pattern := range patterns {
		var sb strings.Builder
		for i := 0; sb.Len() < 60000; i++ {
			sb.WriteString(strings.Repeat(string(rune('a'+i%26)), pattern[i%len(pattern)]))
			sb.WriteByte('\n')
		}
		s := sb.String()
		for limit := 1024; limit <= 6144; limit += 7 {
			out := TruncateToolResult(s, limit)
			if len(out) > limit {
				t.Fatalf("pattern %d limit %d: len %d > limit", pi, limit, len(out))
			}
			m := omittedSummaryRe.FindStringSubmatch(out)
			if m == nil {
				t.Fatalf("pattern %d limit %d: no omitted summary", pi, limit)
			}
			complete, _ := strconv.Atoi(m[1])
			partial, _ := strconv.Atoi(m[2])
			breaks, _ := strconv.Atoi(m[3])

			noticeIdx := strings.Index(out, "\n[truncated:")
			sumIdx := strings.Index(out, "[omitted summary:")
			sumEnd := strings.Index(out[sumIdx:], "]\n")
			if noticeIdx < 0 || sumIdx < 0 || sumEnd < 0 {
				t.Fatalf("pattern %d limit %d: malformed truncation output", pi, limit)
			}
			head, tail := out[:noticeIdx], out[sumIdx+sumEnd+2:]
			if !strings.HasPrefix(s, head) || !strings.HasSuffix(s, tail) {
				t.Fatalf("pattern %d limit %d: head/tail not prefix/suffix", pi, limit)
			}
			headEnd, tailStart := len(head), len(s)-len(tail)
			span := s[headEnd:tailStart]
			if strings.HasPrefix(span, "\n") && headEnd > 0 && s[headEnd-1] != '\n' {
				spanStartsBreakHeadMid++
			}
			if tailStart < len(s) && s[tailStart] == '\n' && !strings.HasSuffix(span, "\n") {
				tailStartsBreak++
			}
			wantComplete, wantPartial, wantBreaks := expectedOmittedCounts(s, headEnd, tailStart)
			if complete != wantComplete || partial != wantPartial || breaks != wantBreaks {
				t.Fatalf("pattern %d limit %d: summary complete=%d partial=%d breaks=%d, want complete=%d partial=%d breaks=%d (headEnd=%d tailStart=%d spanStarts=%q spanEnds=%q tailStarts=%q)",
					pi, limit, complete, partial, breaks, wantComplete, wantPartial, wantBreaks,
					headEnd, tailStart, span[:1], span[len(span)-1:], s[tailStart:tailStart+1])
			}
			cases++
		}
	}
	// The sweep is only meaningful if it actually hit the two
	// boundary compositions that were off by one.
	if spanStartsBreakHeadMid == 0 || tailStartsBreak == 0 {
		t.Fatalf("sweep missed boundary cases: spanStartsBreakHeadMid=%d tailStartsBreak=%d of %d cases",
			spanStartsBreakHeadMid, tailStartsBreak, cases)
	}
	t.Logf("sweep cases=%d spanStartsBreakHeadMid=%d tailStartsBreak=%d", cases, spanStartsBreakHeadMid, tailStartsBreak)
}
