// Package tools — tool deferral (Hermes-style) and the tool_search tool.
//
// A provider call carries every registered tool's definition, and
// the definitions dominate the prompt: 32 tools cost ~8,711 tokens
// (CountTokens, wire JSON) on EVERY call, re-sent at every step —
// see docs/token-deferral-measurement.md. Most turns use a handful
// of tools, so most of that is dead weight.
//
// Deferral splits the registry into two sets:
//
//   - core tools (coreToolNames): sent on every provider call.
//   - deferred tools: everything else. They stay registered and
//     callable, but their definitions are NOT sent — until the model
//     finds one with the tool_search tool, which reveals it for the
//     rest of the turn (see core.executeToolSearchTool).
//
// The split is by NAME against coreToolNames, so a tool registered
// late (skill, subagent_*, MCP tools) is classified the same way:
// in the core set only if named there, deferred otherwise. The
// registry's Definitions() still returns everything — it is the
// listing/CLI path, not the per-call path; only the agent's
// toolDefinitions() applies the split.
//
// The tool_search tool is registered late by app.Build (it needs the
// registry to search, like the skill tool needs the skills
// registry): there is deliberately no init() factory for it.
package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/permissions"
)

// ToolSearchRevealedPrefix marks the first line of a tool_search
// result: "REVEALED: name1, name2" or "REVEALED: none". The agent
// loop parses this line to learn which tools the search revealed
// (see core.executeToolSearchTool); the format is the contract
// between this tool and the agent, so both sides use this const.
const ToolSearchRevealedPrefix = "REVEALED:"

// maxToolSearchResults bounds how many tools one search reveals:
// a broad query must not flood the turn with definitions.
const maxToolSearchResults = 5

// coreToolNames is the set of tools sent on every provider call:
// the everyday path (current info, files, shell, math, time,
// skills, questions, code search) plus tool_search itself — the
// discovery path must be visible, or the deferred tools could
// never be reached.
var coreToolNames = map[string]bool{
	"ask_user_question": true,
	"calculator":        true,
	"datetime":          true,
	"file_edit":         true,
	"file_list":         true,
	"file_read":         true,
	"file_write":        true,
	"glob":              true,
	"grep":              true,
	"process_list":      true,
	"shell_exec":        true,
	"skill":             true,
	"tool_search":       true,
	"web_fetch":         true,
	"web_search":        true,
}

// IsCoreTool reports whether name is in the core set (sent on every
// provider call). Names are folded like the registry keys.
func IsCoreTool(name string) bool {
	return coreToolNames[permissions.NormalizeToolName(name)]
}

// CoreDefinitions returns model-facing definitions for the core
// tools only, in registry (sorted-name) order. It is the per-call
// path: the agent's toolDefinitions() starts here and adds the
// tools tool_search revealed this turn.
func (r *Registry) CoreDefinitions() []model.ToolDefinition {
	out := make([]model.ToolDefinition, 0)
	for _, t := range r.List() {
		if IsCoreTool(t.Name()) {
			out = append(out, t.Definition())
		}
	}
	return out
}

// DeferredDefinitions returns model-facing definitions for the
// deferred tools (everything registered that is not core), in
// registry order. It is a listing helper for tests and the
// measurement note; the per-call path never sends these unless a
// tool_search revealed them.
func (r *Registry) DeferredDefinitions() []model.ToolDefinition {
	out := make([]model.ToolDefinition, 0)
	for _, t := range r.List() {
		if !IsCoreTool(t.Name()) {
			out = append(out, t.Definition())
		}
	}
	return out
}

// SearchDeferred finds deferred tools matching query, best first.
// An exact core-tool name matches nothing: the tool is already
// visible, so there is nothing to reveal — a query of "web_search"
// must not surface an unrelated deferred tool whose description
// happens to contain "web" or "search". Matching is otherwise by
// word: every query word must appear in the tool's name or
// description (a name hit weighs more than a description hit), so
// "schedule a reminder" finds cron_schedule and "take a
// screenshot" finds screenshot. Core tools never match — they are
// already visible, so searching for one is a no-op, not a reveal.
// An empty query matches nothing. At most limit tools are
// returned (limit <= 0 means the default).
func (r *Registry) SearchDeferred(query string, limit int) []Tool {
	if limit <= 0 {
		limit = maxToolSearchResults
	}
	// Exact core-tool name: already visible, nothing to reveal.
	if IsCoreTool(strings.TrimSpace(query)) {
		return nil
	}
	words := searchWords(query)
	if len(words) == 0 {
		return nil
	}
	type scored struct {
		tool  Tool
		score int
	}
	var hits []scored
	for _, t := range r.List() {
		if IsCoreTool(t.Name()) {
			continue
		}
		name := strings.ToLower(t.Name())
		desc := strings.ToLower(t.Description())
		score := 0
		for _, w := range words {
			switch {
			case strings.Contains(name, w):
				score += 2
			case strings.Contains(desc, w):
				score++
			}
		}
		if score > 0 {
			hits = append(hits, scored{tool: t, score: score})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].tool.Name() < hits[j].tool.Name()
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]Tool, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.tool)
	}
	return out
}

