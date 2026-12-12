package core

// Golden-set harness (M-G1): the recorded turn cases in
// testdata/golden/cases.json run offline against a scripted fake
// provider and fixture tools — no network, no secrets, no live
// config. One command:
//
//	go test ./internal/core/ -run TestGoldenSet -count=1 -v
//
// (or `make golden`). Exit is non-zero on any regression: reply
// checks (substrings/regex), the exact tool-call sequence, the
// expected turn error, and the M-G1 first-error category must all
// match. What is pinned, precisely (M-G1 fix rounds 1-2):
//
//   - Input: each case declares input_contains anchors (1-3
//     substrings, the semantic tie between the input and its
//     script/checks); the harness fails a case whose input no
//     longer contains every anchor, or that declares none. The
//     scripted provider separately asserts the case input reached
//     it as the last user message — that only proves loop
//     plumbing (the harness itself sends the input), NOT that the
//     input matches the script; the anchors carry that tie.
//     Editing input and anchors together is an intentional case
//     edit the set cannot judge.
//   - Tool arguments: fixture tools assert the exact arguments
//     they EXECUTED with (checks.tool_arguments, required on
//     every case), and attempted-but-never-executed calls assert
//     theirs too (checks.denied_tool_arguments, also required;
//     non-empty exactly when gate_deny is set), so a gate-denied
//     call's attempted arguments are pinned while its
//     never-executed status is proven by the executed list.
//
// Mutating a case's input away from its anchors, a scripted tool
// call's arguments, or a denied call's arguments therefore fails
// the set instead of passing blind. The cases
// pin agent-loop behaviour (tool chaining, error recovery,
// provider failure, gate denial, budget refusal, max-steps)
// across weather, news, file ops, Bengali chat and tool chains;
// they do NOT judge live model quality — that needs real traces
// (`orion stats failures`).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/irfan/orion/internal/failstats"
	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/permissions"
	"github.com/irfan/orion/internal/tools"
)

type goldenFile struct {
	Version int          `json:"version"`
	Cases   []goldenCase `json:"cases"`
}

type goldenCase struct {
	ID    string `json:"id"`
	Area  string `json:"area"`
	Input string `json:"input"`
	// InputContains anchors the input to its script/checks: 1-3
	// substrings that must appear in Input (e.g. a weather case
	// anchors "weather" and the place). Required: without anchors
	// the input can drift to unrelated text and the scripted
	// provider still passes, because the harness sends whatever
	// Input says.
	InputContains []string `json:"input_contains"`
	MaxSteps      int      `json:"max_steps,omitempty"`
	// GateDeny installs a real permission gate denying these
	// tools: the call is attempted, never executed.
	GateDeny []string `json:"gate_deny,omitempty"`
	// RefuseError is a turn refused before it ran (budget
	// pre-flight): no provider call, no steps; the case pins
	// the refused-line category round-trip instead.
	RefuseError string                       `json:"refuse_error,omitempty"`
	Tools       map[string]goldenToolFixture `json:"tools"`
	Steps       []goldenStep                 `json:"steps"`
	Checks      goldenChecks                 `json:"checks"`
}

type goldenToolFixture struct {
	Result string `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

type goldenStep struct {
	Text     string `json:"text,omitempty"`
	Error    string `json:"error,omitempty"`
	ToolCall *struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"tool_call,omitempty"`
}

type goldenChecks struct {
	ReplyContains    []string `json:"reply_contains,omitempty"`
	ReplyNotContains []string `json:"reply_not_contains,omitempty"`
	ReplyRegex       string   `json:"reply_regex,omitempty"`
	ToolCalls        []string `json:"tool_calls"`
	// ToolArguments is the exact argument JSON of every tool
	// call that EXECUTED, in order. Required on every case:
	// undeclared arguments are how the set went blind to
	// argument regressions.
	ToolArguments []string `json:"tool_arguments"`
	// DeniedToolArguments is the exact argument JSON of every
	// tool call that was ATTEMPTED but never executed (the
	// permission gate denied it), in order. Also required on
	// every case ([] when nothing is denied; non-empty exactly
	// when the case sets gate_deny): a denied call excluded from
	// ToolArguments would otherwise have only its name pinned,
	// so mutating its attempted arguments passed blind.
	DeniedToolArguments []string `json:"denied_tool_arguments"`
	ExpectErrorContains string   `json:"expect_error_contains,omitempty"`
	FirstError          string   `json:"first_error,omitempty"`
}

