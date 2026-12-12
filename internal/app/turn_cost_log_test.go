package app

// M-H1 tagging tests: the turn usage line must distinguish
// side-call spend (memory selector / extraction / compaction),
// subagent spend, and whether the provider reported a cache
// split — without those tags `orion stats cost` cannot compute a
// side-call share or an honest cache-hit rate from the log, and
// historical lines stay "unknown" rather than assumed zero.

import (
	"bytes"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/core"
)

func TestTurnUsageLogCarriesCostTags(t *testing.T) {
	var logBuf bytes.Buffer
	a := &App{Logger: log.New(&logBuf, "orion: 2026/12/12 10:00:00 ", 0)}
	stats := &core.TurnStats{
		Provider: "p", Model: "m", Tokens: 1000, PromptTokens: 900,
		CompletionTokens: 100, CacheHitTokens: 450, CacheReported: true,
		Steps: 2, Duration: time.Second, UsageSource: "provider",
		SideTokens: 120, SubagentTokens: 30,
	}
	a.logTurnUsage(7, stats, nil)
	line := logBuf.String()
	for _, want := range []string{"side=120", "subagent=30", "cache_reported=1"} {
		if !strings.Contains(line, want) {
			t.Errorf("log missing %q; log:\n%s", want, line)
		}
	}
	// Appended after the M-G1 fields: the pre-existing prefix
	// shape is unchanged for older log readers.
	if strings.Index(line, "gate_denied=") > strings.Index(line, "side=") {
		t.Errorf("cost tags must append after gate_denied; log:\n%s", line)
	}
	// Unreported cache is tagged 0, distinct from a reported
	// zero hit — the denominator rule stats cost relies on.
	logBuf.Reset()
	stats.CacheReported = false
	stats.CacheHitTokens = 0
	a.logTurnUsage(7, stats, nil)
	if !strings.Contains(logBuf.String(), "cache_reported=0") {
		t.Errorf("unreported cache must tag cache_reported=0; log:\n%s", logBuf.String())
	}
}
