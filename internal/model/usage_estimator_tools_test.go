// Estimator includes tool definitions (night-2 ranked cut 3):
// when the provider reports no usage, the estimated prompt must
// count the tool definitions actually sent on that call
// (req.Tools — the deferred set as sent, not the full
// catalogue), not message contents only. Core tools measured
// 3,874 tok/call (docs/prompt-cache-discipline.md); excluding
// them understated recorded estimated turns by ~40%.
//
// Expected counts below are hand-derived literals from the
// CountTokens rules (types.go), NOT recomputed with CountTokens
// or json.Marshal in the test:
//   - messages "You are helpful." + "What is 2+2?" = 4 + 6 = 10
//     (one token per word/digit-run/punctuation mark)
//   - one tool definition as JSON
//     [{"name":"get_weather","description":"Get the weather",
//     "parameters":{"properties":{},"type":"object"}}]
//     = 44 tokens (each word run and each punctuation rune,
//     "_" included, counts once)
//   - completion "ok" = 1
//
// So with tools: prompt 10+44=54, total 55. Without: 10/11.
package model

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func estimatorFixtureRequest(withTools bool) ChatRequest {
	req := ChatRequest{Messages: []Message{
		{Role: "system", Content: "You are helpful."},
		{Role: "user", Content: "What is 2+2?"},
	}}
	if withTools {
		req.Tools = []ToolDefinition{{
			Name:        "get_weather",
			Description: "Get the weather",
			Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
		}}
	}
	return req
}

func estimatorChat(t *testing.T, response string, req ChatRequest) (*ChatResponse, string) {
	t.Helper()
	var sentBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sentBody = string(b)
		fmt.Fprint(w, response)
	}))
	defer srv.Close()
	p, err := NewProvider(ProviderConfig{Name: "or-free", BaseURL: srv.URL, Model: "or-free"})
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	resp, err := p.Chat(context.Background(), req)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	return resp, sentBody
}

const estimatorNoUsageResponse = `{"model":"m","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`

func TestEstimatedUsageIncludesSentToolDefinitions(t *testing.T) {
	resp, sent := estimatorChat(t, estimatorNoUsageResponse, estimatorFixtureRequest(true))
	if !strings.Contains(sent, "get_weather") {
		t.Fatalf("request body does not carry the tool definition: %s", sent)
	}
	u := resp.Usage
	if u.Source != UsageSourceEstimated {
		t.Errorf("Source = %q, want %q", u.Source, UsageSourceEstimated)
	}
	if u.PromptTokens != 54 {
		t.Errorf("PromptTokens = %d, want 54 (10 messages + 44 tool definition)", u.PromptTokens)
	}
	if u.CompletionTokens != 1 || u.TotalTokens != 55 || u.EstimatedTokens != 55 {
		t.Errorf("usage = %+v, want completion 1 / total 55 / estimated 55", u)
	}
}

func TestEstimatedUsageNoToolsUnchanged(t *testing.T) {
	resp, sent := estimatorChat(t, estimatorNoUsageResponse, estimatorFixtureRequest(false))
	if strings.Contains(sent, "get_weather") {
		t.Fatalf("no-tools request body unexpectedly carries tools: %s", sent)
	}
	u := resp.Usage
	if u.Source != UsageSourceEstimated {
		t.Errorf("Source = %q, want %q", u.Source, UsageSourceEstimated)
	}
	if u.PromptTokens != 10 || u.CompletionTokens != 1 || u.TotalTokens != 11 || u.EstimatedTokens != 11 {
		t.Errorf("usage = %+v, want prompt 10 / completion 1 / total 11 / estimated 11", u)
	}
}

// Fix round 1 (review P2): completion-only mixed shape.
// Anthropic/Ollama construct TotalTokens = prompt + completion
// before estimateUsage, so a partial report (input 0, output 50)
// arrives as prompt 0 / completion 50 / total 50. The heuristic
// fills the prompt (54 with the fixture tool), and the total —
// which cannot already include a prompt — must be recomputed,
// or budget/footer (charging TotalTokens) never charge the tool
// block this slice exists to count.
func TestCompletionOnlyMixedUsageRecomputesTotal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":0,"output_tokens":50}}`)
	}))
	defer srv.Close()
	resp, err := mustProvider(t, "anthropic", srv.URL).Chat(context.Background(), estimatorFixtureRequest(true))
	if err != nil {
		t.Fatalf("anthropic Chat: %v", err)
	}
	u := resp.Usage
	if u.Source != UsageSourceMixed {
		t.Errorf("Source = %q, want %q (prompt filled by heuristic)", u.Source, UsageSourceMixed)
	}
	if u.PromptTokens != 54 || u.CompletionTokens != 50 || u.TotalTokens != 104 {
		t.Errorf("usage = %+v, want prompt 54 (10 messages + 44 tool) / completion 50 reported / total 104 recomputed", u)
	}
	if u.EstimatedTokens != 55 {
		t.Errorf("EstimatedTokens = %d, want 55 (heuristic reconciliation total)", u.EstimatedTokens)
	}
}

// Guard for the same fix: when the provider DID report a total
// that can include the prompt (total > completion) but no prompt
// split, the reported total is charged verbatim — recomputing
// from the estimated prompt would overwrite a measurement.
func TestReportedTotalAboveCompletionUntouchedByPromptFill(t *testing.T) {
	const reported = `{"model":"m","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"completion_tokens":50,"total_tokens":1050}}`
	resp, _ := estimatorChat(t, reported, estimatorFixtureRequest(true))
	u := resp.Usage
	if u.Source != UsageSourceMixed {
		t.Errorf("Source = %q, want %q (prompt filled by heuristic)", u.Source, UsageSourceMixed)
	}
	if u.PromptTokens != 54 || u.CompletionTokens != 50 || u.TotalTokens != 1050 {
		t.Errorf("usage = %+v, want prompt 54 filled / completion 50 / total 1050 provider-reported untouched", u)
	}
}

func TestProviderReportedUsageUntouchedByToolEstimate(t *testing.T) {
	const reported = `{"model":"m","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1000,"completion_tokens":50,"total_tokens":1050}}`
	resp, _ := estimatorChat(t, reported, estimatorFixtureRequest(true))
	u := resp.Usage
	if u.Source != UsageSourceProvider {
		t.Errorf("Source = %q, want %q", u.Source, UsageSourceProvider)
	}
	if u.PromptTokens != 1000 || u.CompletionTokens != 50 || u.TotalTokens != 1050 {
		t.Errorf("usage = %+v, want provider-reported 1000/50/1050 untouched (no tool tokens added on top)", u)
	}
	// The reconciliation estimate still counts the sent tools, so
	// delta = reported - estimated compares like with like.
	if u.EstimatedTokens != 55 {
		t.Errorf("EstimatedTokens = %d, want 55 (10 messages + 44 tool definition + 1 completion)", u.EstimatedTokens)
	}
}
