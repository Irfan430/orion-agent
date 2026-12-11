package tools

// Caps tests: the central tool-result size cap (Registry.Execute),
// the per-tool truncation markers, and multi-megabyte outputs.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/permissions"
)

// --- TruncateToolResult ---

func TestTruncateToolResultUnderLimitUnchanged(t *testing.T) {
	if got := TruncateToolResult("short", 100); got != "short" {
		t.Fatalf("under-limit result changed: %q", got)
	}
	if got := TruncateToolResult(strings.Repeat("x", 100), 100); got != strings.Repeat("x", 100) {
		t.Fatalf("at-limit result changed (len %d)", len(got))
	}
}

func TestTruncateToolResultMarksOriginalSize(t *testing.T) {
	out := TruncateToolResult(strings.Repeat("y", 5000), 1024)
	omitted, head, tail, total := parseTruncNotice(t, out)
	if total != 5000 || omitted != total-head-tail || omitted <= 0 {
		t.Fatalf("notice: omitted %d head %d tail %d total %d", omitted, head, tail, total)
	}
	if len(out) > 1024 {
		t.Fatalf("truncated result too long: %d bytes (notice must fit inside the limit)", len(out))
	}
	if !strings.HasPrefix(out, strings.Repeat("y", head)) || !strings.HasSuffix(out, strings.Repeat("y", tail)) {
		t.Fatal("truncated result does not keep head and tail of the original")
	}
}

func TestTruncateToolResultDoesNotSplitUTF8(t *testing.T) {
	// Cut lands inside a multi-byte rune: the result must stay valid UTF-8.
	s := strings.Repeat("a", 1023) + "é" + strings.Repeat("b", 100)
	out := TruncateToolResult(s, 1024)
	if !utf8.ValidString(out) {
		t.Fatal("truncated result is not valid UTF-8")
	}
	// Head+tail: the head is all a's, the tail keeps the final b's,
	// and the é in the omitted middle never appears half-cut.
	if !strings.HasPrefix(out, strings.Repeat("a", 100)) {
		t.Fatal("truncated result should keep the ASCII head")
	}
	if !strings.HasSuffix(out, strings.Repeat("b", 100)) {
		t.Fatal("truncated result should keep the final bytes")
	}
}

func TestTruncateToolResultNonPositiveLimitMeansDefault(t *testing.T) {
	out := TruncateToolResult(strings.Repeat("z", DefaultMaxToolResultBytes+10), 0)
	if len(out) > DefaultMaxToolResultBytes {
		t.Fatalf("zero limit did not use the default cap: %d bytes", len(out))
	}
	if _, _, _, total := parseTruncNotice(t, out); total != DefaultMaxToolResultBytes+10 {
		t.Fatalf("zero limit notice total = %d, want %d", total, DefaultMaxToolResultBytes+10)
	}
}

// --- Registry central cap ---

// hugeTool returns whatever payload the test sets, unbounded: it
// stands in for any tool (built-in or added later) that produces
// far more output than the cap.
type hugeTool struct {
	payload string
	errText string
}

func (h hugeTool) Name() string        { return "calculator" }
func (h hugeTool) Description() string { return "Returns a huge payload for cap tests." }

// RiskClass declares the tool Safe (Register requires a class
// matching permissions.Classify; "calculator" is in the gate's Safe map).
func (h hugeTool) RiskClass() permissions.Class { return permissions.ClassSafe }
func (h hugeTool) Definition() model.ToolDefinition {
	return model.ToolDefinition{Name: "calculator", Description: h.Description(), Parameters: map[string]any{"type": "object"}}
}
func (h hugeTool) Execute(_ context.Context, _ json.RawMessage) (string, error) {
	if h.errText != "" {
		return "", fmt.Errorf("%s", h.errText)
	}
	return h.payload, nil
}

