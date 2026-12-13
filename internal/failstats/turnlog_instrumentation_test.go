package failstats

// Turn-log instrumentation tags (hist_tok/recall/revealed/
// tool_bytes/tool_max/cap_hits): the parser must surface them with
// presence flags so `orion stats cost` can tell a measured zero
// from a legacy line that predates the tags (unknown, never zero).

import "testing"

func TestParseTurnLineInstrumentationTags(t *testing.T) {
	line := "orion: 2026/12/14 06:00:00 app: chat 7: turn usage tokens=1000 prompt=900 completion=100 cached=0 steps=3 latency=1s model=m provider=p source=provider estimated=0 delta=+0 outcome=ok first_error=none tools=2 tool_errors=0 gate_denied=0 side=0 subagent=0 cache_reported=0 hist_tok=8192 recall=4 revealed=6 tool_bytes=40000 tool_max=32768 cap_hits=1"
	rec, ok := ParseTurnLine(line)
	if !ok {
		t.Fatalf("ParseTurnLine rejected instrumented line")
	}
	if rec.HistoryTokens != 8192 || !rec.HasHistoryTokens {
		t.Errorf("HistoryTokens = %d/%v, want 8192/true", rec.HistoryTokens, rec.HasHistoryTokens)
	}
	if rec.RecallItems != 4 || !rec.HasRecallItems {
		t.Errorf("RecallItems = %d/%v, want 4/true", rec.RecallItems, rec.HasRecallItems)
	}
	if rec.RevealedTools != 6 || !rec.HasRevealedTools {
		t.Errorf("RevealedTools = %d/%v, want 6/true", rec.RevealedTools, rec.HasRevealedTools)
	}
	if rec.ToolResultBytes != 40000 || !rec.HasToolResultBytes {
		t.Errorf("ToolResultBytes = %d/%v, want 40000/true", rec.ToolResultBytes, rec.HasToolResultBytes)
	}
	if rec.ToolResultMaxBytes != 32768 || !rec.HasToolResultMaxBytes {
		t.Errorf("ToolResultMaxBytes = %d/%v, want 32768/true", rec.ToolResultMaxBytes, rec.HasToolResultMaxBytes)
	}
	if rec.ToolCapHits != 1 || !rec.HasToolCapHits {
		t.Errorf("ToolCapHits = %d/%v, want 1/true", rec.ToolCapHits, rec.HasToolCapHits)
	}
	if rec.Corrupt {
		t.Errorf("instrumented line marked corrupt")
	}
}

func TestParseTurnLineLegacyHasNoInstrumentation(t *testing.T) {
	line := "orion: 2026/12/12 10:00:00 app: chat 7: turn usage tokens=1000 prompt=900 completion=100 cached=0 steps=1 latency=1s model=m provider=p source=provider estimated=0 delta=+0 outcome=ok first_error=none tools=0 tool_errors=0 gate_denied=0 side=0 subagent=0 cache_reported=0"
	rec, ok := ParseTurnLine(line)
	if !ok {
		t.Fatalf("ParseTurnLine rejected legacy line")
	}
	if rec.HasHistoryTokens || rec.HasRecallItems || rec.HasRevealedTools ||
		rec.HasToolResultBytes || rec.HasToolResultMaxBytes || rec.HasToolCapHits {
		t.Errorf("legacy line claims instrumentation present: %+v", rec)
	}
	// Measured zeros are present-and-zero, distinct from legacy.
	line += " hist_tok=0 recall=0 revealed=0 tool_bytes=0 tool_max=0 cap_hits=0"
	rec, ok = ParseTurnLine(line)
	if !ok || !rec.HasHistoryTokens || !rec.HasToolCapHits || rec.HistoryTokens != 0 || rec.ToolCapHits != 0 {
		t.Errorf("measured-zero line = %+v ok=%v, want present zeros", rec, ok)
	}
}

func TestParseTurnLineCorruptInstrumentation(t *testing.T) {
	line := "orion: 2026/12/14 06:00:00 app: chat 7: turn usage tokens=1000 prompt=900 completion=100 cached=0 steps=1 latency=1s model=m provider=p source=provider estimated=0 delta=+0 outcome=ok first_error=none tools=0 tool_errors=0 gate_denied=0 side=0 subagent=0 cache_reported=0 hist_tok=-5 recall=0 revealed=0 tool_bytes=0 tool_max=0 cap_hits=0"
	rec, ok := ParseTurnLine(line)
	if !ok {
		t.Fatalf("ParseTurnLine rejected line")
	}
	if !rec.Corrupt {
		t.Errorf("negative hist_tok must mark record corrupt")
	}
}
