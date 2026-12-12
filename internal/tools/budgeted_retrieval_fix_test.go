package tools

// M-H6 fix round 1 (review FAIL): long-line footer truthfulness,
// exact omitted-summary counts gated on the omitted span, raised-cap
// scaling of file_read/shell self-bounds, honest unknown size past
// 1MB, and cap overflow clamping.

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// --- 1. Long-line footer ---

func TestFileReadLongLineFooterTruthful(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "long.txt")
	content := strings.Repeat("x", 100*1024) + "\nsecond line\nthird line\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	tool := &fileReadTool{roots: []string{dir}}

	// Unranged: line 1 is cut mid-line at the byte budget. The
	// footer must say so, must not claim "showing lines 1-1", and
	// must not offer a range continuation that skips the remainder.
	out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"path": path}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"line 1 was cut at the 24576-byte read budget",
		"not reachable with start_line/end_line",
		"shell_exec",
		"grep",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("unranged long-line footer missing %q: tail %q", want, out[len(out)-400:])
		}
	}
	if strings.Contains(out, "showing lines 1-1") {
		t.Errorf("footer falsely claims whole line 1 shown: tail %q", out[len(out)-400:])
	}
	if strings.Contains(out, "Continue with start_line=2") {
		t.Errorf("footer offers continuation skipping the line remainder: tail %q", out[len(out)-400:])
	}

	// Ranged over the long line: a continuation to the next line is
	// fine only if it says it skips the rest of the cut line.
	out, err = tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"path": path, "start_line": 1, "end_line": 3,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "line 1 was cut at the 24576-byte read budget") ||
		!strings.Contains(out, "not reachable with start_line/end_line") {
		t.Errorf("ranged long-line footer untruthful: tail %q", out[len(out)-400:])
	}
	if strings.Contains(out, "Continue with start_line=2") &&
		!strings.Contains(out, "skipping the rest of line 1") {
		t.Errorf("ranged continuation skips remainder silently: tail %q", out[len(out)-400:])
	}
	if strings.Contains(out, "showing lines 1-1") {
		t.Errorf("ranged footer falsely claims whole line 1 shown: tail %q", out[len(out)-400:])
	}
}

// --- 2. Omitted summary exactness + span gate ---

var omittedSummaryRe = regexp.MustCompile(`\[omitted summary: (\d+) complete lines plus (\d+) partial line fragments in the omitted middle \((\d+) line breaks\)`)

func TestTruncateOmittedSummaryExactCounts(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 2000; i++ {
		fmt.Fprintf(&sb, "result line %d with some content here\n", i)
	}
	s := sb.String()
	out := TruncateToolResult(s, 4096)
	if len(out) > 4096 {
		t.Fatalf("len %d > limit", len(out))
	}
	m := omittedSummaryRe.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no exact omitted summary in %q", out[1000:1500])
	}
	complete, _ := strconv.Atoi(m[1])
	partial, _ := strconv.Atoi(m[2])
	breaks, _ := strconv.Atoi(m[3])

	// Derive the actual omitted span from the kept head and tail.
	noticeIdx := strings.Index(out, "\n[truncated:")
	if noticeIdx < 0 {
		t.Fatal("no truncation notice")
	}
	head := out[:noticeIdx]
	sumIdx := strings.Index(out, "[omitted summary:")
	sumEnd := strings.Index(out[sumIdx:], "]\n")
	if sumEnd < 0 {
		t.Fatal("no summary terminator")
	}
	tail := out[sumIdx+sumEnd+2:]
	if !strings.HasPrefix(s, head) || !strings.HasSuffix(s, tail) {
		t.Fatal("head/tail are not prefix/suffix of input")
	}
	span := s[len(head) : len(s)-len(tail)]
	// Independent expectation: enumerate the lines of s (see
	// expectedOmittedCounts), not the production formula.
	wantComplete, wantPartial, wantBreaks := expectedOmittedCounts(s, len(head), len(s)-len(tail))
	if breaks != wantBreaks || complete != wantComplete || partial != wantPartial {
		t.Fatalf("summary complete=%d partial=%d breaks=%d, want complete=%d partial=%d breaks=%d (span %d bytes)",
			complete, partial, breaks, wantComplete, wantPartial, wantBreaks, len(span))
	}
}