func TestRegistryCapsHugeResult(t *testing.T) {
	reg := NewRegistry()
	payload := strings.Repeat("q", 2*1024*1024) // 2 MiB
	if err := reg.Register(hugeTool{payload: payload}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	out, err := reg.Execute(context.Background(), "calculator", json.RawMessage("{}"))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(out) > DefaultMaxToolResultBytes {
		t.Fatalf("result not capped: %d bytes", len(out))
	}
	if _, _, _, total := parseTruncNotice(t, out); total != len(payload) {
		t.Fatalf("notice total = %d, want %d", total, len(payload))
	}
}

func TestRegistryCapsHugeErrorText(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(hugeTool{errText: strings.Repeat("e", 2*1024*1024)}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	_, err := reg.Execute(context.Background(), "calculator", json.RawMessage("{}"))
	if err == nil {
		t.Fatal("expected an error")
	}
	if len(err.Error()) > DefaultMaxToolResultBytes {
		t.Fatalf("error text not capped: %d bytes", len(err.Error()))
	}
	if !strings.Contains(err.Error(), "[truncated:") {
		t.Fatalf("capped error text has no marker: tail %q", err.Error()[len(err.Error())-120:])
	}
}

func TestRegistrySetMaxResultBytes(t *testing.T) {
	reg := NewRegistry()
	if got := reg.MaxResultBytes(); got != DefaultMaxToolResultBytes {
		t.Fatalf("default MaxResultBytes = %d, want %d", got, DefaultMaxToolResultBytes)
	}
	reg.SetMaxResultBytes(4096)
	if got := reg.MaxResultBytes(); got != 4096 {
		t.Fatalf("MaxResultBytes = %d, want 4096", got)
	}
	if err := reg.Register(hugeTool{payload: strings.Repeat("q", 100000)}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	out, err := reg.Execute(context.Background(), "calculator", json.RawMessage("{}"))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(out) > 4096 {
		t.Fatalf("custom cap not honoured: %d bytes", len(out))
	}
	if _, _, _, total := parseTruncNotice(t, out); total != 100000 {
		t.Fatalf("custom cap notice total = %d, want 100000", total)
	}
	// Non-positive restores the default.
	reg.SetMaxResultBytes(0)
	if got := reg.MaxResultBytes(); got != DefaultMaxToolResultBytes {
		t.Fatalf("SetMaxResultBytes(0) = %d, want default %d", got, DefaultMaxToolResultBytes)
	}
}

// --- Multi-megabyte tool outputs ---

func TestFileReadMultiMBTruncates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "big.txt")
	const size = 3 * 1024 * 1024
	if err := os.WriteFile(path, []byte(strings.Repeat("x", size)), 0o600); err != nil {
		t.Fatalf("write big file: %v", err)
	}
	// Tool level: first 1 MiB plus a marker with the true size.
	tool := &fileReadTool{roots: []string{dir}}
	out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"path": path}))
	if err != nil {
		t.Fatalf("file_read of a 3 MiB file should truncate, not fail: %v", err)
	}
	marker := fmt.Sprintf("\n[truncated to 1MB] (file is %d bytes)", size)
	if !strings.HasSuffix(out, marker) {
		t.Fatalf("missing size marker: tail %q", out[len(out)-100:])
	}
	if len(out) != maxFileRead+len(marker) {
		t.Fatalf("file_read output len = %d, want %d", len(out), maxFileRead+len(marker))
	}
	// Registry level (the central choke point): the same read
	// reaches the model capped at the default 256 KiB, with the
	// registry's own marker carrying the size it saw.
	reg, err := DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	regOut, err := reg.Execute(context.Background(), "file_read", mustJSON(t, map[string]any{"path": path}))
	if err != nil {
		t.Fatalf("registry file_read: %v", err)
	}
	if len(regOut) > DefaultMaxToolResultBytes+512 {
		// +512, not +100: the registry truncates at the cap and
		// then wraps an external-content result in the
		// untrusted-data delimiters (Audit 23 F-A23W3-13),
		// which add ~370 bytes after truncation.
		t.Fatalf("registry result not capped: %d bytes", len(regOut))
	}
	if _, _, _, total := parseTruncNotice(t, regOut); total != maxFileRead+len(marker) {
		t.Fatalf("registry notice total = %d, want %d", total, maxFileRead+len(marker))
	}
	// Head+tail (P2-7): file_read's own end marker, previously cut
	// off by head-only registry truncation, now survives in the tail.
	if !strings.Contains(regOut, "[truncated to 1MB]") {
		t.Fatal("file_read tail marker should survive registry truncation")
	}
}

