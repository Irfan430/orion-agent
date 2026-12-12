package model

import (
	"encoding/json"
	"strings"
	"testing"
)

// M-H2 (stable-prefix + cache discipline): Anthropic caching is
// explicit — without cache_control breakpoints nothing is ever
// cached, however stable the prefix. These tests pin the wire
// shape: breakpoints on the last stable tool and the system
// block, plus the last message block once a turn is multi-step
// (up to 3 of Anthropic's 4), and volatile system messages
// (recall sections, which the agent loop places after the
// history precisely because they change every turn) staying in
// place instead of being hoisted into the top-level system
// prompt, where their churn would invalidate the whole cached
// prefix.

func anthropicWire(t *testing.T, req ChatRequest) map[string]any {
	t.Helper()
	p := &anthropicProvider{cfg: ProviderConfig{Name: "anthropic", Model: "test-model"}}
	built, err := p.buildRequest(req, false)
	if err != nil {
		t.Fatalf("buildRequest: %v", err)
	}
	b, err := json.Marshal(built)
	if err != nil {
		t.Fatalf("marshal built request: %v", err)
	}
	var wire map[string]any
	if err := json.Unmarshal(b, &wire); err != nil {
		t.Fatalf("unmarshal wire: %v", err)
	}
	return wire
}

func cacheControlOf(t *testing.T, v any) bool {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	cc, ok := m["cache_control"].(map[string]any)
	return ok && cc["type"] == "ephemeral"
}

func countBreakpoints(v any) int {
	n := 0
	switch x := v.(type) {
	case map[string]any:
		if cc, ok := x["cache_control"].(map[string]any); ok && cc["type"] == "ephemeral" {
			n++
		}
		for _, sub := range x {
			n += countBreakpoints(sub)
		}
	case []any:
		for _, sub := range x {
			n += countBreakpoints(sub)
		}
	}
	return n
}

func cacheTestRequest() ChatRequest {
	return ChatRequest{
		Messages: []Message{
			{Role: "system", Content: "stable system prompt"},
			{Role: "user", Content: "earlier question"},
			{Role: "assistant", Content: "earlier answer"},
			{Role: "system", Content: "recall section that changes every turn"},
			{Role: "user", Content: "current question"},
		},
		Tools: []ToolDefinition{
			{Name: "core_a", Description: "a", Parameters: map[string]any{"type": "object"}},
			{Name: "core_b", Description: "b", Parameters: map[string]any{"type": "object"}},
			{Name: "revealed_c", Description: "c", Parameters: map[string]any{"type": "object"}},
		},
		StableTools: 2,
	}
}

// TestAnthropicCacheBreakpointsPlaced: the breakpoint sits on the
// last STABLE tool (revealed tools append after it, so a reveal
// does not move the tools breakpoint) and on the system block —
// never on volatile content. This is an initial user turn (the
// request ends with the question), so there is deliberately NO
// last-message breakpoint: a single-step turn never re-reads it,
// and marking it would pay the 1.25x cache-write premium on the
// whole history+recall+question delta for nothing (fix round 1,
// F2). The multi-step shape is pinned separately below.
func TestAnthropicCacheBreakpointsPlaced(t *testing.T) {
	wire := anthropicWire(t, cacheTestRequest())

	tools, _ := wire["tools"].([]any)
	if len(tools) != 3 {
		t.Fatalf("tools = %d, want 3", len(tools))
	}
	if cacheControlOf(t, tools[0]) {
		t.Error("tools[0] carries a breakpoint, want only the last stable tool")
	}
	if !cacheControlOf(t, tools[1]) {
		t.Error("tools[1] (last stable tool) has no cache_control breakpoint")
	}
	if cacheControlOf(t, tools[2]) {
		t.Error("tools[2] (revealed, volatile tail) carries a breakpoint")
	}

	sys, _ := wire["system"].([]any)
	if len(sys) != 1 {
		t.Fatalf("system = %v, want one content block", wire["system"])
	}
	block, _ := sys[0].(map[string]any)
	if block["type"] != "text" || block["text"] != "stable system prompt" {
		t.Errorf("system block = %v, want the stable prompt only", block)
	}
	if !cacheControlOf(t, block) {
		t.Error("system block has no cache_control breakpoint")
	}

	msgs, _ := wire["messages"].([]any)
	last, _ := msgs[len(msgs)-1].(map[string]any)
	if blocks, _ := last["content"].([]any); len(blocks) > 0 && cacheControlOf(t, blocks[len(blocks)-1]) {
		t.Errorf("last message = %v, want NO breakpoint on an initial user turn", last)
	}
	if got := countBreakpoints(wire); got != 2 {
		t.Errorf("breakpoints = %d, want 2 (stable tools, system) on an initial turn", got)
	}
}

