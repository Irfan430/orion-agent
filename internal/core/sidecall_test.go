// M-H5: mechanical side calls (memory selector, session
// extraction, auto-compaction summarisation) route to the
// configured cheap tier with confidence-gated escalation to the
// main model. Unconfigured = main model only, no validator.
// Bengali golden fixtures: a cheap model that answers a Bengali
// task with valid Bengali output is accepted; garbage or
// shape-breaking output escalates instead of being trusted.
package core

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/tools"
)

func sideReply(content string, total int) *model.ChatResponse {
	return &model.ChatResponse{
		Message:      model.Message{Role: "assistant", Content: content},
		FinishReason: "stop",
		Usage:        model.Usage{PromptTokens: total - 1, CompletionTokens: 1, TotalTokens: total},
	}
}

func TestSideCallSelectorRouting(t *testing.T) {
	manifest := typedMemoryManifest(testTypedMemories())

	t.Run("unconfigured: main model only", func(t *testing.T) {
		main := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
			return sideReply(`["prefer-brevity"]`, 50), nil
		}}
		a := newTestAgent(t, testConfig(5), main, tools.NewRegistry(), newFakeStore())
		got, err := a.defaultMemorySelector(context.Background(), manifest, "ছোট করে বলো", nil, nil)
		if err != nil || len(got) != 1 || main.calls() != 1 {
			t.Fatalf("got=%v err=%v main.calls=%d", got, err, main.calls())
		}
	})

	t.Run("bengali golden: cheap valid selection accepted, main untouched", func(t *testing.T) {
		main := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
			t.Error("main model called for a valid cheap selection")
			return sideReply(`[]`, 50), nil
		}}
		cheap := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
			return sideReply(`["prefer-brevity"]`, 10), nil
		}}
		a := newTestAgent(t, testConfig(5), main, tools.NewRegistry(), newFakeStore())
		a.SetSideCallProvider(cheap, []string{"selector"}, true)
		got, err := a.defaultMemorySelector(context.Background(), manifest, "আমাকে সবসময় ছোট করে উত্তর দাও", nil, nil)
		if err != nil || len(got) != 1 || got[0] != "prefer-brevity" {
			t.Fatalf("got=%v err=%v", got, err)
		}
		if cheap.calls() != 1 || main.calls() != 0 {
			t.Errorf("calls cheap=%d main=%d, want 1/0", cheap.calls(), main.calls())
		}
		if u := a.takeSideChannelUsage(); u.TotalTokens != 10 {
			t.Errorf("side usage = %d, want cheap tier's 10 (side= tag)", u.TotalTokens)
		}
	})

	t.Run("cheap garbage escalates once to main, both attempts metered", func(t *testing.T) {
		cheap := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
			return sideReply("আমি জানি না কোনটা relevant", 10), nil
		}}
		main := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
			return sideReply(`["favourite-number"]`, 50), nil
		}}
		a := newTestAgent(t, testConfig(5), main, tools.NewRegistry(), newFakeStore())
		a.SetSideCallProvider(cheap, []string{"selector"}, true)
		got, err := a.defaultMemorySelector(context.Background(), manifest, "আমার প্রিয় সংখ্যা কত?", nil, nil)
		if err != nil || len(got) != 1 || got[0] != "favourite-number" {
			t.Fatalf("got=%v err=%v", got, err)
		}
		if cheap.calls() != 1 || main.calls() != 1 {
			t.Errorf("calls cheap=%d main=%d, want 1/1", cheap.calls(), main.calls())
		}
		if u := a.takeSideChannelUsage(); u.TotalTokens != 60 {
			t.Errorf("side usage = %d, want 60 (cheap+escalation)", u.TotalTokens)
		}
	})

	t.Run("cheap names only unknown memories: low confidence, escalates", func(t *testing.T) {
		cheap := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
			return sideReply(`["hallucinated-memory"]`, 10), nil
		}}
		main := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
			return sideReply(`[]`, 50), nil
		}}
		a := newTestAgent(t, testConfig(5), main, tools.NewRegistry(), newFakeStore())
		a.SetSideCallProvider(cheap, []string{"selector"}, true)
		got, err := a.defaultMemorySelector(context.Background(), manifest, "আজকের আবহাওয়া কেমন?", nil, nil)
		if err != nil || len(got) != 0 || main.calls() != 1 {
			t.Fatalf("got=%v err=%v main.calls=%d", got, err, main.calls())
		}
	})

	// Same instance as main is not routing: no validator may
	// apply, or the identical call's result would be held to
	// the cheap bar with escalation suppressed as a repeat.
	t.Run("same instance as main is a no-op", func(t *testing.T) {
		main := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
			return sideReply(`["hallucinated-memory"]`, 50), nil
		}}
		a := newTestAgent(t, testConfig(5), main, tools.NewRegistry(), newFakeStore())
		a.SetSideCallProvider(main, []string{"selector"}, true)
		got, err := a.defaultMemorySelector(context.Background(), manifest, "আজকের আবহাওয়া কেমন?", nil, nil)
		if err != nil || len(got) != 0 || main.calls() != 1 {
			t.Fatalf("got=%v err=%v main.calls=%d, want unconfigured behaviour (empty, no error, one call)", got, err, main.calls())
		}
	})

	t.Run("task not routed: selector stays on main", func(t *testing.T) {
		cheap := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
			t.Error("cheap tier called for an unrouted task")
			return sideReply(`[]`, 10), nil
		}}
		main := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
			return sideReply(`["deploy-notes"]`, 50), nil
		}}
		a := newTestAgent(t, testConfig(5), main, tools.NewRegistry(), newFakeStore())
		a.SetSideCallProvider(cheap, []string{"extraction"}, true)
		got, err := a.defaultMemorySelector(context.Background(), manifest, "deploy করো", nil, nil)
		if err != nil || len(got) != 1 || cheap.calls() != 0 {
			t.Fatalf("got=%v err=%v cheap.calls=%d", got, err, cheap.calls())
		}
	})
}

