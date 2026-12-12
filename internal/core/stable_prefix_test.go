// M-H2 (stable-prefix + cache discipline): the request prefix a
// provider cache can hit is [tools][system prompt][history].
// These tests pin that the agent's assembly keeps the first two
// byte-identical across turns unless something genuinely changed
// (a reveal, a skill restriction), that a reveal changes ONLY
// the tools tail after the stable core, and that the request
// carries the stable-tool count the Anthropic breakpoint needs.
package core

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/skills"
)

func defsJSON(t *testing.T, defs []model.ToolDefinition) string {
	t.Helper()
	b, err := json.Marshal(defs)
	if err != nil {
		t.Fatalf("marshal definitions: %v", err)
	}
	return string(b)
}

// TestStablePrefixTwoTurnsByteIdentical: two consecutive turns
// send byte-identical tool definitions and system prompt, and
// the stable-tool count covers the whole (core-only) list.
func TestStablePrefixTwoTurnsByteIdentical(t *testing.T) {
	prov := &fakeProvider{}
	a := deferralTestAgent(t)
	a.SetProvider(prov)
	if _, err := a.Run(context.Background(), "first question"); err != nil {
		t.Fatalf("Run turn 1: %v", err)
	}
	req1 := prov.lastReq
	if _, err := a.Run(context.Background(), "second question"); err != nil {
		t.Fatalf("Run turn 2: %v", err)
	}
	req2 := prov.lastReq
	if defsJSON(t, req1.Tools) != defsJSON(t, req2.Tools) {
		t.Error("tool definitions differ between consecutive turns with no reveal")
	}
	if len(req1.Messages) == 0 || len(req2.Messages) == 0 ||
		req1.Messages[0].Content != req2.Messages[0].Content {
		t.Error("system prompt differs between consecutive turns")
	}
	t.Logf("system prompt tokens=%d (CountTokens), core tool definitions=%d",
		model.CountTokens(req1.Messages[0].Content), len(req1.Tools))
	if req1.StableTools != len(req1.Tools) || req2.StableTools != len(req2.Tools) {
		t.Errorf("StableTools = %d/%d, want the full core list (%d) when nothing is revealed",
			req1.StableTools, req2.StableTools, len(req1.Tools))
	}
}

// TestRevealChangesOnlyToolsTail: revealing a deferred tool
// appends it after the stable core — the core definitions stay
// byte-identical and in place, the system prompt is untouched,
// and StableTools still marks the core boundary. Re-revealing
// the same tool changes nothing at all.
func TestRevealChangesOnlyToolsTail(t *testing.T) {
	a := deferralTestAgent(t)
	before, stableBefore := a.toolDefinitionsWithStable()
	sysBefore := a.SystemPrompt() + a.skillSection()

	a.revealTools([]string{"cron_list"})
	after, stableAfter := a.toolDefinitionsWithStable()
	if stableAfter != stableBefore || stableAfter != len(before) {
		t.Errorf("stable count = %d after reveal, want %d (the core)", stableAfter, len(before))
	}
	if len(after) != len(before)+1 {
		t.Fatalf("definitions = %d after reveal, want %d", len(after), len(before)+1)
	}
	if defsJSON(t, after[:len(before)]) != defsJSON(t, before) {
		t.Error("reveal mutated the stable core definitions")
	}
	if after[len(after)-1].Name != "cron_list" {
		t.Errorf("revealed tool = %q, want it appended after the core", after[len(after)-1].Name)
	}
	if got := a.SystemPrompt() + a.skillSection(); got != sysBefore {
		t.Error("reveal changed the system prompt")
	}

	// Re-reveal (recency refresh) is a byte-level no-op.
	a.revealTools([]string{"cron_list"})
	again, _ := a.toolDefinitionsWithStable()
	if defsJSON(t, again) != defsJSON(t, after) {
		t.Error("re-revealing an already-revealed tool changed the definitions")
	}
}

// TestSkillCatalogueOrderIndependent: the skill catalogue in
// the system prompt is sorted, so registration order cannot
// churn the prefix; two assemblies are byte-identical.
func TestSkillCatalogueOrderIndependent(t *testing.T) {
	build := func(names ...string) *Agent {
		a := deferralTestAgent(t)
		reg := skills.NewRegistry()
		for _, n := range names {
			if err := reg.Register(skills.Skill{Name: n, Description: "does " + n}); err != nil {
				t.Fatalf("Register %s: %v", n, err)
			}
		}
		a.SetSkills(reg)
		return a
	}
	a1 := build("zebra", "alpha", "middle")
	a2 := build("middle", "zebra", "alpha")
	if s1, s2 := a1.skillSection(), a2.skillSection(); s1 != s2 {
		t.Errorf("skill catalogue depends on registration order:\n%s\n---\n%s", s1, s2)
	}
	if s1, s2 := a1.skillSection(), a1.skillSection(); s1 != s2 {
		t.Error("skill catalogue differs between two assemblies")
	}
}

// TestToolDefinitionsStableUnderSkillFilter: while a restricted
// skill is active the offered list is filtered (a genuine
// change), but the stable count still marks exactly the leading
// core definitions in the filtered list, so a cache breakpoint
// never lands on a revealed tail tool.
func TestToolDefinitionsStableUnderSkillFilter(t *testing.T) {
	a := deferralTestAgent(t)
	a.revealTools([]string{"cron_list"})
	a.setActiveSkill(skills.Skill{Name: "cron", Tools: []string{"cron_list", "calculator"}})
	defs, stable := a.toolDefinitionsWithStable()
	// Filtered to skill + calculator (core) + cron_list (revealed).
	if stable < 1 || stable >= len(defs) {
		t.Fatalf("stable = %d of %d definitions, want the core boundary inside the list", stable, len(defs))
	}
	for _, d := range defs[:stable] {
		if d.Name == "cron_list" {
			t.Error("revealed tool inside the stable prefix under a skill filter")
		}
	}
	if defs[len(defs)-1].Name != "cron_list" {
		t.Errorf("last definition = %q, want the revealed cron_list in the tail", defs[len(defs)-1].Name)
	}
}