func TestTruncateOmittedSummaryGatedOnSpan(t *testing.T) {
	// Many lines overall, but the omitted middle is one huge line:
	// no line summary may be claimed for the span.
	var sb strings.Builder
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&sb, "h%03d\n", i)
	}
	sb.WriteString(strings.Repeat("x", 100000) + "\n")
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&sb, "t%03d\n", i)
	}
	out := TruncateToolResult(sb.String(), 4096)
	if len(out) > 4096 {
		t.Fatalf("len %d > limit", len(out))
	}
	if strings.Contains(out, "[omitted summary:") {
		t.Fatalf("summary claimed for a single-line omitted span: %q", out[1500:1900])
	}
}

// --- 3. Raised cap scales file_read / shell self-bounds ---

func TestRaisedCapScalesFileReadSelfBound(t *testing.T) {
	dir := t.TempDir()
	var sb strings.Builder
	for i := 1; i <= 4000; i++ {
		fmt.Fprintf(&sb, "line %d %s\n", i, strings.Repeat("word ", 10))
	}
	path := filepath.Join(dir, "big.txt")
	if err := os.WriteFile(path, []byte(sb.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	reg, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	reg.SetMaxResultBytes(4 * DefaultMaxToolResultBytes)
	out, err := reg.Execute(context.Background(), "file_read", mustJSON(t, map[string]any{"path": path}))
	if err != nil {
		t.Fatal(err)
	}
	// Scaled budget is 96 KiB of content under a 128 KiB cap; the
	// old fixed 24 KiB self-bound returned ~24 KiB regardless.
	if len(out) < 48*1024 {
		t.Fatalf("raised-cap file_read = %d bytes, self-bound did not scale", len(out))
	}
	if len(out) > CapForTool("file_read", 4*DefaultMaxToolResultBytes) {
		t.Fatalf("raised-cap file_read = %d bytes, over scaled cap", len(out))
	}
	if !strings.Contains(out, "start_line") {
		t.Fatalf("raised-cap file_read lacks range guidance: tail %q", out[len(out)-300:])
	}
}

func TestLoweredCapScalesFileReadSelfBound(t *testing.T) {
	dir := t.TempDir()
	var sb strings.Builder
	for i := 1; i <= 4000; i++ {
		fmt.Fprintf(&sb, "line %d %s\n", i, strings.Repeat("word ", 10))
	}
	path := filepath.Join(dir, "big.txt")
	if err := os.WriteFile(path, []byte(sb.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	reg, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	reg.SetMaxResultBytes(4096)
	out, err := reg.Execute(context.Background(), "file_read", mustJSON(t, map[string]any{"path": path}))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > 4096 {
		t.Fatalf("lowered-cap file_read = %d bytes, over cap", len(out))
	}
	// With the self-bound scaled down, the guidance footer fits
	// whole inside the cap instead of being head/tail truncated.
	if strings.Contains(out, "[truncated:") {
		t.Fatalf("lowered-cap file_read was registry-truncated, self-bound did not scale down: %q", out)
	}
	if !strings.Contains(out, "start_line") {
		t.Fatalf("lowered-cap file_read lacks range guidance: %q", out)
	}
}

func TestRaisedCapScalesShellSelfBound(t *testing.T) {
	reg, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	reg.SetMaxResultBytes(4 * DefaultMaxToolResultBytes)
	out, err := reg.Execute(context.Background(), "shell_exec", mustJSON(t, map[string]any{
		"command": "seq 1 30000",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > CapForTool("shell_exec", 4*DefaultMaxToolResultBytes) {
		t.Fatalf("raised-cap shell = %d bytes, over scaled cap", len(out))
	}
	// seq output is ~168 KiB. With the self-bound scaled past it,
	// registry head/tail truncation keeps the final lines; the old
	// fixed 64 KiB self-bound cut head-only around line 11000.
	if !strings.Contains(out, "30000") {
		t.Fatalf("raised-cap shell lost the output tail, self-bound did not scale: tail %q", out[len(out)-300:])
	}
}

// --- 4. Honest size past 1MB + ranged start past the read window ---

type fakeFileInfo struct {
	size int64
	mode os.FileMode
}

func (f fakeFileInfo) Name() string       { return "fake" }
func (f fakeFileInfo) Size() int64        { return f.size }
func (f fakeFileInfo) Mode() os.FileMode  { return f.mode }
func (f fakeFileInfo) ModTime() time.Time { return time.Time{} }
func (f fakeFileInfo) IsDir() bool        { return false }
func (f fakeFileInfo) Sys() any           { return nil }

func linesData(n int) []byte {
	var sb strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&sb, "line-%d %s\n", i, strings.Repeat("w", 48))
	}
	return []byte(sb.String())
}

func TestFileReadBeyondLimitUnknownSize(t *testing.T) {
	full := linesData(20000) // ~1.16 MB, past the 1MB read cap
	if len(full) <= maxFileRead {
		t.Fatalf("fixture %d bytes not past cap", len(full))
	}
	data := full[:maxFileRead+1] // readFileBounded's contract
	// FIFO: fstat size 0. Grew during read: fstat size under cap.
	// Neither knows the true size; the footer must not invent one.
	for _, info := range []fakeFileInfo{
		{size: 0, mode: os.ModeNamedPipe},
		{size: 500000, mode: 0},
	} {
		out, err := renderFileRead("file_read", data, info, fileReadArgs{Path: "x"}, defaultFileReadBytes)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "size is unknown") {
			t.Errorf("info size %d: footer does not admit unknown size: tail %q", info.size, out[len(out)-400:])
		}
		if strings.Contains(out, fmt.Sprintf("file is %d bytes", maxFileRead+1)) {
			t.Errorf("info size %d: footer invents exact size: tail %q", info.size, out[len(out)-400:])
		}
		if !strings.Contains(out, "1MB") {
			t.Errorf("info size %d: footer missing 1MB limit: tail %q", info.size, out[len(out)-400:])
		}
	}
	// Known size (regular file fstat past the cap) stays exact.
	out, err := renderFileRead("file_read", data, fakeFileInfo{size: 3 * 1024 * 1024}, fileReadArgs{Path: "x"}, defaultFileReadBytes)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, fmt.Sprintf("file is %d bytes", 3*1024*1024)) {
		t.Fatalf("known-size footer lost exact size: tail %q", out[len(out)-400:])
	}
}

func TestFileReadRangedStartPastReadWindow(t *testing.T) {
	full := linesData(20000)
	data := full[:maxFileRead+1]
	start := 99999
	_, err := renderFileRead("file_read", data, fakeFileInfo{size: int64(len(full))},
		fileReadArgs{Path: "x", StartLine: &start}, defaultFileReadBytes)
	if err == nil {
		t.Fatal("start past read window: want error")
	}
	if strings.Contains(err.Error(), "past the end of the file") {
		t.Fatalf("error falsely claims end of file for >1MB file: %v", err)
	}
	if !strings.Contains(err.Error(), "shell_exec") {
		t.Fatalf("error lacks shell_exec guidance: %v", err)
	}
	// A start genuinely past the end of a fully-read file keeps
	// the plain past-end error.
	small := linesData(10)
	start = 11
	_, err = renderFileRead("file_read", small, fakeFileInfo{size: int64(len(small))},
		fileReadArgs{Path: "x", StartLine: &start}, defaultFileReadBytes)
	if err == nil || !strings.Contains(err.Error(), "past the end of the file") {
		t.Fatalf("small file past-end error changed: %v", err)
	}
}

// --- 5. Cap overflow clamping ---

func TestCapForToolOverflowClamped(t *testing.T) {
	const configMax = 10 * 1024 * 1024
	if got := CapForTool("file_read", math.MaxInt); got != CapForTool("file_read", configMax) {
		t.Fatalf("CapForTool(file_read, MaxInt) = %d, want clamped %d", got, CapForTool("file_read", configMax))
	}
	if got := CapForTool("calculator", math.MaxInt); got != configMax {
		t.Fatalf("CapForTool(calculator, MaxInt) = %d, want clamped %d", got, configMax)
	}
	if got := CapForTool("file_read", configMax); got != 1280*1024 {
		t.Fatalf("CapForTool(file_read, config max) = %d, want %d", got, 1280*1024)
	}
	// Exact scaling at a non-multiple configured cap (no
	// divide-first precision loss).
	if got := CapForTool("file_read", 300000); got != 37500 {
		t.Fatalf("CapForTool(file_read, 300000) = %d, want 37500", got)
	}
	reg := NewRegistry()
	reg.SetMaxResultBytes(math.MaxInt)
	if got := reg.MaxResultBytes(); got != configMax {
		t.Fatalf("SetMaxResultBytes(MaxInt) stored %d, want clamped %d", got, configMax)
	}
}