func TestShellExecMultiMBTruncatesAndReportsTotal(t *testing.T) {
	tool := &shellExecTool{}
	out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"command": "yes x | head -c 3000000"}))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(out, "[truncated]") {
		t.Fatalf("expected [truncated] marker, output len %d", len(out))
	}
	// The writer counts discarded bytes, so the marker reports the
	// true output size (3,000,000), not just the cap.
	if !strings.Contains(out, "total output was 3000000 bytes") {
		t.Fatalf("marker should report the true total size: tail %q", out[len(out)-120:])
	}
	if len(out) > maxShellOutput+512 {
		t.Fatalf("output not capped: %d bytes", len(out))
	}
}

// --- Head+tail truncation (P2-7) ---

var truncNoticeRe = regexp.MustCompile(`\[truncated: omitted (\d+) bytes from the middle; showing first (\d+) bytes and last (\d+) bytes of (\d+) total bytes\]`)

func parseTruncNotice(t *testing.T, out string) (omitted, head, tail, total int) {
	t.Helper()
	m := truncNoticeRe.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no head+tail truncation notice in output (len %d)", len(out))
	}
	vals := make([]int, 4)
	for i, s := range m[1:] {
		v, err := strconv.Atoi(s)
		if err != nil {
			t.Fatalf("notice field %q: %v", s, err)
		}
		vals[i] = v
	}
	return vals[0], vals[1], vals[2], vals[3]
}

func TestTruncateToolResultHeadTail300KiB(t *testing.T) {
	// Plan check (P2-7): a 300 KiB result over the 256 KiB cap keeps
	// its ending visible.
	const size = 300 * 1024
	headMark := "HEAD-MARKER\n"
	tailMark := "\nTAIL-MARKER-END"
	midMark := "MIDDLE-MARKER-SHOULD-BE-OMITTED"
	s := headMark + strings.Repeat("a", 125*1024) + midMark +
		strings.Repeat("b", size-len(headMark)-125*1024-len(midMark)-len(tailMark)) + tailMark
	if len(s) != size {
		t.Fatalf("fixture size = %d, want %d", len(s), size)
	}
	out := TruncateToolResult(s, DefaultMaxToolResultBytes)
	if len(out) > DefaultMaxToolResultBytes {
		t.Fatalf("truncated result exceeds limit: %d > %d", len(out), DefaultMaxToolResultBytes)
	}
	if !strings.HasPrefix(out, headMark) {
		t.Fatal("head marker missing")
	}
	if !strings.HasSuffix(out, tailMark) {
		t.Fatalf("tail marker (final bytes) missing: suffix %q", out[len(out)-40:])
	}
	if strings.Contains(out, midMark) {
		t.Fatal("middle marker should have been omitted")
	}
	omitted, head, tail, total := parseTruncNotice(t, out)
	if total != size {
		t.Fatalf("notice total = %d, want %d", total, size)
	}
	if omitted != total-head-tail {
		t.Fatalf("notice arithmetic: omitted %d != total %d - head %d - tail %d", omitted, total, head, tail)
	}
	content := head + tail
	if head*100 < content*39 || head*100 > content*41 {
		t.Fatalf("head share not ~40%%: head %d of content %d", head, content)
	}
	if tail*100 < content*59 || tail*100 > content*61 {
		t.Fatalf("tail share not ~60%%: tail %d of content %d", tail, content)
	}
	// ASCII fixture: head + notice + tail accounts for every byte.
	notice := truncNoticeRe.FindString(out)
	if head+len(notice)+2+tail != len(out) { // +2 for the newlines around the notice
		t.Fatalf("byte accounting: head %d + notice %d + tail %d != out %d", head, len(notice), tail, len(out))
	}
	if out[:head] != s[:head] || out[len(out)-tail:] != s[len(s)-tail:] {
		t.Fatal("kept head/tail are not the original head/tail bytes")
	}
}

