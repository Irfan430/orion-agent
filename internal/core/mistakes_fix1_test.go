package core

// M-I3 fix round 1 probes: correction extraction must not fire
// on ordinary speech, and the tool-failure source must only
// record tools that actually ran and failed.

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/model"
)

func TestCorrectionFalsePositivesRecordNothing(t *testing.T) {
	rec := &fakeMistakeRecorder{}
	a := newV2TestAgent(t)
	a.SetMistakeRecorder(rec)
	ctx := WithMistakeSource(context.Background(), "session:abc")
	innocent := []string{
		"I don't know the answer to that",
		"I don't know, maybe check the logs",
		"I have never been to Poland",
		"I've never used that tool before",
		"never been there, sounds nice",
		"please stop by the shop on your way home",
		"stop by my desk later",
		"don't you think spaces are better?",
		"why don't we use spaces instead?",
		"do you never sleep?",
		"have you never tried it?",
		"translate: don't use tabs",
		"translate this to Bengali: never push on Fridays",
		"what does \"don't use tabs\" mean in Bengali?",
		"I don't like tabs very much",
		"I don't want to change anything today",
		"don't worry about it",
		"never mind, I found it",
		"stop it, that's funny",
		"don't do that again please", // no extractable behaviour
		"the train never arrives on time",
		"we never got the delivery yesterday",
		"চিন্তা করো না, সব ঠিক আছে",
	}
	for _, input := range innocent {
		if _, err := a.Run(ctx, input); err != nil {
			t.Fatalf("Run(%q): %v", input, err)
		}
	}
	if entries := rec.all(); len(entries) != 0 {
		t.Fatalf("innocent phrases recorded corrections: %+v", entries)
	}
}

func TestCorrectionRealCorrectionsStillRecord(t *testing.T) {
	cases := []struct{ input, wantSubject string }{
		{"don't use tabs for indentation", "use tabs"},
		{"No, do not push to main directly", "push to main"},
		{"please don't dump raw tool output", "dump raw"},
		{"stop using tabs please", "using tabs"},
		{"never push without running tests", "push without"},
		{"you should never force-push shared branches", "force-push"},
		{"don't ever commit secrets to the repo", "commit"},
		{"ট্যাব ব্যবহার করো না", "ব্যবহার"},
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

// Unknown tools and schema-validation failures never ran: they
// must not become tool-failure findings. A tool that ran and
// failed (execution) still records, with a bounded name.
func TestToolFailureOnlyForToolsThatRan(t *testing.T) {
	rec := &fakeMistakeRecorder{}
	a := toolFailureAgent(t, rec, "execution")
	ctx := WithMistakeSource(context.Background(), "session:abc")
	// Unknown tool: never ran.
	a.executeTool(ctx, model.ToolCall{ID: "c1", Name: "no_such_tool_xyz", Arguments: `{}`})
	if entries := rec.all(); len(entries) != 0 {
		t.Fatalf("unknown tool recorded %+v, want none", entries)
	}
	// Schema validation: calculator definition has no required
	// fields, so use a kind the registry produces for validation
	// via a tool returning invalid_args — treated the same: the
	// call was rejected on arguments, not an execution failure.
	b := toolFailureAgent(t, rec, "invalid_args")
	b.executeTool(ctx, model.ToolCall{ID: "c2", Name: "calculator", Arguments: `{}`})
	if entries := rec.all(); len(entries) != 0 {
		t.Fatalf("invalid_args recorded %+v, want none", entries)
	}
	// Execution failure still records.
	a.executeTool(ctx, model.ToolCall{ID: "c3", Name: "calculator", Arguments: `{}`})
	if entries := rec.all(); len(entries) != 1 {
		t.Fatalf("execution failure recorded %+v, want 1", entries)
	}
}

func TestToolFailureNameBounded(t *testing.T) {
	rec := &fakeMistakeRecorder{}
	a := newV2TestAgent(t)
	a.SetMistakeRecorder(rec)
	long := strings.Repeat("x", 500)
	a.recordToolFailure(context.Background(), long, "execution")
	entries := rec.all()
	if len(entries) != 1 {
		t.Fatalf("recorded %+v, want 1", entries)
	}
	if len(entries[0].subject) > 100 || strings.Contains(entries[0].rule, long) {
		t.Fatalf("tool name not bounded in finding: subject %q", entries[0].subject)
	}
}
