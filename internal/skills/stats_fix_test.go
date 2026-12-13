package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Fix round 1 regression tests (M-I4 review P2-1..P2-4 + P3s).

// P2-1: invoke-failed ghosts must not consume the budget real
// (listed/invoked) skills need. 500 invented ghost names, then a
// real skill is listed: it must record.
func TestGhostInvokesCannotBlindRealSkills(t *testing.T) {
	path := filepath.Join(t.TempDir(), "skill-stats.json")
	s, err := OpenStatsStore(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 500; i++ {
		if err := s.RecordInvoke(fmt.Sprintf("ghost-%d", i), false); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.RecordListed([]string{"real-skill"}); err != nil {
		t.Fatalf("RecordListed after ghost flood: %v", err)
	}
	snap := s.Snapshot()
	if snap["real-skill"].Listed != 1 {
		t.Fatalf("real skill blinded by ghosts: snap has %d entries, real-skill=%+v", len(snap), snap["real-skill"])
	}
	// Ghost budget is bounded separately and evicts: the store
	// never grows past real cap + ghost cap.
	if len(snap) > maxStatsEntries+maxGhostEntries {
		t.Fatalf("entries = %d, want <= %d", len(snap), maxStatsEntries+maxGhostEntries)
	}
	ghosts := 0
	for _, st := range snap {
		if isGhostEntry(&st) {
			ghosts++
		}
	}
	if ghosts > maxGhostEntries {
		t.Fatalf("ghost entries = %d, want <= %d", ghosts, maxGhostEntries)
	}
	// A frequently-failed ghost survives eviction pressure from
	// one-off ghosts (eviction drops lowest-value first).
	for i := 0; i < 5; i++ {
		if err := s.RecordInvoke("popular-ghost", false); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 300; i++ {
		if err := s.RecordInvoke(fmt.Sprintf("one-off-%d", i), false); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.Snapshot()["popular-ghost"].InvokeFailed; got != 5 {
		t.Fatalf("popular-ghost InvokeFailed = %d, want 5 (evicted under pressure)", got)
	}
	if s.Snapshot()["real-skill"].Listed != 1 {
		t.Fatal("real skill lost under ghost pressure")
	}
}

// P2-1b: when the REAL cap itself is full, dropping a listed
// skill is loud (error), never silent.
func TestListedDropAtRealCapIsLoud(t *testing.T) {
	path := filepath.Join(t.TempDir(), "skill-stats.json")
	s, err := OpenStatsStore(path)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, maxStatsEntries)
	for i := 0; i < maxStatsEntries; i++ {
		names = append(names, fmt.Sprintf("skill-%d", i))
	}
	if err := s.RecordListed(names); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordListed([]string{"one-too-many"}); err == nil {
		t.Fatal("listed skill dropped at cap must return an error, not silence")
	}
}

// P2-2: a ghost invoke-failed long before the skill existed
// must not backdate its stale age. FirstListed, not FirstSeen,
// drives the never-invoked branch, and the reason must not
// claim the turns spanned the ghost period.
func TestStaleAgeRunsFromFirstListedNotGhost(t *testing.T) {
	path := filepath.Join(t.TempDir(), "skill-stats.json")
	s, err := OpenStatsStore(path)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC)
	now := t0.Add(45 * 24 * time.Hour)
	s.now = func() time.Time { return t0 }
	if err := s.RecordInvoke("foo", false); err != nil { // hallucinated 45d ago
		t.Fatal(err)
	}
	s.now = func() time.Time { return now }
	for i := 0; i < 20; i++ { // created today, listed 20 turns today
		if err := s.RecordListed([]string{"foo"}); err != nil {
			t.Fatal(err)
		}
	}
	snap := s.Snapshot()
	if !snap["foo"].FirstListed.Equal(now) {
		t.Fatalf("FirstListed = %v, want %v", snap["foo"].FirstListed, now)
	}
	stale := StaleSkills([]Skill{{Name: "foo"}}, snap, now, DefaultStaleOptions())
	if len(stale) != 0 {
		t.Fatalf("brand-new skill flagged stale on ghost age: %+v", stale)
	}
	// 31 days after first listing with no invoke it IS stale,
	// and the evidence dates from first listing.
	later := now.Add(31 * 24 * time.Hour)
	stale = StaleSkills([]Skill{{Name: "foo"}}, snap, later, DefaultStaleOptions())
	if len(stale) != 1 || !strings.Contains(stale[0].Reason, "first listed 31 days ago") {
		t.Fatalf("stale after real age = %+v", stale)
	}
	// Legacy snapshot (Listed>0, no FirstListed): no truthful
	// age, never flagged on FirstSeen alone.
	legacy := map[string]SkillStats{
		"old": {Name: "old", Listed: 40, FirstSeen: now.Add(-90 * 24 * time.Hour), LastListed: now},
	}
	if stale := StaleSkills([]Skill{{Name: "old"}}, legacy, now, DefaultStaleOptions()); len(stale) != 0 {
		t.Fatalf("legacy entry flagged without FirstListed evidence: %+v", stale)
	}
}

// P2-3: two stores on one file (daemon + CLI) must merge on
// persist, not clobber: each side's increments survive.
func TestCrossProcessStoresMergeOnPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "skill-stats.json")
	daemon, err := OpenStatsStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := daemon.RecordListed([]string{"adder"}); err != nil {
		t.Fatal(err)
	}
	cli, err := OpenStatsStore(path)
	if err != nil {
		t.Fatal(err)
	}
	// Interleave: daemon lists twice more, CLI lists once and
	// invokes; daemon persists last and must not erase CLI's.
	if err := daemon.RecordListed([]string{"adder"}); err != nil {
		t.Fatal(err)
	}
	if err := cli.RecordListed([]string{"adder"}); err != nil {
		t.Fatal(err)
	}
	if err := cli.RecordInvoke("adder", true); err != nil {
		t.Fatal(err)
	}
	if err := daemon.RecordListed([]string{"adder", "daemon-only"}); err != nil {
		t.Fatal(err)
	}
	if err := cli.RecordListed([]string{"cli-only"}); err != nil {
		t.Fatal(err)
	}
	fresh, err := OpenStatsStore(path)
	if err != nil {
		t.Fatal(err)
	}
	snap := fresh.Snapshot()
	// adder listed: daemon 3 + CLI 1 = 4, invoked 1.
	if snap["adder"].Listed != 4 || snap["adder"].Invoked != 1 {
		t.Fatalf("adder = %+v, want listed 4 invoked 1 (clobbered)", snap["adder"])
	}
	if snap["daemon-only"].Listed != 1 || snap["cli-only"].Listed != 1 {
		t.Fatalf("per-process skills lost: %+v", snap)
	}
	// Snapshot on a long-lived store sees the other process's
	// writes too (merge-on-read).
	if got := daemon.Snapshot()["cli-only"].Listed; got != 1 {
		t.Fatalf("daemon snapshot cli-only listed = %d, want 1", got)
	}
}

