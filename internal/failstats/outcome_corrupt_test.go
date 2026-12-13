package failstats

import "testing"

// Corrupt hardening (slice 7, G5): a corrupt tool_errors= value
// parses to 0 with Corrupt=true, so before this slice a line
// claiming outcome=ok with an unreadable tool-error counter
// judged Passed — the counter that decides ok vs error was
// exactly the field that could not be read, and the judge
// believed the ok claim anyway. Cost aggregation already
// excludes corrupt records; the failure baseline must never
// pass one. Binary precedent: unverifiable ok is error, and it
// stays in the denominator as Failed rather than vanishing.
func TestParseTurnLineCorruptCounterNeverOK(t *testing.T) {
	cases := []struct {
		name string
		line string
	}{
		{
			"garbage tool_errors",
			"orion: 2026/12/13 10:00:00 app: chat 7: turn usage tokens=10 outcome=ok first_error=none tools=2 tool_errors=banana gate_denied=0",
		},
		{
			"negative tool_errors",
			"orion: 2026/12/13 10:00:00 app: chat 7: turn usage tokens=10 outcome=ok first_error=none tools=2 tool_errors=-1 gate_denied=0",
		},
		{
			"overflow tool_errors",
			"orion: 2026/12/13 10:00:00 app: chat 7: turn usage tokens=10 outcome=ok first_error=none tools=2 tool_errors=9999999999 gate_denied=0",
		},
		{
			"garbage gate_denied",
			"orion: 2026/12/13 10:00:00 app: chat 7: turn usage tokens=10 outcome=ok first_error=none tools=2 tool_errors=0 gate_denied=banana",
		},
	}
	for _, c := range cases {
		rec, ok := ParseTurnLine(c.line)
		if !ok {
			t.Fatalf("%s: line did not parse", c.name)
		}
		if !rec.Corrupt {
			t.Errorf("%s: Corrupt = false, want true", c.name)
		}
		if rec.Outcome != OutcomeError {
			t.Errorf("%s: outcome = %q, want error (unreadable counter can never prove ok)", c.name, rec.Outcome)
		}
		rep := Aggregate([]TurnRecord{rec}, nil)
		if rep.Passed != 0 || rep.Failed != 1 {
			t.Errorf("%s: aggregate passed=%d failed=%d, want 0/1", c.name, rep.Passed, rep.Failed)
		}
	}
	// Guard: a genuinely clean line still passes, and a corrupt
	// line already claiming error stays error (no double count,
	// no relabel).
	clean := "orion: 2026/12/13 10:00:00 app: chat 7: turn usage tokens=10 outcome=ok first_error=none tools=1 tool_errors=0 gate_denied=0"
	rec, ok := ParseTurnLine(clean)
	if !ok || rec.Corrupt || rec.Outcome != OutcomeOK {
		t.Errorf("clean line = %+v ok=%v, want clean ok", rec, ok)
	}
	if rep := Aggregate([]TurnRecord{rec}, nil); rep.Passed != 1 || rep.Failed != 0 {
		t.Errorf("clean aggregate passed=%d failed=%d, want 1/0", rep.Passed, rep.Failed)
	}
}

// Aggregate judges by the evidence on the record, not only by
// the claimed outcome: a corrupt record claiming ok is Failed,
// never Passed, even if it did not come through ParseTurnLine's
// downgrade — the same defence-in-depth as the tool-error and
// gate-denial counters.
func TestAggregateCorruptNeverPassed(t *testing.T) {
	rec := TurnRecord{HasOutcome: true, Outcome: OutcomeOK, Category: CategoryNone, Corrupt: true}
	rep := Aggregate([]TurnRecord{rec}, nil)
	if rep.Passed != 0 || rep.Failed != 1 {
		t.Errorf("aggregate passed=%d failed=%d, want 0/1 (corrupt ok is never Passed)", rep.Passed, rep.Failed)
	}
}
