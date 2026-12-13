package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStatsStorePersistsCounters0600(t *testing.T) {
	path := filepath.Join(t.TempDir(), "skill-stats.json")
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	s, err := OpenStatsStore(path)
	if err != nil {
		t.Fatalf("OpenStatsStore: %v", err)
	}
	s.now = func() time.Time { return now }
	if err := s.RecordListed([]string{"adder", "wide"}); err != nil {
		t.Fatalf("RecordListed: %v", err)
	}
	if err := s.RecordInvoke("adder", true); err != nil {
		t.Fatalf("RecordInvoke ok: %v", err)
	}
	if err := s.RecordInvoke("nope", false); err != nil {
		t.Fatalf("RecordInvoke fail: %v", err)
	}
	if err := s.RecordToolCall("adder", false); err != nil {
		t.Fatalf("RecordToolCall: %v", err)
	}
	if err := s.RecordToolCall("adder", true); err != nil {
		t.Fatalf("RecordToolCall err: %v", err)
	}
	if err := s.RecordBlocked("adder"); err != nil {
		t.Fatalf("RecordBlocked: %v", err)
	}
	if err := s.RecordEnd("adder"); err != nil {
		t.Fatalf("RecordEnd: %v", err)
	}
	if err := s.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("stats file perm = %o, want 600", perm)
	}
	// Reopen: counters survive.
	s2, err := OpenStatsStore(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	snap := s2.Snapshot()
	adder := snap["adder"]
	if adder.Listed != 1 || adder.Invoked != 1 || adder.Ended != 1 ||
		adder.ToolCalls != 2 || adder.ToolErrors != 1 || adder.Blocked != 1 {
		t.Fatalf("adder stats = %+v", adder)
	}
	if !adder.FirstSeen.Equal(now) || !adder.LastInvoked.Equal(now) || !adder.LastListed.Equal(now) {
		t.Fatalf("adder times = %+v", adder)
	}
	if snap["nope"].InvokeFailed != 1 || snap["wide"].Listed != 1 {
		t.Fatalf("snap = %+v", snap)
	}
	if rate, ok := adder.HitRate(); !ok || rate != 1 {
		t.Fatalf("HitRate = %v,%v want 1,true", rate, ok)
	}
	if _, ok := snap["nope"].HitRate(); ok {
		t.Fatal("HitRate with zero listed must report ok=false")
	}
}

func TestStatsStoreCorruptFileRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "skill-stats.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStatsStore(path); err == nil {
		t.Fatal("corrupt stats file must be refused, not silently reset")
	}
}

func TestStatsStoreBoundsModelSuppliedNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "skill-stats.json")
	s, err := OpenStatsStore(path)
	if err != nil {
		t.Fatal(err)
	}
	// Control characters / overlong names (model-supplied unknown
	// skill names) are not recorded under their raw text.
	if err := s.RecordInvoke("bad\nname", false); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordInvoke(strings.Repeat("x", 500), false); err != nil {
		t.Fatal(err)
	}
	if len(s.Snapshot()) != 0 {
		t.Fatalf("unbounded names recorded: %+v", s.Snapshot())
	}
}

func TestStaleSkillsFlagging(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	list := []Skill{
		{Name: "never-used", Source: "user"},
		{Name: "idle", Source: "user"},
		{Name: "fresh", Source: "user"},
		{Name: "popular", Source: "builtin"},
		{Name: "unseen", Source: "user"},
	}
	snap := map[string]SkillStats{
		"never-used": {Name: "never-used", Listed: 40, FirstListed: now.Add(-60 * 24 * time.Hour), FirstSeen: now.Add(-60 * 24 * time.Hour), LastListed: now},
		"idle":       {Name: "idle", Listed: 40, Invoked: 3, FirstSeen: now.Add(-200 * 24 * time.Hour), LastInvoked: now.Add(-120 * 24 * time.Hour), LastListed: now},
		"fresh":      {Name: "fresh", Listed: 40, FirstListed: now.Add(-2 * 24 * time.Hour), FirstSeen: now.Add(-2 * 24 * time.Hour), LastListed: now},
		"popular":    {Name: "popular", Listed: 40, Invoked: 30, FirstSeen: now.Add(-200 * 24 * time.Hour), LastInvoked: now.Add(-time.Hour), LastListed: now},
	}
	stale := StaleSkills(list, snap, now, DefaultStaleOptions())
	got := map[string]string{}
	for _, st := range stale {
		got[st.Skill.Name] = st.Reason
	}
	if len(got) != 2 || got["never-used"] == "" || got["idle"] == "" {
		t.Fatalf("stale = %+v, want never-used + idle only", got)
	}
}

func TestImproveCandidatesFromErrorAndBlockedRates(t *testing.T) {
	list := []Skill{{Name: "flaky"}, {Name: "tight"}, {Name: "fine"}}
	snap := map[string]SkillStats{
		"flaky": {Name: "flaky", Listed: 10, Invoked: 5, ToolCalls: 20, ToolErrors: 15},
		"tight": {Name: "tight", Listed: 10, Invoked: 5, ToolCalls: 4, Blocked: 6},
		"fine":  {Name: "fine", Listed: 10, Invoked: 5, ToolCalls: 20, ToolErrors: 1},
	}
	cands := ImproveCandidates(list, snap)
	if len(cands) != 2 {
		t.Fatalf("candidates = %+v, want flaky + tight", cands)
	}
}

func TestFormatStatsReportHonestAboutSuccessSignal(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	list := []Skill{{Name: "adder", Source: "user"}, {Name: "old", Source: "user"}}
	snap := map[string]SkillStats{
		"adder": {Name: "adder", Listed: 10, Invoked: 4, InvokeTurns: 4, ToolCalls: 8, ToolErrors: 2, FirstSeen: now.Add(-90 * 24 * time.Hour), LastInvoked: now, LastListed: now},
		"old":   {Name: "old", Listed: 40, FirstListed: now.Add(-90 * 24 * time.Hour), FirstSeen: now.Add(-90 * 24 * time.Hour), LastListed: now},
		"ghost": {Name: "ghost", InvokeFailed: 3},
	}
	out := FormatStatsReport(list, snap, now, DefaultStaleOptions())
	for _, want := range []string{"adder", "40%", "old", "stale", "ghost", "no task-success signal"} {
		if !strings.Contains(out, want) {
			t.Fatalf("report missing %q:\n%s", want, out)
		}
	}
}
