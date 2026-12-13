package app

// Turn-log instrumentation tags: hist_tok/recall/revealed/
// tool_bytes/tool_max/cap_hits ride every new turn usage line
// (measured zeros included, so stats cost can tell them from
// legacy lines without the tags), appended after the pre-existing
// fields so older log readers keep parsing the same prefix.

import (
	"bytes"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/core"
	"github.com/irfan/orion/internal/failstats"
)

func TestTurnUsageLogCarriesInstrumentationTags(t *testing.T) {
	var logBuf bytes.Buffer
	a := &App{Logger: log.New(&logBuf, "orion: 2026/12/14 06:00:00 ", 0)}
	stats := &core.TurnStats{
		Provider: "p", Model: "m", Tokens: 1000, PromptTokens: 900,
		CompletionTokens: 100, Steps: 3, Duration: time.Second,
		UsageSource: "provider", ToolCalls: 2,
		HistoryTokens: 8192, RecallItems: 4, RevealedTools: 6,
		ToolResultBytes: 40000, ToolResultMaxBytes: 32768, ToolCapHits: 1,
	}
	a.logTurnUsage(7, stats, nil)
	line := logBuf.String()
	for _, want := range []string{
		"hist_tok=8192", "recall=4", "revealed=6",
		"tool_bytes=40000", "tool_max=32768", "cap_hits=1",
	} {
		if !strings.Contains(line, want) {
			t.Errorf("log missing %q; log:\n%s", want, line)
		}
	}
	if strings.Index(line, "cache_reported=") > strings.Index(line, "hist_tok=") {
		t.Errorf("instrumentation tags must append after cache_reported; log:\n%s", line)
	}
	// Round-trip through the stats parser: the writer shape is the
	// parser's contract.
	rec, ok := failstats.ParseTurnLine(strings.TrimSpace(line))
	if !ok || !rec.HasHistoryTokens || rec.HistoryTokens != 8192 || rec.ToolCapHits != 1 {
		t.Errorf("round-trip parse = %+v ok=%v", rec, ok)
	}
	// Measured zeros are tagged, not omitted.
	logBuf.Reset()
	a.logTurnUsage(7, &core.TurnStats{Provider: "p", Model: "m", UsageSource: "provider"}, nil)
	for _, want := range []string{"hist_tok=0", "recall=0", "revealed=0", "tool_bytes=0", "tool_max=0", "cap_hits=0"} {
		if !strings.Contains(logBuf.String(), want) {
			t.Errorf("zero stats log missing %q; log:\n%s", want, logBuf.String())
		}
	}
}
