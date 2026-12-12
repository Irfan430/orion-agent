package core

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/tools"
)

// M-H7: cost-aware turn planning — pre-turn estimate, soft step
// budget, snippet-sufficiency signal. Aggregate mechanisms only:
// nothing here is tuned to any single question.

// Estimate accuracy bounds on fixtures whose token counts are known
// independently of the estimator: the calibration samples recorded
// in internal/model CountTokens ("hello world, this is a test" = 7
// real tokens) and hand-counted word/punctuation fixtures. The
// estimate must land within ±35% of the known count (plus the
// documented per-message framing allowance), for context and for
// the tool catalogue alike.
func TestEstimateTurnPlanAccuracyBounds(t *testing.T) {
	prose := strings.Repeat("hello world, this is a test. ", 20) // 7 tokens x20 = 140
	msgs := []model.Message{
		{Role: "system", Content: prose},
		{Role: "user", Content: prose},
	}
	plan := estimateTurnPlan(msgs, nil, 0, 40)
	known := 280 + 2*4 // content + framing allowance per message
	if plan.EstimatedContextTokens < known*65/100 || plan.EstimatedContextTokens > known*135/100 {
		t.Errorf("context estimate %d outside ±35%% of known %d", plan.EstimatedContextTokens, known)
	}
	if plan.EstimatedToolTokens != 0 {
		t.Errorf("tool estimate with no tools = %d, want 0", plan.EstimatedToolTokens)
	}
	if plan.EstPromptTokens != plan.EstimatedContextTokens {
		t.Errorf("prompt estimate %d != context %d with no tools", plan.EstPromptTokens, plan.EstimatedContextTokens)
	}

	// Tool catalogue: name + description + JSON schema are all
	// billed on every step, so all three must be counted, and
	// adding a tool must increase the estimate.
	one := []model.ToolDefinition{{
		Name:        "web_search",
		Description: "Search the web and return numbered results with snippets.",
		Parameters: map[string]any{
			"type":       "object",
			"properties": map[string]any{"query": map[string]any{"type": "string"}},
			"required":   []string{"query"},
		},
	}}
	p1 := estimateTurnPlan(msgs, one, 0, 40)
	if p1.EstimatedToolTokens <= 0 {
		t.Fatal("tool catalogue not counted in estimate")
	}
	// Hand count: description 9 words; schema JSON ~110 chars of
	// dense punctuation/identifiers. A sane estimate is tens of
	// tokens — not single digits (schema ignored), not hundreds.
	if p1.EstimatedToolTokens < 20 || p1.EstimatedToolTokens > 120 {
		t.Errorf("one-tool estimate %d outside plausible bounds [20,120]", p1.EstimatedToolTokens)
	}
	p2 := estimateTurnPlan(msgs, append(one, one[0]), 0, 40)
	if p2.EstimatedToolTokens <= p1.EstimatedToolTokens {
		t.Errorf("adding a tool did not raise estimate: %d -> %d", p1.EstimatedToolTokens, p2.EstimatedToolTokens)
	}
	if p1.EstPromptTokens != p1.EstimatedContextTokens+p1.EstimatedToolTokens {
		t.Errorf("prompt estimate %d != context+tools %d", p1.EstPromptTokens, p1.EstimatedContextTokens+p1.EstimatedToolTokens)
	}

	// Images are charged, not invisible.
	withImg := []model.Message{{Role: "user", Content: "look", Images: []model.ImageContent{{}}}}
	if got := estimateTurnPlan(withImg, nil, 0, 40).EstimatedContextTokens; got < model.EstimatedTokensPerImage {
		t.Errorf("image message estimate %d < per-image charge %d", got, model.EstimatedTokensPerImage)
	}
}

