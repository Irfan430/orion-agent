package tools

// M-H6 budgeted retrieval: per-tool output caps, extractive
// summarise-on-overflow, file_read line ranges + large-file
// guidance, and measured fixture token deltas (before = the old
// uniform 256 KiB cap / whole-file dump, after = per-tool caps).

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/model"
)

func TestCapForToolPerToolBudgets(t *testing.T) {
	cases := map[string]int{
		"file_read":    32 * 1024,
		"grep":         16 * 1024,
		"glob":         8 * 1024,
		"file_list":    8 * 1024,
		"shell_exec":   16 * 1024,
		"code_exec":    16 * 1024,
		"web_fetch":    32 * 1024,
		"web_search":   16 * 1024,
		"browser":      16 * 1024,
		"process_list": 8 * 1024,
	}
	for name, want := range cases {
		if got := CapForTool(name, DefaultMaxToolResultBytes); got != want {
			t.Errorf("CapForTool(%q, default) = %d, want %d", name, got, want)
		}
	}
	// Unlisted tools keep the configured cap.
	if got := CapForTool("calculator", DefaultMaxToolResultBytes); got != DefaultMaxToolResultBytes {
		t.Errorf("unlisted tool cap = %d, want configured %d", got, DefaultMaxToolResultBytes)
	}
	// A user-lowered global cap still wins over the per-tool budget.
	if got := CapForTool("file_read", 4096); got != 4096 {
		t.Errorf("lowered global cap: got %d, want 4096", got)
	}
	// A user-raised global cap scales per-tool budgets up
	// proportionally (escape hatch), never past the global cap.
	if got := CapForTool("file_read", 4*DefaultMaxToolResultBytes); got != 128*1024 {
		t.Errorf("raised global cap: got %d, want %d", got, 128*1024)
	}
	if got := CapForTool("calculator", 4*DefaultMaxToolResultBytes); got != 4*DefaultMaxToolResultBytes {
		t.Errorf("raised global cap unlisted: got %d", got)
	}
	// Non-positive configured means the default, as elsewhere.
	if got := CapForTool("grep", 0); got != 16*1024 {
		t.Errorf("zero configured: got %d, want %d", got, 16*1024)
	}
}

func TestRegistryAppliesPerToolCap(t *testing.T) {
	reg, err := DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "big.txt")
	var sb strings.Builder
	for i := 1; i <= 4000; i++ {
		fmt.Fprintf(&sb, "line %d %s\n", i, strings.Repeat("word ", 10))
	}
	if err := os.WriteFile(path, []byte(sb.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := reg.Execute(context.Background(), "file_read", mustJSON(t, map[string]any{"path": path}))
	if err != nil {
		t.Fatalf("file_read: %v", err)
	}
	if len(out) > 32*1024 {
		t.Fatalf("registry file_read = %d bytes, want <= per-tool cap %d", len(out), 32*1024)
	}
	if !strings.Contains(out, "start_line") {
		t.Fatalf("large file_read lacks range guidance: tail %q", out[len(out)-300:])
	}
}

func TestTruncateExtractiveOmittedSummary(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 2000; i++ {
		fmt.Fprintf(&sb, "result line %d with some content here\n", i)
	}
	out := TruncateToolResult(sb.String(), 4096)
	if len(out) > 4096 {
		t.Fatalf("len %d > limit", len(out))
	}
	if !strings.Contains(out, "[omitted summary:") || !strings.Contains(out, "partial line fragments in the omitted middle") {
		t.Fatalf("no extractive omitted summary in %q", out[1000:1400])
	}
	// Single-line overflow: no fake line summary.
	out = TruncateToolResult(strings.Repeat("x", 100000), 4096)
	if strings.Contains(out, "[omitted summary:") {
		t.Fatal("single-line result got a line summary")
	}
}

func writeLines(t *testing.T, dir, name string, n int) string {
	t.Helper()
	var sb strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&sb, "line-%d\n", i)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(sb.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFileReadRanges(t *testing.T) {
	dir := t.TempDir()
	path := writeLines(t, dir, "f.txt", 100)
	tool := &fileReadTool{roots: []string{dir}}
	out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"path": path, "start_line": 10, "end_line": 12,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "line-10\nline-11\nline-12\n") {
		t.Fatalf("range read = %q", out)
	}
	if !strings.Contains(out, "showing lines 10-12 of 100") {
		t.Fatalf("range read lacks position footer: %q", out)
	}
	// Open-ended range.
	out, err = tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"path": path, "start_line": 98,
	}))
	if err != nil || !strings.HasPrefix(out, "line-98\nline-99\nline-100\n") {
		t.Fatalf("open range = %q err %v", out, err)
	}
	// Invalid ranges are invalid_args, not silent whole-file dumps.
	for _, args := range []map[string]any{
		{"path": path, "start_line": 0},
		{"path": path, "start_line": 50, "end_line": 40},
		{"path": path, "start_line": 101},
		{"path": path, "end_line": 5, "start_line": -1},
	} {
		if _, err := tool.Execute(context.Background(), mustJSON(t, args)); err == nil {
			t.Errorf("args %v: want error", args)
		}
	}
	// Small file, no range: byte-identical whole file.
	out, err = tool.Execute(context.Background(), mustJSON(t, map[string]any{"path": path}))
	if err != nil || !strings.HasPrefix(out, "line-1\n") || !strings.HasSuffix(out, "line-100\n") || strings.Contains(out, "[file is") {
		t.Fatalf("small whole read changed: %q err %v", out, err)
	}
}