// P2-4: hit rate is turns-with-invoke / listed turns, never
// over 100%, however often the model re-invokes in one turn.
func TestHitRateCountsInvokeTurnsNotInvokes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "skill-stats.json")
	s, err := OpenStatsStore(path)
	if err != nil {
		t.Fatal(err)
	}
	for turn := 0; turn < 2; turn++ {
		if err := s.RecordListed([]string{"adder"}); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 3; i++ { // 3 invokes in the same turn
			if err := s.RecordInvoke("adder", true); err != nil {
				t.Fatal(err)
			}
		}
	}
	st := s.Snapshot()["adder"]
	if st.Invoked != 6 || st.InvokeTurns != 2 || st.Listed != 2 {
		t.Fatalf("adder = %+v, want invoked 6 invoke-turns 2 listed 2", st)
	}
	if rate, ok := st.HitRate(); !ok || rate != 1 {
		t.Fatalf("HitRate = %v,%v want 1,true (was 300%%)", rate, ok)
	}
	// Invoke in a turn where the skill was not listed does not
	// inflate the numerator.
	if err := s.RecordListed([]string{"other"}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordInvoke("adder", true); err != nil {
		t.Fatal(err)
	}
	st = s.Snapshot()["adder"]
	if st.InvokeTurns != 2 {
		t.Fatalf("unlisted-turn invoke counted: %+v", st)
	}
	// Report renders <=100% and defines the rate truthfully.
	out := FormatStatsReport([]Skill{{Name: "adder"}}, s.Snapshot(), time.Now(), DefaultStaleOptions())
	if strings.Contains(out, "300%") || !strings.Contains(out, "hit 100%") {
		t.Fatalf("report hit rate wrong:\n%s", out)
	}
	if !strings.Contains(out, "listed turns with an invoke") {
		t.Fatalf("report must define hit rate as invoke-turns/listed:\n%s", out)
	}
}

// P3: load-time caps — a hand-edited file with negative/huge
// counters and excess ghosts loads clamped and bounded.
func TestLoadClampsCountersAndBoundsGhosts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "skill-stats.json")
	var b strings.Builder
	b.WriteString(`{"version":1,"skills":{`)
	b.WriteString(`"huge":{"name":"huge","listed":-5,"invoked":999999999999999999,"tool_calls":10,"tool_errors":999999999999999999,"first_seen":"2026-01-01T00:00:00Z"}`)
	for i := 0; i < maxGhostEntries+50; i++ {
		fmt.Fprintf(&b, `,"ghost-%d":{"name":"ghost-%d","invoke_failed":1,"first_seen":"2026-01-01T00:00:00Z"}`, i, i)
	}
	b.WriteString("}}")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenStatsStore(path)
	if err != nil {
		t.Fatal(err)
	}
	snap := s.Snapshot()
	huge := snap["huge"]
	if huge.Listed != 0 || huge.Invoked > maxStatsCounter || huge.ToolErrors > maxStatsCounter {
		t.Fatalf("counters not clamped: %+v", huge)
	}
	ghosts := 0
	for _, st := range snap {
		if isGhostEntry(&st) {
			ghosts++
		}
	}
	if ghosts > maxGhostEntries {
		t.Fatalf("loaded ghosts = %d, want <= %d", ghosts, maxGhostEntries)
	}
	// ImproveCandidates must not overflow on clamped values.
	_ = ImproveCandidates([]Skill{{Name: "huge"}}, snap)
}

// P3: report truncates very long skill names.
func TestReportTruncatesLongNames(t *testing.T) {
	long := strings.Repeat("x", 500)
	list := []Skill{{Name: long}}
	snap := map[string]SkillStats{long: {Name: long, Listed: 3, Invoked: 1, InvokeTurns: 1}}
	out := FormatStatsReport(list, snap, time.Now(), DefaultStaleOptions())
	if strings.Contains(out, long) {
		t.Fatalf("report floods with untruncated name:\n%s", out)
	}
}