// TestAnthropicVolatileSystemStaysInPlace: a system message after
// the history (the recall layout) must not be hoisted into the
// top-level system prompt — it rides in position as a user text
// block, so per-turn recall churn sits after the stable prefix.
func TestAnthropicVolatileSystemStaysInPlace(t *testing.T) {
	system, out, err := toAnthropicMessages(cacheTestRequest().Messages)
	if err != nil {
		t.Fatalf("toAnthropicMessages: %v", err)
	}
	if system != "stable system prompt" {
		t.Errorf("system = %q, want only the leading stable prompt", system)
	}
	if strings.Contains(system, "recall") {
		t.Errorf("volatile recall hoisted into system: %q", system)
	}
	// user, assistant, user(recall+question merged): the recall
	// text is present, in position, after the history.
	if len(out) != 3 {
		t.Fatalf("messages = %d, want 3: %+v", len(out), out)
	}
	last := out[2]
	if last.Role != "user" {
		t.Fatalf("last role = %q, want user", last.Role)
	}
	blocks, ok := last.Content.([]anthropicContentBlock)
	if !ok {
		t.Fatalf("last content = %T, want blocks", last.Content)
	}
	var texts []string
	for _, b := range blocks {
		texts = append(texts, b.Text)
	}
	joined := strings.Join(texts, "\n")
	if !strings.Contains(joined, "recall section") || !strings.Contains(joined, "current question") {
		t.Errorf("last turn = %q, want recall then question", joined)
	}
	if strings.Index(joined, "recall section") > strings.Index(joined, "current question") {
		t.Errorf("recall must precede the question it informs: %q", joined)
	}
}

// TestAnthropicOnlyFirstSystemMessageExtracts: ONLY the first
// system message is the stable prompt. A second system message
// is volatile by construction (the agent loop's recall/typed
// sections) and rides in position even when it is still
// leading — with empty history, or after the budget trim drops
// every history turn, recall would otherwise become "leading"
// and hoist into the cached system block, churning the prefix
// every turn (fix round 1, F1).
func TestAnthropicOnlyFirstSystemMessageExtracts(t *testing.T) {
	system, out, err := toAnthropicMessages([]Message{
		{Role: "system", Content: "stable prompt"},
		{Role: "system", Content: "volatile recall"},
		{Role: "user", Content: "hi"},
	})
	if err != nil {
		t.Fatalf("toAnthropicMessages: %v", err)
	}
	if system != "stable prompt" {
		t.Errorf("system = %q, want only the first system message", system)
	}
	if len(out) != 1 {
		t.Fatalf("messages = %d, want 1 (recall+question merged): %+v", len(out), out)
	}
	blocks, ok := out[0].Content.([]anthropicContentBlock)
	if !ok || len(blocks) != 2 || blocks[0].Text != "volatile recall" || blocks[1].Text != "hi" {
		t.Errorf("messages[0] = %+v, want recall block then question block", out[0])
	}
}

// TestAnthropicRecallNotHoistedWhenHistoryEmpty: the two shapes
// where recall becomes leading-adjacent — a first turn with no
// history (system, recall, typed-memory, question) and a turn
// whose history the budget trim dropped entirely (system,
// recall, question). In both, the cached system block must hold
// the stable prompt only and recall must stay in the messages.
func TestAnthropicRecallNotHoistedWhenHistoryEmpty(t *testing.T) {
	shapes := map[string][]Message{
		"first turn, empty history": {
			{Role: "system", Content: "stable system prompt"},
			{Role: "system", Content: "recall section that changes every turn"},
			{Role: "system", Content: "typed memory section that also changes"},
			{Role: "user", Content: "current question"},
		},
		"trim dropped all history": {
			{Role: "system", Content: "stable system prompt"},
			{Role: "system", Content: "recall section that changes every turn"},
			{Role: "user", Content: "current question"},
		},
	}
	for name, msgs := range shapes {
		t.Run(name, func(t *testing.T) {
			req := cacheTestRequest()
			req.Messages = msgs
			wire := anthropicWire(t, req)
			sys, _ := wire["system"].([]any)
			if len(sys) != 1 {
				t.Fatalf("system = %v, want one content block", wire["system"])
			}
			block, _ := sys[0].(map[string]any)
			if block["text"] != "stable system prompt" {
				t.Errorf("system block = %v, want the stable prompt only (recall hoisted?)", block)
			}
			wireMsgs, _ := wire["messages"].([]any)
			raw, _ := json.Marshal(wireMsgs)
			if !strings.Contains(string(raw), "recall section") {
				t.Errorf("messages = %s, want recall riding in position", raw)
			}
			if got := countBreakpoints(wire); got != 2 {
				t.Errorf("breakpoints = %d, want 2 (stable tools, system; initial turn)", got)
			}
		})
	}
}

