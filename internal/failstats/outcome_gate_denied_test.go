package failstats

import "testing"

// Gate-denial parity with D: a turn whose tool calls were denied
// by the permission gate is never outcome=ok — not at write time
// (OutcomeFor, covered in outcome_tool_errors_test.go), not when
// parsing a historical line that claims ok, and not in the
// aggregate pass count. Binary outcome precedent: a recovered
// failure is error. Before this slice the line below parsed ok
// with first_error=gate_denied and Aggregate counted it Passed
// while the category table counted the denial — outcome and
// judge disagreed exactly as in the pre-D tool-error case.
func TestOutcomeForGateDeniedNeverOK(t *testing.T) {
	if got := OutcomeFor(nil, 0, 0); got != OutcomeOK {
		t.Errorf("OutcomeFor(nil, 0, 0) = %q, want ok", got)
	}
	if got := OutcomeFor(nil, 0, 2); got != OutcomeError {
		t.Errorf("OutcomeFor(nil, 0, 2) = %q, want error (gate_denied>0 is never ok)", got)
	}
}

func TestParseTurnLineGateDeniedDowngradesOK(t *testing.T) {
	line := "orion: 2026/12/13 10:00:00 app: chat 7: turn usage tokens=10 prompt=8 completion=2 cached=0 steps=2 latency=1s model=m provider=p source=provider estimated=9 delta=+1 outcome=ok first_error=gate_denied tools=2 tool_errors=0 gate_denied=2"
	rec, ok := ParseTurnLine(line)
	if !ok {
		t.Fatal("line did not parse")
	}
	if rec.Outcome != OutcomeError {
		t.Errorf("outcome = %q, want error (gate_denied=2 can never be ok)", rec.Outcome)
	}
	if rec.Category != CategoryGateDenied {
		t.Errorf("category = %q, want gate_denied (downgrade the outcome, do not relabel the category)", rec.Category)
	}
	rep := Aggregate([]TurnRecord{rec}, nil)
	if rep.Passed != 0 || rep.Failed != 1 {
		t.Errorf("aggregate passed=%d failed=%d, want 0/1", rep.Passed, rep.Failed)
	}
}

// A non-none first_error contradicts outcome=ok on its own, even
// with zero counters: the line records that something went wrong,
// so the judge downgrades the outcome instead of passing the
// turn or relabelling the category away. The mirror image —
// first_error=none with a positive gate_denied counter — is
// judged by the counter, and the category names the denial.
func TestParseTurnLineNonNoneFirstErrorDowngradesOK(t *testing.T) {
	cases := []struct {
		name string
		line string
		want Category
	}{
		{
			"provider category, zero counters",
			"orion: 2026/12/13 10:00:00 app: chat 7: turn usage tokens=10 outcome=ok first_error=provider tools=0 tool_errors=0 gate_denied=0",
			CategoryProvider,
		},
		{
			"gate_denied category, zero counter",
			"orion: 2026/12/13 10:00:00 app: chat 7: turn usage tokens=10 outcome=ok first_error=gate_denied tools=1 tool_errors=0 gate_denied=0",
			CategoryGateDenied,
		},
		{
			"unknown category value",
			"orion: 2026/12/13 10:00:00 app: chat 7: turn usage tokens=10 outcome=ok first_error=unknown tools=0 tool_errors=0 gate_denied=0",
			CategoryOther,
		},
		{
			"none category, positive gate_denied counter",
			"orion: 2026/12/13 10:00:00 app: chat 7: turn usage tokens=10 outcome=ok first_error=none tools=2 tool_errors=0 gate_denied=2",
			CategoryGateDenied,
		},
		{
			"none category, positive tool_errors counter",
			"orion: 2026/12/13 10:00:00 app: chat 7: turn usage tokens=10 outcome=ok first_error=none tools=2 tool_errors=1 gate_denied=0",
			CategoryTool,
		},
		{
			"absent first_error, positive gate_denied counter",
			"orion: 2026/12/13 10:00:00 app: chat 7: turn usage tokens=10 outcome=ok tools=2 tool_errors=0 gate_denied=2",
			CategoryGateDenied,
		},
	}
	for _, c := range cases {
		rec, ok := ParseTurnLine(c.line)
		if !ok {
			t.Fatalf("%s: line did not parse", c.name)
		}
		if rec.Outcome != OutcomeError {
			t.Errorf("%s: outcome = %q, want error (non-none first_error / denial counter can never be ok)", c.name, rec.Outcome)
		}
		if rec.Category != c.want {
			t.Errorf("%s: category = %q, want %q", c.name, rec.Category, c.want)
		}
		rep := Aggregate([]TurnRecord{rec}, nil)
		if rep.Passed != 0 || rep.Failed != 1 {
			t.Errorf("%s: aggregate passed=%d failed=%d, want 0/1", c.name, rep.Passed, rep.Failed)
		}
	}
	// Guard: a genuinely clean line still passes.
	clean := "orion: 2026/12/13 10:00:00 app: chat 7: turn usage tokens=10 outcome=ok first_error=none tools=1 tool_errors=0 gate_denied=0"
	rec, ok := ParseTurnLine(clean)
	if !ok || rec.Outcome != OutcomeOK || rec.Category != CategoryNone {
		t.Errorf("clean line = %+v ok=%v, want ok/none", rec, ok)
	}
	if rep := Aggregate([]TurnRecord{rec}, nil); rep.Passed != 1 || rep.Failed != 0 {
		t.Errorf("clean aggregate passed=%d failed=%d, want 1/0", rep.Passed, rep.Failed)
	}
}

// Aggregate judges by the evidence on the record, not only by the
// claimed outcome: a record claiming ok while carrying a denial
// counter or a non-none category is Failed, never Passed. This
// keeps the pass count honest even for records that did not come
// through ParseTurnLine's downgrade.
func TestAggregateGateDeniedNeverPassed(t *testing.T) {
	cases := []struct {
		name string
		rec  TurnRecord
	}{
		{"ok with gate_denied counter and category", TurnRecord{HasOutcome: true, Outcome: OutcomeOK, Category: CategoryGateDenied, GateDenied: 2}},
		{"ok with gate_denied counter, none category", TurnRecord{HasOutcome: true, Outcome: OutcomeOK, Category: CategoryNone, GateDenied: 1}},
		{"ok with non-none category, zero counters", TurnRecord{HasOutcome: true, Outcome: OutcomeOK, Category: CategoryGateDenied}},
	}
	for _, c := range cases {
		rep := Aggregate([]TurnRecord{c.rec}, nil)
		if rep.Passed != 0 || rep.Failed != 1 {
			t.Errorf("%s: aggregate passed=%d failed=%d, want 0/1", c.name, rep.Passed, rep.Failed)
		}
	}
}
