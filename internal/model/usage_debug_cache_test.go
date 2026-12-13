package model

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// E: ORION_DEBUG_USAGE=1 logs the RAW provider usage object
// verbatim, so a cached=0 claim is provable provider-side (the
// field arrived as 0) instead of inferred from parsed counts.
// Off by default: no log line at all.
func TestRawProviderUsageDebugLog(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"model":"m1","choices":[{"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1000,"completion_tokens":10,"total_tokens":1010,"prompt_cache_hit_tokens":0,"prompt_cache_miss_tokens":1000}}`)
	}))
	defer srv.Close()

	var buf bytes.Buffer
	old := modelLogger
	modelLogger = log.New(&buf, "", 0)
	defer func() { modelLogger = old }()

	t.Setenv("ORION_DEBUG_USAGE", "")
	if _, err := mustProvider(t, "deepseek", srv.URL).Chat(context.Background(), sampleRequest()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "raw usage") {
		t.Errorf("raw usage logged while debug off:\n%s", buf.String())
	}

	t.Setenv("ORION_DEBUG_USAGE", "1")
	resp, err := mustProvider(t, "deepseek", srv.URL).Chat(context.Background(), sampleRequest())
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Usage.CacheReported || resp.Usage.CacheHit() != 0 {
		t.Fatalf("usage = %+v, want reported zero hit", resp.Usage)
	}
	out := buf.String()
	for _, want := range []string{"raw usage", "provider=deepseek", `"prompt_cache_hit_tokens":0`, `"prompt_cache_miss_tokens":1000`} {
		if !strings.Contains(out, want) {
			t.Errorf("debug log missing %q:\n%s", want, out)
		}
	}
}

// E: OpenRouter + an Anthropic model gets explicit cache_control
// on the stable system prefix (OpenRouter forwards breakpoints
// for Anthropic models; automatic-cache providers/models get
// none — the byte-stable prefix is their mechanism). The
// breakpoint must sit on the FIRST system message only: volatile
// recall sections after the history never carry one.
func TestOpenRouterAnthropicCacheControlStablePrefix(t *testing.T) {
	p := &openAIProvider{name: "openrouter", cfg: ProviderConfig{Name: "openrouter", Model: "anthropic/claude-sonnet-4"}}
	req := ChatRequest{
		Messages: []Message{
			{Role: "system", Content: "stable system prompt"},
			{Role: "user", Content: "earlier"},
			{Role: "assistant", Content: "answer"},
			{Role: "system", Content: "volatile recall"},
			{Role: "user", Content: "now"},
		},
		Tools:       []ToolDefinition{{Name: "core_a", Description: "a", Parameters: map[string]any{"type": "object"}}},
		StableTools: 1,
	}
	b, err := json.Marshal(p.buildRequest(req, false))
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(b, &wire); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(wire.Messages[0].Content), `"cache_control":{"type":"ephemeral"}`) {
		t.Errorf("stable system message has no cache_control breakpoint: %s", wire.Messages[0].Content)
	}
	if !strings.Contains(string(wire.Messages[0].Content), "stable system prompt") {
		t.Errorf("stable system content lost: %s", wire.Messages[0].Content)
	}
	for i, m := range wire.Messages[1:] {
		if strings.Contains(string(m.Content), "cache_control") {
			t.Errorf("messages[%d] carries cache_control, want only the stable prefix: %s", i+1, m.Content)
		}
	}

	// Non-Anthropic OpenRouter model and plain DeepSeek: no
	// breakpoints anywhere (automatic caching; an unknown field
	// could 400 on strict endpoints).
	for _, tc := range []struct{ name, model string }{
		{"openrouter", "deepseek/deepseek-chat"},
		{"openrouter", "openrouter/auto"},
		{"deepseek", "deepseek-chat"},
		{"openai", "gpt-5"},
		{"or-free", "or-free"},
	} {
		q := &openAIProvider{name: tc.name, cfg: ProviderConfig{Name: tc.name, Model: tc.model}}
		bb, err := json.Marshal(q.buildRequest(req, false))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(bb), "cache_control") {
			t.Errorf("%s/%s request carries cache_control, want none: %s", tc.name, tc.model, bb)
		}
	}
}

// E: Anthropic input_tokens EXCLUDES cache_read/cache_creation,
// so the prompt total is their sum — otherwise a mostly-cached
// prompt reports prompt < cached and the hit clamps away.
func TestAnthropicPromptTotalIncludesCacheTokens(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"model":"claude","content":[{"type":"text","text":"hi"}],"stop_reason":"end_turn","usage":{"input_tokens":200,"output_tokens":10,"cache_read_input_tokens":800,"cache_creation_input_tokens":100}}`)
	}))
	defer srv.Close()
	resp, err := mustProvider(t, "anthropic", srv.URL).Chat(context.Background(), sampleRequest())
	if err != nil {
		t.Fatal(err)
	}
	if resp.Usage.PromptTokens != 1100 {
		t.Errorf("PromptTokens = %d, want 1100 (200 input + 800 cache_read + 100 cache_creation)", resp.Usage.PromptTokens)
	}
	if resp.Usage.CacheHit() != 800 || resp.Usage.CacheMiss() != 300 {
		t.Errorf("split hit=%d miss=%d, want 800/300", resp.Usage.CacheHit(), resp.Usage.CacheMiss())
	}
	if resp.Usage.TotalTokens != 1110 {
		t.Errorf("TotalTokens = %d, want 1110", resp.Usage.TotalTokens)
	}
}