func TestFileReadLargeDefaultGuidance(t *testing.T) {
	dir := t.TempDir()
	var sb strings.Builder
	for i := 1; i <= 4000; i++ {
		fmt.Fprintf(&sb, "line %d %s\n", i, strings.Repeat("word ", 10))
	}
	path := filepath.Join(dir, "big.txt")
	if err := os.WriteFile(path, []byte(sb.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	tool := &fileReadTool{roots: []string{dir}}
	out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"path": path}))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > 32*1024 {
		t.Fatalf("large default read = %d bytes, want bounded", len(out))
	}
	for _, want := range []string{"4000 lines", "grep", "start_line"} {
		if !strings.Contains(out, want) {
			t.Fatalf("guidance missing %q: tail %q", want, out[len(out)-400:])
		}
	}
	if strings.Contains(out, "line 4000") {
		t.Fatal("large default read dumped the whole file")
	}
}

// Measured fixture deltas: model.CountTokens on the exact strings
// the model would see before (uniform 256 KiB cap, whole-file
// dump) and after (per-tool cap / range guidance). Logged so the
// numbers are reproducible with -v; asserted so they cannot
// silently regress to no saving.
func TestBudgetedRetrievalFixtureTokenDeltas(t *testing.T) {
	dir := t.TempDir()
	var sb strings.Builder
	for i := 1; i <= 4000; i++ {
		fmt.Fprintf(&sb, "line %d %s\n", i, strings.Repeat("word ", 10))
	}
	content := sb.String()
	path := filepath.Join(dir, "big.txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	tool := &fileReadTool{roots: []string{dir}}
	after, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"path": path}))
	if err != nil {
		t.Fatal(err)
	}
	// Before: whole file under the old uniform cap (it fit).
	before := TruncateToolResult(content, DefaultMaxToolResultBytes)
	bTok, aTok := model.CountTokens(before), model.CountTokens(after)
	t.Logf("fixture file_read 4000-line file: before %d tokens (%d bytes), after %d tokens (%d bytes), delta %d tokens (%.1f%%)",
		bTok, len(before), aTok, len(after), aTok-bTok, 100*float64(aTok-bTok)/float64(bTok))
	if aTok >= bTok/2 {
		t.Fatalf("file_read fixture: after %d tokens, want < half of before %d", aTok, bTok)
	}

	// Shell/grep-shaped bulk output under old uniform cap vs the
	// new per-tool cap.
	var bulk strings.Builder
	for i := 0; i < 3000; i++ {
		fmt.Fprintf(&bulk, "match %d: some output text with several words in it\n", i)
	}
	bBefore := TruncateToolResult(bulk.String(), DefaultMaxToolResultBytes)
	bAfter := TruncateToolResult(bulk.String(), CapForTool("grep", DefaultMaxToolResultBytes))
	bbTok, baTok := model.CountTokens(bBefore), model.CountTokens(bAfter)
	t.Logf("fixture grep bulk output: before %d tokens (%d bytes), after %d tokens (%d bytes), delta %d tokens (%.1f%%)",
		bbTok, len(bBefore), baTok, len(bAfter), baTok-bbTok, 100*float64(baTok-bbTok)/float64(bbTok))
	if baTok >= bbTok/2 {
		t.Fatalf("grep fixture: after %d tokens, want < half of before %d", baTok, bbTok)
	}
}