func TestEstimateTurnPlanSoftBudgetDefaultsAndClamps(t *testing.T) {
	if got := estimateTurnPlan(nil, nil, 0, 40).SoftStepBudget; got != defaultSoftStepBudget {
		t.Errorf("default soft budget = %d, want %d", got, defaultSoftStepBudget)
	}
	if got := estimateTurnPlan(nil, nil, 3, 40).SoftStepBudget; got != 3 {
		t.Errorf("configured soft budget = %d, want 3", got)
	}
	// Fix round 1 (F4): a soft budget at or past the hard cap can
	// never fire its notice, so it is effectively disabled (0) —
	// the footer must not render a fraction implying a budget
	// that does not exist. Same for the default when max_steps
	// is small, and for an explicitly negative config (off).
	for _, tc := range []struct{ configured, max int }{{99, 10}, {10, 10}, {0, 8}, {0, 5}, {-1, 40}, {-5, 40}} {
		if got := estimateTurnPlan(nil, nil, tc.configured, tc.max).SoftStepBudget; got != 0 {
			t.Errorf("soft budget configured=%d max=%d = %d, want 0 (disabled)", tc.configured, tc.max, got)
		}
	}
}

// Past the soft budget the model gets exactly one wrap-up notice
// and the turn CONTINUES — soft informs, it never hard-kills a
// turn mid-task. Under budget, no notice is injected.
func TestSoftBudgetNoticeOnceAndTurnContinues(t *testing.T) {
	cfg := testConfig(10)
	cfg.SoftStepBudget = 2
	var noticeRequests, maxNoticesInRequest int
	var firstNotice string
	prov := &fakeProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		n := 0
		for _, m := range req.Messages {
			if strings.Contains(m.Content, softBudgetNoticeMarker) {
				n++
				if firstNotice == "" {
					firstNotice = m.Content
				}
			}
		}
		if n > 0 {
			noticeRequests++
		}
		if n > maxNoticesInRequest {
			maxNoticesInRequest = n
		}
		if call <= 4 {
			return toolCallResponse("c", "web_search", `{"query":"x"}`), nil
		}
		return textResponse("final answer"), nil
	}}
	search := &countingWebTool{name: "web_search", result: fakeSearchResults}
	reg := tools.NewRegistry()
	if err := reg.Register(search); err != nil {
		t.Fatal(err)
	}
	mem := newFakeStore()
	a := newTestAgent(t, cfg, prov, reg, mem)
	out, err := a.Run(context.Background(), "do a multi step thing")
	if err != nil {
		t.Fatalf("Run past soft budget must not be killed: %v", err)
	}
	if out != "final answer" {
		t.Errorf("answer = %q, want final answer", out)
	}
	if noticeRequests == 0 {
		t.Error("no soft-budget notice reached the model past the budget")
	}
	// Exactly one notice is injected (it then rides along in the
	// in-flight transcript, so later requests legitimately carry
	// that same single copy — never a second one).
	if maxNoticesInRequest != 1 {
		t.Errorf("max notices in one request = %d, want exactly 1", maxNoticesInRequest)
	}
	// Fix round 1 (F3): wording counts COMPLETED steps. Soft
	// budget 2, notice first rides step 3, so 2 steps are done —
	// not "used 3 steps".
	if !strings.Contains(firstNotice, "completed 2 steps") {
		t.Errorf("notice wording off by one, want %q in: %q", "completed 2 steps", firstNotice)
	}
	// The notice is in-flight only: never persisted to memory.
	for _, m := range mem.allMessages() {
		if strings.Contains(m.Content, softBudgetNoticeMarker) {
			t.Error("soft-budget notice was persisted to memory")
		}
	}

	// Under budget: no notice at all.
	noticeRequests = 0
	prov2 := &fakeProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		for _, m := range req.Messages {
			if strings.Contains(m.Content, softBudgetNoticeMarker) {
				noticeRequests++
			}
		}
		return textResponse("quick"), nil
	}}
	a2 := newTestAgent(t, cfg, prov2, tools.NewRegistry(), newFakeStore())
	if _, err := a2.Run(context.Background(), "hi"); err != nil {
		t.Fatal(err)
	}
	if noticeRequests != 0 {
		t.Errorf("notice injected under budget (%d requests)", noticeRequests)
	}
}