// TestAnthropicCacheBreakpointsMinimalRequest: a tool-less
// side call (selector/extraction/compaction shape: stable
// system, volatile transcript) gets only the system breakpoint
// — never a last-message one, which would pay the cache-write
// premium on content that will never repeat. A request with
// neither system nor tools gets none.
func TestAnthropicCacheBreakpointsMinimalRequest(t *testing.T) {
	wire := anthropicWire(t, ChatRequest{
		Messages: []Message{{Role: "user", Content: "hi"}},
	})
	if _, ok := wire["system"]; ok {
		t.Errorf("system present for a systemless request: %v", wire["system"])
	}
	if _, ok := wire["tools"]; ok {
		t.Errorf("tools present for a toolless request: %v", wire["tools"])
	}
	if got := countBreakpoints(wire); got != 0 {
		t.Errorf("breakpoints = %d, want 0 for a bare side call", got)
	}

	wire = anthropicWire(t, ChatRequest{
		Messages: []Message{
			{Role: "system", Content: "You extract session memory."},
			{Role: "user", Content: "a volatile transcript that never repeats"},
		},
	})
	if got := countBreakpoints(wire); got != 1 {
		t.Errorf("breakpoints = %d, want 1 (system only, no last-message)", got)
	}
}

// TestAnthropicStableToolsSemantics: StableTools distinguishes
// "unspecified" from "zero stable" (fix round 1, F3). Negative
// means unspecified — the whole list is treated as stable and
// the breakpoint lands on the last tool. Zero means NO tool is
// stable (e.g. a skill filter that kept only revealed tools):
// no tools breakpoint at all, never one on a volatile tail
// tool. Beyond the list clamps to the last tool.
func TestAnthropicStableToolsSemantics(t *testing.T) {
	cases := []struct {
		stable    int
		wantTool  int // index carrying the breakpoint, -1 for none
		wantTotal int
	}{
		{-1, 2, 2}, // unspecified: whole list stable
		{-5, 2, 2}, // any negative is unspecified
		{0, -1, 1}, // zero stable: system breakpoint only
		{1, 0, 2},
		{3, 2, 2},
		{99, 2, 2}, // clamped
	}
	for _, c := range cases {
		req := cacheTestRequest()
		req.StableTools = c.stable
		wire := anthropicWire(t, req)
		tools, _ := wire["tools"].([]any)
		for i, tool := range tools {
			if got := cacheControlOf(t, tool); got != (i == c.wantTool) {
				t.Errorf("StableTools=%d: tools[%d] breakpoint = %v, want %v",
					c.stable, i, got, i == c.wantTool)
			}
		}
		if got := countBreakpoints(wire); got != c.wantTotal {
			t.Errorf("StableTools=%d: breakpoints = %d, want %d", c.stable, got, c.wantTotal)
		}
	}
}

// TestAnthropicLastMessageBreakpointOnlyMultiStep: the
// last-message breakpoint fires only once the turn is already
// multi-step — the request ends with (or contains, after a
// merged reminder) a tool result, so a next step is likely to
// re-read the prefix. On the initial user turn it never fires
// (pinned in TestAnthropicCacheBreakpointsPlaced): single-step
// turns are the common case and would pay the 1.25x write
// premium on content nothing re-reads (fix round 1, F2).
func TestAnthropicLastMessageBreakpointOnlyMultiStep(t *testing.T) {
	multiStep := func(tail ...Message) ChatRequest {
		req := cacheTestRequest()
		req.Messages = append(req.Messages,
			Message{Role: "assistant", ToolCalls: []ToolCall{{ID: "call_1", Name: "core_a", Arguments: "{}"}}},
		)
		req.Messages = append(req.Messages, tail...)
		return req
	}
	lastBlocks := func(t *testing.T, wire map[string]any) []any {
		t.Helper()
		msgs, _ := wire["messages"].([]any)
		last, _ := msgs[len(msgs)-1].(map[string]any)
		blocks, _ := last["content"].([]any)
		if len(blocks) == 0 {
			t.Fatalf("last message = %v, want content blocks", last)
		}
		return blocks
	}

	t.Run("ends with tool result", func(t *testing.T) {
		wire := anthropicWire(t, multiStep(
			Message{Role: "tool", ToolCallID: "call_1", Content: "tool output"},
		))
		blocks := lastBlocks(t, wire)
		last, _ := blocks[len(blocks)-1].(map[string]any)
		if last["type"] != "tool_result" || !cacheControlOf(t, last) {
			t.Errorf("last block = %v, want tool_result with breakpoint", last)
		}
		if got := countBreakpoints(wire); got != 3 {
			t.Errorf("breakpoints = %d, want 3 (stable tools, system, last message)", got)
		}
	})

	t.Run("tool result plus merged reminder", func(t *testing.T) {
		wire := anthropicWire(t, multiStep(
			Message{Role: "tool", ToolCallID: "call_1", Content: "tool output"},
			Message{Role: "user", Content: "reminder: finish the deferred call"},
		))
		blocks := lastBlocks(t, wire)
		if !cacheControlOf(t, blocks[len(blocks)-1]) {
			t.Errorf("last block = %v, want breakpoint (turn is multi-step)", blocks[len(blocks)-1])
		}
		if got := countBreakpoints(wire); got != 3 {
			t.Errorf("breakpoints = %d, want 3", got)
		}
	})
}

