package core

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/permissions"
	"github.com/irfan/orion/internal/subagent"
	"github.com/irfan/orion/internal/tools"
)

// Outcome-honesty slice 2 (G2/G4): tool-error counting must use the
// typed failure signal, never sniff result text for an "Error"
// prefix. Seam: Agent.Run with a fake provider + fake/real tools,
// asserting the TurnFinished counters (the public event the turn
// log's outcome= is derived from).

type typedStubTool struct {
	name   string
	result string
	err    error
}

func (t *typedStubTool) Name() string        { return t.name }
func (t *typedStubTool) Description() string { return "test tool " + t.name }
func (t *typedStubTool) RiskClass() permissions.Class {
	return permissions.Classify(t.name)
}
func (t *typedStubTool) Definition() model.ToolDefinition {
	return model.ToolDefinition{Name: t.name, Description: t.Description()}
}
func (t *typedStubTool) Execute(_ context.Context, _ json.RawMessage) (string, error) {
	return t.result, t.err
}

type typedSink struct{}

func (typedSink) AddSubagentUsage(int) {}

// typedFailureTurn runs one turn whose first step calls toolName
// with args, then answers with text, and returns TurnFinished.
func typedFailureTurn(t *testing.T, reg *tools.Registry, toolName, args string) ProgressEvent {
	t.Helper()
	prov := &fakeProvider{
		chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
			if call == 1 {
				return toolCallResponse("call-1", toolName, args), nil
			}
			return textResponse("done"), nil
		},
	}
	a := newTestAgent(t, testConfig(5), prov, reg, newFakeStore())
	var finished ProgressEvent
	got := false
	out, err := a.RunWithEventHandler(context.Background(), "do it", func(ev ProgressEvent) {
		if ev.Kind == EventTurnFinished {
			finished = ev
			got = true
		}
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out != "done" {
		t.Fatalf("Run = %q, want %q", out, "done")
	}
	if !got {
		t.Fatal("no TurnFinished event emitted")
	}
	return finished
}

func typedRegistry(t *testing.T, tool tools.Tool) *tools.Registry {
	t.Helper()
	reg := tools.NewRegistry()
	if err := reg.Register(tool); err != nil {
		t.Fatal(err)
	}
	return reg
}

// A successful tool whose content starts with "Error" is not a
// tool error. (calculator: a computed tool whose result reaches
// the counter unwrapped — external-content tools like file_read
// are delimiter-wrapped, which masked the prefix sniff.)
func TestTypedFailureSuccessTextStartingWithErrorCountsZero(t *testing.T) {
	stub := &typedStubTool{name: "calculator", result: "Error handling in Go: a field guide"}
	finished := typedFailureTurn(t, typedRegistry(t, stub), "calculator", `{}`)
	if finished.ToolCalls != 1 || finished.ToolErrors != 0 || finished.GateDeniedCalls != 0 {
		t.Errorf("TurnFinished calls/errors/gateDenied = %d/%d/%d, want 1/0/0 (success text starting with Error is not a failure)",
			finished.ToolCalls, finished.ToolErrors, finished.GateDeniedCalls)
	}
}

// A genuine tool error still counts exactly one tool error.
func TestTypedFailureGenuineToolErrorCountsOne(t *testing.T) {
	stub := &typedStubTool{name: "file_read", err: errors.New("disk exploded")}
	finished := typedFailureTurn(t, typedRegistry(t, stub), "file_read", `{"path":"notes.txt"}`)
	if finished.ToolCalls != 1 || finished.ToolErrors != 1 || finished.GateDeniedCalls != 0 {
		t.Errorf("TurnFinished calls/errors/gateDenied = %d/%d/%d, want 1/1/0",
			finished.ToolCalls, finished.ToolErrors, finished.GateDeniedCalls)
	}
}

// A prepare-phase refusal (invalid JSON arguments, never executed)
// still counts one tool error, as the prefix sniff counted it.
func TestTypedFailurePrepareRefusalCountsOne(t *testing.T) {
	stub := &typedStubTool{name: "file_read", result: "ok"}
	finished := typedFailureTurn(t, typedRegistry(t, stub), "file_read", `not json`)
	if finished.ToolCalls != 1 || finished.ToolErrors != 1 || finished.GateDeniedCalls != 0 {
		t.Errorf("TurnFinished calls/errors/gateDenied = %d/%d/%d, want 1/1/0 (prepare refusal is a tool error)",
			finished.ToolCalls, finished.ToolErrors, finished.GateDeniedCalls)
	}
}

// G4: a failed subagent child fetched via subagent_result is a
// successful payload with the failure in-band; it must count one
// tool error so the parent turn cannot record outcome=ok.
func TestTypedFailureFailedSubagentResultCountsOne(t *testing.T) {
	mgr := subagent.NewManagerWithExecutor(2, func(_ context.Context, _ string) (string, subagent.Usage, error) {
		return "", subagent.Usage{Tokens: 10}, errors.New("child blew up")
	})
	t.Cleanup(mgr.Shutdown)
	id, err := mgr.Spawn("doomed brief", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Wait(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if st, _ := mgr.Status(id); st != subagent.StatusFailed {
		t.Fatalf("child status = %q, want %q", st, subagent.StatusFailed)
	}
	subTools, err := tools.NewSubagentTools(mgr, typedSink{})
	if err != nil {
		t.Fatal(err)
	}
	reg := tools.NewRegistry()
	for _, tool := range subTools {
		if err := reg.Register(tool); err != nil {
			t.Fatal(err)
		}
	}
	args, _ := json.Marshal(map[string]any{"id": id})
	finished := typedFailureTurn(t, reg, "subagent_result", string(args))
	if finished.ToolCalls != 1 || finished.ToolErrors != 1 || finished.GateDeniedCalls != 0 {
		t.Errorf("TurnFinished calls/errors/gateDenied = %d/%d/%d, want 1/1/0 (failed child is a tool error)",
			finished.ToolCalls, finished.ToolErrors, finished.GateDeniedCalls)
	}
}

// typedInBandTool returns a payload with the typed Failed flag
// (the screenshot aux-failure / failed-subagent shape: nil error,
// failure in-band).
type typedInBandTool struct {
	typedStubTool
	failed bool
}

func (t *typedInBandTool) ExecuteResult(_ context.Context, _ json.RawMessage) (tools.ToolResult, error) {
	return tools.ToolResult{Text: t.result, Failed: t.failed}, nil
}

// Fix round 1 (P1 counting seam): an in-band Failed result counts
// one tool error at TurnFinished even when its payload is JSON
// that does not start with "Error" (the screenshot
// description_error variant the prefix sniff never counted).
func TestTypedFailureInBandFailedJSONCountsOne(t *testing.T) {
	stub := &typedInBandTool{
		typedStubTool: typedStubTool{name: "calculator", result: `{"description_error":"402"}`},
		failed:        true,
	}
	finished := typedFailureTurn(t, typedRegistry(t, stub), "calculator", `{}`)
	if finished.ToolCalls != 1 || finished.ToolErrors != 1 || finished.GateDeniedCalls != 0 {
		t.Errorf("TurnFinished calls/errors/gateDenied = %d/%d/%d, want 1/1/0 (in-band Failed counts)",
			finished.ToolCalls, finished.ToolErrors, finished.GateDeniedCalls)
	}
}

// Fix round 1 (P2): a gate denial counts in GateDeniedCalls only,
// never also as a tool error (no double count at TurnFinished).
func TestTypedFailureGateDenialCountsGateOnly(t *testing.T) {
	rules := permissions.NewRuleStore("")
	gate := permissions.NewGate(rules, func(ctx context.Context, req permissions.ApprovalRequest) error {
		return nil
	})
	stub := &gateStubTool{name: "shell_exec"}
	prov := &fakeProvider{
		chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
			if call == 1 {
				return toolCallResponse("call-1", "shell_exec", `{"command":"echo hi"}`), nil
			}
			return textResponse("done"), nil
		},
	}
	ctx := permissions.WithUnattendedContext(permissions.WithApprovalContext(context.Background(), 42, 42))
	_, finished := fc3Turn(t, ctx, prov, gate, stub)
	if finished.ToolCalls != 1 || finished.GateDeniedCalls != 1 || finished.ToolErrors != 0 {
		t.Errorf("TurnFinished calls/gateDenied/errors = %d/%d/%d, want 1/1/0 (gate denial is not a tool error)",
			finished.ToolCalls, finished.GateDeniedCalls, finished.ToolErrors)
	}
}

// Fix round 1 (P2): executeToolResult preserves the typed Failed
// flag on the returned result — in-band failure, prepare refusal,
// and success alike — so single-call callers see the same signal
// the batch counter uses.
func TestExecuteToolResultPreservesFailedFlag(t *testing.T) {
	stub := &typedInBandTool{
		typedStubTool: typedStubTool{name: "calculator", result: `{"description_error":"402"}`},
		failed:        true,
	}
	prov := &fakeProvider{}
	a := newTestAgent(t, testConfig(5), prov, typedRegistry(t, stub), newFakeStore())

	res, denied := a.executeToolResult(context.Background(),
		model.ToolCall{ID: "c1", Name: "calculator", Arguments: `{}`})
	if denied || !res.Failed {
		t.Errorf("in-band failure: denied=%v Failed=%v, want false/true", denied, res.Failed)
	}
	res, denied = a.executeToolResult(context.Background(),
		model.ToolCall{ID: "c2", Name: "calculator", Arguments: `not json`})
	if denied || !res.Failed {
		t.Errorf("prepare refusal: denied=%v Failed=%v, want false/true", denied, res.Failed)
	}
	stub.failed = false
	res, denied = a.executeToolResult(context.Background(),
		model.ToolCall{ID: "c3", Name: "calculator", Arguments: `{}`})
	if denied || res.Failed {
		t.Errorf("success: denied=%v Failed=%v, want false/false", denied, res.Failed)
	}
}

// Fix round 1 (P2): cancelRemaining counts cancelled calls as tool
// errors, consistent with the in-wave cancellation slots (which
// set failed=true) — the same cancellation must not count
// differently depending on which wave boundary it hit.
func TestCancelRemainingCountsToolErrors(t *testing.T) {
	stub := &typedStubTool{name: "calculator", result: "ok"}
	prov := &fakeProvider{}
	a := newTestAgent(t, testConfig(5), prov, typedRegistry(t, stub), newFakeStore())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stats toolBatchStats
	appended := 0
	fetchCount := 0
	searchedUsable := false
	err := a.executeToolBatch(ctx, 1, []model.ToolCall{
		{ID: "c1", Name: "calculator", Arguments: `{}`},
		{ID: "c2", Name: "calculator", Arguments: `{}`},
	}, model.Usage{}, &fetchCount, &searchedUsable, a.newToolTurnState(), &stats, func(model.Message) { appended++ })
	if err == nil {
		t.Fatal("executeToolBatch on cancelled ctx = nil error, want cancellation")
	}
	if appended != 2 || stats.calls != 2 || stats.toolErrors != 2 || stats.gateDenied != 0 {
		t.Errorf("appended=%d calls/errors/gateDenied=%d/%d/%d, want 2 and 2/2/0",
			appended, stats.calls, stats.toolErrors, stats.gateDenied)
	}
}
