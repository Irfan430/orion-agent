package failstats

import (
	"errors"
	"testing"
)

// D: a turn with tool_errors>0 is never outcome=ok — not at write
// time (OutcomeFor), not when parsing a historical line that
// claims ok, and not in the aggregate pass count. A recovered
// tool error still produced an answer, but judging it "ok" hid
// exactly the failures the baseline exists to count.
func TestOutcomeForToolErrorsNeverOK(t *testing.T) {
	if got := OutcomeFor(nil, 0, 0); got != OutcomeOK {
		t.Errorf("OutcomeFor(nil, 0, 0) = %q, want ok", got)
	}
	if got := OutcomeFor(nil, 1, 0); got != OutcomeError {
		t.Errorf("OutcomeFor(nil, 1, 0) = %q, want error (tool_errors>0 is never ok)", got)
	}
	if got := OutcomeFor(errors.New("boom"), 0, 0); got != OutcomeError {
		t.Errorf("OutcomeFor(err, 0, 0) = %q, want error", got)
	}
}

func TestParseTurnLineToolErrorsDowngradesOK(t *testing.T) {
	line := "orion: 2026/12/13 10:00:00 app: chat 7: turn usage tokens=10 prompt=8 completion=2 cached=0 steps=2 latency=1s model=m provider=p source=provider estimated=9 delta=+1 outcome=ok first_error=tool tools=3 tool_errors=2 gate_denied=0"
	rec, ok := ParseTurnLine(line)
	if !ok {
		t.Fatal("line did not parse")
	}
	if rec.Outcome != OutcomeError {
		t.Errorf("outcome = %q, want error (tool_errors=2 can never be ok)", rec.Outcome)
	}
	rep := Aggregate([]TurnRecord{rec}, nil)
	if rep.Passed != 0 || rep.Failed != 1 {
		t.Errorf("aggregate passed=%d failed=%d, want 0/1", rep.Passed, rep.Failed)
	}
}