// goldenAttempt is one attempted tool call: name plus the raw
// argument JSON exactly as the model (here, the script) sent it.
type goldenAttempt struct {
	name string
	args string
}

// goldenExec records fixture executions and asserts each one
// against the case's declared tool_arguments, in order. A
// mismatch is recorded, not returned as a tool error: the loop
// recovering from it must not mask the regression.
type goldenExec struct {
	mu       sync.Mutex
	expected []string
	calls    int
	executed []goldenAttempt
	problems []string
}

func (e *goldenExec) assert(name string, args json.RawMessage) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.executed = append(e.executed, goldenAttempt{name: name, args: string(args)})
	i := e.calls
	e.calls++
	if i >= len(e.expected) {
		e.problems = append(e.problems, fmt.Sprintf("tool %q executed with %s but the case declares only %d executed call(s)", name, args, len(e.expected)))
		return
	}
	if !jsonEqual(args, []byte(e.expected[i])) {
		e.problems = append(e.problems, fmt.Sprintf("executed call %d (%s) arguments = %s, want %s", i, name, args, e.expected[i]))
	}
}

// deniedCalls returns the attempted calls that never executed:
// the executed calls are an in-order subsequence of the attempted
// ones (the loop runs calls sequentially), so walk both and keep
// every attempt no execution matches. For a gate-denied case this
// is the denied call itself; if the gate regresses and the call
// runs, it moves to the executed list and both argument checks
// fail.
func deniedCalls(attempted, executed []goldenAttempt) []goldenAttempt {
	var denied []goldenAttempt
	next := 0
	for _, a := range attempted {
		if next < len(executed) && executed[next].name == a.name &&
			jsonEqual([]byte(executed[next].args), []byte(a.args)) {
			next++
			continue
		}
		denied = append(denied, a)
	}
	return denied
}

// jsonEqual compares two JSON documents by value, so key order
// and spacing in the recorded arguments do not matter — values do.
func jsonEqual(a, b []byte) bool {
	var av, bv any
	if json.Unmarshal(a, &av) != nil || json.Unmarshal(b, &bv) != nil {
		return string(a) == string(b)
	}
	return reflect.DeepEqual(av, bv)
}

// goldenTool is a fixture tool: a real tool name (so registration
// classification is the production one) with a recorded result.
type goldenTool struct {
	name    string
	fixture goldenToolFixture
	exec    *goldenExec
}

func (g goldenTool) Name() string        { return g.name }
func (g goldenTool) Description() string { return "golden fixture for " + g.name }
func (g goldenTool) RiskClass() permissions.Class {
	return permissions.Classify(g.name)
}
func (g goldenTool) Definition() model.ToolDefinition {
	return model.ToolDefinition{Name: g.name, Description: g.Description(),
		Parameters: map[string]any{"type": "object"}}
}
func (g goldenTool) Execute(_ context.Context, args json.RawMessage) (string, error) {
	g.exec.assert(g.name, args)
	if g.fixture.Error != "" {
		return "", errors.New(g.fixture.Error)
	}
	return g.fixture.Result, nil
}

