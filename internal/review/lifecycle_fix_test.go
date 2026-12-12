package review

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/skills"
)

// Fix round 1 regression tests (M-I4 review P2-5 + archive P3).

// P2-5: one slash-named stale skill must not abort the proposer:
// it is skipped and reported, the rest are proposed.
func TestProposeStaleSkillsSkipsSlashNamedSkill(t *testing.T) {
	_, _, engine := lifecycleFixture(t)
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	list := []skills.Skill{{Name: "a/b", Source: "user"}, {Name: "old-skill", Source: "user"}}
	snap := map[string]skills.SkillStats{
		"a/b":       {Name: "a/b", Listed: 40, FirstListed: now.Add(-60 * 24 * time.Hour), LastListed: now},
		"old-skill": {Name: "old-skill", Listed: 40, FirstListed: now.Add(-60 * 24 * time.Hour), LastListed: now},
	}
	created, deduped, skipped, err := ProposeStaleSkills(engine.Store, list, snap, now, skills.DefaultStaleOptions())
	if err != nil {
		t.Fatalf("ProposeStaleSkills must not abort on slash name: %v", err)
	}
	if len(created) != 1 || created[0].TargetSkill != "old-skill" || deduped != 0 {
		t.Fatalf("created=%+v deduped=%d, want old-skill only", created, deduped)
	}
	if len(skipped) != 1 || skipped[0].Name != "a/b" || skipped[0].Reason == "" {
		t.Fatalf("skipped = %+v, want a/b with reason", skipped)
	}
}

// P3: a pre-planted symlinked archive dir must refuse the apply
// instead of moving the skill outside the review dir.
func TestApplyPruneRefusesSymlinkedArchiveDir(t *testing.T) {
	dataDir, skillsDir, engine := lifecycleFixture(t)
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	reg := skills.NewRegistry()
	if _, err := reg.LoadDir(skillsDir); err != nil {
		t.Fatal(err)
	}
	created, _, _, err := ProposeStaleSkills(engine.Store, reg.List(), staleSnapshot(now), now, skills.DefaultStaleOptions())
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	reviewDir := filepath.Join(dataDir, "review")
	if err := os.MkdirAll(reviewDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(reviewDir, "archived-skills")); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Apply(created[0].ID); err == nil {
		t.Fatal("apply through symlinked archive dir must refuse")
	} else if !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("error should name the symlink: %v", err)
	}
	if _, err := os.Stat(filepath.Join(skillsDir, "old-skill.md")); err != nil {
		t.Fatalf("skill file must survive refused apply: %v", err)
	}
	entries, _ := os.ReadDir(outside)
	if len(entries) != 0 {
		t.Fatalf("skill escaped to outside dir: %v", entries)
	}
}
