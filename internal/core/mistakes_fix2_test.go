package core

// M-I3 fix round 2 probes: correction-extraction residuals and
// the ask_user_question timeout exclusion from tool-failure.

import (
	"context"
	"strings"
	"testing"
)

func TestCorrectionResidualsRecordNothing(t *testing.T) {
	rec := &fakeMistakeRecorder{}
	a := newV2TestAgent(t)
	a.SetMistakeRecorder(rec)
	ctx := WithMistakeSource(context.Background(), "session:abc")
	innocent := []string{
		"never again will I trust that deploy script",
		"never again shall we meet like this",
		"if we should never meet again, good luck",
		"there should never be a dull moment",
		"don't look now, but the build is green",
		"do not disturb mode is on during meetings",
		"please enable do not disturb",
		"here is the snippet:\n```\ndon't use tabs\n```\nwhat does it do?",
		"```go\n// never push to main\n```",
	}
	for _, input := range innocent {
		if _, err := a.Run(ctx, input); err != nil {
			t.Fatalf("Run(%q): %v", input, err)
		}
	}
	if entries := rec.all(); len(entries) != 0 {
		t.Fatalf("residual phrases recorded corrections: %+v", entries)
	}
}

func TestCorrectionResidualRealCorrectionsStillRecord(t *testing.T) {
	cases := []struct{ input, wantSubject string }{
		{"never again use tabs for indentation", "use tabs"},
		{"you should never force-push shared branches", "force-push"},
		{"don't look at the raw logs, summarise them", "look at"},
		{"don't use tabs\n```\nsome code\n```", "use tabs"},
	}
	for _, c := range cases {
		rec := &fakeMistakeRecorder{}
		a := newV2TestAgent(t)
		a.SetMistakeRecorder(rec)
		ctx := WithMistakeSource(context.Background(), "session:abc")
		if _, err := a.Run(ctx, c.input); err != nil {
			t.Fatalf("Run(%q): %v", c.input, err)
		}
		entries := rec.all()
		if len(entries) != 1 || entries[0].kind != "user-correction" {
			t.Fatalf("Run(%q) recorded %+v, want one user-correction", c.input, entries)
		}
		if !strings.Contains(strings.ToLower(entries[0].subject), c.wantSubject) {
			t.Fatalf("Run(%q) subject %q, want containing %q", c.input, entries[0].subject, c.wantSubject)
		}
	}
}

// ask_user_question timing out is the user not answering, not a
// tool failure: it must not feed the mistake ledger.
func TestAskUserQuestionTimeoutNotToolFailure(t *testing.T) {
	rec := &fakeMistakeRecorder{}
	a := newV2TestAgent(t)
	a.SetMistakeRecorder(rec)
	a.recordToolFailure(context.Background(), "ask_user_question", "timeout")
	if entries := rec.all(); len(entries) != 0 {
		t.Fatalf("ask_user_question timeout recorded as tool failure: %+v", entries)
	}
	// Other tools still record.
	a.recordToolFailure(context.Background(), "shell_exec", "execution")
	if entries := rec.all(); len(entries) != 1 {
		t.Fatalf("shell_exec failure not recorded: %+v", entries)
	}
}