// TestAnthropicEmptyBlocksGetNoBreakpoint: empty/whitespace
// shapes never carry cache_control (fix round 1, F4) — a
// whitespace-only system prompt produces no system block, an
// empty tool result is not marked, and a whitespace text block
// after a tool result is skipped in favour of the last block
// with actual content.
func TestAnthropicEmptyBlocksGetNoBreakpoint(t *testing.T) {
	t.Run("whitespace system prompt", func(t *testing.T) {
		req := cacheTestRequest()
		req.Messages[0].Content = "  \n\t "
		wire := anthropicWire(t, req)
		if _, ok := wire["system"]; ok {
			t.Errorf("system present for a whitespace-only prompt: %v", wire["system"])
		}
		if got := countBreakpoints(wire); got != 1 {
			t.Errorf("breakpoints = %d, want 1 (stable tools only)", got)
		}
	})

	t.Run("empty tool result", func(t *testing.T) {
		req := cacheTestRequest()
		req.Messages = append(req.Messages,
			Message{Role: "assistant", ToolCalls: []ToolCall{{ID: "call_1", Name: "core_a", Arguments: "{}"}}},
			Message{Role: "tool", ToolCallID: "call_1", Content: ""},
		)
		wire := anthropicWire(t, req)
		if got := countBreakpoints(wire); got != 2 {
			t.Errorf("breakpoints = %d, want 2 (no mark on the empty tool result)", got)
		}
	})

	t.Run("whitespace text after tool result", func(t *testing.T) {
		req := cacheTestRequest()
		req.Messages = append(req.Messages,
			Message{Role: "assistant", ToolCalls: []ToolCall{{ID: "call_1", Name: "core_a", Arguments: "{}"}}},
			Message{Role: "tool", ToolCallID: "call_1", Content: "tool output"},
			Message{Role: "user", Content: "   "},
		)
		wire := anthropicWire(t, req)
		msgs, _ := wire["messages"].([]any)
		last, _ := msgs[len(msgs)-1].(map[string]any)
		blocks, _ := last["content"].([]any)
		if len(blocks) != 2 {
			t.Fatalf("last message blocks = %v, want tool_result + whitespace text", blocks)
		}
		if !cacheControlOf(t, blocks[0]) {
			t.Errorf("tool_result block = %v, want the breakpoint", blocks[0])
		}
		if cacheControlOf(t, blocks[1]) {
			t.Errorf("whitespace text block = %v, must not carry cache_control", blocks[1])
		}
	})
}

// TestAnthropicStablePrefixBytesAcrossTurns: two turns that
// differ only in volatile content (recall section + current
// question) produce byte-identical tools and system wire JSON —
// the prefix a cache can actually hit.
func TestAnthropicStablePrefixBytesAcrossTurns(t *testing.T) {
	prefix := func(req ChatRequest) string {
		wire := anthropicWire(t, req)
		b, err := json.Marshal(map[string]any{"tools": wire["tools"], "system": wire["system"]})
		if err != nil {
			t.Fatalf("marshal prefix: %v", err)
		}
		return string(b)
	}
	turn1 := cacheTestRequest()
	turn2 := cacheTestRequest()
	turn2.Messages[3].Content = "a completely different recall section"
	turn2.Messages[4].Content = "a different question"
	if a, b := prefix(turn1), prefix(turn2); a != b {
		t.Errorf("stable prefix differs across turns:\nturn1: %s\nturn2: %s", a, b)
	}
}