func TestTruncateToolResultMultibyteAtBothCuts(t *testing.T) {
	for _, r := range []string{"é", "€", "😀"} { // 2-, 3-, 4-byte runes
		for _, limit := range []int{1024, 1025, 1026, 1027, 4099} {
			s := strings.Repeat(r, 5000)
			out := TruncateToolResult(s, limit)
			if !utf8.ValidString(out) {
				t.Fatalf("rune %q limit %d: output not valid UTF-8", r, limit)
			}
			if len(out) > limit {
				t.Fatalf("rune %q limit %d: output %d bytes exceeds limit", r, limit, len(out))
			}
			omitted, head, tail, total := parseTruncNotice(t, out)
			if total != len(s) || omitted != total-head-tail {
				t.Fatalf("rune %q limit %d: notice omitted %d head %d tail %d total %d", r, limit, omitted, head, tail, total)
			}
			if out[:head] != s[:head] || out[len(out)-tail:] != s[len(s)-tail:] {
				t.Fatalf("rune %q limit %d: kept bytes are not original head/tail", r, limit)
			}
		}
	}
}

func TestTruncateToolResultBinaryishStaysValidUTF8(t *testing.T) {
	s := "HEAD" + strings.Repeat("\xff\xfe\x80\x81", 2000) + "TAIL"
	out := TruncateToolResult(s, 1024)
	if !utf8.ValidString(out) {
		t.Fatal("binary-ish result produced invalid UTF-8")
	}
	if len(out) > 1024 {
		t.Fatalf("output %d bytes exceeds limit", len(out))
	}
	if !strings.HasPrefix(out, "HEAD") || !strings.HasSuffix(out, "TAIL") {
		t.Fatal("head/tail markers missing on binary-ish result")
	}
	if !strings.Contains(out, "[truncated: omitted ") {
		t.Fatal("omitted-count notice missing on binary-ish result")
	}
}

func TestTruncateToolResultEmptyAndSmallEdges(t *testing.T) {
	if got := TruncateToolResult("", 1024); got != "" {
		t.Fatalf("empty result changed: %q", got)
	}
	if got := TruncateToolResult("x", 1024); got != "x" {
		t.Fatalf("small result changed: %q", got)
	}
	at := strings.Repeat("x", 1024)
	if got := TruncateToolResult(at, 1024); got != at {
		t.Fatal("at-limit result changed")
	}
	over := TruncateToolResult(strings.Repeat("x", 1025), 1024)
	if len(over) > 1024 {
		t.Fatalf("just-over-limit output %d bytes exceeds limit", len(over))
	}
	omitted, head, tail, total := parseTruncNotice(t, over)
	if total != 1025 || omitted != total-head-tail || omitted <= 0 {
		t.Fatalf("just-over-limit notice: omitted %d head %d tail %d total %d", omitted, head, tail, total)
	}
}

func TestTruncateToolResultTinyLimit(t *testing.T) {
	s := "HEAD" + strings.Repeat("m", 500) + "TAIL"
	out := TruncateToolResult(s, 64)
	if len(out) > 64 || !utf8.ValidString(out) {
		t.Fatalf("tiny limit: len %d valid %v", len(out), utf8.ValidString(out))
	}
	if !strings.HasPrefix(out, "HEAD") || !strings.HasSuffix(out, "TAIL") {
		t.Fatalf("tiny limit lost head/tail: %q", out)
	}
	if !strings.Contains(out, "[truncated: omitted ") {
		t.Fatalf("tiny limit lost notice: %q", out)
	}
	out = TruncateToolResult(s, 8)
	if len(out) > 8 || !utf8.ValidString(out) {
		t.Fatalf("micro limit: len %d valid %v (%q)", len(out), utf8.ValidString(out), out)
	}
}

func TestRegistryResultKeepsTailVisible(t *testing.T) {
	reg := NewRegistry()
	payload := "HEAD-MARKER" + strings.Repeat("q", 400*1024) + "TAIL-MARKER-END"
	if err := reg.Register(hugeTool{payload: payload}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	out, err := reg.Execute(context.Background(), "calculator", json.RawMessage("{}"))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(out) > DefaultMaxToolResultBytes {
		t.Fatalf("registry result exceeds cap: %d", len(out))
	}
	if !strings.HasPrefix(out, "HEAD-MARKER") || !strings.HasSuffix(out, "TAIL-MARKER-END") {
		t.Fatal("registry result lost head or tail marker")
	}
}
