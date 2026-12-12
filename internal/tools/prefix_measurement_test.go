package tools

import (
	"encoding/json"
	"testing"

	"github.com/irfan/orion/internal/model"
)

// TestRevealCacheTradeoffMeasurement measures the M-H2
// reveal-vs-cache tradeoff inputs (docs/prompt-cache-
// discipline.md): the stable core prefix, the full tool set a
// no-deferral request would carry, and the tail delta one
// reveal adds. Exact numbers are logged for the doc; the
// assertions pin the relations the tradeoff argument rests on
// (core is a strict prefix saving, one reveal costs far less
// than the whole deferred set), not brittle exact counts.
func TestRevealCacheTradeoffMeasurement(t *testing.T) {
	reg := fullTestRegistry(t)
	wireTokens := func(defs []model.ToolDefinition) int {
		type fn struct {
			Type     string               `json:"type"`
			Function model.ToolDefinition `json:"function"`
		}
		out := make([]fn, 0, len(defs))
		for _, d := range defs {
			out = append(out, fn{Type: "function", Function: d})
		}
		b, err := json.Marshal(out)
		if err != nil {
			t.Fatalf("marshal wire definitions: %v", err)
		}
		return model.CountTokens(string(b))
	}
	core := reg.CoreDefinitions()
	full := reg.Definitions()
	deferred := reg.DeferredDefinitions()
	coreTok, fullTok := wireTokens(core), wireTokens(full)
	// One typical reveal: cron_list (a small deferred tool).
	var oneReveal []model.ToolDefinition
	for _, d := range deferred {
		if d.Name == "cron_list" {
			oneReveal = append(append([]model.ToolDefinition(nil), core...), d)
		}
	}
	if oneReveal == nil {
		t.Fatal("cron_list not in deferred definitions")
	}
	oneTok := wireTokens(oneReveal)
	t.Logf("core tools=%d wire tokens=%d; full tools=%d wire tokens=%d; deferred=%d; core+1 reveal (cron_list) tokens=%d (tail delta %d)",
		len(core), coreTok, len(full), fullTok, len(deferred), oneTok, oneTok-coreTok)
	if coreTok >= fullTok {
		t.Errorf("core prefix %d tokens must be smaller than full set %d", coreTok, fullTok)
	}
	if oneTok-coreTok >= fullTok-coreTok {
		t.Errorf("one reveal delta %d must be far below the whole deferred set %d",
			oneTok-coreTok, fullTok-coreTok)
	}
}
