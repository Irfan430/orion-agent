package coststats

// M-H1 tests: aggregate cost baseline over the per-turn usage
// records. The math under test is the measurement every later
// Phase H milestone reports deltas against, so median/p90, the
// same-provider cache-hit denominator, side-call share and the
// corrupt/empty handling are pinned exactly.

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/failstats"
)

func turn(tokens, prompt, cached, steps int, provider, model string) failstats.TurnRecord {
	return failstats.TurnRecord{
		Time:     time.Date(2026, 12, 12, 10, 0, 0, 0, time.Local),
		Tokens:   tokens,
		Prompt:   prompt,
		Cached:   cached,
		Steps:    steps,
		Provider: provider,
		Model:    model,
		Source:   "provider",
		Outcome:  failstats.OutcomeOK,
	}
}

// TestAggregateDistributionMath: median is the middle (mean of the
// two middles on even n), p90 is nearest-rank — both pinned on
// known inputs, for tokens and steps alike.
func TestAggregateDistributionMath(t *testing.T) {
	var turns []failstats.TurnRecord
	// tokens 100..1000 step 100 (n=10): median 550, p90 = 9th = 900.
	for i := 1; i <= 10; i++ {
		turns = append(turns, turn(i*100, i*90, 0, i, "p", "m"))
	}
	rep := Aggregate(turns)
	if rep.Turns != 10 || rep.TotalTokens != 5500 {
		t.Fatalf("Turns/Total = %d/%d, want 10/5500", rep.Turns, rep.TotalTokens)
	}
	if rep.Tokens.Median != 550 || rep.Tokens.P90 != 900 || rep.Tokens.Min != 100 || rep.Tokens.Max != 1000 || rep.Tokens.Mean != 550 {
		t.Errorf("Tokens dist = %+v, want min100 median550 p90 900 max1000 mean550", rep.Tokens)
	}
	if rep.Steps.Median != 5.5 || rep.Steps.P90 != 9 {
		t.Errorf("Steps dist = %+v, want median5.5 p90 9", rep.Steps)
	}
	// Odd n: median is the middle value itself.
	rep = Aggregate([]failstats.TurnRecord{turn(30, 0, 0, 3, "p", "m"), turn(10, 0, 0, 1, "p", "m"), turn(20, 0, 0, 2, "p", "m")})
	if rep.Tokens.Median != 20 || rep.Tokens.P90 != 30 {
		t.Errorf("odd-n Tokens = %+v, want median20 p90 30", rep.Tokens)
	}
	// Single turn: every statistic is that turn.
	rep = Aggregate([]failstats.TurnRecord{turn(42, 40, 0, 1, "p", "m")})
	if rep.Tokens.Median != 42 || rep.Tokens.P90 != 42 || !rep.Thin {
		t.Errorf("single Tokens = %+v thin=%v, want 42/42 thin", rep.Tokens, rep.Thin)
	}
}

