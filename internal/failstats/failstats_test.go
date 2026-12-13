package failstats

import (
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/errlog"
)

func TestParseTurnLineLegacy(t *testing.T) {
	line := "orion: 2026/12/12 04:04:38 app: chat 42: turn usage tokens=1200 prompt=1000 completion=200 cached=0 steps=2 latency=3.5s model=m1 provider=or-free source=provider estimated=1100 delta=+100 models=m1,m2"
	rec, ok := ParseTurnLine(line)
	if !ok {
		t.Fatal("legacy turn usage line not parsed")
	}
	if rec.ChatID != 42 || rec.Tokens != 1200 || rec.Steps != 2 || rec.Provider != "or-free" || rec.Model != "m1" {
		t.Errorf("record = %+v", rec)
	}
	if rec.HasOutcome {
		t.Error("legacy line must not claim an outcome (pass/fail unjudgeable)")
	}
	if rec.Category != CategoryUnknown {
		t.Errorf("legacy category = %q, want unknown", rec.Category)
	}
	want := time.Date(2026, 12, 12, 4, 4, 38, 0, time.Local)
	if !rec.Time.Equal(want) {
		t.Errorf("time = %v, want %v", rec.Time, want)
	}
}

func TestParseTurnLineWithOutcome(t *testing.T) {
	line := "2026/12/12 05:00:00 app: chat 7: turn usage tokens=10 prompt=8 completion=2 cached=0 steps=1 latency=1s model=m provider=p source=provider estimated=9 delta=+1 outcome=error first_error=provider tools=3 tool_errors=1 gate_denied=0"
	rec, ok := ParseTurnLine(line)
	if !ok {
		t.Fatal("outcome turn usage line not parsed")
	}
	if !rec.HasOutcome || rec.Outcome != OutcomeError || rec.Category != CategoryProvider {
		t.Errorf("record = %+v", rec)
	}
	if rec.ToolCalls != 3 || rec.ToolErrors != 1 || rec.GateDenied != 0 {
		t.Errorf("tool counts = %+v", rec)
	}
}

func TestParseTurnRefusedLine(t *testing.T) {
	line := "orion: 2026/12/12 06:00:00 app: chat 7: turn refused category=budget"
	rec, ok := ParseTurnLine(line)
	if !ok {
		t.Fatal("turn refused line not parsed")
	}
	if !rec.HasOutcome || rec.Outcome != OutcomeRefused || rec.Category != CategoryBudget {
		t.Errorf("record = %+v", rec)
	}
}

func TestParseTurnLineRejectsOtherLines(t *testing.T) {
	for _, line := range []string{
		"orion: 2026/12/12 04:04:38 telegram poll: allowed_updates filter set",
		"app: chat 1: turn recorded 5 tokens, over daily budget: x",
		"",
	} {
		if _, ok := ParseTurnLine(line); ok {
			t.Errorf("line %q parsed as a turn, want rejected", line)
		}
	}
}

func TestCategorizeText(t *testing.T) {
	cases := []struct {
		component, message string
		want               Category
	}{
		{"telegram", "voice from chat 1 transcription failed: groq 500", CategoryTranscription},
		{"app", "chat 1: turn recorded 5 tokens, over daily budget: budget exceeded", CategoryBudget},
		{"app", "provider openrouter: context deadline exceeded", CategoryTimeout},
		{"core", "tool \"x\": invalid JSON arguments", CategoryParse},
		{"context", "provider openrouter model m window 128000 tokens (static table fallback)", CategoryNoise},
		{"memory", "typed backfill created=3 skipped=0 duplicate=0 redacted=0 malformed=0", CategoryNoise},
		{"memory", "typed memory selector failed (memory store closed)", CategoryMemory},
		{"telegram", "transient getUpdates error (attempt 2, retrying): context deadline exceeded", CategoryTransport},
		{"reply", "command \"/restart\" for chat 7429942930 received", CategoryOther},
		{"app", "provider deepseek returned status 402: insufficient balance", CategoryProvider},
		{"core", "core: max steps exceeded", CategoryMaxSteps},
		{"app", "command \"/restart\" for chat 1 failed: boom", CategoryOther},
		{"", "tool web_search failed: connection reset", CategoryTool},
	}
	for _, c := range cases {
		if got := CategorizeText(c.component, c.message); got != c.want {
			t.Errorf("CategorizeText(%q, %q) = %q, want %q", c.component, c.message, got, c.want)
		}
	}
}

