package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/skills"
)

// M-I4: /usage carries the skill-lifecycle report once counters
// exist, and stays byte-identical without a stats store.
func TestUsageLineIncludesSkillStats(t *testing.T) {
	reg := skills.NewRegistry()
	if err := reg.Register(skills.Skill{Name: "adder", Description: "Adds.", Content: "# Adder\nAdd."}); err != nil {
		t.Fatal(err)
	}
	store, err := skills.OpenStatsStore(filepath.Join(t.TempDir(), "skill-stats.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := &App{Skills: reg, SkillStats: store}
	if out := a.UsageLineForChat(1); strings.Contains(out, "Skill lifecycle") {
		t.Fatalf("empty stats must not render a report:\n%s", out)
	}
	if err := store.RecordListed([]string{"adder"}); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordInvoke("adder", true); err != nil {
		t.Fatal(err)
	}
	out := a.UsageLineForChat(1)
	if !strings.Contains(out, "Skill lifecycle") || !strings.Contains(out, "adder: hit 100%") {
		t.Fatalf("/usage missing skill stats:\n%s", out)
	}
	bare := &App{Skills: reg}
	if out := bare.UsageLineForChat(1); strings.Contains(out, "Skill lifecycle") {
		t.Fatalf("no store must render no report:\n%s", out)
	}
}

// P3 (M-I4 fix round): App.Close flushes debounced skill-stats
// counters instead of losing the final window on shutdown.
func TestAppCloseFlushesSkillStats(t *testing.T) {
	path := filepath.Join(t.TempDir(), "skill-stats.json")
	store, err := skills.OpenStatsStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RecordListed([]string{"adder"}); err != nil {
		t.Fatal(err)
	}
	// Tool-call counts are debounced: dirty but maybe unpersisted.
	if err := store.RecordToolCall("adder", true); err != nil {
		t.Fatal(err)
	}
	a := &App{SkillStats: store}
	if err := a.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	fresh, err := skills.OpenStatsStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fresh.Snapshot()["adder"]; got.ToolCalls != 1 || got.ToolErrors != 1 {
		t.Fatalf("debounced counters lost on Close: %+v", got)
	}
}