// TestAggregateCacheHitSameProviderOnly: the cache-hit rate is
// per provider, and its denominator is only the prompt tokens of
// turns where the provider actually reported a cache split
// (cache_reported=1 only; legacy lines are excluded entirely —
// conditioning on cached>0 would overstate the rate). An
// unreported cached=0 is unknown, never a 0% hit —
// the provider-confounded comparison the plan forbids.
func TestAggregateCacheHitSameProviderOnly(t *testing.T) {
	reported := turn(110, 100, 80, 1, "anthropic", "claude")
	reported.CacheReported, reported.HasCacheReported = true, true
	reportedZero := turn(110, 100, 0, 1, "anthropic", "claude")
	reportedZero.CacheReported, reportedZero.HasCacheReported = true, true
	legacyHit := turn(110, 100, 50, 1, "openrouter", "free") // legacy: excluded even though cached>0
	legacyUnknown := turn(1010, 1000, 0, 1, "openrouter", "free")
	rep := Aggregate([]failstats.TurnRecord{reported, reportedZero, legacyHit, legacyUnknown})
	if len(rep.Providers) != 2 {
		t.Fatalf("Providers = %+v, want 2", rep.Providers)
	}
	byName := map[string]ProviderStat{}
	for _, p := range rep.Providers {
		byName[p.Provider] = p
	}
	a := byName["anthropic"]
	if a.CacheHitRate == nil || *a.CacheHitRate != 0.4 { // 80 / (100+100)
		t.Errorf("anthropic cache rate = %v, want 0.4", a.CacheHitRate)
	}
	o := byName["openrouter"]
	if o.CacheHitRate != nil { // legacy-only: unknown, never hit-conditioned
		t.Errorf("openrouter cache rate = %v, want nil (legacy excluded)", *o.CacheHitRate)
	}
	if o.CacheReportedTurns != 0 || o.CacheUnknownTurns != 0 {
		t.Errorf("openrouter cache turns reported/unknown = %d/%d, want 0/0 (both legacy)", o.CacheReportedTurns, o.CacheUnknownTurns)
	}
	// No reported turn at all: rate is unknown (nil), not 0.
	rep = Aggregate([]failstats.TurnRecord{legacyUnknown})
	if rep.Providers[0].CacheHitRate != nil {
		t.Errorf("unreported-only cache rate = %v, want nil (unknown)", *rep.Providers[0].CacheHitRate)
	}
	var b strings.Builder
	Format(&b, rep)
	if !strings.Contains(b.String(), "cache-hit unknown") {
		t.Errorf("format must say cache-hit unknown, got:\n%s", b.String())
	}
}

// TestAggregateSideCallShare: side-call (selector/extraction/
// compaction) share is computed only over turns carrying the
// side= tag; historical turns without it are unknown, never
// assumed zero. Same for subagent=.
func TestAggregateSideCallShare(t *testing.T) {
	tagged := turn(1000, 900, 0, 2, "p", "m")
	tagged.SideTokens, tagged.HasSide = 100, true
	tagged.SubagentTokens, tagged.HasSubagent = 200, true
	tagged2 := turn(1000, 900, 0, 1, "p", "m")
	tagged2.SideTokens, tagged2.HasSide = 300, true
	tagged2.SubagentTokens, tagged2.HasSubagent = 0, true
	legacy := turn(5000, 4900, 0, 5, "p", "m") // no tags: unknown
	rep := Aggregate([]failstats.TurnRecord{tagged, tagged2, legacy})
	if rep.Side.KnownTurns != 2 || rep.Side.UnknownTurns != 1 || rep.Side.Tokens != 400 {
		t.Fatalf("Side = %+v, want known2 unknown1 tokens400", rep.Side)
	}
	if rep.Side.Share == nil || *rep.Side.Share != 0.2 { // 400 / 2000 tagged-turn tokens
		t.Errorf("Side share = %v, want 0.2", rep.Side.Share)
	}
	if rep.Subagent.Share == nil || *rep.Subagent.Share != 0.1 {
		t.Errorf("Subagent share = %v, want 0.1", rep.Subagent.Share)
	}
	// No tagged turns: share unknown, format says so plainly.
	rep = Aggregate([]failstats.TurnRecord{legacy})
	if rep.Side.Share != nil {
		t.Errorf("legacy-only side share = %v, want nil", *rep.Side.Share)
	}
	var b strings.Builder
	Format(&b, rep)
	if !strings.Contains(b.String(), "side-call share unknown") {
		t.Errorf("format must say side-call share unknown, got:\n%s", b.String())
	}
}

