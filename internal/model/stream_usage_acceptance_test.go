package model

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Streaming usage acceptance (night-2 slice): aggregators/proxies
// commonly attach the final usage object to the finish-reason chunk
// (non-empty choices) instead of sending the dedicated
// empty-choices chunk OpenAI's include_usage produces. Dropping
// that shape left every Telegram (streaming) turn estimated with
// cached=0. Usage is therefore accepted on any chunk that signals
// completion — empty choices, or a choice carrying a finish_reason
// — and still ignored on mid-stream content snapshots, so per-chunk
// cumulative usage is never summed (last accepted wins).

func streamUsageServer(t *testing.T, chunks ...string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, c := range chunks {
			fmt.Fprint(w, c)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return srv
}

// (a) Usage on the finish chunk (with choices) is provider-reported,
// cache split included — both the empty-delta finish chunk and the
// final-content-plus-finish chunk shapes.
func TestOpenAIStreamAcceptsUsageOnFinishChunk(t *testing.T) {
	cases := []struct {
		name   string
		chunks []string
	}{
		{
			name: "empty delta finish chunk",
			chunks: []string{
				"data: {\"choices\":[{\"delta\":{\"content\":\"hi\"},\"finish_reason\":null}]}\n\n",
				"data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":10530,\"completion_tokens\":3,\"total_tokens\":10533,\"prompt_tokens_details\":{\"cached_tokens\":8000}}}\n\n",
			},
		},
		{
			name: "final content and finish on same chunk",
			chunks: []string{
				"data: {\"choices\":[{\"delta\":{\"content\":\"h\"},\"finish_reason\":null}]}\n\n",
				"data: {\"choices\":[{\"delta\":{\"content\":\"i\"},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":10530,\"completion_tokens\":3,\"total_tokens\":10533,\"prompt_tokens_details\":{\"cached_tokens\":8000}}}\n\n",
			},
		},
		{
			name: "tool_calls finish chunk",
			chunks: []string{
				"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"get_weather\",\"arguments\":\"{}\"}}]},\"finish_reason\":null}]}\n\n",
				"data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"tool_calls\"}],\"usage\":{\"prompt_tokens\":10530,\"completion_tokens\":3,\"total_tokens\":10533,\"prompt_tokens_details\":{\"cached_tokens\":8000}}}\n\n",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := streamUsageServer(t, tc.chunks...)
			resp, err := mustProvider(t, "openai", srv.URL).Stream(context.Background(), sampleRequest(), func(chunk string) error { return nil })
			if err != nil {
				t.Fatalf("Stream: %v", err)
			}
			if resp.Usage.Source != UsageSourceProvider {
				t.Fatalf("Source = %q, want %q (finish-chunk usage must not fall back to the estimator)", resp.Usage.Source, UsageSourceProvider)
			}
			if resp.Usage.PromptTokens != 10530 || resp.Usage.CompletionTokens != 3 || resp.Usage.TotalTokens != 10533 {
				t.Fatalf("Usage = %+v, want provider 10530/3/10533", resp.Usage)
			}
			if !resp.Usage.CacheReported || resp.Usage.CacheHit() != 8000 {
				t.Fatalf("CacheReported=%v CacheHit=%d, want true/8000", resp.Usage.CacheReported, resp.Usage.CacheHit())
			}
		})
	}
}

// (b) Usage on the dedicated empty-choices final chunk still works,
// and wins over an earlier finish-chunk usage (last accepted, never
// summed).
func TestOpenAIStreamEmptyChoicesUsageStillAcceptedAndWins(t *testing.T) {
	srv := streamUsageServer(t,
		"data: {\"choices\":[{\"delta\":{\"content\":\"hi\"},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":100,\"completion_tokens\":1,\"total_tokens\":101}}\n\n",
		"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":10530,\"completion_tokens\":3,\"total_tokens\":10533,\"prompt_cache_hit_tokens\":10527,\"prompt_cache_miss_tokens\":3}}\n\n",
	)
	resp, err := mustProvider(t, "openai", srv.URL).Stream(context.Background(), sampleRequest(), func(chunk string) error { return nil })
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if resp.Usage.Source != UsageSourceProvider || resp.Usage.PromptTokens != 10530 || resp.Usage.TotalTokens != 10533 {
		t.Fatalf("Usage = %+v, want empty-choices provider usage 10530/10533 (not summed with finish chunk)", resp.Usage)
	}
	if !resp.Usage.CacheReported || resp.Usage.CacheHit() != 10527 {
		t.Fatalf("CacheReported=%v CacheHit=%d, want true/10527", resp.Usage.CacheReported, resp.Usage.CacheHit())
	}
}

// (c) No usage anywhere: estimated fallback unchanged. Usage riding
// only on mid-stream content chunks (no finish_reason, no final
// empty-choices chunk) is a cumulative snapshot and stays ignored.
func TestOpenAIStreamNoFinalUsageFallsBackToEstimate(t *testing.T) {
	cases := []struct {
		name   string
		chunks []string
	}{
		{
			name: "no usage at all",
			chunks: []string{
				"data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"},\"finish_reason\":\"stop\"}]}\n\n",
			},
		},
		{
			name: "usage only on mid-stream content chunks",
			chunks: []string{
				"data: {\"choices\":[{\"delta\":{\"content\":\"Hel\"}}],\"usage\":{\"prompt_tokens\":1000,\"completion_tokens\":1,\"total_tokens\":1001}}\n\n",
				"data: {\"choices\":[{\"delta\":{\"content\":\"lo\"},\"finish_reason\":\"stop\"}]}\n\n",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := streamUsageServer(t, tc.chunks...)
			resp, err := mustProvider(t, "openai", srv.URL).Stream(context.Background(), sampleRequest(), func(chunk string) error { return nil })
			if err != nil {
				t.Fatalf("Stream: %v", err)
			}
			// sampleRequest estimate: 10 message + 44 tool-definition
			// prompt tokens (hand-derived in
			// usage_estimator_tools_test.go), "Hello" = 1 completion.
			if resp.Usage.Source != UsageSourceEstimated {
				t.Fatalf("Source = %q, want %q", resp.Usage.Source, UsageSourceEstimated)
			}
			if resp.Usage.PromptTokens != 54 || resp.Usage.CompletionTokens != 1 || resp.Usage.TotalTokens != 55 {
				t.Fatalf("Usage = %+v, want estimate 54/1/55", resp.Usage)
			}
			if resp.Usage.CacheReported {
				t.Fatal("CacheReported must be false when no final usage was accepted")
			}
		})
	}
}