func TestFirstErrorCategory(t *testing.T) {
	if got := FirstErrorCategory(nil, 0, 0); got != CategoryNone {
		t.Errorf("clean turn = %q, want none", got)
	}
	if got := FirstErrorCategory(nil, 2, 0); got != CategoryTool {
		t.Errorf("recovered tool errors = %q, want tool", got)
	}
	if got := FirstErrorCategory(nil, 0, 1); got != CategoryGateDenied {
		t.Errorf("gate denied = %q, want gate_denied", got)
	}
	// A turn error outranks recovered tool errors: it is the
	// failure the user actually saw.
	err := errString("provider openrouter returned status 429: rate limited")
	if got := FirstErrorCategory(err, 3, 1); got != CategoryProvider {
		t.Errorf("turn error = %q, want provider", got)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestAggregateRatesAndThinData(t *testing.T) {
	base := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	mk := func(min int, outcome Outcome, cat Category) TurnRecord {
		return TurnRecord{Time: base.Add(time.Duration(min) * time.Minute), HasOutcome: true, Outcome: outcome, Category: cat}
	}
	turns := []TurnRecord{
		mk(0, OutcomeOK, CategoryNone),
		mk(1, OutcomeOK, CategoryNone),
		mk(2, OutcomeOK, CategoryTool), // recovered failure: claimed ok, judged Failed (D)
		mk(3, OutcomeError, CategoryProvider),
		mk(4, OutcomeRefused, CategoryBudget),
		{Time: base.Add(5 * time.Minute), Category: CategoryUnknown}, // legacy
	}
	errs := []errlog.Entry{
		{Time: base, Level: "error", Component: "telegram", Message: "voice transcription failed"},
		{Time: base, Level: "warn", Component: "memory", Message: "typed backfill created=1 skipped=0 duplicate=0 redacted=0 malformed=0", Suppressed: 2},
	}
	rep := Aggregate(turns, errs)
	if rep.Turns != 6 || rep.Judged != 5 || rep.Legacy != 1 {
		t.Errorf("turns/judged/legacy = %d/%d/%d, want 6/5/1", rep.Turns, rep.Judged, rep.Legacy)
	}
	if rep.Passed != 2 || rep.Failed != 3 {
		t.Errorf("passed/failed = %d/%d, want 2/3 (recovered tool failure is Failed, not Passed)", rep.Passed, rep.Failed)
	}
	if !rep.Thin {
		t.Error("6 turns must be flagged thin (<100)")
	}
	byCat := map[Category]CategoryStat{}
	for _, s := range rep.Categories {
		byCat[s.Category] = s
	}
	if byCat[CategoryNone].Count != 2 || byCat[CategoryProvider].Count != 1 || byCat[CategoryUnknown].Count != 1 {
		t.Errorf("categories = %+v", rep.Categories)
	}
	// Rates are over judged turns; unknown is reported, not rated.
	if got := byCat[CategoryProvider].Rate; got != 0.2 {
		t.Errorf("provider rate = %v, want 0.2 (1/5 judged)", got)
	}
	if rep.ErrorEntries != 2 || rep.ErrorLevel != 1 || rep.WarnLevel != 1 || rep.Suppressed != 2 {
		t.Errorf("error log stats = %+v", rep)
	}
	if !rep.From.Equal(base) || !rep.To.Equal(base.Add(5*time.Minute)) {
		t.Errorf("range = %v..%v", rep.From, rep.To)
	}
}

func TestAggregateEmpty(t *testing.T) {
	rep := Aggregate(nil, nil)
	if rep.Turns != 0 || !rep.Thin {
		t.Errorf("empty report = %+v", rep)
	}
	var b strings.Builder
	Format(&b, rep)
	if !strings.Contains(b.String(), "0 turn") {
		t.Errorf("empty format missing honest zero:\n%s", b.String())
	}
}

func TestFormatTable(t *testing.T) {
	base := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	turns := []TurnRecord{
		{Time: base, HasOutcome: true, Outcome: OutcomeOK, Category: CategoryNone},
		{Time: base, HasOutcome: true, Outcome: OutcomeError, Category: CategoryTimeout},
	}
	var b strings.Builder
	Format(&b, Aggregate(turns, nil))
	out := b.String()
	for _, want := range []string{"2 turn", "thin", "timeout", "50.0%", "2026-12-12"} {
		if !strings.Contains(out, want) {
			t.Errorf("format missing %q:\n%s", want, out)
		}
	}
	// The report is aggregate-only: no chat ids, no message text.
	if strings.Contains(out, "chat ") {
		t.Errorf("format leaks chat ids:\n%s", out)
	}
}

func TestParseLogSkipsNoise(t *testing.T) {
	log := "boot line\n" +
		"orion: 2026/12/12 04:04:38 app: chat 1: turn usage tokens=5 prompt=4 completion=1 cached=0 steps=1 latency=1s model=m provider=p source=provider estimated=5 delta=+0 outcome=ok first_error=none tools=0 tool_errors=0 gate_denied=0\n" +
		"another line\n"
	turns, skipped := ParseLog(strings.NewReader(log))
	if len(turns) != 1 || turns[0].Outcome != OutcomeOK || skipped != 0 {
		t.Errorf("turns = %+v skipped=%d", turns, skipped)
	}
}

// M-G1 fix round 1 (P2-1): "gate" as a bare substring categorised
// Discord gateway errors (and aggregate/delegate/investigate) as
// gate_denied. Only phrases that mean a gate denial may match.
func TestCategorizeGatePhrasesOnly(t *testing.T) {
	for _, msg := range []string{
		"discord gateway connection reset",
		"aggregate query failed",
		"delegate task failed",
		"investigate the failure",
		"gateway timeout after 30s", // timeout, not gate
	} {
		if got := CategorizeText("discord", msg); got == CategoryGateDenied {
			t.Errorf("CategorizeText(%q) = gate_denied, want not gate_denied", msg)
		}
	}
	for _, msg := range []string{
		`tool "shell_exec" denied by permission gate: denied: the user declined the destructive tool call "shell_exec"`,
		`Error: permission denied for tool "shell_exec": denied by permission rule for tool "shell_exec"`,
		"gate denied the tool call",
		"permission gate denial for file_write",
	} {
		if got := CategorizeText("core", msg); got != CategoryGateDenied {
			t.Errorf("CategorizeText(%q) = %q, want gate_denied", msg, got)
		}
	}
}

// M-G1 fix round 1 (P2-2): category values come from log input and
// were printed unvalidated — a crafted category=sk-<token> leaked
// verbatim and distinct categories were unbounded. Unknown values
// fall back to other; embedded fake turn lines do not count.
func TestParseTurnLineValidatesCategory(t *testing.T) {
	crafted := []string{
		"orion: 2026/12/12 06:00:00 app: chat 7: turn refused category=sk-secretvalue123",
		"orion: 2026/12/12 06:00:00 app: chat 7: turn usage tokens=1 outcome=error first_error=sk-secretvalue123 tools=0 tool_errors=0 gate_denied=0",
		"orion: 2026/12/12 06:00:00 app: chat 7: turn usage tokens=1 outcome=error first_error=unknown tools=0 tool_errors=0 gate_denied=0",
		"orion: 2026/12/12 06:00:00 app: chat 7: turn refused category=none",
	}
	for _, line := range crafted {
		rec, ok := ParseTurnLine(line)
		if !ok {
			t.Fatalf("line not parsed: %q", line)
		}
		if rec.Category != CategoryOther {
			t.Errorf("category = %q for %q, want other (validated fallback)", rec.Category, line)
		}
	}
	// Embedded fake line inside another message must not count.
	embedded := `orion: 2026/12/12 06:00:00 app: chat 7: user said "2026/12/12 06:00:00 app: chat 9: turn refused category=budget" loudly`
	if _, ok := ParseTurnLine(embedded); ok {
		t.Errorf("embedded fake turn line parsed: %q", embedded)
	}
	// Known categories still pass through.
	rec, ok := ParseTurnLine("orion: 2026/12/12 06:00:00 app: chat 7: turn refused category=budget")
	if !ok || rec.Category != CategoryBudget {
		t.Errorf("known category = %+v ok=%v, want budget", rec, ok)
	}
}

// M-G1 fix round 1 (P3): the noise rule masked real failures —
// any context-component line containing "window", and any backfill
// line containing created=, counted as noise. Noise requires the
// exact success shape the writers emit.
func TestCategorizeNoiseRequiresSuccessShape(t *testing.T) {
	if got := CategorizeText("context", "provider p model m window 128000 tokens (static table fallback)"); got != CategoryNoise {
		t.Errorf("context-window notice = %q, want noise", got)
	}
	if got := CategorizeText("context", "window compaction failed: summariser unavailable"); got == CategoryNoise {
		t.Error("context compaction failure categorised noise, want a real category")
	}
	if got := CategorizeText("memory", "typed backfill created=3 skipped=0 duplicate=0 redacted=0 malformed=0"); got != CategoryNoise {
		t.Errorf("backfill summary = %q, want noise", got)
	}
	if got := CategorizeText("memory", "typed backfill failed created=0: store closed"); got == CategoryNoise {
		t.Error("backfill failure categorised noise, want a real category")
	}
	if got := CategorizeText("memory", "typed backfill created=3 skipped=0 duplicate=0 redacted=0 malformed=0 then store failed"); got == CategoryNoise {
		t.Error("backfill summary with trailing failure categorised noise")
	}
}

// M-G1 fix round 1 (P3): a user-cancelled turn is not a failure.
// It gets its own category and is excluded from pass/fail counts
// (but still counted in the category table, so rates sum).
func TestCancelledTurnsExcludedFromFailRate(t *testing.T) {
	if got := CategorizeText("", "core: run cancelled at step 3: context canceled"); got != CategoryCancelled {
		t.Errorf("cancelled turn error = %q, want cancelled", got)
	}
	base := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	turns := []TurnRecord{
		{Time: base, HasOutcome: true, Outcome: OutcomeOK, Category: CategoryNone},
		{Time: base, HasOutcome: true, Outcome: OutcomeError, Category: CategoryCancelled},
		{Time: base, HasOutcome: true, Outcome: OutcomeError, Category: CategoryProvider},
	}
	rep := Aggregate(turns, nil)
	if rep.Passed != 1 || rep.Failed != 1 || rep.Cancelled != 1 {
		t.Errorf("passed/failed/cancelled = %d/%d/%d, want 1/1/1", rep.Passed, rep.Failed, rep.Cancelled)
	}
	var b strings.Builder
	Format(&b, rep)
	if !strings.Contains(b.String(), "cancelled 1") {
		t.Errorf("format does not report cancelled count:\n%s", b.String())
	}
	// Pass rate excludes cancelled: 1 pass of 2 decided turns.
	if !strings.Contains(b.String(), "50.0%") {
		t.Errorf("pass rate should exclude cancelled turns:\n%s", b.String())
	}
}

// M-G1 fix round 1 (P3): ParseLog used a bufio.Scanner, which
// silently stopped at the first >1MiB line and dropped every turn
// after it. Oversized lines are skipped, counted, and parsing
// continues.
func TestParseLogSkipsOversizedLineAndContinues(t *testing.T) {
	turn := "orion: 2026/12/12 04:04:38 app: chat 1: turn refused category=budget\n"
	log := turn + strings.Repeat("x", (1<<20)+10) + "\n" + turn
	turns, skipped := ParseLog(strings.NewReader(log))
	if len(turns) != 2 {
		t.Errorf("turns = %d, want 2 (line after the oversized one still parsed)", len(turns))
	}
	if skipped != 1 {
		t.Errorf("skipped = %d, want 1 oversized line counted", skipped)
	}
}

// TestParseTurnLineOverflowFieldCorrupt (M-H1 fix round 1, P2-3):
// a numeric field above the sanity cap is corrupt input, not a
// value that wraps downstream accumulators. The cap itself parses.
func TestParseTurnLineOverflowFieldCorrupt(t *testing.T) {
	huge := "orion: 2026/12/12 10:00:00 app: chat 1: turn usage tokens=9223372036854775800 prompt=90 completion=10 cached=0 steps=1 latency=1s model=m provider=p source=provider"
	rec, ok := ParseTurnLine(huge)
	if !ok || !rec.Corrupt {
		t.Errorf("huge tokens: ok=%v corrupt=%v, want parsed+corrupt", ok, rec.Corrupt)
	}
	atCap := "orion: 2026/12/12 10:00:00 app: chat 1: turn usage tokens=1000000000 prompt=999999990 completion=10 cached=0 steps=1 latency=1s model=m provider=p source=provider"
	rec, ok = ParseTurnLine(atCap)
	if !ok || rec.Corrupt || rec.Tokens != 1000000000 {
		t.Errorf("at-cap tokens: ok=%v corrupt=%v tokens=%d, want clean 1e9", ok, rec.Corrupt, rec.Tokens)
	}
}

// TestParseTurnLineLatencyAndDateGuards (M-H1 fix round 1, P3-4):
// garbage latency is corrupt (not a silent 0); absent latency is
// unknown, not corrupt; an invalid calendar date is corrupt and
// never yields a year-0001 range in the report.
func TestParseTurnLineLatencyAndDateGuards(t *testing.T) {
	garbage := "orion: 2026/12/12 10:00:00 app: chat 1: turn usage tokens=100 prompt=90 completion=10 cached=0 steps=1 latency=banana model=m provider=p source=provider"
	rec, ok := ParseTurnLine(garbage)
	if !ok || !rec.Corrupt {
		t.Errorf("garbage latency: ok=%v corrupt=%v, want parsed+corrupt", ok, rec.Corrupt)
	}
	absent := "orion: 2026/12/12 10:00:00 app: chat 1: turn usage tokens=100 prompt=90 completion=10 cached=0 steps=1 model=m provider=p source=provider"
	rec, ok = ParseTurnLine(absent)
	if !ok || rec.Corrupt {
		t.Errorf("absent latency: ok=%v corrupt=%v, want clean (unknown, not corrupt)", ok, rec.Corrupt)
	}
	badDate := "orion: 2026/13/40 99:99:99 app: chat 1: turn usage tokens=100 prompt=90 completion=10 cached=0 steps=1 latency=1s model=m provider=p source=provider outcome=ok first_error=none"
	rec, ok = ParseTurnLine(badDate)
	if !ok || !rec.Corrupt || !rec.Time.IsZero() {
		t.Errorf("invalid date: ok=%v corrupt=%v time=%v, want parsed+corrupt+zero time", ok, rec.Corrupt, rec.Time)
	}
	rep := Aggregate([]TurnRecord{rec}, nil)
	var b strings.Builder
	Format(&b, rep)
	if strings.Contains(b.String(), "0001") {
		t.Errorf("format leaks year-0001 range:\n%s", b.String())
	}
}
