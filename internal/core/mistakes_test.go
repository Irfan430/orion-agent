package core

// M-D4 (P3-3): core finding sources wired into the deterministic
// mistake ledger — drift verification (recall_v2.go) and the
// session-extraction save gate (extraction.go). The recorder is a
// structural interface; app adapts review.Ledger onto it.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/permissions"
	"github.com/irfan/orion/internal/tools"
)

type recordedMistake struct {
	kind, subject, rule, how, source string
}

type fakeMistakeRecorder struct {
	mu      sync.Mutex
	entries []recordedMistake
	err     error
}

func (f *fakeMistakeRecorder) RecordMistake(kind, subject, rule, how, source string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.entries = append(f.entries, recordedMistake{kind, subject, rule, how, source})
	return f.err
}

func (f *fakeMistakeRecorder) all() []recordedMistake {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]recordedMistake(nil), f.entries...)
}

func driftAgent(t *testing.T, rec *fakeMistakeRecorder) *Agent {
	t.Helper()
	a := newV2TestAgent(t)
	root := t.TempDir()
	writeTreeFile(t, root, "main.go", "package main\n")
	a.SetDriftRoot(root)
	src := &fakeTypedSource{memories: []TypedMemory{
		{Name: "deploy-notes", Description: "deploy flag", Type: "project", Body: "Pass `--old-flag` to deploy."},
		{Name: "good-one", Description: "favourite number", Type: "user", Body: "Favourite number is 17."},
	}}
	a.SetTypedMemorySource(src)
	a.SetMemorySelector(func(ctx context.Context, manifest []TypedMemory, input string, recentTools []string, surfaced []string) ([]string, error) {
		return []string{"deploy-notes", "good-one"}, nil
	})
	if rec != nil {
		a.SetMistakeRecorder(rec)
	}
	return a
}

func TestDriftFindingRecordedWithContextSource(t *testing.T) {
	rec := &fakeMistakeRecorder{}
	a := driftAgent(t, rec)
	ctx := WithMistakeSource(context.Background(), "session:abc")
	got := a.recallTypedFor(ctx, "guide", nil)
	if len(got) != 1 || got[0].Name != "good-one" {
		t.Fatalf("recallTypedFor = %v, want only [good-one]", namesOf(got))
	}
	entries := rec.all()
	if len(entries) != 1 {
		t.Fatalf("recorded mistakes = %v, want exactly 1 drift finding", entries)
	}
	e := entries[0]
	if e.kind != "drift" || e.subject != "deploy-notes" || e.source != "session:abc" {
		t.Fatalf("finding = %+v, want drift/deploy-notes/session:abc", e)
	}
	if !strings.Contains(e.rule, "--old-flag") || !strings.Contains(e.rule, "deploy-notes") {
		t.Fatalf("rule does not name the memory and missing ref: %q", e.rule)
	}
	if e.how == "" {
		t.Fatal("finding how is empty")
	}
}

func TestDriftFindingFallbackSourceStablePerAgentDistinctAcrossAgents(t *testing.T) {
	rec := &fakeMistakeRecorder{}
	a := driftAgent(t, rec)
	a.recallTypedFor(context.Background(), "guide", nil)
	a.recallTypedFor(context.Background(), "guide", nil)
	entries := rec.all()
	if len(entries) != 2 {
		t.Fatalf("recorded = %d, want 2 (one per recall)", len(entries))
	}
	if entries[0].source == "" || entries[0].source != entries[1].source {
		t.Fatalf("fallback sources = %q, %q; want one stable non-empty source per agent",
			entries[0].source, entries[1].source)
	}
	// A second agent (e.g. after a daemon restart) is a distinct
	// source, so the same drift can reach the ledger threshold.
	b := driftAgent(t, rec)
	b.recallTypedFor(context.Background(), "guide", nil)
	entries = rec.all()
	if entries[2].source == entries[0].source {
		t.Fatalf("second agent reused fallback source %q", entries[2].source)
	}
}

func TestDriftWithoutRecorderAndRecorderErrorAreBestEffort(t *testing.T) {
	a := driftAgent(t, nil)
	if got := a.recallTypedFor(context.Background(), "guide", nil); len(got) != 1 {
		t.Fatalf("recall without recorder = %v, want [good-one]", namesOf(got))
	}
	rec := &fakeMistakeRecorder{err: errors.New("ledger on fire")}
	b := driftAgent(t, rec)
	if got := b.recallTypedFor(context.Background(), "guide", nil); len(got) != 1 {
		t.Fatalf("recall with failing recorder = %v, want [good-one] (recording never breaks a turn)", namesOf(got))
	}
}

