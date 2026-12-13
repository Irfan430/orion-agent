package coststats

// Turn-log instrumentation aggregation: distributions are computed
// only over turns carrying the tags; legacy turns are disclosed as
// uninstrumented, never averaged in as zeros (that would halve a
// history-fill median the day the tags land).

import (
	"bytes"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/failstats"
)

func instrumentedTurn(hist, recall, revealed, toolBytes, toolMax, capHits int) failstats.TurnRecord {
	t := turn(1000, 900, 0, 3, "p", "m")
	t.HistoryTokens, t.HasHistoryTokens = hist, true
	t.RecallItems, t.HasRecallItems = recall, true
	t.RevealedTools, t.HasRevealedTools = revealed, true
	t.ToolResultBytes, t.HasToolResultBytes = toolBytes, true
	t.ToolResultMaxBytes, t.HasToolResultMaxBytes = toolMax, true
	t.ToolCapHits, t.HasToolCapHits = capHits, true
	return t
}

func TestAggregateInstrumentation(t *testing.T) {
	turns := []failstats.TurnRecord{
		instrumentedTurn(1000, 0, 0, 0, 0, 0),
		instrumentedTurn(3000, 2, 4, 10000, 8000, 0),
		instrumentedTurn(8192, 5, 10, 40000, 32768, 2),
		turn(1000, 900, 0, 1, "p", "m"), // legacy: no tags
	}
	rep := Aggregate(turns)
	if rep.InstrumentedTurns != 3 || rep.UninstrumentedTurns != 1 {
		t.Errorf("instrumented/uninstrumented = %d/%d, want 3/1", rep.InstrumentedTurns, rep.UninstrumentedTurns)
	}
	// Hand-derived: hist values 1000,3000,8192 -> median 3000, p90 8192.
	if rep.HistoryTokens.N != 3 || rep.HistoryTokens.Median != 3000 || rep.HistoryTokens.P90 != 8192 {
		t.Errorf("HistoryTokens = %+v, want n3 median3000 p90 8192", rep.HistoryTokens)
	}
	if rep.RecallItems.Median != 2 || rep.RevealedTools.Median != 4 {
		t.Errorf("Recall/Revealed median = %v/%v, want 2/4", rep.RecallItems.Median, rep.RevealedTools.Median)
	}
	if rep.ToolResultBytes.Median != 10000 || rep.ToolResultMaxBytes.Max != 32768 {
		t.Errorf("ToolBytes median %v ToolMax max %v, want 10000/32768", rep.ToolResultBytes.Median, rep.ToolResultMaxBytes.Max)
	}
	if rep.ToolCapHits != 2 || rep.ToolCapHitTurns != 1 {
		t.Errorf("cap hits/turns = %d/%d, want 2/1", rep.ToolCapHits, rep.ToolCapHitTurns)
	}
	var buf bytes.Buffer
	Format(&buf, rep)
	out := buf.String()
	for _, want := range []string{"hist_tok", "cap_hits", "1 uninstrumented"} {
		if !strings.Contains(out, want) {
			t.Errorf("Format missing %q:\n%s", want, out)
		}
	}
}

func TestAggregateInstrumentationUnknownOnLegacyOnly(t *testing.T) {
	rep := Aggregate([]failstats.TurnRecord{turn(1000, 900, 0, 1, "p", "m")})
	if rep.InstrumentedTurns != 0 || rep.HistoryTokens.N != 0 {
		t.Errorf("legacy-only instrumented = %d n=%d, want 0/0", rep.InstrumentedTurns, rep.HistoryTokens.N)
	}
	var buf bytes.Buffer
	Format(&buf, rep)
	if !strings.Contains(buf.String(), "instrumentation unknown") {
		t.Errorf("legacy-only Format must say instrumentation unknown:\n%s", buf.String())
	}
}

func TestAggregateInstrumentationInconsistentIsCorrupt(t *testing.T) {
	// tool_max larger than the sum of all results cannot come from
	// the writer; exclude and count corrupt like other bad fields.
	rep := Aggregate([]failstats.TurnRecord{instrumentedTurn(100, 0, 0, 10, 999, 0)})
	if rep.Corrupt != 1 || rep.Turns != 0 {
		t.Errorf("inconsistent tool_max: corrupt=%d turns=%d, want 1/0", rep.Corrupt, rep.Turns)
	}
}