// The plan rides TurnFinished so the footer and the turn log can
// show estimate vs actual on aggregate.
func TestTurnFinishedCarriesTurnPlan(t *testing.T) {
	cfg := testConfig(10)
	cfg.SoftStepBudget = 5
	prov := &fakeProvider{chatFn: func(call int, req model.ChatRequest) (*model.ChatResponse, error) {
		return textResponse("ok"), nil
	}}
	a := newTestAgent(t, cfg, prov, tools.NewRegistry(), newFakeStore())
	var finished *ProgressEvent
	_, err := a.RunWithEventHandler(context.Background(), "hello", func(ev ProgressEvent) {
		if ev.Kind == EventTurnFinished {
			e := ev
			finished = &e
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if finished == nil {
		t.Fatal("no TurnFinished event")
	}
	if finished.EstPromptTokens <= 0 {
		t.Errorf("EstPromptTokens = %d, want > 0 (system prompt + input)", finished.EstPromptTokens)
	}
	if finished.SoftStepBudget != 5 {
		t.Errorf("SoftStepBudget = %d, want 5", finished.SoftStepBudget)
	}
}

// Fix round 1 (F2): the in-flight cost note must not leak into
// session-memory extraction (neither the extraction prompt nor the
// snapshot noteTurnCompleted hands a custom extractor) or into the
// MaxStepsError transcript callers may resume from. It is not from
// the user and must never be summarised as a durable fact.
func TestSoftBudgetNoticeFilteredFromExtractionAndTranscript(t *testing.T) {
	notice := model.Message{Role: "user", Content: softBudgetNotice(turnPlan{SoftStepBudget: 2, EstPromptTokens: 100}, 2)}
	transcript := []model.Message{
		{Role: "user", Content: "remember I prefer short answers"},
		notice,
		{Role: "assistant", Content: "noted"},
	}
	if p := extractionPrompt(transcript); strings.Contains(p, softBudgetNoticeMarker) {
		t.Errorf("cost note reached extraction prompt:\n%s", p)
	}
	if got := (&MaxStepsError{Messages: transcript}).Transcript(); len(got) != 2 {
		t.Errorf("MaxStepsError transcript = %d messages, want 2 (cost note filtered)", len(got))
	} else {
		for _, m := range got {
			if strings.Contains(m.Content, softBudgetNoticeMarker) {
				t.Errorf("cost note reached MaxStepsError transcript: %q", m.Content)
			}
		}
	}

	a := newV2TestAgent(t)
	app := &fakeSessionAppender{}
	a.SetSessionMemoryAppender(app)
	a.SetExtractionThresholds(100, 1)
	captured := make(chan []model.Message, 1)
	a.SetSessionExtractor(func(ctx context.Context, turns []model.Message) (string, error) {
		captured <- turns
		return "- prefers short answers", nil
	})
	a.noteTurnCompleted(context.Background(), transcript)
	select {
	case turns := <-captured:
		for _, m := range turns {
			if strings.Contains(m.Content, softBudgetNoticeMarker) {
				t.Errorf("cost note reached extractor snapshot: %q", m.Content)
			}
		}
		if len(turns) != 2 {
			t.Errorf("extractor snapshot = %d messages, want 2", len(turns))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("extraction did not fire")
	}
}

// Fix round 1 (F8): the cost note is a user-role message, but it
// must not steal trimHistoryToBudget's latest-user protection from
// the real question — under a tight budget the question survives
// and old filler pays.
func TestTrimHistoryCostNoteDoesNotStealLastUserProtection(t *testing.T) {
	msgs := []model.Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "important question " + strings.Repeat("details ", 20)},
		{Role: "assistant", Content: strings.Repeat("filler ", 200)},
		{Role: "assistant", Content: strings.Repeat("more filler ", 200)},
		{Role: "user", Content: softBudgetNotice(turnPlan{SoftStepBudget: 2, EstPromptTokens: 100}, 2)},
	}
	trimmed, _ := trimHistoryToBudget(msgs, 250)
	found := false
	for _, m := range trimmed {
		if strings.Contains(m.Content, "important question") {
			found = true
		}
	}
	if !found {
		t.Errorf("real user question dropped while cost note held lastUser protection: %+v", trimmed)
	}
}
