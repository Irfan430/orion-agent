// Package core — tool deferral: the revealed-tool set and the
// tool_search interception.
//
// toolDefinitions() (see skills.go) sends only the core tools on
// every provider call; deferred tools are hidden until the model
// finds one with the tool_search tool. The reveal is agent-loop
// state for the current turn, like the active skill: it is cleared
// when a new turn starts (see run()), so a reveal never carries
// into the next turn — the model re-searches when it needs a
// deferred tool again.
//
// The tool_search tool itself is stateless (it just searches the
// registry and returns matches); activation — which tools are
// revealed — is agent-loop state, owned here, exactly like the
// skill tool's activation lives in executeSkillTool.
package core

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/tools"
)

// revealTools adds names to the turn's revealed set: the next
// provider call offers them alongside the core tools. Names that
// are not registered tools are ignored at definition time
// (toolDefinitions looks each name up in the registry), so a stale
// name can never conjure a tool.
func (a *Agent) revealTools(names []string) {
	a.activeMu.Lock()
	defer a.activeMu.Unlock()
	if a.revealed == nil {
		a.revealed = map[string]bool{}
	}
	for _, name := range names {
		if strings.TrimSpace(name) != "" {
			a.revealed[name] = true
		}
	}
}

// revealedToolNames returns the revealed tool names in sorted
// order, for a deterministic definition list.
func (a *Agent) revealedToolNames() []string {
	a.activeMu.Lock()
	defer a.activeMu.Unlock()
	out := make([]string, 0, len(a.revealed))
	for name := range a.revealed {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// clearRevealed ends the turn's reveal set. Called when a new turn
// starts (see run()), next to clearActiveSkill.
func (a *Agent) clearRevealed() {
	a.activeMu.Lock()
	defer a.activeMu.Unlock()
	a.revealed = nil
}

// parseRevealedNames reads the machine-readable first line of a
// tool_search result ("REVEALED: name1, name2" or "REVEALED:
// none", see tools.ToolSearchRevealedPrefix). It reports whether
// the line was present at all: a result without it is not a
// tool_search result, and nothing is revealed from it.
func parseRevealedNames(result string) ([]string, bool) {
	line := result
	if i := strings.Index(line, "\n"); i >= 0 {
		line = line[:i]
	}
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, tools.ToolSearchRevealedPrefix) {
		return nil, false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(line, tools.ToolSearchRevealedPrefix))
	if rest == "" || rest == "none" {
		return nil, true
	}
	var out []string
	for _, part := range strings.Split(rest, ",") {
		if name := strings.TrimSpace(part); name != "" {
			out = append(out, name)
		}
	}
	return out, true
}

// executeToolSearchTool runs a "tool_search" tool call: the
// registry searches the deferred tools and returns the matches
// with their schemas, and this method owns the reveal state — the
// matches join the turn's offered definitions (see
// toolDefinitions), so the model can call one on its next step.
// The registry call goes through the text-only Execute (the tool
// returns no images), mirroring executeSkillTool.
//
// The skill restriction still applies to the reveal: a match the
// active skill forbids stays hidden, and the result says so — the
// model is never told a tool is available that it cannot call.
// The tool itself is stateless and cannot know the skill state;
// the filter lives here, in exactly one place.
func (a *Agent) executeToolSearchTool(ctx context.Context, tc model.ToolCall, args json.RawMessage) string {
	result, err := a.tools.Execute(ctx, tc.Name, args)
	if err != nil {
		a.logf("tool %q failed: %v", tc.Name, err)
		return fmt.Sprintf("Error executing tool %q: %v", tc.Name, err)
	}
	revealed, ok := parseRevealedNames(result)
	if !ok || len(revealed) == 0 {
		return result
	}
	var kept, withheld []string
	for _, name := range revealed {
		if allowed, _ := a.skillAllows(name); allowed {
			kept = append(kept, name)
		} else {
			withheld = append(withheld, name)
		}
	}
	if len(kept) > 0 {
		a.revealTools(kept)
	}
	if len(withheld) > 0 {
		verb := "is"
		if len(withheld) > 1 {
			verb = "are"
		}
		result += fmt.Sprintf("\nNote: %s %s not available while the active skill restricts tools.", strings.Join(withheld, ", "), verb)
	}
	return result
}