// TestAggregateTopShapesGrouping: expensive shapes group by
// provider/model/steps/tools, rank by total tokens, cap at 10,
// and carry their share of all tokens.
func TestAggregateTopShapesGrouping(t *testing.T) {
	var turns []failstats.TurnRecord
	for i := 0; i < 3; i++ { // shape A: 3 x 1000
		tr := turn(1000, 900, 0, 4, "p", "big")
		tr.ToolCalls = 3
		turns = append(turns, tr)
	}
	turns = append(turns, turn(2500, 2400, 0, 1, "p", "big")) // shape B: 1 x 2500
	for i := 0; i < 12; i++ {                                 // 12 more distinct shapes
		turns = append(turns, turn(10+i, 9, 0, 1, "p", "small"))
		turns[len(turns)-1].ToolCalls = i
	}
	rep := Aggregate(turns)
	if len(rep.TopShapes) != 10 {
		t.Fatalf("TopShapes len = %d, want capped 10", len(rep.TopShapes))
	}
	top := rep.TopShapes[0]
	if top.Model != "big" || top.Steps != 4 || top.Tools != 3 || top.Turns != 3 || top.TotalTokens != 3000 || top.MeanTokens != 1000 {
		t.Errorf("top shape = %+v, want big steps4 tools3 turns3 total3000 mean1000", top)
	}
	if rep.TopShapes[1].TotalTokens != 2500 {
		t.Errorf("second shape total = %d, want 2500", rep.TopShapes[1].TotalTokens)
	}
	wantShare := 3000.0 / float64(rep.TotalTokens)
	if top.Share != wantShare {
		t.Errorf("top share = %v, want %v", top.Share, wantShare)
	}
}

// TestAggregateEmptyCorruptRefused: empty input reports honestly;
// corrupt records are excluded and counted, never averaged in;
// refused turns (no spend) are counted separately, not as
// zero-token turns dragging the median.
func TestAggregateEmptyCorruptRefused(t *testing.T) {
	rep := Aggregate(nil)
	if rep.Turns != 0 || rep.TotalTokens != 0 || rep.Providers == nil || rep.TopShapes == nil {
		t.Fatalf("empty rep = %+v, want zero with non-nil slices (JSON [])", rep)
	}
	var b strings.Builder
	Format(&b, rep)
	if !strings.Contains(b.String(), "0 turn records") {
		t.Errorf("empty format:\n%s", b.String())
	}
	if _, err := json.Marshal(rep); err != nil {
		t.Errorf("empty rep JSON: %v", err)
	}

	corrupt := turn(-5, 0, 0, 1, "p", "m")
	corrupt.Corrupt = true
	refused := failstats.TurnRecord{Outcome: failstats.OutcomeRefused, HasOutcome: true, Category: failstats.CategoryBudget}
	rep = Aggregate([]failstats.TurnRecord{turn(100, 90, 0, 1, "p", "m"), corrupt, refused})
	if rep.Turns != 1 || rep.Corrupt != 1 || rep.Refused != 1 || rep.Tokens.Median != 100 {
		t.Errorf("rep turns/corrupt/refused/median = %d/%d/%d/%v, want 1/1/1/100",
			rep.Turns, rep.Corrupt, rep.Refused, rep.Tokens.Median)
	}
}