func TestExtractionGateDropRecorded(t *testing.T) {
	a := newV2TestAgent(t)
	rec := &fakeMistakeRecorder{}
	a.SetMistakeRecorder(rec)
	app := &fakeSessionAppender{}
	a.SetSessionMemoryAppender(app)
	// Derivable content only: the save gate drops it whole.
	a.SetSessionExtractor(func(ctx context.Context, turns []model.Message) (string, error) {
		return "The repository has a cmd/ directory. Git history shows the Agent struct was added in commit abc123.", nil
	})
	a.runSessionExtraction(WithMistakeSource(context.Background(), "session:xyz"), testTranscript())
	if app.count() != 0 {
		t.Fatalf("gate-dropped summary was appended (%d entries)", app.count())
	}
	entries := rec.all()
	if len(entries) != 1 {
		t.Fatalf("recorded = %v, want 1 extraction-gate finding", entries)
	}
	e := entries[0]
	if e.kind != "extraction-gate" || e.source != "session:xyz" || e.rule == "" || e.how == "" {
		t.Fatalf("finding = %+v, want extraction-gate with source/rule/how", e)
	}
}

func TestExtractionKeptSummaryRecordsNothing(t *testing.T) {
	a := newV2TestAgent(t)
	rec := &fakeMistakeRecorder{}
	a.SetMistakeRecorder(rec)
	app := &fakeSessionAppender{}
	a.SetSessionMemoryAppender(app)
	a.SetSessionExtractor(func(ctx context.Context, turns []model.Message) (string, error) {
		return "The owner decided to use the staging cluster for all deploys.", nil
	})
	a.runSessionExtraction(WithMistakeSource(context.Background(), "session:xyz"), testTranscript())
	if app.count() != 1 {
		t.Fatalf("kept summary not appended (%d entries)", app.count())
	}
	if entries := rec.all(); len(entries) != 0 {
		t.Fatalf("recorded = %v, want none for a kept summary", entries)
	}
}

type extractionTurnValueKey struct{}

// Fix round 1 (m-d4-review.md P3-3): background extraction must not
// retain turn context values (sender/approval/unattended marks).
// Disabled recorder = literal pre-M-D4 behaviour (Background ctx);
// enabled = only the source string is captured before the goroutine,
// still no turn values, and the gate drop is recorded under it.
func TestExtractionBackgroundContextDropsTurnValues(t *testing.T) {
	run := func(t *testing.T, rec *fakeMistakeRecorder) (any, []recordedMistake) {
		t.Helper()
		a := newV2TestAgent(t)
		if rec != nil {
			a.SetMistakeRecorder(rec)
		}
		a.SetSessionMemoryAppender(&fakeSessionAppender{})
		seen := make(chan any, 1)
		a.SetSessionExtractor(func(ctx context.Context, turns []model.Message) (string, error) {
			seen <- ctx.Value(extractionTurnValueKey{})
			// Derivable only: dropped whole by the save gate.
			return "The repository has a cmd/ directory. Git history shows the Agent struct was added in commit abc123.", nil
		})
		ctx := context.WithValue(context.Background(), extractionTurnValueKey{}, "turn-secret")
		ctx = WithMistakeSource(ctx, "session:xyz")
		a.maybeExtractSessionMemory(ctx, testTranscript())
		select {
		case v := <-seen:
			if rec == nil {
				return v, nil
			}
			// Recording happens after the extractor returns; poll.
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				if entries := rec.all(); len(entries) > 0 {
					return v, entries
				}
				time.Sleep(5 * time.Millisecond)
			}
			t.Fatal("extraction-gate finding was not recorded")
			return v, nil
		case <-time.After(5 * time.Second):
			t.Fatal("background extraction did not run")
			return nil, nil
		}
	}
	if v, _ := run(t, nil); v != nil {
		t.Fatalf("disabled recorder: extraction ctx retained turn value %v, want none (zero change)", v)
	}
	rec := &fakeMistakeRecorder{}
	v, entries := run(t, rec)
	if v != nil {
		t.Fatalf("enabled recorder: extraction ctx retained turn value %v, want none (source string only)", v)
	}
	if len(entries) != 1 || entries[0].kind != "extraction-gate" || entries[0].source != "session:xyz" {
		t.Fatalf("recorded = %+v, want one extraction-gate finding from session:xyz", entries)
	}
}

// --- M-I3: repeated tool failures + user corrections -----------------

type ledgerFailingTool struct{ kind string }

func (t *ledgerFailingTool) Name() string        { return "calculator" }
func (t *ledgerFailingTool) Description() string { return "Always fails." }
func (t *ledgerFailingTool) RiskClass() permissions.Class {
	return permissions.ClassSafe
}
func (t *ledgerFailingTool) Definition() model.ToolDefinition {
	return model.ToolDefinition{Name: "calculator", Description: t.Description(),
		Parameters: map[string]any{"type": "object"}}
}
func (t *ledgerFailingTool) Execute(_ context.Context, _ json.RawMessage) (string, error) {
	return "", &tools.ToolError{Tool: "calculator", Kind: t.kind, Err: errors.New("boom with secret-arg-value")}
}