func TestSideCallExtractionAndCompactionRouting(t *testing.T) {
	turns := []model.Message{
		{Role: "user", Content: "মনে রাখো, আমি সবসময় বাংলায় ছোট উত্তর পছন্দ করি"},
		{Role: "assistant", Content: "ঠিক আছে, বাংলায় ছোট করে উত্তর দেব।"},
	}

	t.Run("bengali golden: cheap bullet extraction accepted", func(t *testing.T) {
		main := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
			t.Error("main called for valid cheap extraction")
			return sideReply("", 50), nil
		}}
		cheap := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
			return sideReply("- ব্যবহারকারী বাংলায় ছোট উত্তর পছন্দ করেন", 12), nil
		}}
		a := newTestAgent(t, testConfig(5), main, tools.NewRegistry(), newFakeStore())
		a.SetSideCallProvider(cheap, []string{"extraction"}, true)
		got, err := a.defaultSessionExtractor(context.Background(), turns)
		if err != nil || !strings.Contains(got, "বাংলায়") || main.calls() != 0 {
			t.Fatalf("got=%q err=%v main.calls=%d", got, err, main.calls())
		}
	})

	t.Run("cheap prose extraction escalates", func(t *testing.T) {
		cheap := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
			return sideReply("The user said some things about language preferences and brevity in replies.", 12), nil
		}}
		main := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
			return sideReply("- User prefers short Bengali replies", 50), nil
		}}
		a := newTestAgent(t, testConfig(5), main, tools.NewRegistry(), newFakeStore())
		a.SetSideCallProvider(cheap, []string{"extraction"}, true)
		got, err := a.defaultSessionExtractor(context.Background(), turns)
		if err != nil || !strings.Contains(got, "short Bengali") || main.calls() != 1 {
			t.Fatalf("got=%q err=%v main.calls=%d", got, err, main.calls())
		}
		if u := a.takeSideChannelUsage(); u.TotalTokens != 62 {
			t.Errorf("side usage = %d, want 62", u.TotalTokens)
		}
	})

	t.Run("degenerate cheap compaction summary escalates", func(t *testing.T) {
		old := []model.Message{
			{Role: "user", Content: "আমার প্রিয় সংখ্যা ১৭ এবং আমি কাকি বুকিতে থাকি, ফর্কলিফ্ট সার্টিফিকেট করতে চাই"},
			{Role: "assistant", Content: "নোট করলাম: প্রিয় সংখ্যা ১৭, কাকি বুকি, ফর্কলিফ্ট পরিকল্পনা।"},
		}
		cheap := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
			return sideReply("ok ok ok ok ok ok ok ok", 12), nil
		}}
		main := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
			return sideReply("ব্যবহারকারীর প্রিয় সংখ্যা ১৭, তিনি কাকি বুকিতে থাকেন এবং ফর্কলিফ্ট সার্টিফিকেটের পরিকল্পনা করছেন, যা তার পরবর্তী কাজের সিদ্ধান্ত।", 50), nil
		}}
		a := newTestAgent(t, testConfig(5), main, tools.NewRegistry(), newFakeStore())
		a.SetSideCallProvider(cheap, []string{"compaction"}, true)
		got, err := a.defaultCompactionSummariser(context.Background(), old)
		if err != nil || !strings.Contains(got, "ফর্কলিফ্ট") || main.calls() != 1 {
			t.Fatalf("got=%q err=%v main.calls=%d", got, err, main.calls())
		}
	})

	// The validator must judge the text downstream actually
	// gates — redacted, then what-not-to-save filtered — not
	// the raw reply. Here every shared token sits in a
	// derivable sentence the filter drops, so the raw reply
	// preserves the source but the kept subset does not:
	// accepting it would trip the compaction breaker instead
	// of escalating to a summary that survives downstream.
	t.Run("cheap summary failing after downstream filter escalates", func(t *testing.T) {
		old := []model.Message{
			{Role: "user", Content: "project plan build discussion turn"},
			{Role: "assistant", Content: "decided to proceed with the project build"},
			{Role: "user", Content: "reviewed the project plan and build schedule"},
		}
		cheap := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
			return sideReply("The repository has a cmd/ directory covering the project plan build schedule discussion turns. The user smiled warmly today.", 12), nil
		}}
		main := &fakeProvider{chatFn: func(int, model.ChatRequest) (*model.ChatResponse, error) {
			return sideReply("The user discussed the project plan and decided to proceed with the build schedule after reviewing the discussion turns.", 50), nil
		}}
		a := newTestAgent(t, testConfig(5), main, tools.NewRegistry(), newFakeStore())
		a.SetSideCallProvider(cheap, []string{"compaction"}, true)
		got, err := a.defaultCompactionSummariser(context.Background(), old)
		if err != nil || !strings.Contains(got, "decided to proceed") || cheap.calls() != 1 || main.calls() != 1 {
			t.Fatalf("got=%q err=%v calls cheap=%d main=%d, want escalation to the main summary", got, err, cheap.calls(), main.calls())
		}
	})
}