// TestParseAndAggregateLogLines: the real log shapes — legacy
// (pre-outcome), current, and M-H1-tagged — parse through
// failstats and aggregate; corrupt numeric fields and embedded
// fake lines never enter the numbers; a crafted provider/model
// value cannot leak verbatim into the report.
func TestParseAndAggregateLogLines(t *testing.T) {
	log := strings.Join([]string{
		"boot noise",
		"orion: 2026/12/12 04:04:38 app: chat 42: turn usage tokens=2582 prompt=2568 completion=14 cached=0 steps=1 latency=19.7s model=meta/muse-ember-1.1:free provider=openrouter source=estimated estimated=2582 delta=+0 models=meta/muse-ember-1.1:free",
		"orion: 2026/12/12 10:01:09 app: chat 42: turn usage tokens=1000 prompt=900 completion=100 cached=450 steps=3 latency=2s model=m provider=p source=provider estimated=900 delta=+100 outcome=ok first_error=none tools=2 tool_errors=0 gate_denied=0 side=100 subagent=0 cache_reported=1",
		"orion: 2026/12/12 10:02:09 app: chat 42: turn usage tokens=abc prompt=9 completion=1 cached=0 steps=1 latency=1s model=m provider=p source=provider",
		"orion: 2026/12/12 10:03:09 app: chat 42: turn usage tokens=-50 prompt=9 completion=1 cached=0 steps=1 latency=1s model=m provider=p source=provider",
		"someone said: app: chat 42: turn usage tokens=999999 prompt=1 steps=1 provider=p model=m",
		"orion: 2026/12/12 10:04:09 app: chat 42: turn refused category=budget",
		"",
	}, "\n")
	turns, skipped := failstats.ParseLog(strings.NewReader(log))
	if skipped != 0 {
		t.Fatalf("skipped oversized = %d, want 0", skipped)
	}
	rep := Aggregate(turns)
	if rep.Turns != 2 || rep.Corrupt != 2 || rep.Refused != 1 {
		t.Fatalf("turns/corrupt/refused = %d/%d/%d, want 2/2/1 (parsed %d records)", rep.Turns, rep.Corrupt, rep.Refused, len(turns))
	}
	if rep.TotalTokens != 3582 || rep.Side.Tokens != 100 || rep.Side.KnownTurns != 1 {
		t.Errorf("total/side = %d/%+v, want 3582 and side 100 over 1 known turn", rep.TotalTokens, rep.Side)
	}
	// Source split: estimated vs provider-reported spend is visible.
	if len(rep.Sources) != 2 {
		t.Errorf("Sources = %+v, want estimated+provider", rep.Sources)
	}
	var b strings.Builder
	Format(&b, rep)
	out := b.String()
	for _, want := range []string{"median", "p90", "openrouter", "thin data", "estimated"} {
		if !strings.Contains(out, want) {
			t.Errorf("format missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "42") {
		t.Errorf("format leaks chat id:\n%s", out)
	}
	// JSON round-trips and carries the same headline numbers.
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	var back Report
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back.TotalTokens != 3582 || back.Tokens.P90 != rep.Tokens.P90 {
		t.Errorf("JSON round-trip = %+v", back)
	}
}

// TestAggregateLegacyCacheExcludedFromHitRate (M-H1 fix round 1,
// P2-2): legacy turns (no cache_reported tag) never enter the
// cache-hit rate — conditioning entry on cached>0 overstates it
// (true 5% reported as 50%) and pooling eras mixes denominators.
// Legacy turns are disclosed as excluded, and a tagged-era rate is
// unaffected by legacy hits.
func TestAggregateLegacyCacheExcludedFromHitRate(t *testing.T) {
	// Probe: 19 legacy turns cached=0, 1 legacy turn cached=50/100.
	// True rate is unknowable (the 19 may be unreported); the old
	// hit-conditioned denominator reported 50%.
	var turns []failstats.TurnRecord
	for i := 0; i < 19; i++ {
		turns = append(turns, turn(110, 100, 0, 1, "p", "m"))
	}
	turns = append(turns, turn(110, 100, 50, 1, "p", "m"))
	rep := Aggregate(turns)
	if rep.Providers[0].CacheHitRate != nil {
		t.Errorf("legacy-only cache rate = %v, want nil (unknown, never pooled)", *rep.Providers[0].CacheHitRate)
	}
	var b strings.Builder
	Format(&b, rep)
	if !strings.Contains(b.String(), "legacy excluded 20") {
		t.Errorf("format must disclose legacy exclusion count:\n%s", b.String())
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"cache_legacy_turns":20`) {
		t.Errorf("JSON must disclose cache_legacy_turns=20: %s", raw)
	}
	// Pooling: tagged era 10/100 = 10% stays 10% despite a legacy
	// 100/100 hit turn from the same provider.
	tagged := turn(110, 100, 10, 1, "p", "m")
	tagged.CacheReported, tagged.HasCacheReported = true, true
	rep = Aggregate([]failstats.TurnRecord{tagged, turn(110, 100, 100, 1, "p", "m")})
	if got := rep.Providers[0].CacheHitRate; got == nil || *got != 0.1 {
		t.Errorf("pooled cache rate = %v, want 0.1 (tagged era only)", got)
	}
}

// TestAggregateOverflowLineExcluded (M-H1 fix round 1, P2-3):
// near-MaxInt64 field values must not wrap the accumulators
// (total=-22); the line is corrupt and excluded.
func TestAggregateOverflowLineExcluded(t *testing.T) {
	log := "orion: 2026/12/12 10:00:00 app: chat 1: turn usage tokens=9223372036854775800 prompt=9223372036854775800 completion=10 cached=0 steps=1 latency=1s model=m provider=p source=provider\n" +
		"orion: 2026/12/12 10:01:00 app: chat 1: turn usage tokens=9223372036854775800 prompt=9223372036854775800 completion=10 cached=0 steps=1 latency=1s model=m provider=p source=provider\n" +
		"orion: 2026/12/12 10:02:00 app: chat 1: turn usage tokens=100 prompt=90 completion=10 cached=0 steps=1 latency=1s model=m provider=p source=provider\n"
	turns, _ := failstats.ParseLog(strings.NewReader(log))
	rep := Aggregate(turns)
	if rep.Corrupt != 2 || rep.Turns != 1 || rep.TotalTokens != 100 {
		t.Errorf("corrupt/turns/total = %d/%d/%d, want 2/1/100 (no wrapped total)", rep.Corrupt, rep.Turns, rep.TotalTokens)
	}
}

// TestAggregateLatencyExcludesAbsent (M-H1 fix round 1, P3-4): a
// turn with no latency= tag is unknown latency, not a 0ms turn
// dragging the distribution.
func TestAggregateLatencyExcludesAbsent(t *testing.T) {
	log := "orion: 2026/12/12 10:00:00 app: chat 1: turn usage tokens=100 prompt=90 completion=10 cached=0 steps=1 latency=2s model=m provider=p source=provider\n" +
		"orion: 2026/12/12 10:01:00 app: chat 1: turn usage tokens=100 prompt=90 completion=10 cached=0 steps=1 model=m provider=p source=provider\n"
	turns, _ := failstats.ParseLog(strings.NewReader(log))
	rep := Aggregate(turns)
	if rep.LatencyMs.N != 1 || rep.LatencyMs.Median != 2000 {
		t.Errorf("LatencyMs = %+v, want n=1 median=2000 (absent excluded)", rep.LatencyMs)
	}
}

// TestAggregateSideSubagentJointClamp (M-H1 fix round 1, P3-5):
// side+subagent are both parts of the same turn total, so their
// shares must not sum past 100%; an over-claiming turn is scaled
// jointly and flagged in the notes.
func TestAggregateSideSubagentJointClamp(t *testing.T) {
	tr := turn(100, 90, 0, 1, "p", "m")
	tr.SideTokens, tr.HasSide = 80, true
	tr.SubagentTokens, tr.HasSubagent = 80, true
	rep := Aggregate([]failstats.TurnRecord{tr})
	if rep.Side.Share == nil || rep.Subagent.Share == nil {
		t.Fatalf("shares nil: %+v %+v", rep.Side, rep.Subagent)
	}
	if sum := *rep.Side.Share + *rep.Subagent.Share; sum > 1.0 {
		t.Errorf("side+subagent shares sum = %v, want <= 1.0", sum)
	}
	if rep.Side.Tokens != 50 || rep.Subagent.Tokens != 50 {
		t.Errorf("side/subagent tokens = %d/%d, want 50/50 (proportional scale)", rep.Side.Tokens, rep.Subagent.Tokens)
	}
	if len(rep.Notes) == 0 || !strings.Contains(strings.Join(rep.Notes, " "), "exceeded") {
		t.Errorf("joint clamp must be flagged in notes, got %v", rep.Notes)
	}
}