func TestGoldenSet(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "golden", "cases.json"))
	if err != nil {
		t.Fatalf("read golden cases: %v", err)
	}
	var file goldenFile
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatalf("parse golden cases: %v", err)
	}
	if len(file.Cases) < 20 || len(file.Cases) > 30 {
		t.Fatalf("golden set has %d cases, want 20-30", len(file.Cases))
	}
	seen := map[string]bool{}
	areas := map[string]int{}
	for _, c := range file.Cases {
		if seen[c.ID] {
			t.Fatalf("duplicate golden case id %q", c.ID)
		}
		seen[c.ID] = true
		areas[c.Area]++
	}
	for _, c := range file.Cases {
		if c.Input == "" {
			t.Fatalf("golden case %q declares no input", c.ID)
		}
		if len(c.InputContains) < 1 || len(c.InputContains) > 3 {
			t.Fatalf("golden case %q declares %d input_contains anchors, want 1-3 tying the input to its script/checks", c.ID, len(c.InputContains))
		}
		for _, anchor := range c.InputContains {
			if strings.TrimSpace(anchor) == "" {
				t.Fatalf("golden case %q declares a blank input_contains anchor", c.ID)
			}
			if !strings.Contains(c.Input, anchor) {
				t.Fatalf("golden case %q input %q does not contain its declared anchor %q", c.ID, c.Input, anchor)
			}
		}
		if c.Checks.ToolArguments == nil {
			t.Fatalf("golden case %q declares no tool_arguments (use [] when no tool executes)", c.ID)
		}
		if c.Checks.DeniedToolArguments == nil {
			t.Fatalf("golden case %q declares no denied_tool_arguments (use [] when no call is gate-denied)", c.ID)
		}
		if len(c.GateDeny) > 0 && len(c.Checks.DeniedToolArguments) == 0 {
			t.Fatalf("golden case %q sets gate_deny but pins no denied_tool_arguments: the denied call's attempted arguments would be unpinned", c.ID)
		}
		if len(c.GateDeny) == 0 && len(c.Checks.DeniedToolArguments) > 0 {
			t.Fatalf("golden case %q pins denied_tool_arguments without gate_deny", c.ID)
		}
		if c.RefuseError != "" && len(c.Steps) != 0 {
			t.Fatalf("golden case %q: a refused turn has no provider steps", c.ID)
		}
	}
	for _, area := range []string{"weather", "news", "file", "bengali", "tool-chain", "failure"} {
		if areas[area] == 0 {
			t.Fatalf("golden set has no %q cases (areas: %v)", area, areas)
		}
	}
	for _, c := range file.Cases {
		t.Run(c.ID, func(t *testing.T) { runGoldenCase(t, c) })
	}
}

