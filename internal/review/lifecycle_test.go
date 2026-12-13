package review

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/skills"
)

func lifecycleFixture(t *testing.T) (dataDir, skillsDir string, engine *Engine) {
	t.Helper()
	dataDir = t.TempDir()
	skillsDir = filepath.Join(dataDir, "skills")
	if err := os.MkdirAll(skillsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillsDir, "old-skill.md"),
		[]byte("# old-skill\n\nDoes an old thing.\n\nOld body.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillsDir, "good-skill.md"),
		[]byte("# good-skill\n\nDoes a good thing.\n\nGood body.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	return dataDir, skillsDir, &Engine{Store: store, SkillsDir: skillsDir}
}

func staleSnapshot(now time.Time) map[string]skills.SkillStats {
	return map[string]skills.SkillStats{
		"old-skill":  {Name: "old-skill", Listed: 40, FirstListed: now.Add(-60 * 24 * time.Hour), FirstSeen: now.Add(-60 * 24 * time.Hour), LastListed: now},
		"good-skill": {Name: "good-skill", Listed: 40, Invoked: 30, FirstSeen: now.Add(-60 * 24 * time.Hour), LastListed: now, LastInvoked: now},
	}
}

func TestProposeStaleSkillsCreatesPendingPruneOnly(t *testing.T) {
	_, skillsDir, engine := lifecycleFixture(t)
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	reg := skills.NewRegistry()
	if _, err := reg.LoadDir(skillsDir); err != nil {
		t.Fatal(err)
	}
	created, deduped, _, err := ProposeStaleSkills(engine.Store, reg.List(), staleSnapshot(now), now, skills.DefaultStaleOptions())
	if err != nil {
		t.Fatalf("ProposeStaleSkills: %v", err)
	}
	if len(created) != 1 || deduped != 0 {
		t.Fatalf("created=%d deduped=%d, want 1/0", len(created), deduped)
	}
	p := created[0]
	if p.Kind != KindSkillLifecycle || p.LifecycleAction != LifecyclePrune ||
		p.TargetSkill != "old-skill" || p.Status != StatusPending ||
		p.Source != ProposalSourceSkillLifecycle {
		t.Fatalf("proposal = %+v", p)
	}
	// Nothing pruned yet: proposal only, owner gate.
	if _, err := os.Stat(filepath.Join(skillsDir, "old-skill.md")); err != nil {
		t.Fatalf("skill file must survive proposal creation: %v", err)
	}
	// Re-proposing with changed counts dedups (evidence is not
	// part of the proposal's identity).
	snap := staleSnapshot(now)
	st := snap["old-skill"]
	st.Listed = 99
	snap["old-skill"] = st
	created2, deduped2, _, err := ProposeStaleSkills(engine.Store, reg.List(), snap, now, skills.DefaultStaleOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(created2) != 0 || deduped2 != 1 {
		t.Fatalf("re-propose created=%d deduped=%d, want 0/1", len(created2), deduped2)
	}
}

func TestApplyPruneProposalArchivesSkillFile(t *testing.T) {
	_, skillsDir, engine := lifecycleFixture(t)
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	reg := skills.NewRegistry()
	if _, err := reg.LoadDir(skillsDir); err != nil {
		t.Fatal(err)
	}
	created, _, _, err := ProposeStaleSkills(engine.Store, reg.List(), staleSnapshot(now), now, skills.DefaultStaleOptions())
	if err != nil {
		t.Fatal(err)
	}
	applied, err := engine.Apply(created[0].ID)
	if err != nil {
		t.Fatalf("Apply prune: %v", err)
	}
	if applied.Status != StatusApplied || applied.AppliedTarget == "" {
		t.Fatalf("applied = %+v", applied)
	}
	if _, err := os.Stat(filepath.Join(skillsDir, "old-skill.md")); !os.IsNotExist(err) {
		t.Fatalf("pruned skill still in skills dir: %v", err)
	}
	archived, err := os.ReadFile(applied.AppliedTarget)
	if err != nil || !strings.Contains(string(archived), "Old body.") {
		t.Fatalf("archive = %q, %v (prune must be reversible)", archived, err)
	}
	if _, err := os.Stat(filepath.Join(skillsDir, "good-skill.md")); err != nil {
		t.Fatalf("unrelated skill touched: %v", err)
	}
	// Applying twice refuses.
	if _, err := engine.Apply(created[0].ID); err == nil {
		t.Fatal("second apply must refuse")
	}
}

func TestRejectPruneProposalKeepsSkill(t *testing.T) {
	_, skillsDir, engine := lifecycleFixture(t)
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	reg := skills.NewRegistry()
	if _, err := reg.LoadDir(skillsDir); err != nil {
		t.Fatal(err)
	}
	created, _, _, err := ProposeStaleSkills(engine.Store, reg.List(), staleSnapshot(now), now, skills.DefaultStaleOptions())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Reject(created[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(skillsDir, "old-skill.md")); err != nil {
		t.Fatalf("rejected prune must keep skill: %v", err)
	}
}

func TestImproveProposalApplyReplacesAndArchivesOld(t *testing.T) {
	_, skillsDir, engine := lifecycleFixture(t)
	p, deduped, err := ProposeSkillImprove(engine.Store, "good-skill",
		"Does a good thing, better.", "New improved body.", []string{"file_read"},
		"evidence: 15 of 20 tool calls errored while active", nil)
	if err != nil || deduped {
		t.Fatalf("ProposeSkillImprove: %v deduped=%v", err, deduped)
	}
	// Not applied yet: file unchanged.
	data, _ := os.ReadFile(filepath.Join(skillsDir, "good-skill.md"))
	if strings.Contains(string(data), "New improved body.") {
		t.Fatal("improve applied without owner approval")
	}
	applied, err := engine.Apply(p.ID)
	if err != nil {
		t.Fatalf("Apply improve: %v", err)
	}
	data, _ = os.ReadFile(filepath.Join(skillsDir, "good-skill.md"))
	if !strings.Contains(string(data), "New improved body.") ||
		!strings.Contains(string(data), "- file_read") {
		t.Fatalf("improved skill file:\n%s", data)
	}
	archived, err := os.ReadFile(applied.AppliedTarget)
	if err != nil || !strings.Contains(string(archived), "Good body.") {
		t.Fatalf("old version archive = %q, %v", archived, err)
	}
}

func TestLifecycleProposalValidationRejectsForgeryShapes(t *testing.T) {
	_, _, engine := lifecycleFixture(t)
	// Improve with unknown tool is refused at proposal time.
	if _, _, err := ProposeSkillImprove(engine.Store, "good-skill", "desc", "body",
		[]string{"no_such_tool_xyz"}, "evidence", nil); err == nil {
		t.Fatal("improve with unknown tool must be refused")
	}
	// A hand-edited stored lifecycle proposal with a path-like
	// target must fail apply-time validation.
	bad := Proposal{
		Kind: KindSkillLifecycle, LifecycleAction: LifecyclePrune,
		TargetSkill: "../../etc/passwd", Title: "Prune ../../etc/passwd",
		Body: "evidence", Source: ProposalSourceSkillLifecycle, Confidence: 0.5,
	}
	stored, _, err := engine.Store.Add(bad)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Apply(stored.ID); err == nil {
		t.Fatal("path-like target must fail apply validation")
	}
}