func toolFailureAgent(t *testing.T, rec *fakeMistakeRecorder, kind string) *Agent {
	t.Helper()
	reg := tools.NewRegistry()
	if err := reg.Register(&ledgerFailingTool{kind: kind}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	a := newTestAgent(t, testConfig(5), &fakeProvider{}, reg, newFakeStore())
	if rec != nil {
		a.SetMistakeRecorder(rec)
	}
	return a
}

func TestToolFailureRecordedWithoutArgsOrErrorText(t *testing.T) {
	rec := &fakeMistakeRecorder{}
	a := toolFailureAgent(t, rec, "execution")
	ctx := WithMistakeSource(context.Background(), "session:abc")
	out, denied := a.executeTool(ctx, model.ToolCall{ID: "c1", Name: "calculator", Arguments: `{"text":"secret-arg-value"}`})
	if denied || !strings.Contains(out, "Error executing tool") {
		t.Fatalf("executeTool = %q denied=%v, want execution error text", out, denied)
	}
	entries := rec.all()
	if len(entries) != 1 {
		t.Fatalf("recorded = %v, want exactly 1 tool-failure finding", entries)
	}
	e := entries[0]
	if e.kind != "tool-failure" || e.subject != "the calculator tool" || e.source != "session:abc" {
		t.Fatalf("finding = %+v, want tool-failure/the calculator tool/session:abc", e)
	}
	if e.rule == "" || e.how == "" {
		t.Fatalf("finding rule/how empty: %+v", e)
	}
	// Arguments and raw error text may carry secrets: neither may
	// enter the ledger finding.
	if strings.Contains(e.subject+e.rule+e.how, "secret-arg-value") || strings.Contains(e.rule, "boom") {
		t.Fatalf("finding leaks args/error text: %+v", e)
	}
}

func TestToolDeniedAndCancelledRecordNothing(t *testing.T) {
	rec := &fakeMistakeRecorder{}
	a := toolFailureAgent(t, rec, "denied")
	ctx := WithMistakeSource(context.Background(), "session:abc")
	a.executeTool(ctx, model.ToolCall{ID: "c1", Name: "calculator", Arguments: `{}`})
	if entries := rec.all(); len(entries) != 0 {
		t.Fatalf("security-denied tool recorded %v, want none (a denial is a decision, not a failure)", entries)
	}
	// A cancelled context is the user interrupting, not a mistake.
	b := toolFailureAgent(t, rec, "execution")
	cctx, cancel := context.WithCancel(WithMistakeSource(context.Background(), "session:abc"))
	cancel()
	b.executeTool(cctx, model.ToolCall{ID: "c2", Name: "calculator", Arguments: `{}`})
	if entries := rec.all(); len(entries) != 0 {
		t.Fatalf("cancelled tool recorded %v, want none", entries)
	}
}

func TestUserCorrectionRecorded(t *testing.T) {
	rec := &fakeMistakeRecorder{}
	a := newV2TestAgent(t)
	a.SetMistakeRecorder(rec)
	ctx := WithMistakeSource(context.Background(), "session:abc")
	if _, err := a.Run(ctx, "No, don't use tabs for indentation, use spaces."); err != nil {
		t.Fatalf("Run: %v", err)
	}
	entries := rec.all()
	if len(entries) != 1 {
		t.Fatalf("recorded = %v, want exactly 1 user-correction finding", entries)
	}
	e := entries[0]
	if e.kind != "user-correction" || e.source != "session:abc" {
		t.Fatalf("finding = %+v, want user-correction/session:abc", e)
	}
	if !strings.Contains(strings.ToLower(e.subject), "use tabs") {
		t.Fatalf("subject %q does not name the corrected behaviour", e.subject)
	}
	if e.rule == "" || e.how == "" {
		t.Fatalf("finding rule/how empty: %+v", e)
	}
}

func TestOrdinaryAndUnattendedTurnsRecordNoCorrection(t *testing.T) {
	rec := &fakeMistakeRecorder{}
	a := newV2TestAgent(t)
	a.SetMistakeRecorder(rec)
	ctx := WithMistakeSource(context.Background(), "session:abc")
	for _, input := range []string{
		"please summarise this file for me",
		"don't forget to check the logs",
		"that's wrong",
	} {
		if _, err := a.Run(ctx, input); err != nil {
			t.Fatalf("Run(%q): %v", input, err)
		}
	}
	// A scheduled (unattended) turn's prompt is not a user correction,
	// even when it contains a don't-phrase.
	uctx := permissions.WithUnattendedContext(ctx)
	if _, err := a.Run(uctx, "don't use tabs for indentation"); err != nil {
		t.Fatalf("Run unattended: %v", err)
	}
	if entries := rec.all(); len(entries) != 0 {
		t.Fatalf("recorded = %v, want none", entries)
	}
}