func runGoldenCase(t *testing.T, c goldenCase) {
	t.Helper()
	if c.RefuseError != "" {
		runGoldenRefusedCase(t, c)
		return
	}
	exec := &goldenExec{expected: c.Checks.ToolArguments}
	reg := tools.NewRegistry()
	for name, fixture := range c.Tools {
		if err := reg.Register(goldenTool{name: name, fixture: fixture, exec: exec}); err != nil {
			t.Fatalf("register fixture tool %q: %v", name, err)
		}
	}
	var inputProblems []string
	prov := &fakeProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		// The scripted provider asserts it received the case
		// input: the last user message must carry it, on every
		// step. This pins loop plumbing only — the harness sends
		// c.Input itself, so it cannot tie the input to the
		// script; the input_contains anchors (validated in
		// TestGoldenSet) carry that tie.
		lastUser := ""
		for _, m := range req.Messages {
			if m.Role == "user" {
				lastUser = m.Content
			}
		}
		if !strings.Contains(lastUser, c.Input) {
			inputProblems = append(inputProblems, fmt.Sprintf("provider call %d last user message %q does not contain case input %q", call, lastUser, c.Input))
		}
		if call > len(c.Steps) {
			return nil, errors.New("golden: provider script exhausted")
		}
		step := c.Steps[call-1]
		switch {
		case step.Error != "":
			return nil, errors.New(step.Error)
		case step.ToolCall != nil:
			return toolCallResponse("golden-call", step.ToolCall.Name, step.ToolCall.Arguments), nil
		default:
			return textResponse(step.Text), nil
		}
	}}
	maxSteps := c.MaxSteps
	if maxSteps <= 0 {
		maxSteps = 8
	}
	agent := newTestAgent(t, testConfig(maxSteps), prov, reg, newFakeStore())
	ctx := context.Background()
	if len(c.GateDeny) > 0 {
		rules := permissions.NewRuleStore("")
		for _, name := range c.GateDeny {
			if err := rules.Set(name, permissions.ActionDeny); err != nil {
				t.Fatalf("gate deny rule %q: %v", name, err)
			}
		}
		agent.SetPermissionGate(permissions.NewGate(rules, nil))
		ctx = permissions.WithApprovalContext(ctx, 42, 42)
	}
	var toolCalls []string
	var attempted []goldenAttempt
	var finished *ProgressEvent
	reply, err := agent.RunWithEventHandler(ctx, c.Input, func(ev ProgressEvent) {
		switch ev.Kind {
		case EventToolCallStarted:
			toolCalls = append(toolCalls, ev.ToolName)
			attempted = append(attempted, goldenAttempt{name: ev.ToolName, args: ev.Arguments})
		case EventTurnFinished:
			evCopy := ev
			finished = &evCopy
		}
	})
	if c.Checks.ExpectErrorContains != "" {
		if err == nil || !strings.Contains(err.Error(), c.Checks.ExpectErrorContains) {
			t.Fatalf("turn error = %v, want containing %q", err, c.Checks.ExpectErrorContains)
		}
	} else if err != nil {
		t.Fatalf("turn error = %v, want success (reply %q)", err, reply)
	}
	for _, want := range c.Checks.ReplyContains {
		if !strings.Contains(reply, want) {
			t.Errorf("reply %q missing %q", reply, want)
		}
	}
	for _, unwanted := range c.Checks.ReplyNotContains {
		if strings.Contains(reply, unwanted) {
			t.Errorf("reply %q must not contain %q", reply, unwanted)
		}
	}
	if c.Checks.ReplyRegex != "" {
		if !regexp.MustCompile(c.Checks.ReplyRegex).MatchString(reply) {
			t.Errorf("reply %q does not match %q", reply, c.Checks.ReplyRegex)
		}
	}
	if strings.Join(toolCalls, ",") != strings.Join(c.Checks.ToolCalls, ",") {
		t.Errorf("tool calls = %v, want %v", toolCalls, c.Checks.ToolCalls)
	}
	for _, p := range inputProblems {
		t.Error(p)
	}
	exec.mu.Lock()
	if exec.calls != len(c.Checks.ToolArguments) {
		t.Errorf("executed tool calls = %d, want %d declared in tool_arguments", exec.calls, len(c.Checks.ToolArguments))
	}
	for _, p := range exec.problems {
		t.Error(p)
	}
	executed := append([]goldenAttempt(nil), exec.executed...)
	exec.mu.Unlock()
	// Denied calls: attempted but never executed. Their exact
	// attempted arguments are pinned, and the executed list above
	// proves they never ran.
	denied := deniedCalls(attempted, executed)
	if len(denied) != len(c.Checks.DeniedToolArguments) {
		t.Errorf("denied (attempted, never executed) tool calls = %v, want %d declared in denied_tool_arguments %v",
			denied, len(c.Checks.DeniedToolArguments), c.Checks.DeniedToolArguments)
	} else {
		for i, d := range denied {
			if !jsonEqual([]byte(d.args), []byte(c.Checks.DeniedToolArguments[i])) {
				t.Errorf("denied call %d (%s) attempted arguments = %s, want %s", i, d.name, d.args, c.Checks.DeniedToolArguments[i])
			}
		}
	}
	if finished != nil && finished.GateDeniedCalls != len(c.Checks.DeniedToolArguments) {
		t.Errorf("gate_denied calls in turn stats = %d, want %d declared in denied_tool_arguments",
			finished.GateDeniedCalls, len(c.Checks.DeniedToolArguments))
	}
	if c.Checks.FirstError != "" {
		if finished == nil {
			t.Fatal("no TurnFinished event")
		}
		got := failstats.FirstErrorCategory(err, finished.ToolErrors, finished.GateDeniedCalls)
		if string(got) != c.Checks.FirstError {
			t.Errorf("first_error = %q, want %q (tool_errors=%d gate_denied=%d)",
				got, c.Checks.FirstError, finished.ToolErrors, finished.GateDeniedCalls)
		}
	}
}

// runGoldenRefusedCase pins a budget-refused turn: it never reaches
// the provider, so the case asserts the record the app writes for
// it — the refused error categorises as declared, and the
// "turn refused" line round-trips through the stats parser as a
// judged, failed turn of that category.
func runGoldenRefusedCase(t *testing.T, c goldenCase) {
	t.Helper()
	if len(c.Checks.ToolCalls) != 0 || len(c.Checks.ToolArguments) != 0 || len(c.Checks.DeniedToolArguments) != 0 {
		t.Fatalf("refused case %q must declare no tool calls", c.ID)
	}
	cat := failstats.CategorizeText("", c.RefuseError)
	if string(cat) != c.Checks.FirstError {
		t.Errorf("refused category = %q, want %q", cat, c.Checks.FirstError)
	}
	line := fmt.Sprintf("orion: 2026/12/12 06:00:00 app: chat 7: turn refused category=%s", cat)
	rec, ok := failstats.ParseTurnLine(line)
	if !ok || !rec.HasOutcome || rec.Outcome != failstats.OutcomeRefused || rec.Category != cat {
		t.Errorf("refused line round-trip = %+v ok=%v", rec, ok)
	}
}