// searchWords splits a query into folded search words: lowercase,
// split on anything that is not a letter or digit, with stopwords
// dropped — a bare "a" or "the" matches every description and
// would drown the ranking. An empty query yields no words.
func searchWords(query string) []string {
	var words []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			if w := cur.String(); !searchStopwords[w] {
				words = append(words, w)
			}
			cur.Reset()
		}
	}
	for _, r := range strings.ToLower(query) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 127 {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return words
}

// searchStopwords are query words too common to rank on: they
// appear in nearly every tool description.
var searchStopwords = map[string]bool{
	"a": true, "an": true, "the": true, "to": true, "of": true,
	"for": true, "and": true, "or": true, "in": true, "on": true,
	"with": true, "you": true, "your": true, "it": true, "is": true,
	"do": true, "does": true, "can": true, "i": true, "me": true,
	"my": true, "by": true, "at": true, "from": true, "that": true,
	"this": true, "use": true, "using": true, "into": true,
}

// toolSearchTool is the model-facing tool_search tool, backed by
// the tools registry it searches. Construct it with
// NewToolSearchTool; it is registered late by app.Build, after the
// registry exists (like the skill tool).
type toolSearchTool struct {
	reg *Registry
}

// NewToolSearchTool builds the "tool_search" tool backed by reg. A
// nil registry is a constructor error: the tool must fail at wiring
// time, never panic later on a nil dereference mid-turn.
func NewToolSearchTool(reg *Registry) (Tool, error) {
	if reg == nil {
		return nil, fmt.Errorf("tools: tool_search requires a non-nil tools registry")
	}
	return &toolSearchTool{reg: reg}, nil
}

func (t *toolSearchTool) Name() string { return "tool_search" }

// RiskClass declares the tool safe: it only looks up tool
// descriptions in the registry and returns them.
func (t *toolSearchTool) RiskClass() permissions.Class { return permissions.ClassSafe }

func (t *toolSearchTool) Description() string {
	return "Find a tool you need that is not listed: search the hidden tools by keyword (for example \"screenshot\" or \"schedule a reminder\") and reveal the ones you need. Call it, then use a revealed tool on your next step."
}

func (t *toolSearchTool) Definition() model.ToolDefinition {
	return model.ToolDefinition{
		Name:        t.Name(),
		Description: t.Description(),
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{
					"type":        "string",
					"description": "Keyword or phrase describing the tool you need, e.g. \"take a screenshot\" or \"schedule a reminder\".",
				},
			},
			"required": []string{"query"},
		},
	}
}

// Execute searches the deferred tools for query and returns the
// matches with their full schemas, so the model can call a revealed
// tool correctly on its next step. The first line is the
// machine-readable reveal contract (ToolSearchRevealedPrefix): the
// agent loop parses it to add the tools to the turn's offered
// definitions. The schema is deliberately complete — a revealed
// tool the model cannot call for want of its parameters would be
// a second round-trip for nothing.
func (t *toolSearchTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	var parsed struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal(args, &parsed); err != nil {
		return "", &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: fmt.Errorf("query must be a string: %v", err)}
	}
	query := strings.TrimSpace(parsed.Query)
	if query == "" {
		return "", &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: fmt.Errorf("query must not be empty: describe the tool you need")}
	}
	matches := t.reg.SearchDeferred(query, maxToolSearchResults)
	if len(matches) == 0 {
		return fmt.Sprintf("%s none\nNo hidden tool matches %q. Try different keywords (for example \"screenshot\", \"schedule\", \"plan\", \"subagent\"), or use a listed tool instead.", ToolSearchRevealedPrefix, query), nil
	}
	names := make([]string, 0, len(matches))
	var b strings.Builder
	for _, m := range matches {
		names = append(names, m.Name())
	}
	fmt.Fprintf(&b, "%s %s\n", ToolSearchRevealedPrefix, strings.Join(names, ", "))
	for _, m := range matches {
		def := m.Definition()
		params, _ := json.Marshal(def.Parameters)
		fmt.Fprintf(&b, "\n- %s: %s\n  Parameters: %s\n", def.Name, def.Description, params)
	}
	b.WriteString("These tools are now available: call one by name on your next step.")
	return b.String(), nil
}
